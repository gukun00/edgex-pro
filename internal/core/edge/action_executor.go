package edge

import (
	"bytes"
	"context"
	"edge-gateway/internal/model"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// handleValue is the main entry point for processing incoming values.
func (e *Engine) handleValue(val model.Value) {
	// Update Cache (Thread Safe)
	cacheKey := fmt.Sprintf("%s/%s/%s", val.ChannelID, val.DeviceID, val.PointID)
	e.cacheMu.Lock()
	e.valueCache[cacheKey] = val
	e.cacheMu.Unlock()

	// Find Matched Rules via Index (O(1) lookup)
	e.indexMu.RLock()
	ruleIDs, exists := e.ruleIndex[cacheKey]
	e.indexMu.RUnlock()

	if !exists || len(ruleIDs) == 0 {
		return
	}

	e.mu.RLock()
	var matchedRules []model.EdgeRule
	for _, id := range ruleIDs {
		if rule, ok := e.rules[id]; ok {
			if rule.Enable {
				// Check Interval Logic (Throttling)
				if rule.CheckInterval != "" {
					e.stateMu.RLock()
					state := e.ruleStates[rule.ID]
					e.stateMu.RUnlock()

					if state != nil {
						if interval, err := time.ParseDuration(rule.CheckInterval); err == nil {
							if time.Since(state.LastCheckTime) < interval {
								continue
							}
						}
					}
				}
				matchedRules = append(matchedRules, rule)
			}
		}
	}
	e.mu.RUnlock()

	// Sort by Priority (High to Low)
	if len(matchedRules) > 1 {
		sort.Slice(matchedRules, func(i, j int) bool {
			return matchedRules[i].Priority > matchedRules[j].Priority
		})
	}

	// Dispatch to Worker Pool
	for _, rule := range matchedRules {
		e.statsMu.Lock()
		e.rulesTriggered++
		e.statsMu.Unlock()

		select {
		case e.workerPool <- &ruleTask{rule: rule, val: val}:
			// Queued successfully
		default:
			e.statsMu.Lock()
			e.rulesDropped++
			e.statsMu.Unlock()
			log.Printf("[EdgeCompute] Worker pool full, dropping rule execution for rule %s", rule.ID)
		}
	}
}

// executeRule executes a single rule against a value.
func (e *Engine) executeRule(rule model.EdgeRule, val model.Value) {
	e.stateMu.Lock()
	state, exists := e.ruleStates[rule.ID]
	if !exists {
		state = &model.RuleRuntimeState{
			RuleID:        rule.ID,
			RuleName:      rule.Name,
			Enable:        rule.Enable,
			CurrentStatus: "NORMAL",
		}
		e.ruleStates[rule.ID] = state
	}
	e.stateMu.Unlock()

	// Prepare Env for Expression
	env := make(map[string]any)
	// Try to convert trigger value to float for numeric comparisons
	triggerVal := val.Value
	if fVal, ok := toFloat(triggerVal); ok {
		triggerVal = fVal
	}
	env["value"] = triggerVal // Current triggering value

	// Populate env with aliases from cache
	if len(rule.Sources) > 0 {
		e.cacheMu.RLock()
		for _, src := range rule.Sources {
			if src.Alias == "" && src.PointID == "" {
				continue
			}

			var srcVal any
			found := false

			// Check if the triggering value belongs to this source
			// If so, use the triggering value as it is the most up-to-date
			if matchSource(src, val) {
				srcVal = val.Value
				found = true
			} else {
				key := fmt.Sprintf("%s/%s/%s", src.ChannelID, src.DeviceID, src.PointID)
				if v, ok := e.valueCache[key]; ok {
					srcVal = v.Value
					found = true
				}
			}

			if found {
				// Try to convert to float for better expression compatibility
				if fVal, ok := toFloat(srcVal); ok {
					srcVal = fVal
				}

				if src.Alias != "" {
					env[src.Alias] = srcVal
				}
				if src.PointID != "" {
					env[src.PointID] = srcVal
				}
			} else {
				// Missing value - use NaN to ensure comparisons fail safely (false) instead of crashing
				if src.Alias != "" {
					env[src.Alias] = math.NaN()
				}
				if src.PointID != "" {
					env[src.PointID] = math.NaN()
				}
			}
		}
		e.cacheMu.RUnlock()
	}

	var rawTriggered bool
	var err error
	var outputVal model.Value = val

	switch rule.Type {
	case "threshold", "state":
		rawTriggered, err = evaluateThreshold(rule.Condition, env)
	case "calculation":
		// Calculation rules always "trigger" if calculation succeeds,
		// and they output a new value.
		var res any
		res, err = evaluateCalculation(rule.Expression, env)
		if err == nil {
			outputVal.Value = res
			rawTriggered = true
		}
	case "window":
		rawTriggered, outputVal, err = e.evaluateWindow(rule, val, env)
	default:
		// Default to threshold if condition exists, otherwise ignore
		if rule.Condition != "" {
			rawTriggered, err = evaluateThreshold(rule.Condition, env)
		}
	}

	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	// Persist state changes
	defer func() { go e.saveRuleState(rule.ID) }()

	if err != nil {
		state.ErrorMessage = err.Error()
		log.Printf("Rule %s evaluation error: %v", rule.Name, err)
		return
	}

	finalTriggered := false

	if !rawTriggered {
		// Reset counters
		state.ConditionStart = time.Time{}
		state.ConditionCount = 0
		finalTriggered = false
		state.CurrentStatus = "NORMAL"
	} else {
		// Condition Met
		if state.ConditionStart.IsZero() {
			state.ConditionStart = time.Now()
		}
		state.ConditionCount++

		// Check Constraints
		constraintsMet := true
		if rule.State != nil {
			// Duration
			if rule.State.Duration != "" {
				if dur, err := time.ParseDuration(rule.State.Duration); err == nil {
					if time.Since(state.ConditionStart) < dur {
						constraintsMet = false
						state.CurrentStatus = "WARNING" // Pending
					}
				}
			}
			// Count
			if rule.State.Count > 0 {
				if state.ConditionCount < rule.State.Count {
					constraintsMet = false
					if state.CurrentStatus != "WARNING" {
						state.CurrentStatus = "WARNING"
					}
				}
			}
		}

		if constraintsMet {
			finalTriggered = true
		}
	}

	if finalTriggered {
		prevStatus := state.CurrentStatus

		state.LastTrigger = time.Now()
		state.TriggerCount++
		state.CurrentStatus = "ALARM"
		state.LastValue = outputVal.Value
		state.ErrorMessage = ""

		// Record execution result to bblot
		e.recordMinuteSnapshot(state)

		// Check TriggerMode
		shouldExecute := true
		if rule.TriggerMode == "on_change" {
			// Only execute if previous status was NOT ALARM
			if prevStatus == "ALARM" {
				shouldExecute = false
			}
		}

		if shouldExecute {
			go e.executeActions(rule.ID, rule.Actions, outputVal, env)
		}
	} else {
		// Record status change/normal state to bblot
		e.recordMinuteSnapshot(state)
	}
}

// executeActions executes all actions for a triggered rule.
func (e *Engine) executeActions(ruleID string, actions []model.RuleAction, val model.Value, env map[string]any) {
	for i, action := range actions {
		// Frequency Limit Check
		if intervalStr, ok := action.Config["interval"].(string); ok && intervalStr != "" {
			if duration, err := time.ParseDuration(intervalStr); err == nil {
				e.stateMu.Lock()
				state := e.ruleStates[ruleID]
				if state != nil {
					if state.ActionLastRuns == nil {
						state.ActionLastRuns = make(map[int]time.Time)
					}
					lastRun := state.ActionLastRuns[i]
					if time.Since(lastRun) < duration {
						e.stateMu.Unlock()
						continue // Skip this action
					}
					// Update last run time
					state.ActionLastRuns[i] = time.Now()
					// Trigger save in background to persist state
					go e.saveRuleState(ruleID)
				}
				e.stateMu.Unlock()
			}
		}

		go func(act model.RuleAction) {
			// Use manager context or create a per-action context with timeout if needed
			err := e.executeSingleAction(e.ctx, ruleID, act, val, env)
			if e.actionHook != nil {
				e.actionHook(ruleID, act, val, env, err)
			}
			if err != nil {
				log.Printf("[EdgeAction] Action failed: %v", err)
				e.saveFailedAction(ruleID, act, val, env, err.Error())
			}
		}(action)
	}
}

// resolveValueTemplate resolves template strings in values.
func (e *Engine) resolveValueTemplate(val any, env map[string]any) any {
	strVal, ok := val.(string)
	if !ok {
		return val
	}
	// Check if it looks like a template
	if !strings.Contains(strVal, "${") {
		return val
	}

	// Resolve template
	resolved := os.Expand(strVal, func(k string) string {
		if v, ok := env[k]; ok {
			return fmt.Sprintf("%v", v)
		}
		return ""
	})

	return resolved
}

// executeSingleAction executes a single action based on its type.
func (e *Engine) executeSingleAction(ctx context.Context, ruleID string, action model.RuleAction, val model.Value, env map[string]any) (err error) {
	// Test Hook
	defer func() {
		if e.actionHook != nil {
			e.actionHook(ruleID, action, val, env, err)
		}
	}()

	// Check context cancellation
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	switch action.Type {
	case "log":
		return e.executeLog(ctx, ruleID, action, val)
	case "device_control":
		return e.executeDeviceControl(ctx, ruleID, action, val, env)
	case "mqtt":
		return e.executeMqtt(ctx, ruleID, action, val, env)
	case "database":
		return e.executeDatabase(ctx, ruleID, action, val, env)
	case "http":
		return e.executeHttp(ctx, ruleID, action, val, env)
	default:
		return fmt.Errorf("unsupported action type: %s", action.Type)
	}
}

// executeLog executes a log action.
func (e *Engine) executeLog(ctx context.Context, ruleID string, action model.RuleAction, val model.Value) error {
	level, _ := action.Config["level"].(string)
	msg, _ := action.Config["message"].(string)
	if msg == "" {
		msg = fmt.Sprintf("Rule %s triggered", ruleID)
	}
	prefix := "[EdgeAction]"
	switch strings.ToLower(level) {
	case "warn":
		log.Printf("%s [WARN] %s", prefix, msg)
	case "error":
		log.Printf("%s [ERROR] %s", prefix, msg)
	default:
		log.Printf("%s [INFO] %s", prefix, msg)
	}
	return nil
}

// executeDeviceControl executes a device control action.
func (e *Engine) executeDeviceControl(ctx context.Context, ruleID string, action model.RuleAction, val model.Value, env map[string]any) error {
	if e.writer == nil {
		return fmt.Errorf("DeviceWriter not available")
	}

	channelID, _ := action.Config["channel_id"].(string)
	deviceID, _ := action.Config["device_id"].(string)
	pointID, _ := action.Config["point_id"].(string)
	valToWrite := action.Config["value"]

	if channelID == "" || deviceID == "" || pointID == "" {
		return fmt.Errorf("missing channel_id, device_id or point_id")
	}

	if valToWrite == nil {
		valToWrite = val.Value
	} else {
		valToWrite = e.resolveValueTemplate(valToWrite, env)
	}

	return e.writer.WritePoint(channelID, deviceID, pointID, valToWrite)
}

// executeMqtt executes an MQTT publish action.
func (e *Engine) executeMqtt(ctx context.Context, ruleID string, action model.RuleAction, val model.Value, env map[string]any) error {
	if e.nbm == nil {
		return fmt.Errorf("NorthboundManager not available")
	}
	topic, _ := action.Config["topic"].(string)
	clientID, _ := action.Config["client_id"].(string)
	configID, _ := action.Config["mqtt_config_id"].(string)

	payload, err := json.Marshal(val)
	if err != nil {
		return err
	}

	if msg, ok := action.Config["message"].(string); ok && msg != "" {
		resolvedMsg := os.Expand(msg, func(k string) string {
			if v, ok := env[k]; ok {
				return fmt.Sprintf("%v", v)
			}
			return ""
		})
		payload = []byte(resolvedMsg)
	}

	if configID != "" {
		return e.nbm.PublishMQTTClient(configID, topic, payload)
	}

	if topic == "" {
		return nil
	}

	return e.nbm.PublishMQTT(clientID, topic, payload)
}

// executeDatabase executes a database save action.
func (e *Engine) executeDatabase(ctx context.Context, ruleID string, action model.RuleAction, val model.Value, env map[string]any) error {
	if e.store == nil {
		return fmt.Errorf("storage not available")
	}
	bucket, _ := action.Config["bucket"].(string)
	if bucket == "" {
		bucket = "rule_events"
	}
	key := fmt.Sprintf("%s_%d", ruleID, time.Now().UnixNano())

	data := map[string]interface{}{
		"rule_id": ruleID,
		"value":   val,
		"time":    time.Now(),
	}

	return e.store.SaveData(bucket, key, data)
}

// executeHttp executes an HTTP request action.
func (e *Engine) executeHttp(ctx context.Context, ruleID string, action model.RuleAction, val model.Value, env map[string]any) error {
	payload, err := json.Marshal(val)
	if err != nil {
		return err
	}

	if msg, ok := action.Config["body"].(string); ok && msg != "" {
		resolvedMsg := os.Expand(msg, func(k string) string {
			if v, ok := env[k]; ok {
				return fmt.Sprintf("%v", v)
			}
			return ""
		})
		payload = []byte(resolvedMsg)
	}

	// Check for Northbound Config Reference
	configID, _ := action.Config["http_config_id"].(string)
	if configID != "" {
		if e.nbm == nil {
			return fmt.Errorf("NorthboundManager not available")
		}
		return e.nbm.PublishHTTP(configID, payload)
	}

	// Legacy Inline HTTP
	url, _ := action.Config["url"].(string)
	if url == "" {
		return nil
	}
	method, _ := action.Config["method"].(string)
	if method == "" {
		method = "POST"
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewBuffer(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// saveFailedAction saves a failed action for retry.
func (e *Engine) saveFailedAction(ruleID string, action model.RuleAction, val model.Value, env map[string]any, errStr string) {
	if e.store == nil {
		return
	}
	// Only retry idempotent actions or safe ones
	// For now support mqtt and device_control
	if action.Type != "mqtt" && action.Type != "device_control" {
		return
	}

	fa := model.FailedAction{
		ID:         fmt.Sprintf("%d", time.Now().UnixNano()),
		RuleID:     ruleID,
		Action:     action,
		Value:      val,
		Timestamp:  time.Now(),
		RetryCount: 0,
		LastError:  errStr,
		Env:        env,
	}
	if err := e.store.SaveData("DataCache", fa.ID, fa); err != nil {
		log.Printf("Failed to save failed action: %v", err)
	}
}

// retryLoop periodically retries failed actions.
func (e *Engine) retryLoop() {
	ticker := time.NewTicker(30 * time.Second)
	for range ticker.C {
		e.processFailedActions()
	}
}

// processFailedActions processes and retries failed actions.
func (e *Engine) processFailedActions() {
	if e.store == nil {
		return
	}
	e.store.LoadAll("DataCache", func(k, v []byte) error {
		var fa model.FailedAction
		if err := json.Unmarshal(v, &fa); err != nil {
			return nil
		}

		// Retry logic
		// Use manager context
		err := e.executeSingleAction(e.ctx, fa.RuleID, fa.Action, fa.Value, fa.Env)
		if err == nil {
			// Success, remove
			e.store.DeleteData("DataCache", fa.ID)
			log.Printf("Retry success for action %s", fa.ID)
		} else {
			// Fail, update count
			fa.RetryCount++
			fa.LastError = err.Error()
			if fa.RetryCount > 10 { // Max retries
				e.store.DeleteData("DataCache", fa.ID)
				log.Printf("Max retries reached for action %s, dropping", fa.ID)
			} else {
				e.store.SaveData("DataCache", fa.ID, fa)
			}
		}
		return nil
	})
}

// GetFailedActions retrieves all failed actions.
func (e *Engine) GetFailedActions() []model.FailedAction {
	var result []model.FailedAction
	if e.store == nil {
		return result
	}
	e.store.LoadAll("DataCache", func(k, v []byte) error {
		var fa model.FailedAction
		if err := json.Unmarshal(v, &fa); err == nil {
			result = append(result, fa)
		}
		return nil
	})
	return result
}
