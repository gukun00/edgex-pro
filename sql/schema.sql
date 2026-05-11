-- ============================================
-- Edge Gateway SQLite 数据库建表脚本
-- 版本: v1.0
-- 创建日期: 2026-05-07
-- 说明: 包含所有南向和北向配置表结构
-- ============================================

-- ============================================
-- 1. 南向采集配置表
-- ============================================

-- 1.1 通道表 (channels)
CREATE TABLE IF NOT EXISTS channels (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    protocol TEXT NOT NULL,           -- 协议类型: modbus-tcp, bacnet-ip, iec104, opcua, s7, etc.
    enable BOOLEAN NOT NULL DEFAULT 0,
    config TEXT,                      -- JSON格式的协议配置
    fail_count INTEGER NOT NULL DEFAULT 0,
    success_count INTEGER NOT NULL DEFAULT 0,
    last_fail_time TEXT,
    next_retry_time TEXT,
    state INTEGER NOT NULL DEFAULT 0, -- 0=Online, 1=Unstable, 2=Offline, 3=Quarantine
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- 1.2 设备表 (devices)
CREATE TABLE IF NOT EXISTS devices (
    id TEXT PRIMARY KEY NOT NULL,
    channel_id TEXT NOT NULL,
    name TEXT NOT NULL,
    enable BOOLEAN NOT NULL DEFAULT 0,
    interval INTEGER NOT NULL DEFAULT 1000, -- 采集间隔(毫秒)
    device_file TEXT,                 -- 设备配置文件路径
    config TEXT,                      -- JSON格式的设备配置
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
    update_time TEXT DEFAULT (datetime('now')),
    FOREIGN KEY (channel_id) REFERENCES channels(id) ON DELETE CASCADE
);

-- 1.3 点位表 (points)
CREATE TABLE IF NOT EXISTS points (
    id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    channel_id TEXT NOT NULL,
    name TEXT NOT NULL,
    register_type TEXT,               -- Modbus寄存器类型
    function_code INTEGER DEFAULT 0,  -- Modbus功能码
    address TEXT NOT NULL,            -- 地址字符串 (IOA for IEC104, Register for Modbus, etc.)
    data_type TEXT NOT NULL,          -- int16, uint16, int32, uint32, float32, float64, bool
    scale REAL DEFAULT 1.0,
    offset REAL DEFAULT 0.0,
    format TEXT,
    word_order TEXT,
    read_formula TEXT,
    write_formula TEXT,
    unit TEXT,
    readwrite TEXT DEFAULT 'R',       -- R / RW
    group_name TEXT,
    report_mode TEXT DEFAULT 'cycle', -- cycle / cov / event
    threshold_high REAL,
    threshold_low REAL,
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now')),
    PRIMARY KEY (id, device_id),
    FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE,
    FOREIGN KEY (channel_id) REFERENCES channels(id) ON DELETE CASCADE
);

-- ============================================
-- 2. 指标监控表
-- ============================================

-- 2.1 设备指标表 (device_metrics)
CREATE TABLE IF NOT EXISTS device_metrics (
    device_id TEXT PRIMARY KEY NOT NULL,
    point_success_rate REAL DEFAULT 0.0,
    abnormal_points INTEGER DEFAULT 0,
    consecutive_failures INTEGER DEFAULT 0,
    last_collect_time TEXT,
    avg_rtt_us INTEGER DEFAULT 0,     -- 平均往返时间(微秒)
    max_rtt_us INTEGER DEFAULT 0,
    min_rtt_us INTEGER DEFAULT 0,
    health_score INTEGER DEFAULT 0,   -- 健康评分(0-100)
    total_reads INTEGER DEFAULT 0,
    failed_reads INTEGER DEFAULT 0,
    update_time TEXT DEFAULT (datetime('now')),
    FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
);

-- 2.2 通道指标表 (channel_metrics)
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
    update_time TEXT DEFAULT (datetime('now')),
    FOREIGN KEY (channel_id) REFERENCES channels(id) ON DELETE CASCADE
);

-- ============================================
-- 3. 数据采集历史表
-- ============================================

-- 3.1 数据采集历史表 (data_history)
CREATE TABLE IF NOT EXISTS data_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    channel_id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    point_id TEXT NOT NULL,
    value REAL,
    quality TEXT DEFAULT 'Bad',
    timestamp TEXT NOT NULL,
    stored_at TEXT DEFAULT (datetime('now')),
    FOREIGN KEY (channel_id) REFERENCES channels(id) ON DELETE CASCADE,
    FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
);

-- ============================================
-- 4. 北向输出配置表
-- ============================================

