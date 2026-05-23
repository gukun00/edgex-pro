# NEC100 测试工具使用指南

## 📋 功能概述

NEC100 测试工具 v2.0 支持**南向采集通道 + 北向 TDengine 通道自动分配**,适用于新能源等大规模设备场景。

### ✨ 核心特性

- ✅ **自动生成**: 创建南向设备时自动分配北向 TDengine 通道
- ✅ **动态扩容**: 设备数量超过 200 台时自动创建新通道
- ✅ **负载均衡**: 设备均匀分配到多个通道,避免单点压力
- ✅ **一键清理**: 支持分别清理南向/北向通道
- ✅ **数据库验证**: 内置 SQLite 查询工具验证数据完整性

---

## 🚀 快速开始

### 方式 1: 使用 BAT 脚本 (推荐)

```bash
.\test\run_nec100_test.bat
.\test\run_nec100_test.ps1
```

菜单选项:
- **[1-4]** 预设测试规模(小/中/大/压力测试)
- **[T]** TDengine 自动平衡测试(推荐)
- **[5]** 自定义配置
- **[C]** 清理测试数据
- **[V]** 验证数据库

### 方式 2: 命令行直接调用

```bash
# 基本用法: 生成南向通道
go run ./cmd/test_nec100 -channels=2 -devices=5 -points=10

# 同时生成 TDengine 北上通道(自动分配)
go run ./cmd/test_nec100 -channels=5 -devices=100 -points=10 -tdengine

# 仅清理 TDengine 通道
go run ./cmd/test_nec100 -cleanup -tdengine-only

# 清理所有测试数据(南向+北向)
go run ./cmd/test_nec100 -cleanup -tdengine
```

---

## 📊 TDengine 自动分配示例

### 场景 1: 小规模测试 (100 台设备)

```bash
go run ./cmd/test_nec100 -channels=2 -devices=50 -points=10 -tdengine
```

**结果**:
- 南向通道: 2 个 (TEST_NEC-ch-001, TEST_NEC-ch-002)
- 设备总数: 100 台
- TDengine 通道: **1 个** (100 < 200)
  - `TEST_NEC-td-001`: 包含全部 100 台设备

---

### 场景 2: 中等规模 (500 台设备)

```bash
go run ./cmd/test_nec100 -channels=5 -devices=100 -points=10 -tdengine
```

**结果**:
- 南向通道: 5 个
- 设备总数: 500 台
- TDengine 通道: **3 个** (500 ÷ 200 = 2.5 → 向上取整为 3)
  - `TEST_NEC-td-001`: 200 台设备
  - `TEST_NEC-td-002`: 200 台设备
  - `TEST_NEC-td-003`: 100 台设备

---

### 场景 3: 大规模压力测试 (10,000 台设备)

```bash
go run ./cmd/test_nec100 -channels=50 -devices=200 -points=30 -tdengine
```

**结果**:
- 南向通道: 50 个
- 设备总数: 10,000 台
- TDengine 通道: **50 个** (10,000 ÷ 200 = 50)
  - 每个通道恰好 200 台设备

---

## 🔧 清理策略

### 选项 1: 仅清理南向通道

```bash
go run ./cmd/test_nec100 -cleanup
```

**影响**: 保留 TDengine 通道配置,仅删除南向采集通道及设备。

---

### 选项 2: 仅清理 TDengine 通道

```bash
go run ./cmd/test_nec100 -cleanup -tdengine-only
```

**影响**: 保留南向采集通道,仅删除北向 TDengine 配置。

---

### 选项 3: 清理所有测试数据

```bash
go run ./cmd/test_nec100 -cleanup -tdengine
```

**影响**: 同时删除南向和北向所有测试数据。

---

## 📈 数据库验证

### 使用 BAT 脚本验证

运行 `run_nec100_test.bat`,选择 `[V] Verify database`

### 手动 SQL 查询

```bash
sqlite3 data/gateway.db
```

#### 查询南向通道

```sql
-- 查看所有测试通道
SELECT id, name, protocol, enable 
FROM channels 
WHERE id LIKE 'TEST_NEC-%' 
ORDER BY id;

-- 统计每个通道的设备数
SELECT channel_id, COUNT(*) as device_count 
FROM devices 
WHERE channel_id LIKE 'TEST_NEC-%' 
GROUP BY channel_id 
ORDER BY channel_id;
```

#### 查询 TDengine 通道

```sql
-- 查看所有 TDengine 通道及设备数量
SELECT 
    id, 
    name, 
    enable, 
    json_array_length(device_ids) as device_count 
FROM northbound_tdengine 
WHERE id LIKE 'TEST_NEC-%' 
ORDER BY id;
```

