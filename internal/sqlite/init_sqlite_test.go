package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// TestMain 用于测试前后的清理工作
func TestMain(m *testing.M) {
	// 运行测试前清理
	cleanupTestDB()

	// 运行测试
	code := m.Run()

	// 测试后清理
	cleanupTestDB()

	os.Exit(code)
}

// cleanupTestDB 清理测试数据库文件
func cleanupTestDB() {
	dbPath := "./test_edgex_channel.db"
	os.Remove(dbPath)
}

// getTestDB 获取测试数据库连接
func getTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dbPath := "./test_edgex_channel.db"
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("连接测试数据库失败: %v", err)
	}

	// 配置连接池
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	// 验证连接
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("验证测试数据库连接失败: %v", err)
	}

	return db
}

// initializeTestSchema 初始化测试数据库表结构
func initializeTestSchema(t *testing.T, db *sql.DB) {
	t.Helper()

	// 创建通道表
	_, err := db.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS channels (
			id TEXT PRIMARY KEY NOT NULL,
			name TEXT NOT NULL,
			protocol TEXT NOT NULL,
			enable BOOLEAN NOT NULL DEFAULT 0,
			config TEXT,
			fail_count INTEGER NOT NULL DEFAULT 0,
			success_count INTEGER NOT NULL DEFAULT 0,
			last_fail_time TEXT,
			next_retry_time TEXT,
			state INTEGER NOT NULL DEFAULT 0,
			create_time TEXT DEFAULT (datetime('now')),
			update_time TEXT DEFAULT (datetime('now'))
		)
	`)
	if err != nil {
		t.Fatalf("创建channels表失败: %v", err)
	}

	// 创建设备表（无外键约束）
	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY NOT NULL,
			channel_id TEXT NOT NULL,
			name TEXT NOT NULL,
			enable BOOLEAN NOT NULL DEFAULT 0,
			interval INTEGER NOT NULL DEFAULT 1000,
			device_file TEXT,
			config TEXT,
			storage_enable BOOLEAN NOT NULL DEFAULT 0,
			storage_strategy TEXT DEFAULT 'realtime',
			storage_interval INTEGER DEFAULT 1,
			storage_max_records INTEGER DEFAULT 1000,
			state INTEGER NOT NULL DEFAULT 0,
			quality_score INTEGER NOT NULL DEFAULT 0,
			fail_count INTEGER NOT NULL DEFAULT 0,
			success_count INTEGER NOT NULL DEFAULT 0,
			last_fail_time TEXT,
			next_retry_time TEXT,
			last_collect_time TEXT,
			create_time TEXT DEFAULT (datetime('now')),
			update_time TEXT DEFAULT (datetime('now'))
		)
	`)
	if err != nil {
		t.Fatalf("创建devices表失败: %v", err)
	}

	// 创建点位表（无外键约束）
	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS points (
			id TEXT NOT NULL,
			device_id TEXT NOT NULL,
			channel_id TEXT NOT NULL,
			name TEXT NOT NULL,
			register_type TEXT,
			function_code INTEGER DEFAULT 0,
			address TEXT NOT NULL,
			data_type TEXT NOT NULL,
			scale REAL DEFAULT 1.0,
			offset REAL DEFAULT 0.0,
			format TEXT,
			word_order TEXT,
			read_formula TEXT,
			write_formula TEXT,
			unit TEXT,
			readwrite TEXT DEFAULT 'R',
			group_name TEXT,
			report_mode TEXT DEFAULT 'cycle',
			threshold_high REAL,
			threshold_low REAL,
			create_time TEXT DEFAULT (datetime('now')),
			update_time TEXT DEFAULT (datetime('now')),
			PRIMARY KEY (id, device_id)
		)
	`)
	if err != nil {
		t.Fatalf("创建points表失败: %v", err)
	}

	// 创建设备指标表（无外键约束）
	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS device_metrics (
			device_id TEXT PRIMARY KEY NOT NULL,
			point_success_rate REAL DEFAULT 0.0,
			abnormal_points INTEGER DEFAULT 0,
			consecutive_failures INTEGER DEFAULT 0,
			last_collect_time TEXT,
			avg_rtt_us INTEGER DEFAULT 0,
			max_rtt_us INTEGER DEFAULT 0,
			min_rtt_us INTEGER DEFAULT 0,
			health_score INTEGER DEFAULT 0,
			total_reads INTEGER DEFAULT 0,
			failed_reads INTEGER DEFAULT 0,
			update_time TEXT DEFAULT (datetime('now'))
		)
	`)
	if err != nil {
		t.Fatalf("创建device_metrics表失败: %v", err)
	}

	// 创建通道指标表（无外键约束）
	_, err = db.ExecContext(context.Background(), `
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
		)
	`)
	if err != nil {
		t.Fatalf("创建channel_metrics表失败: %v", err)
	}

	// 创建数据历史表（无外键约束）
	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS data_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel_id TEXT NOT NULL,
			device_id TEXT NOT NULL,
			point_id TEXT NOT NULL,
			value REAL,
			quality TEXT DEFAULT 'Bad',
			timestamp TEXT NOT NULL,
			stored_at TEXT DEFAULT (datetime('now'))
		)
	`)
	if err != nil {
		t.Fatalf("创建data_history表失败: %v", err)
	}
}

// TestCreateTables 测试创建所有表
func TestCreateTables(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()

	initializeTestSchema(t, db)

	// 验证所有表是否存在
	tables := []string{"channels", "devices", "points", "device_metrics", "channel_metrics", "data_history"}
	for _, tableName := range tables {
		var count int
		err := db.QueryRowContext(context.Background(),
			"SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", tableName).Scan(&count)
		if err != nil {
			t.Errorf("查询表 %s 失败: %v", tableName, err)
		}
		if count == 0 {
			t.Errorf("表 %s 不存在", tableName)
		}
	}
}

// TestInsertChannel 测试插入通道数据
func TestInsertChannel(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	configJSON, _ := json.Marshal(map[string]interface{}{
		"ip":   "192.168.1.100",
		"port": 502,
	})

	_, err := db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, config, state)
		VALUES (?, ?, ?, ?, ?, ?)
	`, "test_channel_001", "测试通道", "modbus-tcp", true, string(configJSON), 0)

	if err != nil {
		t.Fatalf("插入通道失败: %v", err)
	}

	// 验证插入
	var id, name, protocol string
	var enable bool
	err = db.QueryRowContext(context.Background(),
		"SELECT id, name, protocol, enable FROM channels WHERE id=?", "test_channel_001").
		Scan(&id, &name, &protocol, &enable)

	if err != nil {
		t.Fatalf("查询通道失败: %v", err)
	}

	if id != "test_channel_001" || name != "测试通道" || protocol != "modbus-tcp" || !enable {
		t.Errorf("通道数据不匹配: id=%s, name=%s, protocol=%s, enable=%v", id, name, protocol, enable)
	}
}

