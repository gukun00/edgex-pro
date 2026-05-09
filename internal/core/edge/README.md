# Edge Computing Engine

边缘计算引擎包，提供高性能的规则评估和执行能力。

## 📋 功能特性

- ⚡ **高性能规则引擎**: 10个工作线程的并发处理
- 🎯 **表达式求值**: 基于 expr-lang 的灵活条件评估
- 🔧 **多种动作类型**: MQTT发布、设备控制、日志记录
- 📊 **状态管理**: 运行时状态跟踪和持久化
- 🪟 **窗口计算**: 滑动窗口聚合（SUM/AVG/MAX/MIN/COUNT/RATE）
- 📈 **指标监控**: 实时性能指标和共享源分析
- 💾 **数据持久化**: bblot分钟级快照存储

## 🏗️ 架构

```
┌─────────────────────────────────────┐
│         Edge Engine                 │
├─────────────────────────────────────┤
│  Worker Pool (10 threads)           │
│  ┌──────────┬──────────┬──────────┐ │
│  │ Worker 1 │ Worker 2 │  ...     │ │
│  └──────────┴──────────┴──────────┘ │
├─────────────────────────────────────┤
│  Rule Index (O(1) lookup)           │
│  Value Cache                        │
│  Window Manager                     │
├─────────────────────────────────────┤
│  Expression Evaluator               │
│  Action Executor                    │
│  State Manager                      │
└─────────────────────────────────────┘
         ↓              ↓
    Pipeline       Storage
```

## 🚀 快速开始

### 创建引擎

```go
import "edge-gateway/internal/core/edge"

// 创建引擎实例
engine := edge.NewEngine(pipeline, store, saveFunc)

// 配置依赖
engine.SetNorthboundManager(nbm)
engine.SetChannelManager(cm)

// 加载规则
engine.LoadRules(rules)

// 启动引擎
engine.Start()
defer engine.Stop()
```

### 规则示例

```yaml
- id: temp_alarm
  name: 温度告警
  type: threshold
  enable: true
  sources:
    - alias: t1
      channel_id: ch1
      device_id: dev1
      point_id: temperature
  condition: "t1 > 80"
  actions:
    - type: mqtt
      config:
        topic: "alarm/temperature"
        message: "Temperature too high: {{t1}}"
```

## 📦 包结构

```
edge/
├── engine.go           # 核心引擎和生命周期管理
├── rule_loader.go      # 规则加载和索引
├── evaluator.go        # 表达式求值
├── action_executor.go  # 动作执行器
├── state_manager.go    # 状态管理和持久化
├── window_manager.go   # 窗口数据管理
├── metrics.go          # 指标收集
└── MIGRATION_GUIDE.md  # 迁移指南
```

## 🔑 核心概念

### 规则类型

- **threshold**: 阈值告警
- **state**: 状态机（需要持续满足条件）
- **calculation**: 计算规则（输出新值）
- **window**: 窗口聚合

### 触发模式

- **always**: 每次条件满足都执行
- **on_change**: 仅在状态变化时执行

### 动作类型

- **mqtt**: 发布到MQTT主题
- **device_control**: 控制设备点位
- **log**: 记录日志
- **http**: HTTP回调

## 📊 性能指标

```go
metrics := engine.GetMetrics()
fmt.Printf("Worker Pool: %d/%d\n", metrics.WorkerPoolUsage, metrics.WorkerPoolSize)
fmt.Printf("Rules Triggered: %d\n", metrics.RulesTriggered)
fmt.Printf("Rules Executed: %d\n", metrics.RulesExecuted)
fmt.Printf("Rules Dropped: %d\n", metrics.RulesDropped)
```

## 🔍 查询日志

```go
// 查询特定时间范围的规则执行日志
logs, err := engine.QueryLogs(startTime, endTime, ruleID)
if err != nil {
    log.Fatal(err)
}

for _, log := range logs {
    fmt.Printf("[%s] %s: %s\n", log.Minute, log.RuleName, log.Status)
}
```

## 🧪 测试

```bash
# 运行所有测试
go test ./internal/core/edge/... -v

# 运行基准测试
go test ./internal/core/edge/... -bench=. -benchmem

# 运行特定测试
go test ./internal/core/edge/... -run TestEngine_LoadRules -v
```

## 📝 注意事项

1. **线程安全**: 所有公开方法都是线程安全的
2. **资源清理**: 务必调用 `Stop()` 释放资源
3. **错误处理**: 动作执行失败不会中断规则评估
4. **性能优化**: 使用规则索引实现 O(1) 查找

## 🔗 相关文档

- [MIGRATION_GUIDE.md](./MIGRATION_GUIDE.md) - 从 managers 包迁移指南
- [Pipeline Documentation](../pipeline/) - 数据管道文档
- [Shadow Documentation](../shadow/) - 影子设备文档

## 📄 License

Same as the main project.
