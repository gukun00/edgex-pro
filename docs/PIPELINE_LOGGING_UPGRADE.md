# Pipeline 日志分级改造

## 📋 改造内容

将 `internal/core/pipeline/pipeline.go` 中的所有 `fmt.Printf` 替换为分级的 zap 日志方法。

### 🔧 修改详情

#### 1. 导入变更

```go
// ❌ 旧代码
import (
    "fmt"
    "sync"
)

// ✅ 新代码
import (
    "sync"
    "go.uber.org/zap"
)
```

#### 2. 日志调用替换

| 位置 | 旧代码（fmt.Printf） | 新代码（zap） | 日志级别 |
|------|---------------------|--------------|---------|
| L132 | `[ShadowIngress] Failed to ingest value: %v` | `zap.L().Warn(...)` | ⚠️ WARN |
| L134 | `[ShadowIngress] ✅ Ingested value...` | `zap.L().Debug(...)` | 🔵 DEBUG |
| L137 | `[Pipeline] ✅ Processed value...` | `zap.L().Debug(...)` | 🔵 DEBUG |
| L145 | `[Storage] Failed to save value: %v` | `zap.L().Error(...)` | 🔴 ERROR |
| L147 | `[Storage] ✅ Saved value...` | `zap.L().Debug(...)` | 🔵 DEBUG |
| L150 | `[Pipeline] ✅ Processed value...` | `zap.L().Debug(...)` | 🔵 DEBUG |

### 🎯 日志分级策略

#### ERROR（错误）- 必须关注
```go
zap.L().Error("Failed to save value to storage", 
    zap.String("pointID", val.PointID), 
    zap.Error(err))
```
**使用场景**：存储失败，可能影响数据持久化

#### WARN（警告）- 需要关注
```go
zap.L().Warn("Failed to ingest value into shadow", 
    zap.String("pointID", val.PointID), 
    zap.Error(err))
```
**使用场景**：影子设备写入失败，但不影响主流程

#### DEBUG（调试）- 详细信息
```go
zap.L().Debug("Ingested value into shadow device", 
    zap.String("pointID", val.PointID))
```
**使用场景**：正常处理流程，用于调试和监控

### 📊 日志输出示例

#### ERROR 级别
```json
{
  "level": "ERROR",
  "ts": "2026-05-22T15:30:00.123+0800",
  "caller": "pipeline/pipeline.go:145",
  "msg": "Failed to save value to storage",
  "pointID": "TEST_NEC-ch-001-dev-0001_pv_u_00",
  "error": "database is locked"
}
```

#### WARN 级别
```json
{
  "level": "WARN",
  "ts": "2026-05-22T15:30:00.456+0800",
  "caller": "pipeline/pipeline.go:132",
  "msg": "Failed to ingest value into shadow",
  "pointID": "TEST_NEC-ch-001-dev-0001_pv_i_01",
  "error": "buffer full"
}
```

#### DEBUG 级别
```json
{
  "level": "DEBUG",
  "ts": "2026-05-22T15:30:00.789+0800",
  "caller": "pipeline/pipeline.go:134",
  "msg": "Ingested value into shadow device",
  "pointID": "TEST_NEC-ch-001-dev-0001_ac_p_02"
}
```

### 🎨 优势对比

| 特性 | fmt.Printf | zap 日志 |
|------|-----------|---------|
| **日志分级** | ❌ 无 | ✅ ERROR/WARN/INFO/DEBUG |
| **结构化输出** | ❌ 纯文本 | ✅ JSON 格式 |
| **字段化** | ❌ 字符串拼接 | ✅ 键值对 |
| **性能** | ⚠️ 一般 | ✅ 高性能 |
| **可过滤** | ❌ 不支持 | ✅ 按级别过滤 |
| **WebSocket 推送** | ❌ 不支持 | ✅ 自动推送 |
| **调用者信息** | ❌ 需手动添加 | ✅ 自动记录 |

### 🔍 日志控制

通过配置文件控制日志级别（`conf/server.yaml`）：

```yaml
server:
  log_level: "debug"  # debug, info, warn, error
```

**不同级别的效果**：

- **debug**：显示所有日志（包括 DEBUG、INFO、WARN、ERROR）
- **info**：显示 INFO、WARN、ERROR
- **warn**：只显示 WARN、ERROR
- **error**：只显示 ERROR

### 📝 最佳实践

#### 1. 错误日志包含完整上下文

```go
// ✅ 推荐：包含关键信息
zap.L().Error("Failed to save value", 
    zap.String("pointID", val.PointID),
    zap.String("deviceID", val.DeviceID),
    zap.String("channelID", val.ChannelID),
    zap.Error(err))

// ❌ 不推荐：缺少上下文
zap.L().Error("Save failed", zap.Error(err))
```

#### 2. 成功操作用 DEBUG 级别

```go
// ✅ 推荐：DEBUG 级别，生产环境可关闭
zap.L().Debug("Value saved successfully", 
    zap.String("pointID", val.PointID))

// ❌ 不推荐：INFO 级别会产生大量日志
zap.L().Info("Value saved")
```

#### 3. 非关键错误用 WARN 级别

```go
// ✅ 推荐：影子设备失败不影响主流程
zap.L().Warn("Shadow ingest failed", zap.Error(err))

// ❌ 不推荐：ERROR 级别会误报严重性
zap.L().Error("Shadow ingest failed", zap.Error(err))
```

### 🧪 验证方法

```bash
# 1. 重新编译并运行
go run ./cmd/main.go -conf ./conf/

# 2. 观察日志输出
tail -f logs/gateway.log | grep -i "pipeline"

# 3. 调整日志级别测试
# 修改 conf/server.yaml
server:
  log_level: "error"  # 只显示 ERROR
  
# 重启后应该只看到存储失败的错误日志
```

### 📈 监控建议

基于日志级别的告警策略：

| 级别 | 告警策略 | 响应时间 |
|------|---------|---------|
| ERROR | 立即告警 | < 5分钟 |
| WARN | 每小时汇总 | < 1小时 |
| DEBUG | 不告警 | - |

### 🔄 相关改造

这是项目日志规范化的第一步，后续可以改造其他模块：

- [ ] `internal/driver/modbus/*.go`
- [ ] `internal/core/managers/*.go`
- [ ] `internal/northbound/*.go`
- [ ] `internal/storage/*.go`

---

**改造日期**：2026-05-22  
**改造范围**：Pipeline 数据处理模块  
**影响文件**：`internal/core/pipeline/pipeline.go`