// TestInsertDevice 测试插入设备数据
func TestInsertDevice(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 先插入通道
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state)
		VALUES (?, ?, ?, ?, ?)
	`, "test_channel_002", "测试通道2", "modbus-tcp", true, 0)
	if err != nil {
		t.Fatalf("插入通道失败: %v", err)
	}

	// 插入设备
	configJSON, _ := json.Marshal(map[string]interface{}{"slave_id": 1})
	_, err = db.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, config, state, quality_score)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, "test_device_001", "test_channel_002", "测试设备", true, 5000, string(configJSON), 0, 95)

	if err != nil {
		t.Fatalf("插入设备失败: %v", err)
	}

	// 验证插入
	var id, name string
	var channelID string
	var qualityScore int
	err = db.QueryRowContext(context.Background(),
		"SELECT id, channel_id, name, quality_score FROM devices WHERE id=?", "test_device_001").
		Scan(&id, &channelID, &name, &qualityScore)

	if err != nil {
		t.Fatalf("查询设备失败: %v", err)
	}

	if channelID != "test_channel_002" || qualityScore != 95 {
		t.Errorf("设备数据不匹配: channelID=%s, qualityScore=%d", channelID, qualityScore)
	}
}

// TestInsertPoint 测试插入点位数据
func TestInsertPoint(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 先插入通道和设备
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "test_channel_003", "测试通道3", "modbus-tcp", true, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, state) VALUES (?, ?, ?, ?, ?, ?)
	`, "test_device_002", "test_channel_003", "测试设备2", true, 5000, 0)

	// 插入点位
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO points (id, device_id, channel_id, name, address, data_type, scale, unit, readwrite)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, "hr_100", "test_device_002", "test_channel_003", "温度", "100", "float32", 0.1, "°C", "R")

	if err != nil {
		t.Fatalf("插入点位失败: %v", err)
	}

	// 验证插入
	var pointID, name, dataType, unit string
	err = db.QueryRowContext(context.Background(),
		"SELECT id, name, data_type, unit FROM points WHERE id=? AND device_id=?", "hr_100", "test_device_002").
		Scan(&pointID, &name, &dataType, &unit)

	if err != nil {
		t.Fatalf("查询点位失败: %v", err)
	}

	if dataType != "float32" || unit != "°C" {
		t.Errorf("点位数据不匹配: dataType=%s, unit=%s", dataType, unit)
	}
}

