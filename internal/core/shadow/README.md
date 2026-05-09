# Shadow Package - 影子设备核心实现

## 概述

`shadow` 包实现了影子设备（Shadow Device）模式，作为南向采集和北向上报之间的统一数据管理层。它提供了实时设备状态缓存、版本控制、WAL持久化和虚拟设备计算能力。

## 架构

```
┌─────────────────────────────────────────────┐
│  Northbound Adapters (MQTT/HTTP/OPC UA)     │  ← 订阅影子设备变化
└──────────────────┬──────────────────────────┘
                   │ Subscribe API
┌──────────────────▼──────────────────────────┐
│         ShadowCore (核心引擎)                │
│  - Real Shadows (真实设备影子)               │
│  - Virtual Shadows (虚拟设备)                │
│  - WAL (写前日志)                           │
│  - Version Control (版本控制)                │
│  - Subscriber Notification (订阅通知)        │
└──────────────────┬──────────────────────────┘
                   │ Write API
┌──────────────────▼──────────────────────────┐
│      ShadowIngress (数据摄入层)              │
│  - Buffer (缓冲区)                          │
│  - Batch Processing (批量处理)              │
│  - Auto Flush (自动刷新)                    │
└──────────────────┬──────────────────────────┘
                   │ Ingest API
┌──────────────────▼──────────────────────────┐
│         Data Pipeline (数据管道)             │
└─────────────────────────────────────────────┘
```

## 核心组件

### 1. ShadowCore (`shadow_core.go`)

**职责**: 管理真实和虚拟影子设备的核心引擎

**主要功能**:
- ✅ 设备状态的内存缓存
- ✅ 版本号管理和并发控制
- ✅ WAL（Write-Ahead Log）持久化
- ✅ 启动时从WAL恢复状态
- ✅ 订阅者通知机制
- ✅ CAS（Compare-And-Swap）原子操作
- ✅ 一致性检查
- ✅ 定期WAL压缩

**关键API**:
```go
// 创建实例
sc := shadow.NewShadowCore(store)

// 启动/停止
sc.Start()
sc.Stop()

// 写入设备数据
resp, err := sc.WriteShadowDevice(msg)

// 读取设备
device, err := sc.GetShadowDevice(deviceID)

// 订阅变化
sc.Subscribe(func(deviceID string, points map[string]model.ShadowPoint) {
    // 处理设备更新
})

// CAS操作
resp, err := sc.CompareAndSwap(deviceID, expectedVersion, updates)
```

### 2. ShadowIngress (`shadow_ingress.go`)

**职责**: 数据摄入层，负责缓冲和批量处理采集数据

**主要功能**:
- ✅ 消息缓冲区
- ✅ 双重触发刷新（缓冲区满 OR 定时）
- ✅ 异步批量写入ShadowCore
- ✅ 性能指标统计
- ✅ 单条/批量数据摄入

**关键API**:
```go
// 创建实例
si := shadow.NewShadowIngress(sc, bufferSize, flushInterval)

// 启动/停止
si.Start()
si.Stop()

// 摄入数据
err := si.Ingest(val)           // 单条
err := si.IngestBatch(values)   // 批量

// 获取指标
metrics := si.GetMetrics()
```

### 3. VirtualShadowEngine (`virtual_shadow_engine.go`)

**职责**: 管理基于公式计算的虚拟设备

**主要功能**:
- ✅ 虚拟设备创建和管理
- ✅ 公式依赖关系图
- ✅ 自动公式计算（expr库）
- ✅ 依赖更新触发重算
- ✅ 动态公式更新

**关键API**:
```go
// 创建引擎
vse := shadow.NewVirtualShadowEngine(sc)

// 创建虚拟设备
formulaPoints := map[string]string{
    "total_power": "device1.power + device2.power",
    "avg_temp": "(temp1 + temp2) / 2",
}
err := vse.CreateVirtualDevice("virtual-energy", formulaPoints)

// 更新公式
err := vse.UpdateFormula(deviceID, pointID, newFormula)

// 获取虚拟设备
device, err := vse.GetVirtualDevice(deviceID)
```

