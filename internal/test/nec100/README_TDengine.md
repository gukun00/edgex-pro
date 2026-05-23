# NEC100 测试工具 - TDengine 北上通道自动分配功能

## 📋 功能说明

本测试工具支持**在生成南向设备时同步自动分配 TDengine 北上通道**,并**按每组最多 200 台设备动态创建新通道**,适用于新能源等大规模场景。

### ✨ 核心特性

- ✅ **自动生成**: 创建南向设备时自动分配北向通道,无需手动操作
- ✅ **动态扩容**: 设备数量超过 200 台时自动创建新通道
- ✅ **负载均衡**: 设备均匀分配到多个通道,避免单点压力
- ✅ **一键清理**: 通过 `-cleanup` 参数同时清理南向和北向数据

---

## 🚀 使用方法

### 1. 生成南向采集通道 + 自动分配 TDengine 北上通道

```bash
# 基本用法: 2 通道 x 5 设备 = 10 台设备 → 1 个 TDengine 通道
go run ./cmd/test_nec100 -channels=2 -devices=5 -points=10 -tdengine

# 中等规模: 5 通道 x 100 设备 = 500 台设备 → 3 个 TDengine 通道
go run ./cmd/test_nec100 -channels=5 -devices=100 -points=20 -tdengine

# 大规模: 10 通道 x 100 设备 = 1000 台设备 → 5 个 TDengine 通道
go run ./cmd/test_nec100 -channels=10 -devices=100 -points=10 -tdengine

# 清理旧数据后重新生成
go run ./cmd/test_nec100 -cleanup -channels=5 -devices=100 -points=10 -tdengine
```

### 2. 仅生成南向采集通道(不生成 TDengine)

```bash
go run ./cmd/test_nec100 -channels=2 -devices=5 -points=10
```

### 3. 清理测试数据

```bash
# 同时清理南向和 TDengine 通道
 go run ./cmd/test_nec100 -cleanup -tdengine
```

---

## 📊 自动分配逻辑

### 示例 1: 500 台设备

```
总设备数: 500
每组最多: 200 台
需要通道数: ceil(500 / 200) = 3 个

通道分配:
├── TEST_NEC-td-001: 设备 1-200   (200 台)
├── TEST_NEC-td-002: 设备 201-400 (200 台)
└── TEST_NEC-td-003: 设备 401-500 (100 台)
```

### 示例 2: 1000 台设备

```
总设备数: 1000
每组最多: 200 台
需要通道数: ceil(1000 / 200) = 5 个

通道分配:
├── TEST_NEC-td-001: 设备 1-200   (200 台)
├── TEST_NEC-td-002: 设备 201-400 (200 台)
├── TEST_NEC-td-003: 设备 401-600 (200 台)
├── TEST_NEC-td-004: 设备 601-800 (200 台)
└── TEST_NEC-td-005: 设备 801-1000 (200 台)
```

---

## 🔧 TDengine 通道配置参数

参照数据库记录 `aa3cb7df-9919-468f-a22c-f4d5d6b1789a`,生成的配置如下:

```json
{
  "id": "TEST_NEC-td-001",
  "name": "TEST_NEC-TDengine组-1",
  "enable": true,
  "host": "192.168.10.128",
  "port": 6041,
  "username": "root",
  "password": "taosdata",
  "database": "edge_data",
  "super_table": "tttt",
  "table_prefix": "t1",
  "auto_create_table": true,
  "batch_size": 100,
  "flush_interval": "10s",
  "max_retries": 0,
  "device_ids": ["device_001", "device_002", ...]  // 最多 200 个
}
```

### 关键参数说明

| 参数 | 值 | 说明 |
|------|-----|------|
| **host** | 192.168.10.128 | TDengine 服务器地址 |
| **port** | 6041 | TDengine RESTful 端口 |
| **database** | edge_data | 数据库名称 |
| **super_table** | tttt | 超级表名称 |
| **table_prefix** | t1, t2, t3... | 子表前缀(每个通道不同) |
| **batch_size** | 100 | 批量写入大小 |
| **flush_interval** | 10s | 刷新间隔 |
| **device_ids** | [...] | 设备 ID 列表(最多 200 个) |

---

## 📈 性能参考