// TestManualCascadeDelete 测试手动级联删除（无外键约束时需手动处理）
func TestManualCascadeDelete(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 插入测试数据
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "manual_cascade_ch", "手动级联测试通道", "modbus-tcp", true, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, state) VALUES (?, ?, ?, ?, ?, ?)
	`, "manual_cascade_dev", "manual_cascade_ch", "手动级联测试设备", true, 5000, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO points (id, device_id, channel_id, name, address, data_type) VALUES (?, ?, ?, ?, ?, ?)
	`, "manual_cascade_pt", "manual_cascade_dev", "manual_cascade_ch", "测试点", "100", "int16")

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO device_metrics (device_id, health_score) VALUES (?, ?)
	`, "manual_cascade_dev", 90)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channel_metrics (channel_id, device_count) VALUES (?, ?)
	`, "manual_cascade_ch", 1)

	// 由于没有外键约束，需要手动按顺序删除
	// 1. 先删除点位
	_, err := db.ExecContext(context.Background(), "DELETE FROM points WHERE device_id=?", "manual_cascade_dev")
	if err != nil {
		t.Fatalf("删除点位失败: %v", err)
	}

	// 2. 删除设备指标
	_, err = db.ExecContext(context.Background(), "DELETE FROM device_metrics WHERE device_id=?", "manual_cascade_dev")
	if err != nil {
		t.Fatalf("删除设备指标失败: %v", err)
	}

	// 3. 删除设备
	_, err = db.ExecContext(context.Background(), "DELETE FROM devices WHERE id=?", "manual_cascade_dev")
	if err != nil {
		t.Fatalf("删除设备失败: %v", err)
	}

	// 4. 删除通道指标
	_, err = db.ExecContext(context.Background(), "DELETE FROM channel_metrics WHERE channel_id=?", "manual_cascade_ch")
	if err != nil {
		t.Fatalf("删除通道指标失败: %v", err)
	}

	// 5. 最后删除通道
	_, err = db.ExecContext(context.Background(), "DELETE FROM channels WHERE id=?", "manual_cascade_ch")
	if err != nil {
		t.Fatalf("删除通道失败: %v", err)
	}

	// 验证所有数据已删除
	var count int

	err = db.QueryRowContext(context.Background(), "SELECT count(*) FROM points WHERE device_id=?", "manual_cascade_dev").Scan(&count)
	if err == nil && count > 0 {
		t.Error("点位未被删除")
	}

	err = db.QueryRowContext(context.Background(), "SELECT count(*) FROM devices WHERE id=?", "manual_cascade_dev").Scan(&count)
	if err == nil && count > 0 {
		t.Error("设备未被删除")
	}

	err = db.QueryRowContext(context.Background(), "SELECT count(*) FROM device_metrics WHERE device_id=?", "manual_cascade_dev").Scan(&count)
	if err == nil && count > 0 {
		t.Error("设备指标未被删除")
	}

	err = db.QueryRowContext(context.Background(), "SELECT count(*) FROM channels WHERE id=?", "manual_cascade_ch").Scan(&count)
	if err == nil && count > 0 {
		t.Error("通道未被删除")
	}
}

