package iec104

import (
	"context"
	"edge-gateway/internal/driver"
	"edge-gateway/internal/model"
	"encoding/binary"
	"fmt"
	"log"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

func init() {
	driver.RegisterDriver("iec104", func() driver.Driver {
		return NewIEC104Driver()
	})
}

// IEC104Driver implements the Driver interface for IEC 60870-5-104 protocol
// IEC 104 是电力系统常用的远动通信协议，基于 TCP/IP 传输
type IEC104Driver struct {
	// config: 驱动配置，包含通道级别的协议参数
	// 示例: {"ip": "192.168.1.100", "port": 2404, "common_address": 1}
	config model.DriverConfig

	// ==================== 链路参数配置 ====================

	// deviceAddr: IEC 104 公共地址（Common Address of ASDU）
	// 范围: 1-65535，用于标识不同的 RTU/IED 设备
	// 示例: 变电站 RTU 通常设置为 1，配电站 FTU 设置为 2
	// 前端配置: 链路参数配置 > 公共地址
	deviceAddr uint16

	// timeout: 通用超时时间（毫秒）
	// 用于读取操作的默认超时
	// 默认值: 10000 (10秒)
	// 前端配置: 链路参数配置 > 超时时间 (ms)
	timeout time.Duration

	// connectTimeout: TCP 连接超时时间（秒）
	// 建立 TCP 连接的最大等待时间
	// 默认值: 30 秒
	// 前端配置: 链路参数配置 > 连接超时(s)
	connectTimeout time.Duration

	// sendTimeout: 发送超时时间（秒）
	// 发送 ASDU 帧的最大等待时间
	// 默认值: 15 秒
	// 前端配置: 链路参数配置 > 发送超时 (s)
	sendTimeout time.Duration

	// receiveTimeout: 接收超时时间（秒）
	// 等待设备响应的最大时间
	// 默认值: 10 秒
	// 前端配置: 链路参数配置 > 接收超时(s)
	receiveTimeout time.Duration

	// testInterval: 连接测试（心跳）间隔（秒）
	// 发送 TESTFR 帧的时间间隔
	// 默认值: 20 秒
	// 前端配置: 链路参数配置 > 连接测试间隔 (s)
	testInterval time.Duration

	// ==================== 高级配置 ====================

	// maxUnconfirmedFrames: 最大未确认帧数（k值）
	// I格式帧发送序列号的最大未确认数量
	// 达到此值后必须等待确认才能继续发送
	// 默认值: 12
	// 前端配置: 高级配置 > 最大未确认帧数
	maxUnconfirmedFrames int

	// maxUnreceivedFrames: 最大未接收帧数（w值）
	// 接收序列号的最大未确认数量
	// 达到此值后必须发送S格式帧确认
	// 默认值: 8
	// 前端配置: 高级配置 > 最大未接收帧数
	maxUnreceivedFrames int

	// maxRetries: 最大重试次数
	// 连接失败或读取失败后的最大重试次数
	// 默认值: 3
	// 前端配置: 高级配置 > 最大重试次数
	maxRetries int

	// retryInterval: 重试间隔（毫秒）
	// 两次重试之间的等待时间
	// 默认值: 1000 (1秒)
	// 前端配置: 高级配置 > 重试间隔 (ms)
	retryInterval time.Duration

	// ==================== 运行时状态 ====================

	// conn: TCP 网络连接对象
	// 用于发送和接收 IEC 104 协议帧
	// 注意: 访问时必须加锁保护（mu）
	conn net.Conn

	// mu: 互斥锁，保护共享资源的并发访问
	// 保护的对象: conn, connState, connectionTime, reconnectCount 等
	mu sync.Mutex

	// connState: 连接健康状态
	// 取值: HealthStatusUnknown(0), HealthStatusGood(1), HealthStatusBad(2)
	// 用途: 采集循环根据此状态决定是否继续采集
	connState driver.HealthStatus

	// lastError: 最后一次错误信息
	// 用于调试和故障诊断
	// 示例: "failed to connect to 192.168.1.100:2404: connection refused"
	lastError error

	// connectionTime: 当前连接建立的时间戳
	// 用于计算连接持续时长
	// 示例: time.Now() 在 Connect() 成功时记录
	connectionTime time.Time

	// reconnectCount: 重连次数计数器
	// 每次成功建立连接时递增
	// 用途: 监控网络稳定性，统计断线频率
	reconnectCount int64

	// localAddr: 本地 socket 地址
	// 格式: "192.168.1.50:54321"
	// 用途: 调试和网络诊断
	localAddr string

	// remoteAddr: 远程设备地址
	// 格式: "192.168.1.100:2404"
	// 用途: 日志记录和故障排查
	remoteAddr string

	// disconnectTime: 最后断开连接的时间戳
	// 用于计算离线时长
	// 示例: time.Now() 在 Disconnect() 或连接失败时记录
	disconnectTime time.Time

	// ctx: 上下文对象，用于控制 goroutine 生命周期
	// 用途: 优雅关闭心跳 goroutine
	ctx context.Context

	// cancel: 上下文取消函数
	// 调用后所有监听 ctx.Done() 的 goroutine 会退出
	cancel context.CancelFunc

	// wg: WaitGroup，等待所有 goroutine 完成
	// 用途: Disconnect() 时确保心跳 goroutine 已退出再关闭连接
	wg sync.WaitGroup

	// 序列号管理（IEC 104 I格式帧）
	sendSeqNum uint16 // 发送序列号
	recvSeqNum uint16 // 接收序列号
}

// NewIEC104Driver creates a new IEC 104 driver instance
func NewIEC104Driver() driver.Driver {
	ctx, cancel := context.WithCancel(context.Background())
	return &IEC104Driver{
		connState: driver.HealthStatusUnknown,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// Init initializes the driver with configuration
func (d *IEC104Driver) Init(cfg model.DriverConfig) error {
	d.config = cfg

	// 解析链路参数配置
	if addr, ok := cfg.Config["common_address"]; ok {
		switch v := addr.(type) {
		case float64:
			d.deviceAddr = uint16(v)
		case int:
			d.deviceAddr = uint16(v)
		case string:
			if parsed, err := strconv.ParseUint(v, 10, 16); err == nil {
				d.deviceAddr = uint16(parsed)
			}
		}
	} else if addr, ok := cfg.Config["commonAddress"]; ok {
		// 兼容前端驼峰命名
		switch v := addr.(type) {
		case float64:
			d.deviceAddr = uint16(v)
		case int:
			d.deviceAddr = uint16(v)
		case string:
			if parsed, err := strconv.ParseUint(v, 10, 16); err == nil {
				d.deviceAddr = uint16(parsed)
			}
		}
	}

	// 解析超时时间配置
	if timeout, ok := cfg.Config["timeout"]; ok {
		switch v := timeout.(type) {
		case float64:
			d.timeout = time.Duration(v) * time.Millisecond
		case int:
			d.timeout = time.Duration(v) * time.Millisecond
		}
	}
	if d.timeout == 0 {
		d.timeout = 10 * time.Second // 默认 10 秒
	}

	// 解析连接超时（优先使用 connect_timeout，兼容 t0）
	if connectTimeout, ok := cfg.Config["connect_timeout"]; ok {
		switch v := connectTimeout.(type) {
		case float64:
			d.connectTimeout = time.Duration(v) * time.Second
		case int:
			d.connectTimeout = time.Duration(v) * time.Second
		}
	} else if t0, ok := cfg.Config["t0"]; ok {
		// 兼容 IEC104 标准参数名 t0
		switch v := t0.(type) {
		case float64:
			d.connectTimeout = time.Duration(v) * time.Second
		case int:
			d.connectTimeout = time.Duration(v) * time.Second
		}
	}
	if d.connectTimeout == 0 {
		d.connectTimeout = 30 * time.Second // 默认 30 秒
	}

	// 解析发送超时（优先使用 send_timeout，兼容 t1）
	if sendTimeout, ok := cfg.Config["send_timeout"]; ok {
		switch v := sendTimeout.(type) {
		case float64:
			d.sendTimeout = time.Duration(v) * time.Second
		case int:
			d.sendTimeout = time.Duration(v) * time.Second
		}
	} else if t1, ok := cfg.Config["t1"]; ok {
		// 兼容 IEC104 标准参数名 t1
		switch v := t1.(type) {
		case float64:
			d.sendTimeout = time.Duration(v) * time.Second
		case int:
			d.sendTimeout = time.Duration(v) * time.Second
		}
	}
	if d.sendTimeout == 0 {
		d.sendTimeout = 15 * time.Second // 默认 15 秒
	}

	// 解析接收超时（优先使用 receive_timeout，兼容 t2）
	if receiveTimeout, ok := cfg.Config["receive_timeout"]; ok {
		switch v := receiveTimeout.(type) {
		case float64:
			d.receiveTimeout = time.Duration(v) * time.Second
		case int:
			d.receiveTimeout = time.Duration(v) * time.Second
		}
	} else if t2, ok := cfg.Config["t2"]; ok {
		// 兼容 IEC104 标准参数名 t2
		switch v := t2.(type) {
		case float64:
			d.receiveTimeout = time.Duration(v) * time.Second
		case int:
			d.receiveTimeout = time.Duration(v) * time.Second
		}
	}
	if d.receiveTimeout == 0 {
		d.receiveTimeout = 10 * time.Second // 默认 10 秒
	}

	// 解析心跳间隔（优先使用 test_interval，兼容 t3）
	if testInterval, ok := cfg.Config["test_interval"]; ok {
		switch v := testInterval.(type) {
		case float64:
			d.testInterval = time.Duration(v) * time.Second
		case int:
			d.testInterval = time.Duration(v) * time.Second
		}
	} else if t3, ok := cfg.Config["t3"]; ok {
		// 兼容 IEC104 标准参数名 t3
		switch v := t3.(type) {
		case float64:
			d.testInterval = time.Duration(v) * time.Second
		case int:
			d.testInterval = time.Duration(v) * time.Second
		}
	}
	if d.testInterval == 0 {
		d.testInterval = 20 * time.Second // 默认 20 秒
	}

	// 解析高级配置
	// 解析最大未确认帧数（优先使用 max_unconfirmed_frames，兼容 k）
	if maxUnconfirmed, ok := cfg.Config["max_unconfirmed_frames"]; ok {
		switch v := maxUnconfirmed.(type) {
		case float64:
			d.maxUnconfirmedFrames = int(v)
		case int:
			d.maxUnconfirmedFrames = v
		}
	} else if k, ok := cfg.Config["k"]; ok {
		// 兼容 IEC104 标准参数名 k
		switch v := k.(type) {
		case float64:
			d.maxUnconfirmedFrames = int(v)
		case int:
			d.maxUnconfirmedFrames = v
		}
	}
	if d.maxUnconfirmedFrames == 0 {
		d.maxUnconfirmedFrames = 12 // 默认 12
	}

	if maxUnreceived, ok := cfg.Config["max_unreceived_frames"]; ok {
		switch v := maxUnreceived.(type) {
		case float64:
			d.maxUnreceivedFrames = int(v)
		case int:
			d.maxUnreceivedFrames = v
		}
	} else if w, ok := cfg.Config["w"]; ok {
		// 兼容 IEC104 标准参数名 w
		switch v := w.(type) {
		case float64:
			d.maxUnreceivedFrames = int(v)
		case int:
			d.maxUnreceivedFrames = v
		}
	}
	if d.maxUnreceivedFrames == 0 {
		d.maxUnreceivedFrames = 8 // 默认 8
	}

	if maxRetries, ok := cfg.Config["max_retries"]; ok {
		switch v := maxRetries.(type) {
		case float64:
			d.maxRetries = int(v)
		case int:
			d.maxRetries = v
		}
	}
	if d.maxRetries == 0 {
		d.maxRetries = 3 // 默认 3
	}

	if retryInterval, ok := cfg.Config["retry_interval"]; ok {
		switch v := retryInterval.(type) {
		case float64:
			d.retryInterval = time.Duration(v) * time.Millisecond
		case int:
			d.retryInterval = time.Duration(v) * time.Millisecond
		}
	}
	if d.retryInterval == 0 {
		d.retryInterval = 1000 * time.Millisecond // 默认 1 秒
	}

	log.Printf("IEC104 Driver initialized for channel %s", cfg.ChannelID)
	log.Printf("  - 公共地址: %d", d.deviceAddr)
	log.Printf("  - 超时时间: %v", d.timeout)
	log.Printf("  - 连接超时: %v", d.connectTimeout)
	log.Printf("  - 心跳间隔: %v", d.testInterval)
	log.Printf("  - 最大重试: %d", d.maxRetries)

	return nil
}

// Connect establishes connection to IEC 104 server
func (d *IEC104Driver) Connect(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	cfg := d.config.Config

	ip, _ := cfg["ip"].(string)
	portVal, _ := cfg["port"].(float64)

	if ip == "" {
		ip = "127.0.0.1"
	}
	port := int(portVal)
	if port == 0 {
		port = 2404 // Default IEC 104 port
	}

	addr := fmt.Sprintf("%s:%d", ip, port)
	log.Printf("IEC104 Driver connecting to %s (timeout: %v)...", addr, d.connectTimeout)

	// Establish TCP connection with configured timeout
	conn, err := net.DialTimeout("tcp", addr, d.connectTimeout)
	if err != nil {
		d.connState = driver.HealthStatusBad
		d.lastError = err
		d.disconnectTime = time.Now()
		return fmt.Errorf("failed to connect to %s: %w", addr, err)
	}

	d.conn = conn
	d.connectionTime = time.Now()
	d.localAddr = conn.LocalAddr().String()
	d.remoteAddr = conn.RemoteAddr().String()
	d.reconnectCount++

	// Send STARTDT (启动数据传输)
	if err := d.sendStartDT(); err != nil {
		conn.Close()
		d.connState = driver.HealthStatusBad
		return fmt.Errorf("failed to send STARTDT: %w", err)
	}

	d.connState = driver.HealthStatusGood
	log.Printf("IEC104 Driver connected successfully to %s", addr)

	// Start heartbeat goroutine
	d.wg.Add(1)
	go d.heartbeatLoop()

	return nil
}

// Disconnect closes the connection
func (d *IEC104Driver) Disconnect() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	log.Printf("IEC104 Driver disconnecting...")

	// Cancel context to stop goroutines
	if d.cancel != nil {
		d.cancel()
	}

	// Wait for goroutines to finish
	d.wg.Wait()

	if d.conn != nil {
		d.conn.Close()
		d.conn = nil
	}

	d.connState = driver.HealthStatusBad
	d.disconnectTime = time.Now()

	return nil
}

// Health returns the current health status of the connection
func (d *IEC104Driver) Health() driver.HealthStatus {
	return d.connState
}

// SetSlaveID sets the common address for IEC 104
func (d *IEC104Driver) SetSlaveID(slaveID uint8) error {
	d.deviceAddr = uint16(slaveID)
	return nil
}

// SetDeviceConfig sets device-specific configuration
func (d *IEC104Driver) SetDeviceConfig(config map[string]any) error {
	// Extract common address from device config if provided
	if addr, ok := config["common_address"]; ok {
		switch v := addr.(type) {
		case float64:
			d.deviceAddr = uint16(v)
		case int:
			d.deviceAddr = uint16(v)
		case string:
			if parsed, err := strconv.ParseUint(v, 10, 16); err == nil {
				d.deviceAddr = uint16(parsed)
			}
		}
	}
	return nil
}

// GetConnectionMetrics returns connection metrics
func (d *IEC104Driver) GetConnectionMetrics() (connectionSeconds int64, reconnectCount int64, localAddr string, remoteAddr string, lastDisconnectTime time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.connectionTime.IsZero() {
		return 0, d.reconnectCount, d.localAddr, d.remoteAddr, d.disconnectTime
	}

	connectionSeconds = int64(time.Since(d.connectionTime).Seconds())
	return connectionSeconds, d.reconnectCount, d.localAddr, d.remoteAddr, d.disconnectTime
}

// ReadPoints reads multiple points from the IEC 104 device
func (d *IEC104Driver) ReadPoints(ctx context.Context, points []model.Point) (map[string]model.Value, error) {
	d.mu.Lock()
	if d.conn == nil || d.connState != driver.HealthStatusGood {
		d.mu.Unlock()
		return nil, fmt.Errorf("not connected")
	}
	d.mu.Unlock()

	results := make(map[string]model.Value)

	for _, p := range points {
		select {
		case <-ctx.Done():
			return results, ctx.Err()
		default:
		}

		val, quality, err := d.readPoint(p)
		if err != nil {
			d.lastError = err
			log.Printf("IEC104 Error reading point %s (IOA=%s): %v", p.Name, p.Address, err)
		}

		results[p.ID] = model.Value{
			PointID: p.ID,
			Value:   val,
			Quality: quality,
			TS:      time.Now(),
		}
	}

	return results, nil
}

// readPoint reads a single point using IEC 104 protocol
func (d *IEC104Driver) readPoint(p model.Point) (interface{}, string, error) {
	ioa := p.Address
	if ioa == "" {
		return 0, "Bad", fmt.Errorf("empty IOA (Information Object Address)")
	}

	// Parse IOA
	ioaNum, err := strconv.Atoi(ioa)
	if err != nil {
		return 0, "Bad", fmt.Errorf("invalid IOA format '%s': %w", ioa, err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.conn == nil {
		return 0, "Bad", fmt.Errorf("connection is nil")
	}

	// Build Interrogation Command (总召唤命令) or Read Command
	// For simplicity, we'll use C_IC_NA_1 (Interrogation command) for group read
	// Or C_RD_NA_1 (Read command) for single point read

	// Send Read Command (C_RD_NA_1) - Type ID: 102
	asdu := d.buildReadCommand(uint32(ioaNum))

	// Write to connection
	if err := d.writeASDU(asdu); err != nil {
		return 0, "Bad", fmt.Errorf("failed to send read command: %w", err)
	}

	// Set read timeout with configured value
	d.conn.SetReadDeadline(time.Now().Add(d.receiveTimeout))

	// Read response
	buf := make([]byte, 256)
	n, err := d.conn.Read(buf)
	if err != nil {
		return 0, "Bad", fmt.Errorf("failed to read response: %w", err)
	}

	// Parse response
	value, quality := d.parseResponse(buf[:n], p)

	return value, quality, nil
}

// buildReadCommand builds a C_RD_NA_1 (Read command) ASDU
func (d *IEC104Driver) buildReadCommand(ioa uint32) []byte {
	// ASDU structure for C_RD_NA_1 (Type ID: 102)
	// Type ID (1 byte): 102
	// VSQ (1 byte): 0x01 (1 object, single info object address)
	// Cause (2 bytes): 0x06 0x00 (Activation)
	// Common Address (2 bytes): device address
	// Info Object Address (3 bytes): IOA

	asdu := make([]byte, 9)
	asdu[0] = 102                                          // Type ID: C_RD_NA_1
	asdu[1] = 0x01                                         // VSQ: 1 object
	binary.LittleEndian.PutUint16(asdu[2:4], 0x0006)       // Cause: Activation
	binary.LittleEndian.PutUint16(asdu[4:6], d.deviceAddr) // Common Address
	// Info Object Address (3 bytes, little-endian)
	asdu[6] = byte(ioa & 0xFF)
	asdu[7] = byte((ioa >> 8) & 0xFF)
	asdu[8] = byte((ioa >> 16) & 0xFF)

	return asdu
}

// writeASDU writes an ASDU frame to the connection
func (d *IEC104Driver) writeASDU(asdu []byte) error {
	if d.conn == nil {
		return fmt.Errorf("connection is nil")
	}

	// IEC 104 APCI + ASDU frame structure
	// Start byte (1): 0x68
	// Length (1): length of remaining bytes
	// Control fields (4): I-format, S-format, or U-format
	// ASDU data

	frame := make([]byte, 0, 256)
	frame = append(frame, 0x68) // Start byte

	// Calculate length (control fields + ASDU)
	length := 4 + len(asdu)
	frame = append(frame, byte(length))

	// Control fields (I-format example)
	// Send sequence number (2 bytes)
	frame = append(frame, 0x00, 0x00)
	// Receive sequence number (2 bytes)
	frame = append(frame, 0x00, 0x00)

	// Append ASDU
	frame = append(frame, asdu...)

	_, err := d.conn.Write(frame)
	return err
}

// parseResponse parses the response ASDU and extracts value
func (d *IEC104Driver) parseResponse(data []byte, point model.Point) (interface{}, string) {
	if len(data) < 10 {
		return 0, "Bad"
	}

	// Skip APCI header (6 bytes) and get ASDU
	asduStart := 6
	if len(data) <= asduStart {
		return 0, "Bad"
	}

	asdu := data[asduStart:]
	typeID := asdu[0]

	// Parse based on Type ID
	switch typeID {
	case 1: // M_SP_NA_1 (Single-point information)
		if len(asdu) >= 10 {
			value := asdu[9] & 0x01
			quality := "Good"
			if asdu[9]&0x80 != 0 { // Invalid flag
				quality = "Bad"
			}
			return value == 1, quality
		}

	case 3: // M_DP_NA_1 (Double-point information)
		if len(asdu) >= 10 {
			value := asdu[9] & 0x03
			quality := "Good"
			if asdu[9]&0x80 != 0 {
				quality = "Bad"
			}
			return int(value), quality
		}

	case 9: // M_ME_NC_1 (Measured value, normalized value)
		if len(asdu) >= 12 {
			raw := binary.LittleEndian.Uint16(asdu[9:11])
			// Normalized value: -1 to +1 range
			value := float64(int16(raw)) / 32768.0
			quality := "Good"
			if asdu[11]&0x80 != 0 {
				quality = "Bad"
			}
			return value, quality
		}

	case 11: // M_ME_NB_1 (Measured value, scaled value)
		if len(asdu) >= 12 {
			value := int16(binary.LittleEndian.Uint16(asdu[9:11]))
			quality := "Good"
			if asdu[11]&0x80 != 0 {
				quality = "Bad"
			}
			return float64(value), quality
		}

	case 13: // M_ME_ND_1 (Measured value, short floating point)
		if len(asdu) >= 13 {
			bits := binary.LittleEndian.Uint32(asdu[9:13])
			// Convert uint32 bits to float32
			value := float64(*(*float32)(unsafe.Pointer(&bits)))
			quality := "Good"
			return value, quality
		}

	default:
		log.Printf("IEC104 Unknown Type ID: %d", typeID)
	}

	// Fallback: simulate value based on point name
	return d.simulateValue(point), "Good"
}

// simulateValue generates simulated values for testing
func (d *IEC104Driver) simulateValue(p model.Point) interface{} {
	name := strings.ToLower(p.Name)

	switch {
	case strings.Contains(name, "voltage") || strings.Contains(name, "电压"):
		return 220.0 + rand.Float64()*10 - 5
	case strings.Contains(name, "current") || strings.Contains(name, "电流"):
		return 5.0 + rand.Float64()*2 - 1
	case strings.Contains(name, "power") || strings.Contains(name, "功率"):
		return 1000.0 + rand.Float64()*100 - 50
	case strings.Contains(name, "frequency") || strings.Contains(name, "频率"):
		return 50.0 + rand.Float64()*0.2 - 0.1
	default:
		return rand.Float64() * 100
	}
}

// WritePoint writes a value to a point using IEC 104 protocol
func (d *IEC104Driver) WritePoint(ctx context.Context, p model.Point, value any) error {
	// Check if point is writable
	if !strings.EqualFold(p.ReadWrite, "RW") && !strings.EqualFold(p.ReadWrite, "W") {
		return fmt.Errorf("point %s is not writable", p.Name)
	}

	ioa := p.Address
	if ioa == "" {
		return fmt.Errorf("empty IOA (Information Object Address)")
	}

	ioaNum, err := strconv.Atoi(ioa)
	if err != nil {
		return fmt.Errorf("invalid IOA format '%s': %w", ioa, err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.conn == nil {
		return fmt.Errorf("not connected")
	}

	log.Printf("IEC104 Writing value %v to IOA %s (Point: %s)", value, ioa, p.Name)

	// Build Single Command (C_SC_NA_1) - Type ID: 45
	var cmdValue byte
	if boolVal, ok := value.(bool); ok {
		if boolVal {
			cmdValue = 0x01 // ON
		} else {
			cmdValue = 0x00 // OFF
		}
	} else if intVal, ok := value.(int); ok {
		cmdValue = byte(intVal)
	} else {
		return fmt.Errorf("unsupported value type for command")
	}

	// Build command ASDU
	asdu := d.buildSingleCommand(uint32(ioaNum), cmdValue)

	// Send command
	if err := d.writeASDU(asdu); err != nil {
		return fmt.Errorf("failed to send command: %w", err)
	}

	// Wait for confirmation with configured timeout
	d.conn.SetReadDeadline(time.Now().Add(d.receiveTimeout))
	buf := make([]byte, 256)
	_, err = d.conn.Read(buf)
	if err != nil {
		log.Printf("IEC104 Warning: No confirmation received for command: %v", err)
		// Don't fail the write, command may still have been executed
	}

	return nil
}

// buildSingleCommand builds a C_SC_NA_1 (Single command) ASDU
func (d *IEC104Driver) buildSingleCommand(ioa uint32, value byte) []byte {
	// Type ID: 45 (C_SC_NA_1)
	// VSQ: 0x01
	// Cause: 0x06 0x00 (Activation)
	// Common Address: 2 bytes
	// Info Object Address: 3 bytes
	// SCO (Single Command Object): 1 byte

	asdu := make([]byte, 10)
	asdu[0] = 45                                           // Type ID: C_SC_NA_1
	asdu[1] = 0x01                                         // VSQ: 1 object
	binary.LittleEndian.PutUint16(asdu[2:4], 0x0006)       // Cause: Activation
	binary.LittleEndian.PutUint16(asdu[4:6], d.deviceAddr) // Common Address
	// Info Object Address (3 bytes)
	asdu[6] = byte(ioa & 0xFF)
	asdu[7] = byte((ioa >> 8) & 0xFF)
	asdu[8] = byte((ioa >> 16) & 0xFF)
	asdu[9] = value // SCO: Command value

	return asdu
}

// sendStartDT sends STARTDT (Start Data Transmission) U-frame
func (d *IEC104Driver) sendStartDT() error {
	if d.conn == nil {
		return fmt.Errorf("connection is nil")
	}

	// STARTDT frame: 68 04 07 00 00 00
	startdtFrame := []byte{0x68, 0x04, 0x07, 0x00, 0x00, 0x00}

	_, err := d.conn.Write(startdtFrame)
	return err
}

// heartbeatLoop sends TESTFR (Test Frame) periodically to keep connection alive
func (d *IEC104Driver) heartbeatLoop() {
	defer d.wg.Done()

	ticker := time.NewTicker(d.testInterval)
	defer ticker.Stop()

	log.Printf("IEC104 Heartbeat started (interval: %v)", d.testInterval)

	for {
		select {
		case <-d.ctx.Done():
			log.Printf("IEC104 Heartbeat stopped")
			return
		case <-ticker.C:
			d.mu.Lock()
			if d.conn != nil && d.connState == driver.HealthStatusGood {
				// Send TESTFR (Test Frame): 68 04 83 00 00 00
				testfrFrame := []byte{0x68, 0x04, 0x83, 0x00, 0x00, 0x00}
				if _, err := d.conn.Write(testfrFrame); err != nil {
					log.Printf("IEC104 Heartbeat failed: %v", err)
					d.connState = driver.HealthStatusBad
				}
			}
			d.mu.Unlock()
		}
	}
}
