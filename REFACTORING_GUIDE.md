# ChannelManager 重构指南

## 概述

本次重构将 `ChannelManager` 的单一巨型类拆分为多个职责明确的组件，遵循**单一职责原则（SRP）**和**依赖倒置原则（DIP）**。

## 重构前后对比

### 重构前（ChannelManager）
- **文件**: `channel_manager.go` (2700+ 行)
- **问题**: 
  - 职责过多（通道管理、驱动管理、调度、状态管理、持久化等）
  - 耦合严重，难以测试和维护
  - 添加新功能需要修改主类

### 重构后（组件化架构）

```
ChannelManagerV2 (协调器 - 薄层)
    ├── ChannelRegistry (通道注册中心)
    ├── DriverManager (驱动管理器)
    ├── DeviceScheduler (设备调度器)
    ├── StateCoordinator (状态协调器)
    └── ConfigPersister (配置持久化器)
```

## 新增组件说明

### 1. ChannelRegistry (`channel_registry.go`)
**职责**: 通道的增删改查和生命周期管理

**核心方法**:
```go
AddChannel(ch *model.Channel) error
RemoveChannel(id string) (*model.Channel, error)
UpdateChannel(ch *model.Channel) error
GetChannel(id string) *model.Channel
ListChannels() []model.Channel
LoadChannels(channels []*model.Channel)
```

### 2. DriverManager (`driver_manager.go`)
**职责**: 驱动的初始化、缓存和复用

**核心方法**:
```go
GetOrCreateDriver(ch *model.Channel) (drv.Driver, error)
GetDriver(channelID string) drv.Driver
RemoveDriver(channelID string)
GetDriverLock(channelID string) *sync.Mutex
HasDriver(channelID string) bool
```

### 3. DeviceScheduler (`device_scheduler.go`)
**职责**: 设备采集调度和执行

**核心方法**:
```go
StartDevice(channelID, deviceID string) error
StopDevice(deviceID string)
CollectDeviceNow(channelID, deviceID string) error
IsDeviceRunning(deviceID string) bool
GetRunningDevices() []string
```

### 4. StateCoordinator (`state_coordinator.go`)
**职责**: 设备状态管理和健康检查

**核心方法**:
```go
RegisterDevice(deviceID, name string)
UnregisterDevice(deviceID string)
ShouldCollect(deviceID string) bool
UpdateState(deviceID string, successCount, failCount int)
GetState(deviceID string) NodeState
IsOnline(deviceID string) bool
ResetDevice(deviceID string)
```

### 5. ConfigPersister (`config_persister.go`)
**职责**: 与 SQLite 交互，加载和保存配置

**核心方法**:
```go
LoadAllChannels() ([]*model.Channel, error)
SaveChannel(ch *model.Channel) error
DeleteChannel(id string) error
LoadDevicePoints(channelID, deviceID string) (*model.Device, error)
SaveDevice(channelID string, device *model.Device) error
SavePoint(channelID, deviceID string, point *model.Point) error
```

### 6. ChannelManagerV2 (`channel_manager_v2.go`)
**职责**: 作为协调器，委托给各个专业组件

**核心方法**:
```go
NewChannelManagerV2(pipeline, saveFunc) (*ChannelManagerV2, error)
Start() error
Stop()
AddChannel(ch *model.Channel) error
RemoveChannel(id string) error
UpdateChannel(ch *model.Channel) error
StartChannel(channelID string) error
StopChannel(channelID string)
ReadDevicePoints(channelID, deviceID string) ([]PointReadResult, error)
WritePoint(channelID, deviceID, pointID string, value interface{}) error
GetChannelStats() []ChannelStatus
```

## 迁移步骤

### Phase 1: 并行运行（当前阶段）✅

新旧版本可以共存，互不影响：

```go
// 旧版本（保持不变）
cm := NewChannelManager(pipeline, saveFunc)

// 新版本（可以使用）
cmV2, err := NewChannelManagerV2(pipeline, saveFunc)
if err != nil {
    log.Fatal(err)
}
```

### Phase 2: 逐步迁移（建议）

#### Step 1: 在 main.go 中启用 V2

```go
// 注释掉旧的 ChannelManager
// cm := core.NewChannelManager(pipeline, saveChannelsToConfig)

// 使用新的 ChannelManagerV2
cm, err := core.NewChannelManagerV2(pipeline, saveChannelsToConfig)
if err != nil {
    log.Fatalf("Failed to create ChannelManagerV2: %v", err)
}

// 启动 V2（会自动从数据库加载）
if err := cm.Start(); err != nil {
    log.Fatalf("Failed to start ChannelManagerV2: %v", err)
}
```