-- 4.1 北向MQTT配置表 (northbound_mqtt)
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
    devices_config TEXT,              -- JSON格式的设备发布配置
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- 4.2 北向HTTP配置表 (northbound_http)
CREATE TABLE IF NOT EXISTS northbound_http (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    enable BOOLEAN NOT NULL DEFAULT 0,
    url TEXT NOT NULL,
    method TEXT DEFAULT 'POST',
    headers TEXT,                     -- JSON格式的HTTP头
    auth_type TEXT DEFAULT 'None',    -- None, Basic, Bearer, APIKey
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
    devices_config TEXT,              -- JSON格式的设备启用配置
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- 4.3 北向OPC UA配置表 (northbound_opcua)
CREATE TABLE IF NOT EXISTS northbound_opcua (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    enable BOOLEAN NOT NULL DEFAULT 0,
    port INTEGER DEFAULT 4840,
    endpoint TEXT,
    security_policy TEXT DEFAULT 'None',
    security_mode TEXT DEFAULT 'None',
    trusted_cert_path TEXT,
    auth_methods TEXT,                -- JSON格式的认证方法列表
    users_config TEXT,                -- JSON格式的用户配置
    cert_file TEXT,
    key_file TEXT,
    devices_config TEXT,              -- JSON格式的设备启用配置
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- 4.4 北向Sparkplug B配置表 (northbound_sparkplug_b)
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
    devices_config TEXT,              -- JSON格式的设备启用配置
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- 4.5 北向TDengine配置表 (northbound_tdengine)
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
    auto_create_table BOOLEAN NOT NULL DEFAULT 0,
    batch_size INTEGER DEFAULT 100,
    flush_interval TEXT DEFAULT '5s',
    max_retries INTEGER DEFAULT 3,
    devices_config TEXT,              -- JSON格式的设备启用配置
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- ============================================
-- 5. 边缘计算规则表
-- ============================================

-- 5.1 边缘规则表 (edge_rules)
CREATE TABLE IF NOT EXISTS edge_rules (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    type TEXT NOT NULL,              -- threshold, calculation, state, window
    enable BOOLEAN NOT NULL DEFAULT 0,
    priority INTEGER DEFAULT 0,
    check_interval TEXT,             -- e.g. "5s", "1m"
    trigger_mode TEXT DEFAULT 'always', -- always, on_change
    sources TEXT,                    -- JSON array of RuleSource
    trigger_logic TEXT DEFAULT 'AND',   -- AND, OR, EXPR
    condition TEXT,                  -- Boolean Expression
    expression TEXT,                 -- Calculation Expression
    actions TEXT,                    -- JSON array of RuleAction
    window_config TEXT,              -- JSON WindowConfig (optional)
    state_config TEXT,               -- JSON StateConfig (optional)
    create_time TEXT DEFAULT (datetime('now')),
    update_time TEXT DEFAULT (datetime('now'))
);

-- 5.2 边缘规则索引
CREATE INDEX IF NOT EXISTS idx_edge_rules_enable ON edge_rules(enable);
CREATE INDEX IF NOT EXISTS idx_edge_rules_type ON edge_rules(type);

-- ============================================
-- 6. 索引（优化查询性能）
-- ============================================

-- 6.1 南向配置索引
CREATE INDEX IF NOT EXISTS idx_devices_channel_id ON devices(channel_id);
CREATE INDEX IF NOT EXISTS idx_points_device_id ON points(device_id);
CREATE INDEX IF NOT EXISTS idx_points_channel_id ON points(channel_id);
CREATE INDEX IF NOT EXISTS idx_points_channel_device ON points(channel_id, device_id);

-- 6.2 数据历史索引
CREATE INDEX IF NOT EXISTS idx_data_history_device_id ON data_history(device_id);
CREATE INDEX IF NOT EXISTS idx_data_history_point_id ON data_history(point_id, device_id);
CREATE INDEX IF NOT EXISTS idx_data_history_timestamp ON data_history(timestamp);
CREATE INDEX IF NOT EXISTS idx_data_history_channel_device ON data_history(channel_id, device_id, timestamp);

-- 6.3 北向配置索引
CREATE INDEX IF NOT EXISTS idx_northbound_mqtt_enable ON northbound_mqtt(enable);
CREATE INDEX IF NOT EXISTS idx_northbound_http_enable ON northbound_http(enable);
CREATE INDEX IF NOT EXISTS idx_northbound_opcua_enable ON northbound_opcua(enable);
CREATE INDEX IF NOT EXISTS idx_northbound_sparkplug_b_enable ON northbound_sparkplug_b(enable);
CREATE INDEX IF NOT EXISTS idx_northbound_tdengine_enable ON northbound_tdengine(enable);

-- ============================================
-- 7. 示例数据（可选）
-- ============================================

-- 7.1 插入 IEC 104 通道示例
INSERT OR REPLACE INTO channels (
    id, name, protocol, enable, config,
    fail_count, success_count, state, update_time
) VALUES (
    'iec104_substation_001',
    '变电站IEC104通道',
    'iec104',
    1,
    '{"ip":"192.168.1.100","port":2404,"common_address":1}',
    0, 0, 0,
    datetime('now')
);

-- 7.2 插入 RTU 设备示例
INSERT OR REPLACE INTO devices (
    id, channel_id, name, enable, interval, config,
    storage_enable, storage_strategy, storage_interval, storage_max_records,
    state, quality_score, fail_count, success_count, last_collect_time, update_time
) VALUES (
    'rtu_device_001',
    'iec104_substation_001',
    '变电站RTU设备',
    1,
    5000,
    '{"common_address":1}',
    1, 'realtime', 1, 1000,
    0, 95, 0, 0,
    datetime('now'),
    datetime('now')
);

-- 7.3 插入 IEC 104 点位示例
INSERT OR REPLACE INTO points (
    id, device_id, channel_id, name, address, data_type, scale, offset, unit, readwrite
) VALUES 
    ('breaker_1_status', 'rtu_device_001', 'iec104_substation_001', '断路器1状态', '1', 'bool', 1.0, 0.0, '', 'R'),
    ('voltage_a', 'rtu_device_001', 'iec104_substation_001', 'A相电压', '2001', 'float32', 1.0, 0.0, 'V', 'R'),
    ('current_a', 'rtu_device_001', 'iec104_substation_001', 'A相电流', '2011', 'float32', 1.0, 0.0, 'A', 'R'),
    ('active_power', 'rtu_device_001', 'iec104_substation_001', '有功功率', '4001', 'float32', 1.0, 0.0, 'kW', 'R'),
    ('breaker_control_1', 'rtu_device_001', 'iec104_substation_001', '断路器1控制', '5001', 'bool', 1.0, 0.0, '', 'RW');

-- ============================================
-- 完成
-- ============================================
