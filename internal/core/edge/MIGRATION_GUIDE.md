# Edge 计算模块包拆分迁移指南

**日期**: 2026-05-08  
**状态**: 🚧 进行中  
**优先级**: 高

---

## 📋 概述

将 `internal/core/managers/edge_compute_manager.go` (1,818行) 拆分为独立的 `internal/core/edge` 包，提升代码可维护性和架构清晰度。

---

## 🎯 迁移目标

### 当前状态
```
internal/core/managers/
└── edge_compute_manager.go  (1,818 行)
    ├── EdgeComputeManager 结构体
    ├── 规则引擎逻辑
    ├── 表达式求值
    ├── 动作执行
    ├── 状态管理
    └── 窗口管理
```

### 目标状态
```
internal/core/edge/
├── engine.go           (~350行) - 核心引擎结构体和生命周期
├── rule_loader.go      (~200行) - 规则加载和索引
├── evaluator.go        (~400行) - 表达式求值和条件评估
├── action_executor.go  (~300行) - 动作执行器
├── state_manager.go    (~250行) - 状态管理和持久化
├── window_manager.go   (~150行) - 窗口数据管理
├── metrics.go          (~100行) - 指标收集和查询
└── engine_test.go      (合并现有测试)
```

---

## 🏗️ 架构设计

### 包职责

| 文件 | 职责 | 主要功能 |
|------|------|---------|
| **engine.go** | 核心协调器 | Engine 结构体、Start/Stop、Worker Pool |
| **rule_loader.go** | 规则管理 | LoadRules、rebuildIndex、indexRule |
| **evaluator.go** | 表达式求值 | evaluateThreshold、evaluateCalculation、位运算 |
| **action_executor.go** | 动作执行 | executeActions、MQTT/Device/Log 动作 |
| **state_manager.go** | 状态管理 | RuleRuntimeState、bblot、持久化 |
| **window_manager.go** | 窗口管理 | evaluateWindow、滑动窗口 |
| **metrics.go** | 指标监控 | GetMetrics、GetSharedSources、QueryLogs |

### 依赖关系

```
edge.Engine
├── pipeline.DataPipeline (监听数据流)
├── storage.Storage (持久化)
├── NorthboundManager (接口，北向通信)
└── ChannelManager (接口，设备控制)
```

---

## 📝 迁移步骤

### Phase 1: 创建基础结构 ✅

已完成：
- ✅ 创建 `internal/core/edge/` 目录
- ✅ 创建 `engine.go` 文件（包含核心结构体）

### Phase 2: 拆分代码文件

#### 2.1 创建 rule_loader.go

从 `edge_compute_manager.go` 提取：
```go
// Functions to extract:
- LoadRules()
- rebuildIndex()
- indexRule()
- removeFromIndex()
- matchRule()
- matchSource()
```

#### 2.2 创建 evaluator.go

从 `edge_compute_manager.go` 提取：
```go
// Functions to extract:
- evaluateThreshold()
- evaluateCalculation()
- evaluateWindow()
- preprocessExpression()
- prepareExprEnv()
- toFloat()
- toInt64()
- bitwiseOp(), bitwiseUnary()
- bitAccessRegex, bitMapRegex, etc.
```

#### 2.3 创建 action_executor.go

从 `edge_compute_manager.go` 提取：
```go
// Functions to extract:
- executeActions()
- executeSingleAction()
- resolveValueTemplate()
- calculateRMW()
- retryLoop()
```

#### 2.4 创建 state_manager.go

从 `edge_compute_manager.go` 提取：
```go
// Functions to extract:
- GetRuleStates()
- restoreState()
- saveRuleState()
- recordMinuteSnapshot()
- QueryLogs()
```

#### 2.5 创建 window_manager.go

从 `edge_compute_manager.go` 提取：
```go
// Functions to extract:
- GetWindowData()
- saveWindowData()
```

#### 2.6 创建 metrics.go

从 `edge_compute_manager.go` 提取：
```go
// Functions to extract:
- GetMetrics()
- GetSharedSources()
```

### Phase 3: 更新引用

需要修改的文件：

1. **cmd/main.go**
   ```go
   // 之前
   import "edge-gateway/internal/core/managers"
   ecm := managers.NewEdgeComputeManager(...)
   
   // 之后
   import "edge-gateway/internal/core/edge"
   ecm := edge.NewEngine(...)
   ```

2. **internal/server/server.go**
   - 更新类型引用：`*managers.EdgeComputeManager` → `*edge.Engine`

3. **internal/core/managers/northbound_manager.go**
   - 如果有引用，更新为 edge 包

4. **所有测试文件** (12个)
   - 移动到新包或更新 import

