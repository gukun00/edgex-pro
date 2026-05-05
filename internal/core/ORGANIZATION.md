# Core 模块组织结构

本目录包含边缘网关的核心业务逻辑,按职责分为以下几个功能组:

## ⚠️ 重要说明:Go 语言包限制

**为什么所有文件都在同一个目录?**

Go 语言要求**同一包(package)的所有非测试 `.go` 文件必须在同一个目录中**,不能分散到子目录。

因此,我们采用**文档化组织**方案:
- ✅ 所有文件保持在 `internal/core/` 根目录
- ✅ 通过文件名清晰表达职责(如 `channel_manager.go`, `device_scheduler.go`)
- ✅ 本文档详细说明逻辑分组和依赖关系
- ❌ 不能物理移动到子目录(会导致编译错误)

这是 Go 的设计原则,也是最佳实践 - **扁平的包结构**比过度分层更易于维护。

## 📁 功能分组

### 1. Manager (管理器层) - 核心业务协调
负责高层次的业务逻辑编排和协调:

- `channel_manager.go` - 通道管理器(主协调器,2743行)
- `channel_manager_v2.go` - 通道管理器V2接口
- `northbound_manager.go` - 北向数据上报管理器
- `northbound_manager_ext.go` - 北向管理器扩展
- `edge_compute_manager.go` - 边缘计算规则管理器
- `device_manager.go` - 设备管理器
- `system_manager.go` - 系统管理器

### 2. Driver (驱动层) - 协议和设备适配
负责协议适配和设备访问抽象:

- `driver_manager.go` - 驱动管理器(缓存和复用驱动)
- `protocol_adapter.go` - 协议适配器注册表
- `device_adapter.go` - 设备适配器(集成RTT/MTU/Gap优化)

### 3. Scheduler (调度层) - 采集调度和持久化
负责任务调度和配置管理:

- `collection_scheduler.go` - 采集调度器(批量读取优化)
- `device_scheduler.go` - 设备调度器
- `config_persister.go` - 配置持久化调度器
- `scheduler.go` - 调度器接口定义

### 4. State (状态层) - 状态管理和健康检查
负责设备状态跟踪和健康监控:

- `state_coordinator.go` - 状态协调器
- `node_status.go` - 节点状态管理(在线/离线/不稳定/隔离)
- `channel_registry.go` - 通道注册表

### 5. Optimizer (优化器层) - 性能优化组件
负责通信参数动态优化:

- `rtt_manager.go` - RTT(往返时间)管理器
- `mtu_manager.go` - MTU(最大传输单元)管理器
- `gap_optimizer.go` - Gap(地址间隔)优化器
- `shadow_device_optimizer.go` - 影子设备优化器

### 6. Shadow (影子设备层) - 设备状态镜像
负责维护设备的虚拟镜像:

- `shadow_core.go` - 影子设备核心(WAL日志、版本控制)
- `shadow_ingress.go` - 影子设备数据入口
- `virtual_shadow_engine.go` - 虚拟影子引擎(公式计算)

### 7. Storage (存储层) - 数据存储和管道
负责数据持久化和流转:

- `device_storage_manager.go` - 设备存储管理器
- `pipeline.go` - 数据管道(采集→处理→上报)

## 🧪 测试文件

测试文件与源文件对应,命名规则为 `*_test.go`:

- 边缘计算测试: `edge_*_test.go` (12个文件)
- 影子设备测试: `shadow_*_test.go` (5个文件)
- 优化器测试: `rtt_manager_test.go`, `mtu_manager_test.go`, `gap_optimizer_test.go`
- 其他组件测试: 对应的 `*_test.go` 文件

## 📂 子目录

- `conf/` - 配置文件
- `registry/` - 协议注册表实现
- `persistence/` - 持久化接口(预留)

## 🔗 依赖关系

```
ChannelManager (主协调器)
  ├── DriverManager (驱动管理)
  ├── StateCoordinator (状态管理)
  ├── CollectionScheduler (采集调度)
  │   ├── DeviceAdapterManager (设备适配)
  │   └── ProtocolAdapterRegistry (协议注册)
  ├── DeviceStorageManager (存储管理)
  └── DataPipeline (数据管道)
      └── ShadowCore (影子设备)
          └── ShadowDeviceOptimizer (优化器)
              ├── RTTManager
              ├── MTUManager
              └── GapOptimizer
```

## 📝 开发规范

1. **文件命名**: 使用小写字母和下划线,清晰表达职责
2. **包声明**: 所有文件都属于 `package core`
3. **导出规则**: 仅导出需要被外部包使用的类型和函数
4. **测试覆盖**: 每个主要组件都应有对应的测试文件
5. **注释规范**: 导出的类型和函数必须有文档注释

## 🔄 重构历史

- 2026-05-05: 创建组织结构文档,明确各组件职责
- 之前: ChannelManager 重构,拆分为多个协作组件
  - DriverManager: 驱动缓存和复用
  - StateCoordinator: 状态管理
  - CollectionScheduler: 采集调度
