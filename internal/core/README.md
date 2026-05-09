# Core 模块架构文档

> **工业边缘网关核心业务逻辑层**  
> 最后更新: 2026-05-09

---

## 📋 目录

- [概述](#概述)
- [包结构](#包结构)
- [详细组件说明](#详细组件说明)
  - [edge - 边缘计算引擎](#edge---边缘计算引擎)
  - [managers - 管理器层](#managers---管理器层)
  - [pipeline - 数据管道](#pipeline---数据管道)
  - [scheduler - 调度器层](#scheduler---调度器层)
  - [shadow - 影子设备](#shadow---影子设备)
  - [registry - 注册表](#registry---注册表)
  - [conf - 配置管理](#conf---配置管理)
- [依赖关系图](#依赖关系图)
- [开发指南](#开发指南)

---

## 概述

`internal/core` 是边缘网关系统的核心业务逻辑层，负责：

- 📡 **南向采集**: Modbus、BACnet、OPC-UA、IEC 104 等协议的设备数据采集
- ⚙️ **边缘计算**: 规则引擎、表达式求值、动作执行
- 🔄 **数据处理**: 数据管道、影子设备、状态管理
- 📤 **北向上报**: MQTT、HTTP、Sparkplug B、TDengine 等数据上报
- ⚡ **性能优化**: RTT、MTU、Gap 动态优化

### 设计原则

1. **模块化**: 每个子包职责单一，高内聚低耦合
2. **接口驱动**: 通过接口解耦，便于测试和扩展
3. **并发安全**: 所有公开方法线程安全
4. **可观测性**: 内置指标收集和日志记录

---

## 包结构

```
internal/core/
├── edge/           # 边缘计算引擎（规则评估与执行）
├── managers/       # 管理器层（通道、设备、北向通信）
├── pipeline/       # 数据管道（采集→处理→上报）
├── scheduler/      # 调度器层（任务调度与优化）
├── shadow/         # 影子设备（虚拟设备镜像）
├── registry/       # 协议注册表
└── conf/           # 配置管理
```

---

## 详细组件说明

### edge - 边缘计算引擎

**职责**: 提供高性能的规则评估和执行能力

#### 核心类

| 类名 | 文件 | 职责 |
|------|------|------|
| `Engine` | [engine.go](edge/engine.go) | 核心引擎，管理规则生命周期、Worker Pool、数据流监听 |
| `NorthboundManager` | [engine.go](edge/engine.go) | 接口：北向通信（MQTT/HTTP 发布） |
| `ChannelManager` | [engine.go](edge/engine.go) | 接口：通道管理（设备读写） |
| `DeviceIO` | [engine.go](edge/engine.go) | 接口：设备 IO 操作 |

#### 功能模块

| 模块 | 文件 | 功能 |
|------|------|------|
| **规则加载** | [rule_loader.go](edge/rule_loader.go) | 规则 CRUD、索引构建、共享源分析 |
| **表达式求值** | [evaluator.go](edge/evaluator.go) | 阈值判断、计算规则、位运算、表达式预处理 |
| **动作执行** | [action_executor.go](edge/action_executor.go) | MQTT 发布、设备控制、日志记录、HTTP 回调、数据库存储 |
| **状态管理** | [state_manager.go](edge/state_manager.go) | 运行时状态跟踪、bblot 分钟级快照、持久化 |
| **窗口管理** | [window_manager.go](edge/window_manager.go) | 滑动窗口聚合（SUM/AVG/MAX/MIN/COUNT/RATE） |
| **指标监控** | [metrics.go](edge/metrics.go) | 性能指标收集、共享源查询、日志查询 |

#### 关键特性

- ⚡ **高性能**: 10 个 Worker 线程并发处理规则
- 🎯 **O(1) 查找**: 基于规则索引的快速匹配
- 📊 **状态机**: 支持 NORMAL → WARNING → ALARM 状态转换
- 💾 **持久化**: bblot 存储分钟级快照，支持历史查询
- 🔧 **灵活表达式**: 基于 expr-lang 的条件评估

#### 使用示例

```go
import "edge-gateway/internal/core/edge"

// 创建引擎
engine := edge.NewEngine(pipeline, store, saveFunc)

// 配置依赖
engine.SetNorthboundManager(nbm)
engine.SetChannelManager(cm)

// 加载规则
engine.LoadRules(rules)

// 启动引擎
engine.Start()
defer engine.Stop()

// 查询指标
metrics := engine.GetMetrics()
```

---

### managers - 管理器层

**职责**: 高层次的业务逻辑编排和协调

#### 核心类

| 类名 | 文件 | 职责 |
|------|------|------|
| `ChannelManager` | [channel_manager.go](managers/channel_manager.go) | **主协调器**：管理采集通道、设备生命周期、点位数据 |
| `NorthboundManager` | [northbound_manager.go](managers/northbound_manager.go) | 北向数据上报管理器（MQTT/HTTP/OPC-UA/Sparkplug B/TDengine） |
| `DeviceStorageManager` | [device_storage_manager.go](managers/device_storage_manager.go) | 设备数据存储管理器（历史记录、配置持久化） |
| `SystemManager` | [system_manager.go](managers/system_manager.go) | 系统配置管理器（网络、认证、日志） |

#### ChannelManager 主要功能

1. **通道管理**
   - 添加/更新/删除采集通道（Modbus、BACnet、OPC-UA、IEC 104）
   - 通道启停控制
   - 通道扫描（自动发现设备）

2. **设备管理**
   - 设备 CRUD 操作
   - 设备批量导入/导出
   - 设备状态监控

3. **点位管理**
   - 点位 CRUD 操作
   - 点位批量扫描
   - 实时值读取/写入

4. **数据采集**
   - 集成 Scheduler 进行周期性采集
   - 集成 Shadow 设备进行状态镜像
   - 通过 Pipeline 推送数据

#### NorthboundManager 支持的协议

| 协议 | 功能 | 配置文件 |
|------|------|----------|
| **MQTT** | 多客户端管理、主题发布 | `northbound.yaml` |
| **HTTP** | HTTP POST 上报、Webhook | `northbound.yaml` |
| **OPC-UA** | OPC-UA Server 模式 | `northbound.yaml` |
| **Sparkplug B** | 工业 MQTT 标准 | `northbound.yaml` |
| **TDengine** | 时序数据库存储 | `northbound.yaml` |

---

### pipeline - 数据管道

**职责**: 连接采集层和处理层的数据流基础设施

#### 核心类

| 类名 | 文件 | 职责 |
|------|------|------|
| `DataPipeline` | [data_pipeline.go](pipeline/data_pipeline.go) | 核心管道：接收采集数据、分发给处理器、缓冲队列管理 |
| `Handler` | [data_pipeline.go](pipeline/data_pipeline.go) | 接口：数据处理器（Edge Engine、Shadow Engine 等） |

#### 工作流程

```
采集驱动 → DataPipeline → [Handler 1, Handler 2, ...]
                           ↓              ↓
                        Edge Engine    Shadow Engine
```

#### 关键特性

- 🔄 **异步处理**: 非阻塞数据分发
- 📦 **缓冲队列**: 可配置的缓冲区大小
- 🔌 **插件化**: 支持多个 Handler 订阅
- ⚡ **背压控制**: 队列满时丢弃旧数据

#### 使用示例

```go
import "edge-gateway/internal/core/pipeline"

// 创建管道（缓冲区大小 100）
pl := pipeline.NewDataPipeline(100)

// 注册处理器
pl.AddHandler(edgeEngine.HandleValue)
pl.AddHandler(shadowEngine.HandleValue)

// 推送数据
pl.Push(value)
```

---

### scheduler - 调度器层

**职责**: 负责任务调度、性能优化和配置管理

#### 核心类

| 类名 | 文件 | 职责 |
|------|------|------|
| `CollectionScheduler` | [collection_scheduler.go](scheduler/collection_scheduler.go) | 采集调度器：周期性触发设备数据采集 |
| `DeviceAdapterManager` | [device_adapter.go](scheduler/device_adapter.go) | 设备适配器：集成 RTT/MTU/Gap 优化 |
| `RTTManager` | [rtt_manager.go](scheduler/rtt_manager.go) | RTT 管理器：动态调整超时时间 |
| `MTUManager` | [mtu_manager.go](scheduler/mtu_manager.go) | MTU 管理器：动态调整数据包大小 |
| `GapOptimizer` | [gap_optimizer.go](scheduler/gap_optimizer.go) | Gap 优化器：优化寄存器地址间隔 |
| `ConfigPersister` | [config_persister.go](scheduler/config_persister.go) | 配置持久化：定期保存配置到磁盘 |

#### 优化器工作原理

**RTT Manager**（往返时间优化）
```
初始 RTT = 100ms
  ↓ 监测实际响应时间
动态调整 → RTT = 50ms (更快) 或 RTT = 200ms (更稳定)
```

**MTU Manager**（最大传输单元优化）
```
初始 MTU = 256 bytes
  ↓ 监测丢包率
动态调整 → MTU = 128 bytes (减少丢包) 或 MTU = 512 bytes (提高吞吐)
```

**Gap Optimizer**（地址间隔优化）
```
原始请求: [100], [101], [102], [200], [201]
优化后:   [100-102] (批量读取), [200-201] (批量读取)
```

---

### shadow - 影子设备

**职责**: 维护设备的虚拟镜像，提供数据缓存和优化

#### 核心类

| 类名 | 文件 | 职责 |
|------|------|------|
| `ShadowCore` | [shadow_core.go](shadow/shadow_core.go) | 影子设备核心：WAL 日志、版本控制、状态同步 |
| `ShadowIngress` | [shadow_ingress.go](shadow/shadow_ingress.go) | 数据入口：接收真实设备数据并更新影子 |
| `VirtualShadowEngine` | [virtual_shadow_engine.go](shadow/virtual_shadow_engine.go) | 虚拟引擎：基于公式计算虚拟点位 |
| `ShadowDeviceOptimizer` | [shadow_device_optimizer.go](shadow/shadow_device_optimizer.go) | 优化器：基于影子设备数据进行采集优化 |

#### 影子设备优势

1. **减少采集频率**: 对于变化缓慢的数据，降低采集频率
2. **数据缓存**: 快速响应查询，无需访问物理设备
3. **离线模拟**: 设备离线时仍可提供最近的有效数据
4. **虚拟点位**: 基于真实点位计算公式生成虚拟数据

#### 使用场景

```yaml
# 真实点位
- id: temperature
  address: "40001"
  
# 虚拟点位（基于公式计算）
- id: temperature_fahrenheit
  formula: "temperature * 9/5 + 32"
  type: virtual
```

---

### registry - 注册表

**职责**: 协议适配器的注册和发现

#### 核心类

| 类名 | 文件 | 职责 |
|------|------|------|
| `ProtocolAdapterRegistry` | [registry/protocol_registry.go](registry/protocol_registry.go) | 协议适配器注册表：管理 Modbus、BACnet、OPC-UA 等驱动 |

#### 支持的协议

- ✅ Modbus TCP/RTU
- ✅ BACnet IP
- ✅ OPC-UA
- ✅ IEC 104

---

### conf - 配置管理

**职责**: 配置文件加载和管理

#### 配置文件

| 文件 | 用途 |
|------|------|
| `channels.yaml` | 采集通道配置 |
| `edge_rules.yaml` | 边缘计算规则配置 |
| `northbound.yaml` | 北向上报配置 |
| `server.yaml` | HTTP 服务器配置 |
| `storage.yaml` | 存储配置 |
| `system.yaml` | 系统配置 |
| `users.yaml` | 用户认证配置 |

---

## 依赖关系图

### 高层架构

```
┌─────────────────────────────────────────────┐
│          Application Layer                  │
│    (cmd/main.go, internal/server)           │
└──────────────┬──────────────────────────────┘
               │
┌──────────────▼──────────────────────────────┐
│          Core Infrastructure                │
│                                             │
│  ┌──────────┐    ┌──────────────────────┐   │
│  │ managers │───▶│     edge engine      │   │
│  └────┬─────┘    └──────────────────────┘   │
│       │                                     │
│       ▼                                     │
│  ┌──────────┐    ┌──────────────────────┐   │
│  │scheduler │───▶│    shadow engine     │   │
│  └────┬─────┘    └──────────────────────┘   │
│       │                                     │
│       ▼                                     │
│  ┌──────────┐                               │
│  │ pipeline │◀── 数据流中心                  │
│  └──────────┘                               │
└─────────────────────────────────────────────┘
```

### 数据流

```
物理设备
   ↓
┌──────────────┐
│ Driver Layer │  (Modbus/BACnet/OPC-UA/IEC104)
└──────┬───────┘
       │
       ▼
┌──────────────┐
│  Scheduler   │  (周期性采集 + 优化器)
└──────┬───────┘
       │
       ▼
┌──────────────┐
│   Pipeline   │  (数据分发中心)
└──┬───────┬───┘
   │       │
   ▼       ▼
┌──────┐ ┌────────┐
│ Edge │ │ Shadow │
└──┬───┘ └───┬────┘
   │         │
   ▼         ▼
┌──────────────┐
│ Northbound   │  (MQTT/HTTP/TDengine)
└──────────────┘
```

### 组件依赖

```
ChannelManager (主协调器)
  ├── DriverManager (驱动管理)
  ├── CollectionScheduler (采集调度)
  │   ├── DeviceAdapterManager (设备适配)
  │   │   ├── RTTManager
  │   │   ├── MTUManager
  │   │   └── GapOptimizer
  │   └── ProtocolAdapterRegistry (协议注册)
  ├── DataPipeline (数据管道)
  │   ├── Edge Engine (边缘计算)
  │   └── Shadow Engine (影子设备)
  ├── NorthboundManager (北向上报)
  └── DeviceStorageManager (存储管理)
```

---

## 开发指南

### 添加新功能

#### 1. 添加新的边缘计算动作类型

```go
// 在 edge/action_executor.go 中添加
func (e *Engine) executeCustomAction(ctx context.Context, ruleID string, action model.RuleAction, val model.Value, env map[string]any) error {
    // 实现自定义动作
    return nil
}

// 在 executeSingleAction 的 switch 中注册
case "custom":
    return e.executeCustomAction(ctx, ruleID, action, val, env)
```

#### 2. 添加新的采集协议

```go
// 1. 在 driver 目录实现协议驱动
// 2. 在 registry 中注册
registry.RegisterProtocolAdapter("new-protocol", NewProtocolAdapter)
// 3. 在 ChannelManager 中添加协议支持
```

#### 3. 添加新的北向上报方式

```go
// 1. 在 northbound 目录实现客户端
// 2. 在 NorthboundManager 中添加管理逻辑
// 3. 在 API 层添加配置接口
```

### 测试规范

#### 单元测试

```bash
# 运行特定包的测试
go test ./internal/core/edge/... -v

# 运行所有 core 测试
go test ./internal/core/... -short

# 基准测试
go test ./internal/core/edge/... -bench=. -benchmem
```

#### 测试文件组织

- ✅ 测试文件与被测代码在同一包
- ✅ 使用 `_test` 后缀命名
- ✅ 覆盖主要功能和边界情况

### 代码规范

1. **包声明**: 每个子包独立声明（`package edge`, `package managers` 等）
2. **导出规则**: 仅导出需要被外部包使用的类型和函数
3. **注释规范**: 所有导出的类型和函数必须有文档注释
4. **错误处理**: 使用有意义的错误消息
5. **并发安全**: 共享状态必须使用 Mutex 保护

### 调试技巧

#### 启用详细日志

```go
import "go.uber.org/zap"

// 设置日志级别为 Debug
logger, _ := zap.NewDevelopment()
zap.ReplaceGlobals(logger)
```

#### 查看边缘计算规则状态

```go
// 获取所有规则状态
states := engine.GetRuleStates()
for ruleID, state := range states {
    fmt.Printf("Rule %s: Status=%s, Count=%d\n", 
        ruleID, state.CurrentStatus, state.ConditionCount)
}
```

#### 监控性能指标

```go
// 获取引擎指标
metrics := engine.GetMetrics()
fmt.Printf("Worker Pool: %d/%d\n", metrics.WorkerPoolUsage, metrics.WorkerPoolSize)
fmt.Printf("Rules Triggered: %d\n", metrics.RulesTriggered)
fmt.Printf("Rules Dropped: %d\n", metrics.RulesDropped)
```

---

## 常见问题

### Q: 如何添加新的边缘计算规则？

A: 通过 API 或编辑 `conf/edge_rules.yaml`：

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

### Q: 如何优化采集性能？

A: 系统自动通过以下优化器调整：
- RTT Manager: 动态调整超时时间
- MTU Manager: 动态调整数据包大小
- Gap Optimizer: 批量读取连续寄存器

手动优化建议：
- 合理设置采集周期（避免过频）
- 使用影子设备缓存不变数据
- 启用批量读取（如果设备支持）

### Q: 如何排查设备离线问题？

A: 
1. 检查通道状态：`GET /api/channels/{id}`
2. 查看设备指标：`GET /api/channels/{chId}/devices/{devId}/metrics`
3. 检查日志：WebSocket `/api/ws/logs`
4. 验证网络连接：`ping <device-ip>`

---

## 相关文档

- [ORGANIZATION.md](ORGANIZATION.md) - 详细的组织结构说明
- [REFACTORING_COMPLETE.md](REFACTORING_COMPLETE.md) - 重构完成报告
- [edge/README.md](edge/README.md) - 边缘计算引擎详细文档
- [edge/MIGRATION_GUIDE.md](edge/MIGRATION_GUIDE.md) - Edge 模块迁移指南

---

## 维护者

Edge Gateway Team

**最后更新**: 2026-05-09
