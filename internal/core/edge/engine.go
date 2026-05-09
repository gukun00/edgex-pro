package edge

import (
	"context"
	"edge-gateway/internal/core/pipeline"
	"edge-gateway/internal/model"
	"edge-gateway/internal/sqlite"
	"edge-gateway/internal/storage"
	"fmt"
	"log"
	"sync"
	"time"
)

type ruleTask struct {
	rule model.EdgeRule
	val  model.Value
}

// Engine is the core edge computing engine that evaluates rules and executes actions.
type Engine struct {
	rules      map[string]model.EdgeRule
	pipeline   *pipeline.DataPipeline
	nbm        NorthboundManager
	cm         ChannelManager
	store      *storage.Storage
	mu         sync.RWMutex
	saveFunc   func([]model.EdgeRule) error
	ruleStates map[string]*model.RuleRuntimeState
	windows    map[string][]model.Value
	stateMu    sync.RWMutex
	valueCache map[string]model.Value
	cacheMu    sync.RWMutex

	// Shared Source Index
	ruleIndex map[string][]string // Key: "ChannelID/DeviceID/PointID", Value: []RuleID
	indexMu   sync.RWMutex

	// Worker Pool
	workerPool  chan *ruleTask
	workerCount int
	wg          sync.WaitGroup

	// Metrics
	statsMu        sync.RWMutex
	rulesTriggered int64
	rulesExecuted  int64
	rulesDropped   int64

	stopOnce sync.Once

	// Minute-level bblot cache
	bblotMu     sync.Mutex
	minuteCache map[string]*model.RuleMinuteSnapshot

	// Test Hook
	actionHook func(ruleID string, action model.RuleAction, val model.Value, env map[string]any, err error)

	// Dependency Injection for Testing
	writer DeviceIO

	// Context for cancellation
	ctx    context.Context
	cancel context.CancelFunc
}

// DeviceIO defines the interface for device read/write operations.
type DeviceIO interface {
	WritePoint(channelID, deviceID, pointID string, value any) error
	ReadPoint(channelID, deviceID, pointID string) (model.Value, error)
}

// NorthboundManager defines the interface for northbound communication.
type NorthboundManager interface {
	PublishMQTT(clientID, topic string, payload []byte) error
	PublishMQTTClient(configID, topic string, payload []byte) error
	PublishHTTP(configID string, payload []byte) error
}

// ChannelManager defines the interface for channel management.
type ChannelManager interface {
	WritePoint(channelID, deviceID, pointID string, value any) error
	ReadPoint(channelID, deviceID, pointID string) (model.Value, error)
}

// Metrics contains runtime metrics for the edge engine.
type Metrics struct {
	WorkerPoolSize    int   `json:"worker_pool_size"`
	WorkerPoolUsage   int   `json:"worker_pool_usage"`
	RuleCount         int   `json:"rule_count"`
	SharedSourceCount int   `json:"shared_source_count"`
	CacheSize         int   `json:"cache_size"`
	RulesTriggered    int64 `json:"rules_triggered"`
	RulesExecuted     int64 `json:"rules_executed"`
	RulesDropped      int64 `json:"rules_dropped"`
}

// NewEngine creates a new edge computing engine.
func NewEngine(pipeline *pipeline.DataPipeline, store *storage.Storage, saveFunc func([]model.EdgeRule) error) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{
		ctx:         ctx,
		cancel:      cancel,
		rules:       make(map[string]model.EdgeRule),
		pipeline:    pipeline,
		store:       store,
		saveFunc:    saveFunc,
		ruleStates:  make(map[string]*model.RuleRuntimeState),
		windows:     make(map[string][]model.Value),
		valueCache:  make(map[string]model.Value),
		minuteCache: make(map[string]*model.RuleMinuteSnapshot),
		ruleIndex:   make(map[string][]string),
		workerPool:  make(chan *ruleTask, 1000), // Buffer size 1000
		workerCount: 10,                         // Default 10 workers
	}
}

// SharedSourceInfo contains information about shared data sources.
type SharedSourceInfo struct {
	SourceID        string   `json:"source_id"`
	Subscribers     []string `json:"subscribers"`
	SubscriberCount int      `json:"subscriber_count"`
}

// SetNorthboundManager sets the northbound manager for MQTT/HTTP publishing.
func (e *Engine) SetNorthboundManager(nbm NorthboundManager) {
	e.nbm = nbm
}

// SetChannelManager sets the channel manager for device control.
func (e *Engine) SetChannelManager(cm ChannelManager) {
	e.cm = cm
	if e.writer == nil {
		e.writer = cm
	}
}

// SetDeviceWriter sets the device writer interface.
func (e *Engine) SetDeviceWriter(w DeviceIO) {
	e.writer = w
}

// SetStorage sets the storage backend.
func (e *Engine) SetStorage(s *storage.Storage) {
	e.store = s
}

// SetActionHook sets a hook function for action execution monitoring.
func (e *Engine) SetActionHook(hook func(ruleID string, action model.RuleAction, val model.Value, env map[string]any, err error)) {
	e.actionHook = hook
}

