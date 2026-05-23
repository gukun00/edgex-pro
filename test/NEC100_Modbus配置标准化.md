# NEC100 Modbus 配置标准化

## 📋 修改内容

将 NEC100 测试数据生成中的 Modbus 设备配置从简化格式升级为标准完整格式。

### ❌ 旧配置（简化版）

```go
Config: map[string]any{
    "slave_id": 1,
    "address":  "127.0.0.1:502",
}
```

### ✅ 新配置（标准版）

```go
Config: map[string]any{
    "baudRate":           9600,
    "byte_order_4":       "ABCD",
    "connectionType":     "serial",
    "dataBits":           8,
    "enableSmartProbe":   true,
    "instruction_interval": 10,
    "max_retries":        3,
    "parity":             "E",
    "probeEnableMTU":     true,
    "probeMaxConsecutive": 20,
    "probeMaxDepth":      6,
    "probeTimeout":       3000,
    "retry_interval":     100,
    "start_address":      1,
    "stopBits":           1,
    "url":                "tcp://127.0.0.1:502",
}
```

## 🔧 配置参数说明

### 串口通信参数

| 参数 | 值 | 说明 |
|------|-----|------|
| `baudRate` | 9600 | 波特率 |
| `dataBits` | 8 | 数据位 |
| `stopBits` | 1 | 停止位 |
| `parity` | "E" | 校验位（Even 偶校验） |
| `connectionType` | "serial" | 连接类型（虽然是 TCP，但保留 serial 以兼容驱动） |

### 字节序与地址

| 参数 | 值 | 说明 |
|------|-----|------|
| `byte_order_4` | "ABCD" | 4字节数据的字节序（大端） |
| `start_address` | 1 | 起始地址 |
| `url` | "tcp://127.0.0.1:502" | Modbus TCP 服务器地址 |

### 性能优化参数

| 参数 | 值 | 说明 |
|------|-----|------|
| `instruction_interval` | 10ms | 指令间隔时间 |
| `max_retries` | 3 | 最大重试次数 |
| `retry_interval` | 100ms | 重试间隔 |

### 智能探测参数

| 参数 | 值 | 说明 |
|------|-----|------|
| `enableSmartProbe` | true | 启用智能探测 |
| `probeEnableMTU` | true | 启用 MTU 探测 |
| `probeMaxConsecutive` | 20 | 最大连续探测次数 |
| `probeMaxDepth` | 6 | 最大探测深度 |
| `probeTimeout` | 3000ms | 探测超时时间 |

## 🎯 优势

### 1. 与实际生产环境一致
- ✅ 使用完整的 Modbus 配置参数
- ✅ 包含智能探测、重试机制等高级功能
- ✅ 便于测试真实场景下的驱动行为

### 2. 性能调优
- ✅ `instruction_interval: 10ms` - 避免设备过载
- ✅ `max_retries: 3` - 快速失败策略
- ✅ `retry_interval: 100ms` - 合理的重试间隔

### 3. 智能探测
- ✅ 自动探测设备的寄存器范围
- ✅ MTU 探测优化批量读取
- ✅ 限制探测深度和次数，避免过度扫描

## 📊 对比分析

| 特性 | 旧配置 | 新配置 |
|------|--------|--------|
| 参数量 | 2 个 | 16 个 |
| 智能探测 | ❌ 不支持 | ✅ 支持 |
| 重试机制 | ❌ 无 | ✅ 3次重试 |
| 性能调优 | ❌ 无 | ✅ 指令间隔 10ms |
| 字节序配置 | ❌ 默认 | ✅ ABCD 大端 |
| 真实性 | ⚠️ 简化版 | ✅ 生产级 |

## 🧪 测试验证

```bash
# 清理旧数据
go run ./cmd/test_nec100 -cleanup

# 生成测试数据（使用新的标准配置）
go run ./cmd/test_nec100 -channels=2 -devices=3 -points=10

# 验证数据库中的配置
sqlite3 data/gateway.db <<EOF
SELECT id, config FROM devices WHERE channel_id LIKE 'TEST_NEC%' LIMIT 1;
EOF
```

**预期输出**（JSON 格式）：
```json
{
  "baudRate": 9600,
  "byte_order_4": "ABCD",
  "connectionType": "serial",
  "dataBits": 8,
  "enableSmartProbe": true,
  "instruction_interval": 10,
  "max_retries": 3,
  "parity": "E",
  "probeEnableMTU": true,
  "probeMaxConsecutive": 20,
  "probeMaxDepth": 6,
  "probeTimeout": 3000,
  "retry_interval": 100,
  "start_address": 1,
  "stopBits": 1,
  "url": "tcp://127.0.0.1:502"
}
```

## 📝 相关配置参考

根据项目记忆中的 **Modbus 性能调优参数配置**：

```yaml
batch_size: 40              # 减小批次提高稳定性
instruction_interval: 10ms  # 增加间隔避免设备过载
timeout: 5s                 # 根据网络质量调整
retry_count: 2              # 减少重试次数快速失败
```

当前配置与之对比：
- ✅ `instruction_interval: 10ms` - 符合最佳实践
- ⚠️ `max_retries: 3` - 略高于推荐的 2 次（可根据实际情况调整）
- ℹ️ 未设置 `batch_size` 和 `timeout`（使用驱动默认值）

## 🔄 后续优化建议

如果需要进一步优化，可以考虑：

1. **添加 batch_size 配置**
   ```go
   "batch_size": 40,
   ```

2. **添加 timeout 配置**
   ```go
   "timeout": 5000,  // 5秒
   ```

3. **调整 retry_count**
   ```go
   "max_retries": 2,  // 从 3 改为 2，快速失败
   ```

---

**修改日期**：2026-05-22  
**修改类型**：配置标准化  
**影响范围**：所有 NEC100 测试生成的 Modbus 设备