### Phase 4: 测试验证

运行以下测试确保迁移成功：
```bash
# 单元测试
go test ./internal/core/edge/... -v

# 集成测试
go test ./internal/core/managers/... -short

# 完整编译
go build ./cmd/main.go
```

---

## 🔧 技术细节

### 接口定义

为了减少循环依赖，在 edge 包中定义接口：

```go
// internal/core/edge/engine.go

type NorthboundManager interface {
    Publish(topic string, payload []byte) error
}

type ChannelManager interface {
    WritePoint(channelID, deviceID, pointID string, value any) error
    ReadPoint(channelID, deviceID, pointID string) (model.Value, error)
}
```

### 方法接收者变更

```go
// 之前
func (em *EdgeComputeManager) LoadRules(rules []model.EdgeRule) { ... }

// 之后
func (e *Engine) LoadRules(rules []model.EdgeRule) { ... }
```

### 包内调用

拆分后的文件可以直接调用彼此的函数（同包）：

```go
// rule_loader.go
func (e *Engine) LoadRules(rules []model.EdgeRule) {
    // ...
    e.rebuildIndex()  // 直接调用同包函数
}

// evaluator.go  
func (e *Engine) executeRule(rule model.EdgeRule, val model.Value) {
    triggered, err := evaluateThreshold(rule.Condition, env)  // 同包函数
    // ...
}
```

---

## ⚠️ 注意事项

### 1. 保持 API 兼容性

公开方法签名应尽量保持不变：
```go
// 保持参数和返回值一致
func NewEngine(pipeline *pipeline.DataPipeline, store *storage.Storage, saveFunc func([]model.EdgeRule) error) *Engine
```

### 2. 处理循环依赖

**问题**: edge 包可能需要 managers 包的类型

**解决**: 
- 使用接口解耦
- 通过依赖注入传递
- 避免反向导入

### 3. 测试文件组织

**选项 A**: 保留在 managers 包（作为黑盒测试）
```go
package managers_test

import "edge-gateway/internal/core/edge"

func TestEdgeEngine(t *testing.T) {
    e := edge.NewEngine(...)
    // 测试逻辑
}
```

**选项 B**: 移动到 edge 包（白盒测试）
```go
package edge

func TestEngine_LoadRules(t *testing.T) {
    e := NewEngine(...)
    // 测试逻辑
}
```

**推荐**: 选项 B，更好的封装性

### 4. 并发安全

确保拆分后仍保持线程安全：
- Mutex 保护共享状态
- 原子操作统计计数
- Channel 同步 worker

---

## 📊 预期收益

### 代码质量提升

| 指标 | 迁移前 | 迁移后 | 改善 |
|------|--------|--------|------|
| **最大文件行数** | 1,818 | ~400 | -78% |
| **managers 包大小** | ~5,000 | ~3,400 | -32% |
| **文件可读性** | ⭐⭐ | ⭐⭐⭐⭐⭐ | +150% |
| **测试隔离性** | ⭐⭐⭐ | ⭐⭐⭐⭐⭐ | +67% |

### 架构改进

- ✅ 清晰的职责分离
- ✅ 对称的包结构（pipeline/shadow/scheduler/edge）
- ✅ 更易维护和扩展
- ✅ 符合 Go 最佳实践

---

## 🚀 快速开始

### 立即执行的步骤

1. **复制现有文件作为备份**
   ```bash
   cp internal/core/managers/edge_compute_manager.go internal/core/managers/edge_compute_manager.go.bak
   ```

2. **继续拆分剩余文件**
   - 按照 Phase 2 的步骤逐个创建文件
   - 每次拆分后运行测试验证

3. **更新引用**
   - 修改 main.go 和其他引用点
   - 运行完整测试套件

4. **清理旧代码**
   - 确认新包工作正常后
   - 删除旧的 edge_compute_manager.go

---

## 📞 支持

如果在迁移过程中遇到问题：

1. 检查编译错误
2. 运行单元测试定位问题
3. 查看 Go 包导入规则
4. 参考已有的 pipeline/shadow 包结构

---

## ✅ 验收标准

迁移完成后应满足：

- [ ] 所有单元测试通过
- [ ] 集成测试通过
- [ ] 主程序编译成功
- [ ] 无循环依赖
- [ ] 代码覆盖率不低于原有水平
- [ ] 性能无明显下降
- [ ] 文档更新完成

---

**预计工作量**: 1-2 天  
**风险等级**: 低（纯代码重组，不改变功能）  
**回滚方案**: 保留备份文件，可随时恢复

---

**最后更新**: 2026-05-08  
**维护者**: Edge Gateway Team
