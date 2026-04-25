package tdengine

import (
	"database/sql"
	"edge-gateway/internal/model"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/taosdata/driver-go/v3/taosWS"
	"go.uber.org/zap"
)

const (
	StatusDisconnected = 0
	StatusConnected    = 1
	StatusReconnecting = 2
	StatusError        = 3
)

type TDengineStats struct {
	SuccessCount int64 `json:"success_count"`
	FailCount    int64 `json:"fail_count"`
}

type Client struct {
	config   model.TDengineConfig
	configMu sync.RWMutex
	db       *sql.DB
	stopChan chan struct{}

	status   int
	statusMu sync.RWMutex

	// Batch write buffer
	bufferMu sync.Mutex
	buffer   []model.Value

	// Stats counters
	successCount int64
	failCount    int64

	// Prevent duplicate start
	startMu sync.Mutex
	started bool
}

func NewClient(cfg model.TDengineConfig) *Client {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.FlushInterval == "" {
		cfg.FlushInterval = "5s"
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 3
	}
	if cfg.TablePrefix == "" {
		cfg.TablePrefix = "sensor"
	}

	return &Client{
		config:   cfg,
		stopChan: make(chan struct{}),
		buffer:   make([]model.Value, 0, cfg.BatchSize),
		status:   StatusDisconnected,
	}
}

func (c *Client) GetStatus() int {
	c.statusMu.RLock()
	defer c.statusMu.RUnlock()
	return c.status
}

func (c *Client) GetStats() TDengineStats {
	return TDengineStats{
		SuccessCount: atomic.LoadInt64(&c.successCount),
		FailCount:    atomic.LoadInt64(&c.failCount),
	}
}

func (c *Client) setStatus(s int) {
	c.statusMu.Lock()
	defer c.statusMu.Unlock()
	c.status = s
}

func (c *Client) UpdateConfig(cfg model.TDengineConfig) error {
	c.configMu.Lock()
	c.config = cfg
	c.configMu.Unlock()

	// Restart if connection parameters changed
	if c.db != nil {
		c.Stop()

		// Reset started flag and create new stopChan
		c.startMu.Lock()
		c.started = false
		c.stopChan = make(chan struct{})
		c.startMu.Unlock()

		err := c.Start()
		if err != nil {
			return err
		}
		// 失败了也不影响返回
		return nil
	}
	return nil
}

func (c *Client) Start() error {
	c.startMu.Lock()
	defer c.startMu.Unlock()

	// Prevent duplicate start
	if c.started {
		zap.L().Warn("TDengine client already started, ignoring duplicate start request")
		return nil
	}

	c.started = true
	go c.connectAndRun()
	return nil
}

func (c *Client) connectAndRun() {
	// Continuous reconnection loop
	for {
		select {
		case <-c.stopChan:
			zap.L().Info("TDengine client stop requested during connection attempt")
			return
		default:
		}

		c.setStatus(StatusReconnecting)

		// Build DSN for WebSocket interface
		c.configMu.RLock()
		dsn := fmt.Sprintf("%s:%s@ws(%s:%d)/%s",
			c.config.Username,
			c.config.Password,
			c.config.Host,
			c.config.Port,
			c.config.Database,
		)
		c.configMu.RUnlock()

		// Connect to TDengine using WebSocket
		db, err := sql.Open("taosWS", dsn)
		if err != nil {
			zap.L().Error("Failed to open TDengine connection", zap.Error(err))
			c.setStatus(StatusError)
			// Wait before retrying
			time.Sleep(5 * time.Second)
			continue
		}

		// Test connection
		if err := db.Ping(); err != nil {
			zap.L().Error("Failed to ping TDengine", zap.Error(err))
			c.setStatus(StatusError)
			err := db.Close()
			if err != nil {
				zap.L().Warn("Failed to close TDengine connection", zap.Error(err))
			}
			// Wait before retrying
			time.Sleep(5 * time.Second)
			continue
		}

		c.db = db
		c.setStatus(StatusConnected)
		zap.L().Info("TDengine client connected successfully")

		// Ensure super table exists
		if err := c.ensureSuperTable(); err != nil {
			zap.L().Error("Failed to ensure super table", zap.Error(err))
			// Close connection and retry
			c.db.Close()
			c.db = nil
			c.setStatus(StatusDisconnected)
			time.Sleep(5 * time.Second)
			continue
		}

		zap.L().Info("TDengine super table ensured, starting flush loop")

		// Start flush loop - this will block until stop is requested or connection is lost
		c.flushLoop()

		// If we reach here, the flush loop exited (likely due to stop request)
		// Check if we should exit completely
		select {
		case <-c.stopChan:
			zap.L().Info("TDengine client exiting after flush loop stopped")
			return
		default:
			// Connection was lost, will reconnect
			zap.L().Warn("TDengine connection lost, attempting to reconnect...")
			if c.db != nil {
				c.db.Close()
				c.db = nil
			}
			c.setStatus(StatusDisconnected)
			time.Sleep(5 * time.Second)
			continue
		}
	}
}