// TestDeviceMetrics 测试设备指标操作
func TestDeviceMetrics(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 插入设备和指标
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "metrics_test_ch", "指标测试通道", "modbus-tcp", true, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, state) VALUES (?, ?, ?, ?, ?, ?)
	`, "metrics_test_dev", "metrics_test_ch", "指标测试设备", true, 5000, 0)

	_, err := db.ExecContext(context.Background(), `
		INSERT INTO device_metrics (device_id, point_success_rate, health_score, avg_rtt_us, total_reads, failed_reads)
		VALUES (?, ?, ?, ?, ?, ?)
	`, "metrics_test_dev", 0.98, 95, 15000, 100, 2)

	if err != nil {
		t.Fatalf("插入设备指标失败: %v", err)
	}

	// 查询并验证
	var successRate float64
	var healthScore, avgRTT int
	err = db.QueryRowContext(context.Background(),
		"SELECT point_success_rate, health_score, avg_rtt_us FROM device_metrics WHERE device_id=?", "metrics_test_dev").
		Scan(&successRate, &healthScore, &avgRTT)

	if err != nil {
		t.Fatalf("查询设备指标失败: %v", err)
	}

	if successRate != 0.98 || healthScore != 95 || avgRTT != 15000 {
		t.Errorf("设备指标不匹配: successRate=%.2f, healthScore=%d, avgRTT=%d", successRate, healthScore, avgRTT)
	}

	// 更新指标
	_, err = db.ExecContext(context.Background(), `
		UPDATE device_metrics SET health_score=?, avg_rtt_us=?, update_time=? WHERE device_id=?
	`, 92, 18000, time.Now().Format("2006-01-02 15:04:05"), "metrics_test_dev")

	if err != nil {
		t.Fatalf("更新设备指标失败: %v", err)
	}
}

// TestChannelMetrics 测试通道指标操作
func TestChannelMetrics(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 插入通道和指标
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "ch_metrics_test", "通道指标测试", "modbus-tcp", true, 0)

	_, err := db.ExecContext(context.Background(), `
		INSERT INTO channel_metrics (channel_id, device_count, online_count, quality_score, success_rate)
		VALUES (?, ?, ?, ?, ?)
	`, "ch_metrics_test", 5, 4, 90, 0.95)

	if err != nil {
		t.Fatalf("插入通道指标失败: %v", err)
	}

	// 查询并验证
	var deviceCount, onlineCount, qualityScore int
	var successRate float64
	err = db.QueryRowContext(context.Background(),
		"SELECT device_count, online_count, quality_score, success_rate FROM channel_metrics WHERE channel_id=?", "ch_metrics_test").
		Scan(&deviceCount, &onlineCount, &qualityScore, &successRate)

	if err != nil {
		t.Fatalf("查询通道指标失败: %v", err)
	}

	if deviceCount != 5 || onlineCount != 4 || qualityScore != 90 || successRate != 0.95 {
		t.Errorf("通道指标不匹配: deviceCount=%d, onlineCount=%d, qualityScore=%d, successRate=%.2f",
			deviceCount, onlineCount, qualityScore, successRate)
	}
}

// TestDataHistory 测试数据历史操作
func TestDataHistory(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 插入基础数据
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "history_test_ch", "历史测试通道", "modbus-tcp", true, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, state) VALUES (?, ?, ?, ?, ?, ?)
	`, "history_test_dev", "history_test_ch", "历史测试设备", true, 5000, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO points (id, device_id, channel_id, name, address, data_type) VALUES (?, ?, ?, ?, ?, ?)
	`, "history_test_pt", "history_test_dev", "history_test_ch", "测试点", "100", "int16")

	// 插入历史数据
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO data_history (channel_id, device_id, point_id, value, quality, timestamp)
		VALUES (?, ?, ?, ?, ?, ?)
	`, "history_test_ch", "history_test_dev", "history_test_pt", 25.5, "Good", now)

	if err != nil {
		t.Fatalf("插入历史数据失败: %v", err)
	}

	// 查询历史数据
	var value float64
	var quality string
	err = db.QueryRowContext(context.Background(),
		"SELECT value, quality FROM data_history WHERE device_id=? AND point_id=? ORDER BY id DESC LIMIT 1",
		"history_test_dev", "history_test_pt").
		Scan(&value, &quality)

	if err != nil {
		t.Fatalf("查询历史数据失败: %v", err)
	}

	if value != 25.5 || quality != "Good" {
		t.Errorf("历史数据不匹配: value=%.2f, quality=%s", value, quality)
	}

	// 测试时间范围查询
	var count int
	err = db.QueryRowContext(context.Background(),
		"SELECT count(*) FROM data_history WHERE timestamp >= ?", now).
		Scan(&count)

	if err != nil {
		t.Fatalf("时间范围查询失败: %v", err)
	}

	if count == 0 {
		t.Error("时间范围查询未找到数据")
	}
}