#### 汇总统计

```sql
SELECT 'Southbound Channels' as type, COUNT(*) as count 
FROM channels WHERE id LIKE 'TEST_NEC-%'
UNION ALL
SELECT 'Total Devices', COUNT(*) 
FROM devices WHERE channel_id LIKE 'TEST_NEC-%'
UNION ALL
SELECT 'Total Points', COUNT(*) 
FROM points WHERE device_id LIKE 'TEST_NEC-%'
UNION ALL
SELECT 'TDengine Channels', COUNT(*) 
FROM northbound_tdengine WHERE id LIKE 'TEST_NEC-%';
```

---

## ⚙️ 配置参数说明

### 南向通道配置 (`DefaultChannelConfig`)

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `baudRate` | 9600 | 波特率 |
| `connectionType` | "serial" | 连接类型 |
| `start_address` | 0 | Modbus 地址基址 |
| `batchSize` | 10 | 批量读取寄存器数量 |
| `probeEnableMTU` | false | 禁用 MTU 探测 |

### 点位地址分配

- **起始地址**: 40100 (Holding Register)
- **地址步长**: 2 (float32 占用 2 个寄存器)
- **地址序列**: 40100, 40102, 40104, ...

### TDengine 通道配置

| 参数 | 值 | 说明 |
|------|-----|------|
| `host` | "192.168.10.128" | TDengine 服务器地址 |
| `port` | 6041 | TAOS 端口 |
| `username` | "root" | 用户名 |
| `password` | "taosdata" | 密码 |
| `database` | "edge_data" | 数据库名 |
| `super_table` | "tttt" | 超级表名 |
| `max_devices_per_channel` | 200 | 每通道最大设备数 |

---

## 🎯 最佳实践

### 1. 测试前清理

```bash
# 始终先清理旧数据,避免冲突
go run ./cmd/test_nec100 -cleanup -tdengine
```

### 2. 从小规模开始

```bash
# 先测试小规模,验证配置正确性
go run ./cmd/test_nec100 -channels=2 -devices=5 -points=10 -tdengine

# 验证数据库
sqlite3 data/gateway.db "SELECT COUNT(*) FROM channels WHERE id LIKE 'TEST_NEC-%';"
```

### 3. 逐步扩大规模

```bash
# 中等规模测试
go run ./cmd/test_nec100 -channels=10 -devices=50 -points=20 -tdengine

# 大规模压力测试
go run ./cmd/test_nec100 -channels=50 -devices=200 -points=30 -tdengine
```

### 4. 监控资源占用

```bash
# 查看进程资源占用
tasklist | findstr gateway.exe

# 查看数据库文件大小
dir data\gateway.db
```

---

## ❓ 常见问题

### Q1: 为什么 TDengine 通道数量不是预期的?

**A**: TDengine 通道数量 = ⌈总设备数 / 200⌉ (向上取整)。例如:
- 199 台设备 → 1 个通道
- 200 台设备 → 1 个通道
- 201 台设备 → 2 个通道

---

### Q2: 如何修改每通道最大设备数?

**A**: 修改 `generator.go` 中的常量:

```go
const MaxDevicesPerNorthboundChannel = 200 // 改为其他值
```

然后重新编译:

```bash
go build ./cmd/test_nec100/
```

---

### Q3: 清理失败怎么办?

**A**: 检查以下几点:
1. 确保没有其他程序占用数据库文件
2. 检查 SQLite 文件权限
3. 手动执行 SQL 删除:

```sql
DELETE FROM channels WHERE id LIKE 'TEST_NEC-%';
DELETE FROM devices WHERE channel_id LIKE 'TEST_NEC-%';
DELETE FROM points WHERE device_id LIKE 'TEST_NEC-%';
DELETE FROM northbound_tdengine WHERE id LIKE 'TEST_NEC-%';
```

---

### Q4: 如何验证设备是否正确分配到 TDengine 通道?

**A**: 查询数据库:

```sql
SELECT 
    td.id as td_channel,
    td.name,
    json_array_length(td.device_ids) as device_count,
    json_extract(td.device_ids, '$[0]') as first_device,
    json_extract(td.device_ids, '$[last]') as last_device
FROM northbound_tdengine td
WHERE td.id LIKE 'TEST_NEC-%';
```

---

## 📞 技术支持

如遇问题,请提供以下信息:
1. 测试命令及参数
2. 错误日志输出
3. 数据库验证结果 (`[V] Verify database` 输出)

---

**版本**: v2.0  
**最后更新**: 2026-05-22