func (c *Client) ensureSuperTable() error {
	c.configMu.RLock()
	superTable := c.config.SuperTable
	c.configMu.RUnlock()

	if superTable == "" {
		superTable = "sensors"
	}

	// Create super table if not exists
	createSQL := fmt.Sprintf(`
		CREATE STABLE IF NOT EXISTS %s (
			ts TIMESTAMP,
			val DOUBLE,
			quality INT
		) TAGS (
			device_id NCHAR(64),
			point_id NCHAR(64),
			channel_id NCHAR(64)
		)
	`, superTable)

	_, err := c.db.Exec(createSQL)
	if err != nil {
		return fmt.Errorf("failed to create super table: %w", err)
	}

	zap.L().Info("Super table ensured", zap.String("table", superTable))
	return nil
}

func (c *Client) Write(value model.Value) {
	// Check if client is connected
	if c.GetStatus() != StatusConnected {
		zap.L().Debug("TDengine client not connected, skipping write",
			zap.Int("status", c.GetStatus()))
		return
	}

	c.configMu.RLock()
	deviceIds := c.config.DeviceIds
	c.configMu.RUnlock()

	// Check if device is enabled
	if len(deviceIds) > 0 {
		if enabled, exists := deviceIds[value.DeviceID]; !exists || !enabled {
			return
		}
	}

	c.bufferMu.Lock()
	defer c.bufferMu.Unlock()

	c.buffer = append(c.buffer, value)

	// Flush if buffer is full
	c.configMu.RLock()
	batchSize := c.config.BatchSize
	c.configMu.RUnlock()

	if len(c.buffer) >= batchSize {
		c.flushBuffer()
	}
}

func (c *Client) flushLoop() {
	c.configMu.RLock()
	interval := parseDuration(c.config.FlushInterval, 5*time.Second)
	c.configMu.RUnlock()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.bufferMu.Lock()
			// 💾 将缓冲区数据写入数据库
			c.flushBuffer()
			c.bufferMu.Unlock()
		case <-c.stopChan:
			// Final flush before stop
			c.bufferMu.Lock()
			// 💾 将缓冲区数据写入数据库
			c.flushBuffer()
			c.bufferMu.Unlock()
			return
		}
	}
}

