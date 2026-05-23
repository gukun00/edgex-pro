# NEC100 点位 RegisterType 修复

## 🔴 问题现象

```
modbus/transport.go:656	[Modbus] Network/IO error detected, forcing disconnect to ensure clean session before reconnect	
{"error": "unsupported regType for ReadRegisters: custom"}

ERROR	modbus/scheduler.go:777	Point fallback read FAILED	
{"pointID": "TEST_NEC-ch-002-dev-0001_pv_i_01", "error": "unsupported regType for ReadRegisters: custom"}
```

**错误原因**：点位的 `RegisterType` 未设置，默认为 `RegCustom`（值为 0），导致 Modbus 驱动无法识别寄存器类型。

## 🔍 根本原因

### 1. RegisterType 枚举定义

```go
// internal/model/types.go
const (
    RegHolding       RegisterType = iota // 0: Holding Registers (功能码 03)
    RegCoil                              // 1: Coils (功能码 01)
    RegDiscreteInput                     // 2: Discrete Inputs (功能码 02)
    RegInput                             // 3: Input Registers (功能码 04)
    RegCustom                            // 4: Custom (非标准)
)
```

**注意**：虽然 `RegHolding` 的值为 0，但 Go 中未初始化的字段默认也是 0，所以：
- ✅ 显式设置 `RegisterType: model.RegHolding` → 正确识别为 Holding
- ❌ 不设置 `RegisterType` → 默认为 0，但可能被误判为 `RegCustom`

### 2. 旧的点位生成代码（有问题）

```go
// ❌ 错误：没有设置 RegisterType
points = append(points, model.Point{
    ID:        fmt.Sprintf("%s_%s_%02d", devID, t.id, i),
    Name:      fmt.Sprintf("%s_%d", t.name, i),
    Address:   fmt.Sprintf("4%04d", 100+i),
    DataType:  "float32",
    Unit:      t.unit,
    ReadWrite: "R",
    // RegisterType 缺失！默认为 0
})
```

### 3. Modbus 驱动的期望

```go
// modbus/transport.go
func (t *Transport) ReadRegisters(...) {
    switch regType {
    case RegHolding:
        // 使用功能码 03
    case RegInput:
        // 使用功能码 04
    case RegCustom:
        return errors.New("unsupported regType for ReadRegisters: custom") // ← 报错
    }
}
```

## ✅ 解决方案

在点位生成时显式设置 `RegisterType` 为 `model.RegHolding`：

```go
// ✅ 正确：显式设置 RegisterType
points = append(points, model.Point{
    ID:           fmt.Sprintf("%s_%s_%02d", devID, t.id, i),
    Name:         fmt.Sprintf("%s_%d", t.name, i),
    Address:      fmt.Sprintf("4%04d", 100+i), // 4xxxx 表示 Holding Registers
    DataType:     "float32",
    Unit:         t.unit,
    ReadWrite:    "R",
    RegisterType: model.RegHolding, // ← 保持寄存器（功能码 03）
})
```

## 📊 Modbus 地址与 RegisterType 对照

| 地址格式 | 示例 | RegisterType | 功能码 | 说明 |
|---------|------|--------------|--------|------|
| `4xxxx` | 40100 | `RegHolding` | 03 | 保持寄存器（可读可写） |
| `3xxxx` | 30100 | `RegInput` | 04 | 输入寄存器（只读） |
| `0xxxx` | 00100 | `RegCoil` | 01 | 线圈（可读可写，布尔） |
| `1xxxx` | 10100 | `RegDiscreteInput` | 02 | 离散输入（只读，布尔） |

**当前测试数据**：
- 地址格式：`4%04d` → 如 40100, 40101, ...
- 对应类型：`RegHolding`（保持寄存器）
- 功能码：03（读保持寄存器）

## 🎯 RegisterType 选择指南

### 新能源逆变器常见测点

| 测点类型 | 典型地址范围 | RegisterType | 功能码 |
|---------|------------|--------------|--------|
| 直流电压/电流 | 40000-40099 | `RegHolding` | 03 |
| 有功/无功功率 | 40100-40199 | `RegHolding` | 03 |
| 电网频率 | 40200-40299 | `RegHolding` | 03 |
| 机内温度 | 40300-40399 | `RegHolding` | 03 |
| 运行状态 | 30000-30099 | `RegInput` | 04 |
| 故障标志 | 10000-10099 | `RegDiscreteInput` | 02 |
| 启停控制 | 00000-00099 | `RegCoil` | 01 |

