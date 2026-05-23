# NEC100 设备配置序列化修复

## 🔴 问题现象

```
>>> 步骤 2: 构建测试环境 <<<
开始生成新能源测试环境: 2 通道 x 5 设备 x 10 测点
2026/05/22 13:17:18 生成失败: 创建通道 TEST_NEC-ch-001 失败: failed to persist channel: 事务执行失败: 插入设备失败: sql: converting argument $6 type: unsupported type map[string]interface {}, a map
exit status 1
```

## 🔍 根本原因

SQLite 无法直接存储 Go 的 `map[string]interface{}` 类型。在插入设备记录时，`device.Config` 字段是 map 类型，需要序列化为 JSON 字符串才能存储到数据库的 TEXT 字段中。

**错误代码**：
```go
// ❌ 错误：直接传递 map 类型
_, err := tx.ExecContext(ctx, deviceQuery,
    device.ID, channel.ID, device.Name, device.Enable,
    device.Interval, device.Config,  // ← map[string]any 类型，SQLite 不支持
    ...
)
```

## ✅ 解决方案

在插入设备之前，将 `device.Config` 序列化为 JSON 字符串。

**修复代码**：
```go
// ✅ 正确：先序列化为 JSON
var configJSON string
if device.Config != nil {
    configBytes, err := json.Marshal(device.Config)
    if err != nil {
        return fmt.Errorf("序列化设备配置失败: %w", err)
    }
    configJSON = string(configBytes)
}

_, err := tx.ExecContext(ctx, deviceQuery,
    device.ID, channel.ID, device.Name, device.Enable,
    device.Interval, configJSON,  // ← JSON 字符串，SQLite 支持
    ...
)
```

## 📊 修改位置

**文件**：`internal/sqlite/channel_service.go`

### 1. 添加导入

```go
import (
    "encoding/json"  // ← 新增
    // ...
)
```

### 2. 修复 CreateChannel（第 111-131 行）

```go
// 插入设备记录
for _, device := range channel.Devices {
    // 序列化设备配置为 JSON
    var configJSON string
    if device.Config != nil {
        configBytes, err := json.Marshal(device.Config)
        if err != nil {
            return fmt.Errorf("序列化设备配置失败: %w", err)
        }
        configJSON = string(configBytes)
    }

    deviceQuery := `INSERT INTO devices (...) VALUES (?, ?, ...)`
    _, err := tx.ExecContext(ctx, deviceQuery,
        device.ID, channel.ID, device.Name, device.Enable,
        device.Interval, configJSON,  // ← 使用 JSON 字符串
        ...
    )
    // ...
}
```

### 3. 修复 UpdateChannel（第 177-199 行）

同样的修复应用到 `UpdateChannel` 方法。

## 🎯 技术要点

### SQLite 数据类型映射

| Go 类型 | SQLite 类型 | 说明 |
|---------|------------|------|
| `int`, `int64` | INTEGER | 整数 |
| `float64` | REAL | 浮点数 |
| `string` | TEXT | 文本 |
| `[]byte` | BLOB | 二进制 |
| `time.Time` | TEXT | 格式化字符串 |
| `map[string]any` | ❌ 不支持 | **需要序列化为 JSON** |
| `struct` | ❌ 不支持 | **需要序列化为 JSON** |

### 最佳实践

1. **复杂类型序列化**
   - ✅ 使用 `json.Marshal()` 序列化为 JSON 字符串
   - ✅ 存储到 TEXT 字段
   - ✅ 读取时使用 `json.Unmarshal()` 反序列化

2. **空值处理**
   ```go
   var configJSON string
   if device.Config != nil {
       configBytes, err := json.Marshal(device.Config)
       if err != nil {
           return err
       }
       configJSON = string(configBytes)
   }
   // configJSON 为空字符串表示 NULL
   ```

3. **错误处理**
   - 序列化失败应该返回明确的错误信息
   - 包含上下文信息（如 "序列化设备配置失败"）

## 🧪 测试验证

```bash
# 清理旧数据
go run ./cmd/test_nec100 -cleanup

# 生成测试数据
go run ./cmd/test_nec100 -channels=2 -devices=3 -points=5

# 预期输出：
# >>> 步骤 2: 构建测试环境 <<<
# 开始生成新能源测试环境: 2 通道 x 3 设备 x 5 测点
# 生成完成: 2 通道, 6 设备, 30 测点
# 环境构建完成，耗时: X.XX 秒
```

## 📝 相关修复历史

本次修复是 NEC100 数据持久化问题的第三次修复：

1. **第一次修复**：设备数据未持久化 → 重构为批量创建
2. **第二次修复**：清理超时 → 优化删除性能
3. **第三次修复**（本次）：Config 序列化 → JSON 编码

所有修复都集中在 `internal/sqlite/channel_service.go` 文件中。

---

**修复日期**：2026-05-22  
**错误类型**：SQL 类型转换错误  
**影响范围**：所有涉及设备配置的数据库操作