// Start starts the edge computing engine.
func (e *Engine) Start() {
	// Load rules from database
	if err := e.loadRulesFromDB(); err != nil {
		log.Printf("Warning: Failed to load rules from database: %v", err)
	}

	// Restore state from DB
	e.restoreState()

	// Start Workers
	for i := 0; i < e.workerCount; i++ {
		e.wg.Add(1)
		go e.workerLoop(i)
	}

	// Register handler to data pipeline
	e.pipeline.AddHandler(e.handleValue)

	// Start retry loop
	go e.retryLoop()

	log.Println("Edge Compute Manager started with", e.workerCount, "workers")
}

// Stop stops the edge computing engine gracefully.
func (e *Engine) Stop() {
	e.stopOnce.Do(func() {
		e.cancel() // Cancel context
		close(e.workerPool)
		e.wg.Wait()
	})
}

// workerLoop is the main loop for worker goroutines.
func (e *Engine) workerLoop(id int) {
	defer e.wg.Done()
	for task := range e.workerPool {
		e.executeRule(task.rule, task.val)
		e.statsMu.Lock()
		e.rulesExecuted++
		e.statsMu.Unlock()
	}
}

// UpsertRule creates or updates a rule.
func (e *Engine) UpsertRule(rule model.EdgeRule) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Sanitize rule configuration to remove redundant UI data
	e.sanitizeRule(&rule)

	// If update, remove old index entries first
	if _, exists := e.rules[rule.ID]; exists {
		e.removeFromIndex(rule.ID)
	}

	e.rules[rule.ID] = rule

	// Add new index
	e.indexRule(rule)

	// Save to database
	if err := e.saveRuleToDB(rule); err != nil {
		log.Printf("Warning: Failed to save rule to database: %v", err)
		// Continue anyway, rule is in memory
	}

	return e.persist()
}

// DeleteRule deletes a rule by ID.
func (e *Engine) DeleteRule(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, ok := e.rules[id]; !ok {
		return fmt.Errorf("rule not found")
	}

	e.removeFromIndex(id)
	delete(e.rules, id)

	// Delete from database
	if err := e.deleteRuleFromDB(id); err != nil {
		log.Printf("Warning: Failed to delete rule from database: %v", err)
		// Continue anyway, rule is removed from memory
	}

	return e.persist()
}

// GetRules returns all rules.
func (e *Engine) GetRules() []model.EdgeRule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	rules := make([]model.EdgeRule, 0, len(e.rules))
	for _, r := range e.rules {
		rules = append(rules, r)
	}
	return rules
}

// persist persists all rules to storage.
func (e *Engine) persist() error {
	if e.saveFunc == nil {
		return nil
	}
	rules := make([]model.EdgeRule, 0, len(e.rules))
	for _, r := range e.rules {
		rules = append(rules, r)
	}
	return e.saveFunc(rules)
}

// loadRulesFromDB loads edge rules from SQLite database
func (e *Engine) loadRulesFromDB() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	repo, err := sqlite.NewEdgeRuleRepository()
	if err != nil {
		return fmt.Errorf("failed to create edge rule repository: %w", err)
	}

	rules, err := repo.GetAllRules(ctx)
	if err != nil {
		return fmt.Errorf("failed to load rules from database: %w", err)
	}

	if len(rules) > 0 {
		e.mu.Lock()
		for _, rule := range rules {
			e.rules[rule.ID] = rule
		}
		e.rebuildIndex()
		e.mu.Unlock()
		log.Printf("Loaded %d edge rules from database", len(rules))
	} else {
		log.Println("No edge rules found in database")
	}

	return nil
}

// saveRuleToDB saves a single rule to SQLite database
func (e *Engine) saveRuleToDB(rule model.EdgeRule) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repo, err := sqlite.NewEdgeRuleRepository()
	if err != nil {
		return fmt.Errorf("failed to create edge rule repository: %w", err)
	}

	return repo.UpsertRule(ctx, rule)
}

// deleteRuleFromDB deletes a rule from SQLite database
func (e *Engine) deleteRuleFromDB(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repo, err := sqlite.NewEdgeRuleRepository()
	if err != nil {
		return fmt.Errorf("failed to create edge rule repository: %w", err)
	}

	return repo.DeleteRule(ctx, id)
}

// sanitizeRule removes redundant UI data from rule actions.
func (e *Engine) sanitizeRule(rule *model.EdgeRule) {
	for i := range rule.Actions {
		if rule.Actions[i].Type == "device_control" {
			if targets, ok := rule.Actions[i].Config["targets"].([]interface{}); ok {
				for _, t := range targets {
					if targetMap, ok := t.(map[string]interface{}); ok {
						delete(targetMap, "_deviceList")
						delete(targetMap, "_pointList")
					} else if targetMap, ok := t.(map[string]any); ok {
						delete(targetMap, "_deviceList")
						delete(targetMap, "_pointList")
					}
				}
			}
		}
	}
}
