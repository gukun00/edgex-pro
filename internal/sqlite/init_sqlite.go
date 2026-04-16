package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"
	// 仅需导入这一个包，无需其他依赖
	_ "modernc.org/sqlite"
)

func CreateSQLiteDB() {
	// 1. 获取项目根目录并构建数据库路径
	_, currentFile, _, _ := runtime.Caller(0)
	projectRoot := filepath.Join(filepath.Dir(currentFile), "..", "..")
	dbPath := filepath.Join(projectRoot, "data", "edgex_channel.db")
	log.Printf("Using database path: %s", dbPath)

	//判断数据库是否存在，如果存在就退出不执行了
	if _, err := os.Stat(dbPath); err == nil {
		log.Println("数据库已存在，跳过创建")
		return
	}

	// 确保 data 目录存在
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer db.Close() // 程序退出时关闭连接

	// 2. 验证连接（必须做：sql.Open 不会立即连接）
	if err := db.PingContext(context.Background()); err != nil {
		log.Fatalf("验证数据库连接失败: %v", err)
	}
	log.Printf("成功连接 SQLite 数据库: %s", dbPath)

	// 3. 配置连接池（SQLite 单文件，建议单连接）
	db.SetMaxOpenConns(1)    // 最大打开连接数：1（避免锁冲突）
	db.SetMaxIdleConns(1)    // 最大空闲连接数：1
	db.SetConnMaxLifetime(0) // 连接永久有效

	// 4. 建表
	// 4.1 创建通道表 (channels)
	createChannelsTableSQL := `

	CREATE TABLE IF NOT EXISTS channels (
		id TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		protocol TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		config TEXT, -- JSON格式的协议配置
		fail_count INTEGER NOT NULL DEFAULT 0,
		success_count INTEGER NOT NULL DEFAULT 0,
		last_fail_time TEXT,
		next_retry_time TEXT,
		state INTEGER NOT NULL DEFAULT 0, -- 0=Online, 1=Unstable, 2=Offline, 3=Quarantine
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createChannelsTableSQL)
	if err != nil {
		log.Fatalf("创建channels表失败: %v", err)
	}
	log.Println("channels 表创建/验证成功")

	// 4.2 创建设备表 (devices)
	createDevicesTableSQL := `
	CREATE TABLE IF NOT EXISTS devices (
		id TEXT PRIMARY KEY NOT NULL,
		channel_id TEXT NOT NULL,
		name TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		interval INTEGER NOT NULL DEFAULT 1000, -- 采集间隔(毫秒)
		device_file TEXT, -- 设备配置文件路径
		config TEXT, -- JSON格式的设备配置
		storage_enable BOOLEAN NOT NULL DEFAULT 0,
		storage_strategy TEXT DEFAULT 'realtime', -- realtime / interval
		storage_interval INTEGER DEFAULT 1, -- 存储间隔(分钟)
		storage_max_records INTEGER DEFAULT 1000,
		state INTEGER NOT NULL DEFAULT 0, -- 0=Online, 1=Unstable, 2=Offline, 3=Quarantine
		quality_score INTEGER NOT NULL DEFAULT 0,
		fail_count INTEGER NOT NULL DEFAULT 0,
		success_count INTEGER NOT NULL DEFAULT 0,
		last_fail_time TEXT,
		next_retry_time TEXT,
		last_collect_time TEXT,
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createDevicesTableSQL)
	if err != nil {
		log.Fatalf("创建devices表失败: %v", err)
	}
	log.Println("devices 表创建/验证成功")

	// 4.3 创建点位表 (points)
	createPointsTableSQL := `
	CREATE TABLE IF NOT EXISTS points (
		id TEXT NOT NULL,
		device_id TEXT NOT NULL,
		channel_id TEXT NOT NULL,
		name TEXT NOT NULL,
		register_type TEXT, -- Modbus寄存器类型
		function_code INTEGER DEFAULT 0, -- Modbus功能码
		address TEXT NOT NULL, -- 地址字符串
		data_type TEXT NOT NULL, -- int16, uint16, int32, uint32, float32, float64, bool
		scale REAL DEFAULT 1.0,
		offset REAL DEFAULT 0.0,
		format TEXT,
		word_order TEXT,
		read_formula TEXT,
		write_formula TEXT,
		unit TEXT,
		readwrite TEXT DEFAULT 'R', -- R / RW
		group_name TEXT,
		report_mode TEXT DEFAULT 'cycle', -- cycle / cov / event
		threshold_high REAL,
		threshold_low REAL,
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now')),
		PRIMARY KEY (id, device_id)
	);
	`
	_, err = db.ExecContext(context.Background(), createPointsTableSQL)
	if err != nil {
		log.Fatalf("创建points表失败: %v", err)
	}
	log.Println("points 表创建/验证成功")

	// 4.4 创建设备指标表 (device_metrics)
	createDeviceMetricsTableSQL := `
	CREATE TABLE IF NOT EXISTS device_metrics (
		device_id TEXT PRIMARY KEY NOT NULL,
		point_success_rate REAL DEFAULT 0.0,
		abnormal_points INTEGER DEFAULT 0,
		consecutive_failures INTEGER DEFAULT 0,
		last_collect_time TEXT,
		avg_rtt_us INTEGER DEFAULT 0, -- 平均往返时间(微秒)
		max_rtt_us INTEGER DEFAULT 0,
		min_rtt_us INTEGER DEFAULT 0,
		health_score INTEGER DEFAULT 0, -- 健康评分(0-100)
		total_reads INTEGER DEFAULT 0,
		failed_reads INTEGER DEFAULT 0,
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createDeviceMetricsTableSQL)
	if err != nil {
		log.Fatalf("创建device_metrics表失败: %v", err)
	}
	log.Println("device_metrics 表创建/验证成功")

	// 4.5 创建通道指标表 (channel_metrics)
	createChannelMetricsTableSQL := `
	CREATE TABLE IF NOT EXISTS channel_metrics (
		channel_id TEXT PRIMARY KEY NOT NULL,
		device_count INTEGER DEFAULT 0,
		online_count INTEGER DEFAULT 0,
		offline_count INTEGER DEFAULT 0,
		quality_score INTEGER DEFAULT 0,
		success_rate REAL DEFAULT 0.0,
		last_collect_time TEXT,
		total_reads INTEGER DEFAULT 0,
		failed_reads INTEGER DEFAULT 0,
		avg_latency_ms REAL DEFAULT 0.0,
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createChannelMetricsTableSQL)
	if err != nil {
		log.Fatalf("创建channel_metrics表失败: %v", err)
	}
	log.Println("channel_metrics 表创建/验证成功")

	// 4.6 创建数据采集历史表 (data_history)
	createDataHistoryTableSQL := `
	CREATE TABLE IF NOT EXISTS data_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		channel_id TEXT NOT NULL,
		device_id TEXT NOT NULL,
		point_id TEXT NOT NULL,
		value REAL,
		quality TEXT DEFAULT 'Bad',
		timestamp TEXT NOT NULL,
		stored_at TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createDataHistoryTableSQL)
	if err != nil {
		log.Fatalf("创建data_history表失败: %v", err)
	}
	log.Println("data_history 表创建/验证成功")

	// 4.7 创建北向MQTT配置表 (northbound_mqtt)
	createNorthboundMQTTTableSQL := `
	CREATE TABLE IF NOT EXISTS northbound_mqtt (
		id TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		broker TEXT NOT NULL,
		client_id TEXT NOT NULL,
		topic TEXT NOT NULL,
		subscribe_topic TEXT,
		status_topic TEXT,
		lwt_topic TEXT,
		device_status_topic TEXT,
		device_lifecycle_topic TEXT,
		online_payload TEXT DEFAULT 'online',
		offline_payload TEXT DEFAULT 'offline',
		lwt_payload TEXT DEFAULT 'offline',
		ignore_offline_data BOOLEAN DEFAULT 0,
		write_response_topic TEXT,
		username TEXT,
		password TEXT,
		cache_enable BOOLEAN DEFAULT 0,
		cache_max_count INTEGER DEFAULT 1000,
		cache_flush_interval TEXT DEFAULT '1m',
		devices_config TEXT, -- JSON格式的设备发布配置
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createNorthboundMQTTTableSQL)
	if err != nil {
		log.Fatalf("创建northbound_mqtt表失败: %v", err)
	}
	log.Println("northbound_mqtt 表创建/验证成功")

	// 4.8 创建北向HTTP配置表 (northbound_http)
	createNorthboundHTTPTableSQL := `
	CREATE TABLE IF NOT EXISTS northbound_http (
		id TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		url TEXT NOT NULL,
		method TEXT DEFAULT 'POST',
		headers TEXT, -- JSON格式的HTTP头
		auth_type TEXT DEFAULT 'None', -- None, Basic, Bearer, APIKey
		username TEXT,
		password TEXT,
		token TEXT,
		api_key_name TEXT,
		api_key_value TEXT,
		data_endpoint TEXT,
		device_event_endpoint TEXT,
		cache_enable BOOLEAN DEFAULT 0,
		cache_max_count INTEGER DEFAULT 1000,
		cache_flush_interval TEXT DEFAULT '1m',
		devices_config TEXT, -- JSON格式的设备启用配置
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createNorthboundHTTPTableSQL)
	if err != nil {
		log.Fatalf("创建northbound_http表失败: %v", err)
	}
	log.Println("northbound_http 表创建/验证成功")

	// 4.9 创建北向OPC UA配置表 (northbound_opcua)
	createNorthboundOPCUATableSQL := `
	CREATE TABLE IF NOT EXISTS northbound_opcua (
		id TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		port INTEGER DEFAULT 4840,
		endpoint TEXT,
		security_policy TEXT DEFAULT 'None',
		security_mode TEXT DEFAULT 'None',
		trusted_cert_path TEXT,
		auth_methods TEXT, -- JSON格式的认证方法列表
		users_config TEXT, -- JSON格式的用户配置
		cert_file TEXT,
		key_file TEXT,
		devices_config TEXT, -- JSON格式的设备启用配置
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createNorthboundOPCUATableSQL)
	if err != nil {
		log.Fatalf("创建northbound_opcua表失败: %v", err)
	}
	log.Println("northbound_opcua 表创建/验证成功")

	// 4.10 创建北向Sparkplug B配置表 (northbound_sparkplug_b)
	createNorthboundSparkplugBTableSQL := `
	CREATE TABLE IF NOT EXISTS northbound_sparkplug_b (
		id TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		client_id TEXT NOT NULL,
		group_id TEXT NOT NULL,
		node_id TEXT NOT NULL,
		enable_alias BOOLEAN DEFAULT 0,
		group_path BOOLEAN DEFAULT 0,
		offline_cache BOOLEAN DEFAULT 0,
		cache_mem_size INTEGER DEFAULT 1000,
		cache_disk_size INTEGER DEFAULT 10000,
		cache_resend_int INTEGER DEFAULT 60,
		broker TEXT NOT NULL,
		port INTEGER DEFAULT 1883,
		username TEXT,
		password TEXT,
		ssl BOOLEAN DEFAULT 0,
		ca_cert TEXT,
		client_cert TEXT,
		client_key TEXT,
		key_password TEXT,
		devices_config TEXT, -- JSON格式的设备启用配置
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createNorthboundSparkplugBTableSQL)
	if err != nil {
		log.Fatalf("创建northbound_sparkplug_b表失败: %v", err)
	}
	log.Println("northbound_sparkplug_b 表创建/验证成功")

	// 4.11 创建北向TDengine配置表 (northbound_tdengine)
	createNorthboundTDengineTableSQL := `
	CREATE TABLE IF NOT EXISTS northbound_tdengine (
		id TEXT PRIMARY KEY NOT NULL,
		name TEXT NOT NULL,
		enable BOOLEAN NOT NULL DEFAULT 0,
		host TEXT NOT NULL,
		port INTEGER DEFAULT 6041,
		username TEXT NOT NULL,
		password TEXT NOT NULL,
		database TEXT NOT NULL,
		super_table TEXT NOT NULL,
		table_prefix TEXT,
		batch_size INTEGER DEFAULT 100,
		flush_interval TEXT DEFAULT '5s',
		max_retries INTEGER DEFAULT 3,
		devices_config TEXT, -- JSON格式的设备启用配置
		create_time TEXT DEFAULT (datetime('now')),
		update_time TEXT DEFAULT (datetime('now'))
	);
	`
	_, err = db.ExecContext(context.Background(), createNorthboundTDengineTableSQL)
	if err != nil {
		log.Fatalf("创建northbound_tdengine表失败: %v", err)
	}
	log.Println("northbound_tdengine 表创建/验证成功")

	// 5.0 创建索引以提升查询性能
	createIndexesSQL := []string{
		`CREATE INDEX IF NOT EXISTS idx_devices_channel_id ON devices(channel_id)`,
		`CREATE INDEX IF NOT EXISTS idx_points_device_id ON points(device_id)`,
		`CREATE INDEX IF NOT EXISTS idx_points_channel_id ON points(channel_id)`,
		`CREATE INDEX IF NOT EXISTS idx_points_channel_device ON points(channel_id, device_id)`,
		`CREATE INDEX IF NOT EXISTS idx_data_history_device_id ON data_history(device_id)`,
		`CREATE INDEX IF NOT EXISTS idx_data_history_point_id ON data_history(point_id, device_id)`,
		`CREATE INDEX IF NOT EXISTS idx_data_history_timestamp ON data_history(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_data_history_channel_device ON data_history(channel_id, device_id, timestamp)`,
		// 北向配置索引
		`CREATE INDEX IF NOT EXISTS idx_northbound_mqtt_enable ON northbound_mqtt(enable)`,
		`CREATE INDEX IF NOT EXISTS idx_northbound_http_enable ON northbound_http(enable)`,
		`CREATE INDEX IF NOT EXISTS idx_northbound_opcua_enable ON northbound_opcua(enable)`,
		`CREATE INDEX IF NOT EXISTS idx_northbound_sparkplug_b_enable ON northbound_sparkplug_b(enable)`,
		`CREATE INDEX IF NOT EXISTS idx_northbound_tdengine_enable ON northbound_tdengine(enable)`,
	}
	for _, idxSQL := range createIndexesSQL {
		_, err = db.ExecContext(context.Background(), idxSQL)
		if err != nil {
			log.Fatalf("创建索引失败: %v", err)
		}
	}
	log.Println("索引创建/验证成功")

	// 5. 插入示例数据
	// 5.1 插入通道示例数据
	insertChannelSQL := `
	INSERT OR REPLACE INTO channels (
		id, name, protocol, enable, config,
		fail_count, success_count, state, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	//解释：
	//channelConfigJSON := `{
	//  "baudRate": 9600,              // 波特率（串口通信）
	//  "byte_order_4": "ABCD",        // 4字节数据的字节序
	//  "connectionType": "serial",    // 连接类型：serial/tcp
	//  "dataBits": 8,                 // 数据位
	//  "enableSmartProbe": true,      // 启用智能探测
	//  "instruction_interval": 10,    // 指令间隔（毫秒）
	//  "max_retries": 3,              // 最大重试次数
	//  "parity": "E",                 // 校验位：E=偶校验, O=奇校验, N=无校验
	//  "probeEnableMTU": true,        // 启用MTU探测
	//  "probeMaxConsecutive": 20,     // 最大连续探测次数
	//  "probeMaxDepth": 6,            // 最大探测深度
	//  "probeTimeout": 3000,          // 探测超时时间（毫秒）
	//  "retry_interval": 100,         // 重试间隔（毫秒）
	//  "start_address": 1,            // 起始地址
	//  "stopBits": 1,                 // 停止位
	//  "url": "tcp://127.0.0.1:502"  // 连接URL
	//}`
	//不能有空格相关的东西
	channelConfigJSON := `{"baudRate":9600,"byte_order_4":"ABCD","connectionType":"serial","dataBits":8,"enableSmartProbe":true,"instruction_interval":10,"max_retries":3,"parity":"E","probeEnableMTU":true,"probeMaxConsecutive":20,"probeMaxDepth":6,"probeTimeout":3000,"retry_interval":100,"start_address":1,"stopBits":1,"url":"tcp://127.0.0.1:502"}`
	_, err = db.ExecContext(
		context.Background(),
		insertChannelSQL,
		"channel_modbus_001",
		"Modbus TCP 通道 1",
		"modbus-tcp",
		true,
		channelConfigJSON,
		0,
		100,
		0, // Online
		time.Now().Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		log.Fatalf("插入通道数据失败: %v", err)
	}
	log.Println("通道示例数据插入成功")

	// 5.2 插入设备示例数据
	insertDeviceSQL := `
	INSERT OR REPLACE INTO devices (
		id, channel_id, name, enable, interval, config,
		storage_enable, storage_strategy, storage_interval, storage_max_records,
		state, quality_score, fail_count, success_count, last_collect_time, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	deviceConfigJSON := `{"slave_id": 1}`
	_, err = db.ExecContext(
		context.Background(),
		insertDeviceSQL,
		"device_001",
		"channel_modbus_001",
		"温度传感器 1",
		true,
		5000, // 5秒
		deviceConfigJSON,
		true,
		"interval",
		10,   // 10分钟
		1000, // 最大1000条记录
		0,    // Online
		95,   // 质量评分
		2,    // 失败次数
		98,   // 成功次数
		time.Now().Format("2006-01-02 15:04:05"),
		time.Now().Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		log.Fatalf("插入设备数据失败: %v", err)
	}
	log.Println("设备示例数据插入成功")

	// 5.3 插入点位示例数据
	insertPointSQL := `
	INSERT OR REPLACE INTO points (
		id, device_id, channel_id, name, register_type, function_code,
		address, data_type, scale, offset, unit, readwrite, group_name
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = db.ExecContext(
		context.Background(),
		insertPointSQL,
		"hr_100",
		"device_001",
		"channel_modbus_001",
		"当前温度",
		"HoldingRegister",
		3,
		"100",
		"float32",
		0.1,
		0.0,
		"°C",
		"R",
		"温度组",
	)
	if err != nil {
		log.Fatalf("插入点位数据失败: %v", err)
	}
	log.Println("点位示例数据插入成功")

	// 5.4 插入设备指标示例数据
	insertDeviceMetricsSQL := `
	INSERT OR REPLACE INTO device_metrics (
		device_id, point_success_rate, abnormal_points, consecutive_failures,
		last_collect_time, avg_rtt_us, health_score, total_reads, failed_reads, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = db.ExecContext(
		context.Background(),
		insertDeviceMetricsSQL,
		"device_001",
		0.98, // 98% 成功率
		1,    // 1个异常点
		0,    // 无连续失败
		time.Now().Format("2006-01-02 15:04:05"),
		15000, // 平均RTT 15ms
		95,    // 健康评分
		100,   // 总读取次数
		2,     // 失败次数
		time.Now().Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		log.Fatalf("插入设备指标数据失败: %v", err)
	}
	log.Println("设备指标示例数据插入成功")

	// 5.5 插入通道指标示例数据
	insertChannelMetricsSQL := `
	INSERT OR REPLACE INTO channel_metrics (
		channel_id, device_count, online_count, offline_count,
		quality_score, success_rate, last_collect_time, total_reads, failed_reads,
		avg_latency_ms, update_time
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = db.ExecContext(
		context.Background(),
		insertChannelMetricsSQL,
		"channel_modbus_001",
		1,    // 1个设备
		1,    // 1个在线
		0,    // 0个离线
		95,   // 质量评分
		0.98, // 98% 成功率
		time.Now().Format("2006-01-02 15:04:05"),
		100,  // 总读取次数
		2,    // 失败次数
		15.0, // 平均延迟15ms
		time.Now().Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		log.Fatalf("插入通道指标数据失败: %v", err)
	}
	log.Println("通道指标示例数据插入成功")

	// 6. 查询示例数据
	querySQL := `SELECT id, name, protocol, enable FROM channels WHERE id = ?`
	row := db.QueryRowContext(context.Background(), querySQL, "channel_modbus_001")

	var (
		id       string
		name     string
		protocol string
		enable   bool
	)
	err = row.Scan(&id, &name, &protocol, &enable)
	if err != nil {
		log.Fatalf("查询数据失败: %v", err)
	}
	fmt.Printf("\n=== 查询结果 ===\n")
	fmt.Printf("通道ID: %s\n", id)
	fmt.Printf("通道名称: %s\n", name)
	fmt.Printf("协议: %s\n", protocol)
	fmt.Printf("启用状态: %v\n", enable)

	//// 查询设备列表
	//queryDevicesSQL := `SELECT d.id, d.name, d.state, dm.health_score
	//	FROM devices d
	//	LEFT JOIN device_metrics dm ON d.id = dm.device_id
	//	WHERE d.channel_id = ?`
	//rows, err := db.QueryContext(context.Background(), queryDevicesSQL, "channel_modbus_001")
	//if err != nil {
	//	log.Fatalf("查询设备列表失败: %v", err)
	//}
	//defer rows.Close()
	//
	//fmt.Printf("\n=== 设备列表 ===\n")
	//for rows.Next() {
	//	var devID, devName string
	//	var state, healthScore int
	//	if err := rows.Scan(&devID, &devName, &state, &healthScore); err != nil {
	//		log.Printf("扫描设备行失败: %v", err)
	//		continue
	//	}
	//	fmt.Printf("设备ID: %s, 名称: %s, 状态: %d, 健康评分: %d\n", devID, devName, state, healthScore)
	//}
	//
	//// 查询点位列表
	//queryPointsSQL := `SELECT p.id, p.name, p.address, p.data_type, p.unit
	//	FROM points p
	//	WHERE p.device_id = ?`
	//rows2, err := db.QueryContext(context.Background(), queryPointsSQL, "device_001")
	//if err != nil {
	//	log.Fatalf("查询点位列表失败: %v", err)
	//}
	//defer rows2.Close()
	//
	//fmt.Printf("\n=== 点位列表 ===\n")
	//for rows2.Next() {
	//	var pointID, pointName, address, dataType, unit string
	//	if err := rows2.Scan(&pointID, &pointName, &address, &dataType, &unit); err != nil {
	//		log.Printf("扫描点位行失败: %v", err)
	//		continue
	//	}
	//	fmt.Printf("点位ID: %s, 名称: %s, 地址: %s, 类型: %s, 单位: %s\n", pointID, pointName, address, dataType, unit)
	//}
	//
	//// 7. 更新数据（示例：更新通道状态）
	//updateChannelSQL := `UPDATE channels SET state = ?, update_time = ? WHERE id = ?`
	//_, err = db.ExecContext(
	//	context.Background(),
	//	updateChannelSQL,
	//	1, // Unstable
	//	time.Now().Format("2006-01-02 15:04:05"),
	//	"channel_modbus_001",
	//)
	//if err != nil {
	//	log.Fatalf("更新通道数据失败: %v", err)
	//}
	//log.Println("通道数据更新成功")
	//
	//// 更新设备指标
	//updateDeviceMetricsSQL := `UPDATE device_metrics SET health_score = ?, avg_rtt_us = ?, update_time = ? WHERE device_id = ?`
	//_, err = db.ExecContext(
	//	context.Background(),
	//	updateDeviceMetricsSQL,
	//	92,    // 新健康评分
	//	18000, // 新RTT 18ms
	//	time.Now().Format("2006-01-02 15:04:05"),
	//	"device_001",
	//)
	//if err != nil {
	//	log.Fatalf("更新设备指标失败: %v", err)
	//}
	//log.Println("设备指标更新成功")
	//
	//// 8. 删除数据（示例）
	//deleteSQL := `DELETE FROM channels WHERE id = ?`
	//_, err = db.ExecContext(context.Background(), deleteSQL, "channel_modbus_001")
	//if err != nil {
	//	log.Fatalf("删除数据失败: %v", err)
	//}
	//log.Println("数据删除成功（级联删除相关设备、点位和指标）")
}