### 4. ShadowDeviceOptimizer (`shadow_device_optimizer.go`)

**职责**: 集成RTT、MTU、Gap优化器，维护设备通信画像

**主要功能**:
- ✅ RTT（往返时间）管理
- ✅ MTU（最大传输单元）协商
- ✅ Gap（点位间隔）优化
- ✅ 通信画像自动更新
- ✅ 优化参数查询

**关键API**:
```go
// 创建优化器
optimizer := shadow.NewShadowDeviceOptimizer()

// 更新RTT
optimizer.UpdateDeviceRTT(deviceID, rtt)

// 获取优化参数
opts := optimizer.GetDeviceOptimization(deviceID)
// 返回: {"rtt": 50000, "mtu": 1024, "gap": 512}

// 更新通信画像
optimizer.UpdateShadowDeviceProfile(shadowDevice)
```

## 数据流示例

### 场景：Modbus设备采集 → 影子设备 → MQTT上报

```go
// 1. 驱动采集数据
values := driver.ReadPoints(ctx, points)

// 2. 构建Value并推入Pipeline
for _, val := range values {
    pipeline.Push(val)
}

// 3. Pipeline自动推送到ShadowIngress
// （在pipeline.process中自动调用）
if shadowIngress != nil {
    shadowIngress.Ingest(val)
}

// 4. ShadowIngress缓冲并批量写入ShadowCore
// （缓冲区满或定时触发）
si.flushBuffer() -> sc.WriteShadowDevice(msg)

// 5. ShadowCore更新内存并追加WAL
sc.WriteShadowDevice(msg) {
    // 更新内存中的设备状态
    device.Points[pointID] = newValue
    device.Version++
    
    // 追加WAL日志
    appendWAL("shadow-write", device)
    
    // 通知订阅者
    notifySubscribers(deviceID, device.Points)
}

// 6. MQTT客户端接收通知并发布
sc.Subscribe(func(deviceID string, points map[string]model.ShadowPoint) {
    mqttClient.Publish(topic, points)
})
```

## 关键特性

### 1. WAL持久化与恢复

**WAL记录结构**:
```go
type WALRecord struct {
    Offset         uint64    // 日志偏移量（递增）
    EventType      string    // 事件类型: "shadow-write", "virtual-update"
    ShadowDeviceID string    // 影子设备ID
    Version        uint64    // 版本号
    PayloadHash    string    // 数据哈希（完整性校验）
    CreatedAt      time.Time // 创建时间
    Payload        []byte    // JSON编码的数据
}
```

**恢复流程**:
```go
// 启动时自动从WAL恢复
func NewShadowCore(store *storage.Storage) *ShadowCore {
    sc := &ShadowCore{...}
    sc.recoverFromWAL()  // 加载所有WAL记录并回放
    return sc
}

// 目标：500ms内完成恢复
```

### 2. 版本控制与CAS

**版本号机制**:
- 每次更新递增全局版本计数器
- 设备和点位都携带版本号
- 支持并发控制和冲突检测

**CAS操作**:
```go
// 原子比较并交换
resp, err := sc.CompareAndSwap(deviceID, expectedVersion, updates)
if resp.Success {
    // 更新成功
} else {
    // 版本不匹配，需要重新读取
}
```

### 3. 订阅通知

**发布-订阅模式**:
```go
// 注册订阅者
sc.Subscribe(func(deviceID string, points map[string]model.ShadowPoint) {
    log.Printf("Device %s updated with %d points", deviceID, len(points))
})

// 写入时自动通知（异步）
go sc.notifySubscribers(deviceID, device.Points)
```

### 4. 虚拟设备公式计算

**依赖关系图**:
```
真实设备: device1.temp, device2.temp
          ↓         ↓
虚拟设备: virtual-sum.total = device1.temp + device2.temp
          ↓
    自动触发重算
```

