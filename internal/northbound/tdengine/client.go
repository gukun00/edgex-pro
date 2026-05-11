package tdengine

import (
	"edge-gateway/internal/model"
	"sync"
	"sync/atomic"
	"time"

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

// Client 封装TDengine北向传输的业务逻辑
type Client struct {
	config   model.TDengineConfig
	configMu sync.RWMutex
	conn     *Connection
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

// NewClient 创建新的TDengine客户端实例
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
		conn:     NewConnection(cfg),
		stopChan: make(chan struct{}),
		buffer:   make([]model.Value, 0, cfg.BatchSize),
		status:   StatusDisconnected,
	}
}

// GetStatus 获取连接状态
func (c *Client) GetStatus() int {
	c.statusMu.RLock()
	defer c.statusMu.RUnlock()
	return c.status
}

// GetStats 获取统计信息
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

// UpdateConfig 更新配置
func (c *Client) UpdateConfig(cfg model.TDengineConfig) error {
	c.configMu.Lock()
	c.config = cfg
	c.configMu.Unlock()

	// Update connection config
	c.conn.UpdateConfig(cfg)

	// Restart if connection parameters changed
	if c.conn.IsConnected() {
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

// Start 启动客户端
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

// connectAndRun 连接并运行主循环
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

		// Connect to TDengine
		if err := c.conn.Connect(); err != nil {
			zap.L().Error("Failed to connect to TDengine", zap.Error(err))
			c.setStatus(StatusError)
			// Wait before retrying
			time.Sleep(5 * time.Second)
			continue
		}

		c.setStatus(StatusConnected)
		zap.L().Info("TDengine client connected successfully")

		// Ensure super table exists
		if err := c.conn.EnsureSuperTable(); err != nil {
			zap.L().Error("Failed to ensure super table", zap.Error(err))
			// Close connection and retry
			c.conn.Close()
			c.setStatus(StatusDisconnected)
			time.Sleep(5 * time.Second)
			continue
		}

		//确认表是否存在
		if err := c.conn.CheckTable(); err != nil {
			zap.L().Error("Failed to check super table", zap.Error(err))
			// Close connection and retry
			c.conn.Close()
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
			c.conn.Close()
			c.setStatus(StatusDisconnected)
			time.Sleep(5 * time.Second)
			continue
		}
	}
}

// Write 写入数据（异步批量）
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

// flushLoop 定时刷新缓冲区
func (c *Client) flushLoop() {
	c.configMu.RLock()
	interval := parseDuration(c.config.FlushInterval, 5*time.Second)
	c.configMu.RUnlock()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Check connection status before flushing
			if c.GetStatus() != StatusConnected {
				zap.L().Warn("TDengine flush loop detected disconnection, exiting")
				return
			}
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

// flushBuffer 刷新缓冲区到数据库
func (c *Client) flushBuffer() {
	if len(c.buffer) == 0 {
		zap.L().Debug("TDengine batch write skipped, buffer empty")
		return
	}

	// Check if database connection is available
	if !c.conn.IsConnected() {
		status := c.GetStatus()
		zap.L().Warn("TDengine flush skipped, not connected",
			zap.Int("status", status),
			zap.Int("buffer_size", len(c.buffer)))
		return
	}

	// Use Connection's BatchWrite method
	err := c.conn.BatchWrite(c.buffer)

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

// Stop 停止客户端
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
	c.conn.Close()
	c.setStatus(StatusDisconnected)
	zap.L().Info("TDengine client stopped")
}

// parseDuration 解析时间间隔字符串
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
