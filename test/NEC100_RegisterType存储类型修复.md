# RegisterType 数据库存储类型修复

## 🔴 问题现象

```
unsupported regType for ReadRegisters: custom
```

**根本原因**：数据库中 `register_type` 字段存储的是数字 `0`，而不是字符串 `"Holding Registers"`，导致 Modbus 驱动无法正确识别寄存器类型。

## 🔍 问题分析

### 1. 数据库 Schema

```sql
-- sql/schema.sql
CREATE TABLE IF NOT EXISTS points (
    ...
    register_type TEXT,               -- ← TEXT 类型，期望存储字符串
    ...
);
```

### 2. Go 枚举定义

```go
// internal/model/types.go
type RegisterType int

const (
    RegHolding       RegisterType = iota // 0
    RegCoil                              // 1
    RegDiscreteInput                     // 2
    RegInput                             // 3
    RegCustom                            // 4
)

// String() 方法
func (r RegisterType) String() string {
    switch r {
    case RegHolding:
        return "Holding Registers"
    case RegCoil:
        return "Coils (outputs)"
    // ...
    }
}
```

### 3. 错误的插入方式

```go
// ❌ 错误：直接传入 RegisterType（整数）
_, err := tx.ExecContext(ctx, pointQuery,
    ...,
    point.RegisterType,  // ← 传入 int(0)
    ...
)

// 数据库中存储：0（数字）
// Modbus 驱动读取时：无法识别 0，误判为 RegCustom
```

### 4. 正确的插入方式

```go
// ✅ 正确：调用 String() 方法转换为字符串
_, err := tx.ExecContext(ctx, pointQuery,
    ...,
    point.RegisterType.String(),  // ← 传入 "Holding Registers"
    ...
)

// 数据库中存储："Holding Registers"（字符串）
// Modbus 驱动读取时：正确识别为 RegHolding
```

## ✅ 解决方案

在插入点位时，将 `RegisterType` 转换为字符串：

```go
point.RegisterType.String()  // 返回 "Holding Registers"
```

## 📊 转换对照表

| RegisterType 枚举值 | .String() 返回值 | 数据库存储 | Modbus 功能码 |
|-------------------|-----------------|-----------|--------------|
| `RegHolding` (0) | `"Holding Registers"` | Holding Registers | 03 |
| `RegCoil` (1) | `"Coils (outputs)"` | Coils (outputs) | 01 |
| `RegDiscreteInput` (2) | `"Discrete Inputs"` | Discrete Inputs | 02 |
| `RegInput` (3) | `"Input Registers"` | Input Registers | 04 |
| `RegCustom` (4) | `"Custom"` | Custom | - |

## 📝 修改位置

**文件**：[internal/sqlite/channel_service.go](file://C:/Users/77414/GolandProjects/edgex/internal/sqlite/channel_service.go)

### 1. CreateChannel 方法（第 153 行）

```go
// ❌ 旧代码
point.FunctionCode, point.RegisterType,

// ✅ 新代码
point.FunctionCode, point.RegisterType.String(), // 转换为字符串
```

### 2. UpdateChannel 方法（第 230 行）

同样的修复。

## 🧪 验证方法

```bash
# 1. 清理旧数据
go run ./cmd/test_nec100 -cleanup

# 2. 重新生成测试数据
go run ./cmd/test_nec100 -channels=1 -devices=1 -points=5

# 3. 检查数据库中的 register_type 值
# （需要使用 SQLite 客户端或编写 Go 程序查询）
```

**预期结果**：

数据库中应该存储：
```
id                                    | register_type
--------------------------------------|-------------------
TEST_NEC-ch-001-dev-0001_pv_u_00     | Holding Registers
TEST_NEC-ch-001-dev-0001_pv_i_01     | Holding Registers
TEST_NEC-ch-001-dev-0001_ac_p_02     | Holding Registers
```

**之前的错误结果**：
```
id                                    | register_type
--------------------------------------|-------------------
TEST_NEC-ch-001-dev-0001_pv_u_00     | 0  ← 数字，无法识别
TEST_NEC-ch-001-dev-0001_pv_i_01     | 0
TEST_NEC-ch-001-dev-0001_ac_p_02     | 0
```

## 🎯 为什么需要 String() 方法？

### 1. 类型安全

```go
// RegisterType 是自定义类型，有明确的语义
type RegisterType int

// 提供 String() 方法，方便调试和存储
func (r RegisterType) String() string {
    switch r {
    case RegHolding:
        return "Holding Registers"
    // ...
    }
}
```

### 2. 数据库兼容性

- **SQLite TEXT 字段**：期望字符串
- **Go enum**：底层是整数
- **桥梁**：`.String()` 方法

### 3. 可读性

```
数据库中：
- "Holding Registers" → 人类可读 ✅
- 0                  → 需要查文档才知道含义 ❌
```

## 💡 最佳实践

### 1. 所有枚举类型都应提供 String() 方法

```go
type MyEnum int

const (
    ValueA MyEnum = iota
    ValueB
)

func (e MyEnum) String() string {
    switch e {
    case ValueA:
        return "ValueA"
    case ValueB:
        return "ValueB"
    default:
        return "Unknown"
    }
}
```

### 2. 存入数据库前转换为字符串

```go
// ✅ 推荐
db.Exec("INSERT INTO table (enum_field) VALUES (?)", myEnum.String())

// ❌ 不推荐
db.Exec("INSERT INTO table (enum_field) VALUES (?)", myEnum)
```

### 3. 从数据库读取时反向转换

```go
// 从数据库读取字符串
var regTypeStr string
rows.Scan(&regTypeStr)

// 转换为枚举
registerType := model.ParseRegisterType(regTypeStr)
```

## 🔄 相关修复历史

这是 NEC100 数据持久化问题的第八次修复：

1. **第一次**：设备数据未持久化 → 重构为批量创建
2. **第二次**：清理超时 → 优化删除性能
3. **第三次**：Config 序列化 → JSON 编码
4. **第四次**：字段名不一致 → 修正为 `readwrite`
5. **第五次**：点位 ID 重复 → 使用全局序号
6. **第六次**：Duration 单位转换 → 纳秒转毫秒
7. **第七次**：RegisterType 缺失 → 显式设置为 RegHolding
8. **第八次**（本次）：RegisterType 存储类型 → 整数转字符串

---

**修复日期**：2026-05-22  
**错误类型**：数据类型不匹配（整数 vs 字符串）  
**影响范围**：所有点位的 register_type 字段存储