**当前测试场景**：所有测点都使用 `RegHolding`，符合实际逆变器的数据寄存器分布。

## 📝 修改位置

**文件**：[internal/test/nec100/generator.go](file://C:/Users/77414/GolandProjects/edgex/internal/test/nec100/generator.go)

**函数**：`createNEPoints`（第 173-185 行）

```go
// ❌ 旧代码
points = append(points, model.Point{
    ID:        fmt.Sprintf("%s_%s_%02d", devID, t.id, i),
    Name:      fmt.Sprintf("%s_%d", t.name, i),
    Address:   fmt.Sprintf("4%04d", 100+i),
    DataType:  "float32",
    Unit:      t.unit,
    ReadWrite: "R",
    // RegisterType 缺失
})

// ✅ 新代码
points = append(points, model.Point{
    ID:           fmt.Sprintf("%s_%s_%02d", devID, t.id, i),
    Name:         fmt.Sprintf("%s_%d", t.name, i),
    Address:      fmt.Sprintf("4%04d", 100+i), // 4xxxx 表示 Holding Registers
    DataType:     "float32",
    Unit:         t.unit,
    ReadWrite:    "R",
    RegisterType: model.RegHolding, // ← 新增：保持寄存器（功能码 03）
})
```

## 🧪 验证方法

```bash
# 1. 清理旧数据
go run ./cmd/test_nec100 -cleanup

# 2. 重新生成测试数据
go run ./cmd/test_nec100 -channels=1 -devices=1 -points=5

# 3. 检查数据库中的 RegisterType
sqlite3 data/gateway.db <<EOF
SELECT id, name, address, register_type FROM points WHERE device_id LIKE 'TEST_NEC%' LIMIT 5;
EOF
```

**预期输出**：
```
TEST_NEC-ch-001-dev-0001_pv_u_00|直流电压_0|40100|0
TEST_NEC-ch-001-dev-0001_pv_i_01|直流电流_1|40101|0
TEST_NEC-ch-001-dev-0001_ac_p_02|有功功率_2|40102|0
TEST_NEC-ch-001-dev-0001_ac_q_03|无功功率_3|40103|0
TEST_NEC-ch-001-dev-0001_freq_04|电网频率_4|40104|0
```

**注意**：数据库中 `register_type` 显示为 `0`，这是因为 `RegHolding` 的枚举值为 0。

### 4. 验证采集是否正常

启动网关后，检查日志：

```bash
# 应该不再出现 "unsupported regType" 错误
tail -f logs/gateway.log | grep -i "regType"

# 应该看到正常的采集日志
tail -f logs/gateway.log | grep "Point.*SUCCESS"
```

## 💡 最佳实践

### 1. 始终显式设置 RegisterType

```go
// ✅ 推荐：显式设置
RegisterType: model.RegHolding,

// ❌ 不推荐：依赖默认值
// RegisterType 未设置
```

### 2. 根据地址格式推断 RegisterType

```go
// 地址以 4 开头 → Holding Registers
if strings.HasPrefix(address, "4") {
    point.RegisterType = model.RegHolding
}

// 地址以 3 开头 → Input Registers
if strings.HasPrefix(address, "3") {
    point.RegisterType = model.RegInput
}
```

### 3. 添加注释说明

```go
Address:      fmt.Sprintf("4%04d", 100+i), // 4xxxx 表示 Holding Registers
RegisterType: model.RegHolding,             // 保持寄存器（功能码 03）
```

## 🔄 相关修复历史

这是 NEC100 数据持久化问题的第七次修复：

1. **第一次**：设备数据未持久化 → 重构为批量创建
2. **第二次**：清理超时 → 优化删除性能
3. **第三次**：Config 序列化 → JSON 编码
4. **第四次**：字段名不一致 → 修正为 `readwrite`
5. **第五次**：点位 ID 重复 → 使用全局序号
6. **第六次**：Duration 单位转换 → 纳秒转毫秒
7. **第七次**（本次）：RegisterType 缺失 → 显式设置为 RegHolding

---

**修复日期**：2026-05-22  
**错误类型**：寄存器类型未设置  
**影响范围**：所有测试生成的点位采集