// TestComplexQuery 测试复杂查询（多表关联）
func TestComplexQuery(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 插入完整的数据链路
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "complex_test_ch", "复杂查询通道", "modbus-tcp", true, 0)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, state, quality_score) 
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, "complex_test_dev", "complex_test_ch", "复杂查询设备", true, 5000, 0, 88)

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO points (id, device_id, channel_id, name, address, data_type, unit) 
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, "complex_test_pt", "complex_test_dev", "complex_test_ch", "温度传感器", "100", "float32", "°C")

	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO device_metrics (device_id, health_score, point_success_rate) VALUES (?, ?, ?)
	`, "complex_test_dev", 88, 0.96)

	// 执行复杂查询：获取设备及其点位和指标
	query := `
		SELECT 
			d.id as device_id,
			d.name as device_name,
			d.quality_score,
			dm.health_score,
			dm.point_success_rate,
			p.id as point_id,
			p.name as point_name,
			p.data_type,
			p.unit
		FROM devices d
		LEFT JOIN device_metrics dm ON d.id = dm.device_id
		LEFT JOIN points p ON d.id = p.device_id
		WHERE d.channel_id = ?
	`

	rows, err := db.QueryContext(context.Background(), query, "complex_test_ch")
	if err != nil {
		t.Fatalf("复杂查询失败: %v", err)
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		var deviceID, deviceName, pointID, pointName, dataType, unit string
		var qualityScore, healthScore int
		var successRate float64

		err := rows.Scan(&deviceID, &deviceName, &qualityScore, &healthScore, &successRate,
			&pointID, &pointName, &dataType, &unit)
		if err != nil {
			t.Fatalf("扫描行失败: %v", err)
		}

		if deviceID == "complex_test_dev" {
			found = true
			if qualityScore != 88 || healthScore != 88 || successRate != 0.96 {
				t.Errorf("查询结果不匹配: qualityScore=%d, healthScore=%d, successRate=%.2f",
					qualityScore, healthScore, successRate)
			}
			if pointName != "温度传感器" || dataType != "float32" || unit != "°C" {
				t.Errorf("点位信息不匹配: pointName=%s, dataType=%s, unit=%s", pointName, dataType, unit)
			}
		}
	}

	if !found {
		t.Error("未找到预期的设备数据")
	}
}

// TestIndexes 测试索引是否创建成功
func TestIndexes(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 创建索引
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_devices_channel_id ON devices(channel_id)",
		"CREATE INDEX IF NOT EXISTS idx_points_device_id ON points(device_id)",
		"CREATE INDEX IF NOT EXISTS idx_points_channel_id ON points(channel_id)",
		"CREATE INDEX IF NOT EXISTS idx_data_history_device_id ON data_history(device_id)",
		"CREATE INDEX IF NOT EXISTS idx_data_history_timestamp ON data_history(timestamp)",
	}

	for _, idxSQL := range indexes {
		_, err := db.ExecContext(context.Background(), idxSQL)
		if err != nil {
			t.Errorf("创建索引失败: %v, SQL: %s", err, idxSQL)
		}
	}

	// 验证索引存在
	var count int
	err := db.QueryRowContext(context.Background(),
		"SELECT count(*) FROM sqlite_master WHERE type='index' AND name LIKE 'idx_%'").
		Scan(&count)

	if err != nil {
		t.Fatalf("查询索引失败: %v", err)
	}

	if count < len(indexes) {
		t.Errorf("预期至少 %d 个索引，实际找到 %d 个", len(indexes), count)
	}

	fmt.Printf("成功创建 %d 个索引\n", count)
}

// TestTransaction 测试事务操作
func TestTransaction(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 开启事务
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("开启事务失败: %v", err)
	}

	// 在事务中插入数据
	_, err = tx.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "tx_test_ch", "事务测试通道", "modbus-tcp", true, 0)
	if err != nil {
		tx.Rollback()
		t.Fatalf("事务中插入通道失败: %v", err)
	}

	_, err = tx.ExecContext(context.Background(), `
		INSERT INTO devices (id, channel_id, name, enable, interval, state) VALUES (?, ?, ?, ?, ?, ?)
	`, "tx_test_dev", "tx_test_ch", "事务测试设备", true, 5000, 0)
	if err != nil {
		tx.Rollback()
		t.Fatalf("事务中插入设备失败: %v", err)
	}

	// 提交事务
	err = tx.Commit()
	if err != nil {
		t.Fatalf("提交事务失败: %v", err)
	}

	// 验证数据已提交
	var count int
	err = db.QueryRowContext(context.Background(), "SELECT count(*) FROM channels WHERE id=?", "tx_test_ch").Scan(&count)
	if err != nil || count == 0 {
		t.Error("事务提交后数据未找到")
	}
}

// TestBatchInsert 测试批量插入性能
func TestBatchInsert(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()
	initializeTestSchema(t, db)

	// 插入测试通道
	_, _ = db.ExecContext(context.Background(), `
		INSERT INTO channels (id, name, protocol, enable, state) VALUES (?, ?, ?, ?, ?)
	`, "batch_test_ch", "批量测试通道", "modbus-tcp", true, 0)

	// 开启事务进行批量插入
	tx, _ := db.BeginTx(context.Background(), nil)

	startTime := time.Now()

	// 批量插入100个点位
	stmt, err := tx.PrepareContext(context.Background(), `
		INSERT INTO points (id, device_id, channel_id, name, address, data_type) 
		VALUES (?, 'batch_test_dev', 'batch_test_ch', ?, ?, 'int16')
	`)
	if err != nil {
		tx.Rollback()
		t.Fatalf("准备语句失败: %v", err)
	}
	defer stmt.Close()

	for i := 0; i < 100; i++ {
		pointID := fmt.Sprintf("batch_pt_%d", i)
		pointName := fmt.Sprintf("点位%d", i)
		address := fmt.Sprintf("%d", i)

		_, err = stmt.ExecContext(context.Background(), pointID, pointName, address)
		if err != nil {
			tx.Rollback()
			t.Fatalf("批量插入点位失败: %v", err)
		}
	}

	err = tx.Commit()
	if err != nil {
		t.Fatalf("提交批量插入事务失败: %v", err)
	}

	duration := time.Since(startTime)
	fmt.Printf("批量插入100个点位耗时: %v\n", duration)

	// 验证插入数量
	var count int
	err = db.QueryRowContext(context.Background(),
		"SELECT count(*) FROM points WHERE channel_id=?", "batch_test_ch").
		Scan(&count)

	if err != nil {
		t.Fatalf("查询点位数量失败: %v", err)
	}

	if count != 100 {
		t.Errorf("预期100个点位，实际找到 %d 个", count)
	}
}