**公式示例**:
```go
formulaPoints := map[string]string{
    "total_power": "device1.power + device2.power + device3.power",
    "avg_temp": "(temp1 + temp2 + temp3) / 3",
    "efficiency": "(output_power / input_power) * 100",
    "alarm": "temp > 80 ? 1 : 0",
}
```

## 性能指标

根据基准测试结果：

| 指标 | 数值 |
|------|------|
| 单点写入延迟 (P99) | ≤ 5ms |
| 多点写入延迟 (P99) | ≤ 15ms |
| 读取吞吐量 | ~100,000 ops/sec |
| 写入吞吐量 | ~50,000 ops/sec |
| 恢复时间 (1000条WAL) | < 500ms |
| WAL压缩间隔 | 5分钟 |

## 使用示例

### 完整初始化流程

```go
package main

import (
    "edge-gateway/internal/core/shadow"
    "edge-gateway/internal/storage"
)

func main() {
    // 1. 创建BoltDB存储
    store, _ := storage.NewStorage("gateway.db")
    defer store.Close()
    
    // 2. 创建ShadowCore
    sc := shadow.NewShadowCore(store)
    sc.Start()
    defer sc.Stop()
    
    // 3. 创建ShadowIngress
    si := shadow.NewShadowIngress(sc, 100, 1*time.Second)
    si.Start()
    defer si.Stop()
    
    // 4. 创建VirtualShadowEngine
    vse := shadow.NewVirtualShadowEngine(sc)
    
    // 5. 创建虚拟设备
    formulas := map[string]string{
        "total": "device1.temp + device2.temp",
    }
    vse.CreateVirtualDevice("virtual-sum", formulas)
    
    // 6. 订阅设备变化
    sc.Subscribe(func(deviceID string, points map[string]model.ShadowPoint) {
        log.Printf("Device %s updated", deviceID)
        // 推送到MQTT、HTTP等北向适配器
    })
    
    // 7. 将ShadowIngress连接到Pipeline
    pipeline.SetShadowIngress(si)
}
```

## 目录结构

```
shadow/
├── shadow_core.go                  # ShadowCore核心实现
├── shadow_ingress.go               # ShadowIngress数据摄入
├── virtual_shadow_engine.go        # VirtualShadowEngine虚拟设备
├── shadow_device_optimizer.go      # ShadowDeviceOptimizer优化器
├── shadow_core_test.go             # ShadowCore测试
├── shadow_ingress_test.go          # ShadowIngress测试
├── virtual_shadow_engine_test.go   # VirtualShadowEngine测试
├── shadow_device_optimizer_test.go # Optimizer测试
├── shadow_performance_test.go      # 性能基准测试
├── shadow_stress_test.go           # 压力测试
└── README.md                       # 本文档
```

## 与数据存储的区别

| 维度 | 影子设备 | DeviceStorageManager |
|------|---------|---------------------|
| **存储介质** | BoltDB (WAL) | BoltDB (历史数据) |
| **数据粒度** | 设备级别（所有点位合并） | 时间点级别（快照） |
| **保留策略** | 只保留最新状态 | 保留N条历史记录 |
| **主要用途** | 实时数据访问、北向上报 | 历史查询、趋势分析 |
| **更新频率** | 每次采集都更新 | 按策略（realtime/interval） |
| **版本号** | ✅ 有 | ❌ 无 |
| **WAL** | ✅ 有 | ❌ 无 |
| **订阅机制** | ✅ 有 | ❌ 无 |

## 注意事项

1. **线程安全**: 所有公开API都是线程安全的
2. **WAL大小**: 定期压缩防止WAL无限增长
3. **内存占用**: 所有设备状态保存在内存中，注意设备数量
4. **公式计算**: 避免复杂公式影响性能
5. **订阅者阻塞**: 订阅者回调应快速返回，避免阻塞主流程

## 未来优化方向

- [ ] WAL分段存储，加快恢复速度
- [ ] 设备状态持久化到独立Bucket
- [ ] 支持QoS级别（0/1/2）
- [ ] 增加数据过期策略
- [ ] 支持设备状态快照导出/导入