func (c *Client) flushBuffer() {
	if len(c.buffer) == 0 {
		zap.L().Debug("TDengine batch write skipped, buffer empty")
		return
	}

	// Check if database connection is available
	c.statusMu.RLock()
	db := c.db
	status := c.status
	c.statusMu.RUnlock()

	if db == nil || status != StatusConnected {
		zap.L().Warn("TDengine flush skipped, not connected",
			zap.Int("status", status),
			zap.Int("buffer_size", len(c.buffer)))
		return
	}

	c.configMu.RLock()
	superTable := c.config.SuperTable
	tablePrefix := c.config.TablePrefix
	maxRetries := c.config.MaxRetries
	c.configMu.RUnlock()

	if superTable == "" {
		superTable = "sensors"
	}

	// Build batch INSERT statement
	sql := c.buildBatchInsert(c.buffer, superTable, tablePrefix)
	zap.L().Debug("TDengine batch write", zap.String("sql", sql))

	// Execute with retry
	var err error
	for i := 0; i < maxRetries; i++ {
		_, err = db.Exec(sql)
		if err == nil {
			break
		}
		zap.L().Warn("TDengine write failed, retrying",
			zap.Int("attempt", i+1),
			zap.Int("max_retries", maxRetries),
			zap.Error(err))
		time.Sleep(time.Duration(i+1) * time.Second)
	}

	if err != nil {
		zap.L().Error("Failed to write to TDengine after retries",
			zap.Error(err),
			zap.Int("count", len(c.buffer)))
		atomic.AddInt64(&c.failCount, int64(len(c.buffer)))
	} else {
		atomic.AddInt64(&c.successCount, int64(len(c.buffer)))
		zap.L().Debug("TDengine batch write success",
			zap.Int("count", len(c.buffer)))
	}

	// Clear buffer
	c.buffer = c.buffer[:0]
}

func (c *Client) buildBatchInsert(values []model.Value, superTable, tablePrefix string) string {
	var sb strings.Builder
	sb.WriteString("INSERT INTO ")

	for _, v := range values {
		// Sub-table name: prefix_deviceid (or just use superTable if tablePrefix is empty)
		var tableName string
		if tablePrefix != "" {
			tableName = fmt.Sprintf("%s_%s", tablePrefix, sanitizeTableName(v.DeviceID))
		} else {
			// If no prefix, write directly to super table (not recommended for performance)
			tableName = sanitizeTableName(v.DeviceID)
		}

		// Convert value to float64
		floatVal := convertToFloat64(v.Value)

		// Quality code (default 192 = Good)
		quality := 192

		// Timestamp in milliseconds
		ts := v.TS.UnixMilli()

		// Note: Column order must match the super table definition (ts, val, quality)
		sb.WriteString(fmt.Sprintf("%s USING %s TAGS ('%s', '%s', '%s') VALUES (%d, %.6f, %d) ",
			tableName,
			superTable,
			sanitizeTagValue(v.DeviceID),
			sanitizeTagValue(v.PointID),
			sanitizeTagValue(v.ChannelID),
			ts,
			floatVal,
			quality,
		))
	}

	return sb.String()
}

func (c *Client) Stop() {
	c.startMu.Lock()
	wasStarted := c.started
	c.started = false
	c.startMu.Unlock()

	if !wasStarted {
		zap.L().Debug("TDengine client already stopped, ignoring duplicate stop request")
		return
	}

	close(c.stopChan)
	if c.db != nil {
		c.db.Close()
		c.db = nil
	}
	c.setStatus(StatusDisconnected)
	zap.L().Info("TDengine client stopped")
}

// Helper functions

func parseDuration(s string, defaultDur time.Duration) time.Duration {
	if s == "" {
		return defaultDur
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return defaultDur
	}
	return d
}

func convertToFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case int32:
		return float64(val)
	case uint:
		return float64(val)
	case uint64:
		return float64(val)
	case bool:
		if val {
			return 1.0
		}
		return 0.0
	default:
		return 0.0
	}
}

// Sanitize table name (replace invalid characters)
func sanitizeTableName(name string) string {
	// TDengine table names: letters, numbers, underscore
	result := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			result = append(result, c)
		} else {
			result = append(result, '_')
		}
	}
	return string(result)
}

// Sanitize tag value (escape single quotes)
func sanitizeTagValue(value string) string {
	return strings.ReplaceAll(value, "'", "\\'")
}
