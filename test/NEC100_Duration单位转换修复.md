# Duration 类型数据库存储修复

## 🔴 问题现象

在保存设备配置到数据库时，`model.Duration` 类型的 `Interval` 字段没有正确转换为毫秒，导致数据库中存储的值不正确。

**示例**：
```go
// Go 代码中设置
Interval: model.Duration(5 * time.Second)  // 5秒

// 直接存入数据库（错误）
device.Interval  // 底层是 int64(5000000000) 纳秒

// 数据库中期望的值
interval = 5000  // 毫秒
```

## 🔍 根本原因

### 1. 类型定义

```go
// internal/model/types.go
type Duration time.Duration  // 底层是 int64，单位是纳秒
```

### 2. 数据库 Schema

```sql
-- sql/schema.sql
CREATE TABLE IF NOT EXISTS devices (
    ...
    interval INTEGER NOT NULL DEFAULT 1000, -- 采集间隔(毫秒)
    ...
);
```

**关键点**：数据库中的 `interval` 字段单位是**毫秒**。

### 3. 转换关系

```
time.Duration 底层单位 = 纳秒 (nanosecond)
数据库 interval 单位   = 毫秒 (millisecond)

1 秒 = 1,000 毫秒 = 1,000,000,000 纳秒

所以：
5 * time.Second = 5,000,000,000 纳秒
                = 5,000 毫秒
```

### 4. 错误的插入方式

```go
// ❌ 错误：直接传入 Duration
_, err := tx.ExecContext(ctx, deviceQuery,
    device.ID, channel.ID, device.Name, device.Enable,
    device.Interval,  // ← 这是纳秒值 5000000000
    configJSON,
    ...
)

// 数据库中会存储：5000000000（应该是 5000）
```

## ✅ 解决方案

使用 `time.Duration().Milliseconds()` 方法将纳秒转换为毫秒：

```go
// ✅ 正确：转换为毫秒
_, err := tx.ExecContext(ctx, deviceQuery,
    device.ID, channel.ID, device.Name, device.Enable,
    int64(time.Duration(device.Interval).Milliseconds()), // ← 转换为毫秒
    configJSON,
    ...
)

// 数据库中存储：5000（正确）
```

## 📊 转换示例

| Go 代码 | Duration 值（纳秒） | 转换后（毫秒） | 数据库存储 |
|---------|-------------------|--------------|-----------|
| `1 * time.Second` | 1,000,000,000 | 1000 | 1000 |
| `5 * time.Second` | 5,000,000,000 | 5000 | 5000 |
| `5000 * time.Millisecond` | 5,000,000,000 | 5000 | 5000 |
| `100 * time.Millisecond` | 100,000,000 | 100 | 100 |

## 📝 修改位置

**文件**：`internal/sqlite/channel_service.go`

### 1. CreateChannel 方法（第 126 行）

```go
// ❌ 旧代码
deviceQuery := `INSERT INTO devices (...) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
_, err := tx.ExecContext(ctx, deviceQuery,
    device.ID, channel.ID, device.Name, device.Enable,
    device.Interval, configJSON,  // ← 错误
    ...
)

// ✅ 新代码
deviceQuery := `INSERT INTO devices (...) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
_, err := tx.ExecContext(ctx, deviceQuery,
    device.ID, channel.ID, device.Name, device.Enable,
    int64(time.Duration(device.Interval).Milliseconds()), configJSON,  // ← 正确
    ...
)
```

### 2. UpdateChannel 方法（第 193 行）

同样的修复应用到 `UpdateChannel` 方法。

## 🎯 相关 API

### time.Duration 常用转换方法

```go
d := 5 * time.Second  // Duration 类型

// 转换为不同单位
d.Nanoseconds()   // int64: 5000000000 (纳秒)
d.Microseconds()  // int64: 5000000 (微秒)
d.Milliseconds()  // int64: 5000 (毫秒) ← 我们需要的
d.Seconds()       // float64: 5.0 (秒)
d.Minutes()       // float64: 0.0833... (分钟)
d.Hours()         // float64: 0.00138... (小时)
```

### model.Duration 的序列化

```go
// JSON 序列化时会转换为字符串
d := model.Duration(5 * time.Second)
json.Marshal(d)  // "5s"

// 但从数据库读取时需要反向转换
var intervalMs int64  // 从数据库读取的毫秒值
device.Interval = model.Duration(time.Duration(intervalMs) * time.Millisecond)
```

## 🧪 测试验证

```bash
# 清理旧数据
go run ./cmd/test_nec100 -cleanup

# 生成测试数据
go run ./cmd/test_nec100 -channels=1 -devices=1 -points=5

# 验证数据库中的 interval 值
sqlite3 data/gateway.db <<EOF
SELECT id, name, interval FROM devices WHERE channel_id LIKE 'TEST_NEC%' LIMIT 1;
EOF
```

**预期输出**：
```
TEST_NEC-ch-001-dev-0001|TEST_NEC-逆变器-0-0|5000
```

**如果还是错误的**（未修复前）：
```
TEST_NEC-ch-001-dev-0001|TEST_NEC-逆变器-0-0|5000000000
```

## 📋 完整的数据流

### 写入流程

```
Go 代码: model.Duration(5 * time.Second)
    ↓
内存中: int64(5000000000) 纳秒
    ↓
转换: time.Duration(d).Milliseconds() → int64(5000)
    ↓
数据库: INTEGER 5000 (毫秒)
```

### 读取流程

```
数据库: INTEGER 5000 (毫秒)
    ↓
Go 代码: model.Duration(time.Duration(5000) * time.Millisecond)
    ↓
内存中: int64(5000000000) 纳秒
    ↓
使用: 5 * time.Second
```

## ⚠️ 注意事项

### 1. 其他 Duration 字段

检查项目中是否还有其他地方需要类似的转换：

```bash
# 查找所有直接使用 Duration 的地方
grep -r "device\.Interval" --include="*.go" | grep -v "Milliseconds()"
```

### 2. 查询时的转换

从数据库读取时也需要正确转换：

```go
// ✅ 正确：从毫秒转换为 Duration
var intervalMs int64
err := rows.Scan(&intervalMs)
device.Interval = model.Duration(time.Duration(intervalMs) * time.Millisecond)
```

### 3. 默认值一致性

确保代码中的默认值与数据库 schema 一致：

```sql
-- schema.sql
interval INTEGER NOT NULL DEFAULT 1000, -- 1秒
```

```go
// Go 代码
Interval: model.Duration(1 * time.Second),  // 1秒 = 1000毫秒 ✅
```

## 🔄 相关修复历史

这是 NEC100 数据持久化问题的第六次修复：

1. **第一次**：设备数据未持久化 → 重构为批量创建
2. **第二次**：清理超时 → 优化删除性能
3. **第三次**：Config 序列化 → JSON 编码
4. **第四次**：字段名不一致 → 修正为 `readwrite`
5. **第五次**：点位 ID 重复 → 使用全局序号
6. **第六次**（本次）：Duration 单位转换 → 纳秒转毫秒

---

**修复日期**：2026-05-22  
**错误类型**：数据类型单位不匹配  
**影响范围**：所有设备的 Interval 字段存储