| 设备总数 | TDengine 通道数 | 每通道设备数 | 预计内存占用 |
|---------|----------------|-------------|------------|
| 200     | 1              | 200         | ~50 MB     |
| 500     | 3              | ~167        | ~150 MB    |
| 1000    | 5              | 200         | ~250 MB    |
| 2000    | 10             | 200         | ~500 MB    |
| 5000    | 25             | 200         | ~1.2 GB    |

---

## ✅ 验证步骤

### 1. 运行测试工具

```bash
go run ./cmd/test_nec100 -cleanup -channels=5 -devices=100 -points=10 -tdengine
```

**预期输出**:
```
>>> 步骤 1: 清理旧测试数据 <<<
  删除通道: TEST_NEC-ch-001 (...)
  ...
>>> 清理完成: 共删除 5 个通道 <<<

>>> 开始清理 TDengine 测试通道（前缀: TEST_NEC）<<<
  删除通道: TEST_NEC-td-001 (...)
  ...
>>> TDengine 通道清理完成: 共删除 3 个通道 <<<


>>> 步骤 2: 构建测试环境 <<<
开始生成新能源测试环境: 5 通道 x 100 设备 x 10 测点
进度: 已构建 100 设备, 1000 测点
进度: 已构建 200 设备, 2000 测点
...
生成完成: 5 通道, 500 设备, 5000 测点

>>> 步骤 3: 生成 TDengine 北上通道 <<<

>>> 开始生成 TDengine 北上通道 <<<
总设备数: 500, 每组最多: 200 台
需要创建 3 个 TDengine 通道
  [✓] 通道 1: ID=TEST_NEC-td-001, 设备数=200
  [✓] 通道 2: ID=TEST_NEC-td-002, 设备数=200
  [✓] 通道 3: ID=TEST_NEC-td-003, 设备数=100

>>> TDengine 通道生成完成: 共 3 个通道 <<<

✅ 环境构建完成，耗时: 2.35 秒
```

### 2. 查询数据库验证

```sql
-- 查看创建的 TDengine 通道
SELECT id, name, enable, host, database, super_table, table_prefix, 
       json_array_length(device_ids) as device_count
FROM northbound_tdengine
WHERE id LIKE 'TEST_NEC-td-%'
ORDER BY id;

-- 预期结果:
-- | id                | name                  | enable | host           | database  | super_table | table_prefix | device_count |
-- |-------------------|-----------------------|--------|----------------|-----------|-------------|--------------|--------------|
-- | TEST_NEC-td-001   | TEST_NEC-TDengine组-1 | 1      | 192.168.10.128 | edge_data | tttt        | t1           | 200          |
-- | TEST_NEC-td-002   | TEST_NEC-TDengine组-2 | 1      | 192.168.10.128 | edge_data | tttt        | t2           | 200          |
-- | TEST_NEC-td-003   | TEST_NEC-TDengine组-3 | 1      | 192.168.10.128 | edge_data | tttt        | t3           | 100          |
```

### 3. 启动网关验证数据采集

```bash
# 启动网关
go run ./cmd/main.go -conf ./conf/

# 观察日志,应该看到:
# - 南向通道正常采集数据
# - TDengine 客户端连接成功
# - 数据批量写入 TDengine
```

---

## 🎯 优势总结

1. **自动负载均衡**: 设备均匀分配到多个通道,避免单点压力
2. **故障隔离**: 单个 TDengine 通道故障不影响其他通道
3. **弹性扩展**: 增加设备时自动创建新通道
4. **易于管理**: 通过 `testPrefix` 统一标识和清理
5. **符合规范**: 配置参数参照生产环境标准

---

## ⚠️ 注意事项

1. **TDengine 服务器必须可达**: 确保 `192.168.10.128:6041` 可访问
2. **数据库权限**: 确保 `root/taosdata` 有写入 `edge_data` 数据库的权限
3. **超级表存在**: 确保 `tttt` 超级表已创建(或设置 `auto_create_table=true`)
4. **设备 ID 唯一性**: 设备 ID 格式为 `{prefix}-ch-{N}-dev-{M}`,确保全局唯一
5. **测试数据清理**: 测试完成后务必执行 `-cleanup` 避免数据堆积

---

## 🔗 相关文件

- **生成器**: `internal/test/nec100/generator.go`
- **主程序**: `cmd/test_nec100/main.go`
- **Repository**: `internal/sqlite/northbound_tdengine_repository.go`
- **Schema**: `sql/schema.sql` (northbound_tdengine 表定义)