#### Step 2: 更新 API Handler

如果 API handler 直接使用 `ChannelManager`，需要更新为使用 `ChannelManagerV2`：

```go
// 旧代码
type APIHandler struct {
    cm *core.ChannelManager
}

// 新代码
type APIHandler struct {
    cm *core.ChannelManagerV2
}
```

由于接口保持一致，大部分代码无需修改。

#### Step 3: 移除旧代码

确认 V2 稳定运行后，可以：
1. 备份 `channel_manager.go`
2. 删除或归档旧实现
3. 将 `ChannelManagerV2` 重命名为 `ChannelManager`

### Phase 3: 清理和优化

- 删除未使用的代码
- 补充单元测试
- 优化性能瓶颈

## 优势对比

| 维度 | 重构前 | 重构后 |
|------|--------|--------|
| **代码行数** | 2700+ 行单文件 | 每个组件 200-400 行 |
| **职责清晰度** | ❌ 混乱 | ✅ 清晰明确 |
| **可测试性** | ❌ 需 Mock 大量依赖 | ✅ 每个组件独立测试 |
| **可维护性** | ❌ 牵一发而动全身 | ✅ 模块化修改 |
| **可扩展性** | ❌ 添加功能需改主类 | ✅ 新增组件即可 |
| **并发安全** | ⚠️ 单一锁竞争激烈 | ✅ 细粒度锁 |
| **依赖关系** | ❌ 紧耦合 | ✅ 通过接口解耦 |

## 测试建议

### 单元测试

每个组件都可以独立测试：

```go
func TestChannelRegistry_AddChannel(t *testing.T) {
    registry := NewChannelRegistry(nil)
    ch := &model.Channel{ID: "test", Name: "Test"}
    
    err := registry.AddChannel(ch)
    assert.NoError(t, err)
    
    got := registry.GetChannel("test")
    assert.Equal(t, "Test", got.Name)
}

func TestDriverManager_GetOrCreateDriver(t *testing.T) {
    registry := NewProtocolAdapterRegistry()
    mgr := NewDriverManager(registry)
    
    // 注册 Mock 适配器
    // ...
    
    driver, err := mgr.GetOrCreateDriver(channel)
    assert.NoError(t, err)
    assert.NotNil(t, driver)
}
```

### 集成测试

```go
func TestChannelManagerV2_FullFlow(t *testing.T) {
    pipeline := NewDataPipeline()
    cm, err := NewChannelManagerV2(pipeline, nil)
    assert.NoError(t, err)
    
    // 添加通道
    ch := &model.Channel{...}
    err = cm.AddChannel(ch)
    assert.NoError(t, err)
    
    // 启动通道
    err = cm.StartChannel(ch.ID)
    assert.NoError(t, err)
    
    // 验证数据流
    // ...
}
```

## 回滚方案

如果新版本出现问题，可以快速回滚：

1. **保留旧代码**: `channel_manager.go` 暂时不删除
2. **切换构造函数**: 在 main.go 中改回使用 `NewChannelManager`
3. **重启服务**: 无需修改数据库或其他配置

```go
// 回滚到旧版本
cm := core.NewChannelManager(pipeline, saveFunc)
// 手动加载通道
channels, _ := LoadChannelsFromConfig()
for _, ch := range channels {
    cm.AddChannel(ch)
    if ch.Enable {
        cm.StartChannel(ch.ID)
    }
}
```

## 常见问题

### Q1: 为什么要创建 V2 而不是直接修改？
**A**: 渐进式重构可以降低风险，允许并行测试和快速回滚。

### Q2: 两个版本会冲突吗？
**A**: 不会。它们使用不同的结构体类型，可以同时存在。

### Q3: 数据库 schema 需要变更吗？
**A**: 不需要。新组件使用相同的 SQLite 服务。

### Q4: 性能有影响吗？
**A**: 理论上略有提升（细粒度锁减少竞争），实际差异可忽略。

### Q5: 如何处理正在进行的采集任务？
**A**: `DeviceScheduler` 使用 context 管理，停止时会优雅退出。

## 下一步计划

1. ✅ 创建核心组件（已完成）
2. 🔄 在测试环境中验证 V2
3. 📝 补充单元测试
4. 🚀 生产环境灰度发布
5. 🧹 清理旧代码

## 联系与支持

如有问题，请查看：
- 各组件的代码注释
- 单元测试示例
- 日志输出（已增强）

---

**重构日期**: 2026-04-30  
**版本**: v2.0.0  
**状态**: Phase 1 完成（组件创建）
