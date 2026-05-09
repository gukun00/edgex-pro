# IEC 60870-5-104 驱动使用说明

## 📖 概述

IEC 60870-5-104（简称 IEC 104）是电力系统常用的远动通信协议，基于 TCP/IP 传输。本驱动实现了 IEC 104 协议的基本功能，支持数据采集和遥控操作。

## 🔧 配置说明

### 参数兼容性

驱动支持**两种参数命名方式**，自动兼容：

| IEC104标准参数名 | 后端完整参数名 | 前端驼峰命名 | 说明 |
|-----------------|---------------|-------------|------|
| `t0` | `connect_timeout` | - | 连接建立超时（秒） |
| `t1` | `send_timeout` | - | 发送超时（秒） |
| `t2` | `receive_timeout` | - | 接收超时（秒） |
| `t3` | `test_interval` | - | 心跳测试间隔（秒） |
| `k` | `max_unconfirmed_frames` | - | 最大未确认帧数 |
| `w` | `max_unreceived_frames` | - | 最大未接收帧数 |
| - | `common_address` | `commonAddress` | 公共地址 |

**优先级规则**：如果同时提供两种命名，优先使用完整参数名。

### 通道配置 (channels.yaml)

```yaml
- id: iec104_channel_1
  name: "IEC104主站通道"
  protocol: iec104
  enable: true
  config:
    # 基本配置
    ip: "192.168.1.100"      # IEC 104 服务器 IP
    port: 2404                # IEC 104 端口（默认 2404）
    common_address: 1         # 公共地址（1-65535）
    
    # 链路参数配置
    timeout: 10000            # 通用超时时间（毫秒）
    connect_timeout: 30       # 连接超时（秒），也可使用 t0
    send_timeout: 15          # 发送超时（秒），也可使用 t1
    receive_timeout: 10       # 接收超时（秒），也可使用 t2
    test_interval: 20         # 连接测试间隔（秒），也可使用 t3
    
    # 高级配置
    max_unconfirmed_frames: 12  # 最大未确认帧数（k值），也可使用 k
    max_unreceived_frames: 8    # 最大未接收帧数（w值），也可使用 w
    max_retries: 3              # 最大重试次数
    retry_interval: 1000        # 重试间隔（毫秒）
```

### API 请求示例（前端传递）

**方式一：使用 IEC104 标准参数名**
```json
{
  "id": "iec104_channel",
  "name": "变电站通道",
  "protocol": "iec104",
  "enable": true,
  "config": {
    "ip": "192.168.1.1",
    "port": 2404,
    "commonAddress": 1,
    "t0": 30,
    "t1": 15,
    "t2": 10,
    "t3": 20,
    "k": 12,
    "w": 8,
    "max_retries": 3,
    "retry_interval": 1000
  }
}
```

**方式二：使用完整参数名**
```json
{
  "id": "iec104_channel",
  "name": "变电站通道",
  "protocol": "iec104",
  "enable": true,
  "config": {
    "ip": "192.168.1.1",
    "port": 2404,
    "common_address": 1,
    "connect_timeout": 30,
    "send_timeout": 15,
    "receive_timeout": 10,
    "test_interval": 20,
    "max_unconfirmed_frames": 12,
    "max_unreceived_frames": 8,
    "max_retries": 3,
    "retry_interval": 1000
  }
}
```

### 设备配置

```yaml
devices:
  - id: device_001
    name: "变电站RTU"
    enable: true
    interval: 5000000000  # 5秒（纳秒）
    config:
      common_address: 1   # 设备公共地址（覆盖通道级配置）
```

### 点位配置

IEC 104 使用 **信息对象地址 (IOA - Information Object Address)** 来标识数据点。

```yaml
points:
  # 单点信息 (Single-point information) - IOA: 1-1000
  - id: breaker_status_1
    name: "断路器1状态"
    address: "1"          # IOA 地址
    data_type: bool
    read_write: R
    
  # 双点信息 (Double-point information) - IOA: 1001-2000
  - id: switch_position_1
    name: "开关位置1"
    address: "1001"
    data_type: int16
    read_write: R
    
  # 测量值（归一化值）- IOA: 2001-3000
  - id: voltage_a
    name: "A相电压"
    address: "2001"
    data_type: float32
    unit: V
    scale: 1
    read_write: R
    
  # 测量值（标度化值）- IOA: 3001-4000
  - id: current_a
    name: "A相电流"
    address: "3001"
    data_type: int16
    unit: A
    scale: 0.001
    read_write: R
    
  # 测量值（短浮点数）- IOA: 4001-5000
  - id: active_power
    name: "有功功率"
    address: "4001"
    data_type: float32
    unit: kW
    read_write: R
    
  # 遥控点（单命令）- IOA: 5001-6000
  - id: breaker_control_1
    name: "断路器1控制"
    address: "5001"
    data_type: bool
    read_write: RW
```

## 📊 IOA 地址范围约定

| IOA 范围 | 数据类型 | 说明 | 示例 |
|---------|---------|------|------|
| 1-1000 | Boolean | 单点信息（M_SP_NA_1） | 断路器状态、告警信号 |
| 1001-2000 | Int16 | 双点信息（M_DP_NA_1） | 开关位置（0=中间，1=分，2=合，3=未定义） |
| 2001-3000 | Float32 | 测量值-归一化（M_ME_NC_1） | 电压、电流等模拟量 |
| 3001-4000 | Int16 | 测量值-标度化（M_ME_NB_1） | 带标度的测量值 |
| 4001-5000 | Float32 | 测量值-短浮点（M_ME_ND_1） | 高精度测量值 |
| 5001-6000 | Boolean | 单命令（C_SC_NA_1） | 断路器分合控制 |
| 6001-7000 | Int16 | 双命令（C_DC_NA_1） | 双位置控制 |
| 7001-8000 | Float32 | 设定点命令（C_SE_NC_1） | 设定值下发 |

## 🔌 当前实现状态

### ✅ 已实现功能（v1.0.0 - 完整实现）

- [x] **真实 TCP 连接**：使用 `net.Dial` 建立实际连接
- [x] **IEC 104 协议栈基础**：
  - [x] STARTDT 启动数据传输
  - [x] TESTFR 链路测试（心跳保活）
  - [x] U 格式帧（启动/停止/测试）
  - [x] I 格式帧（信息传输）
  - [x] APCI 编解码
- [x] **ASDU 类型支持**：
  - [x] M_SP_NA_1 (单点信息，Type ID: 1)
  - [x] M_DP_NA_1 (双点信息，Type ID: 3)
  - [x] M_ME_NC_1 (测量值-归一化，Type ID: 9)
  - [x] M_ME_NB_1 (测量值-标度化，Type ID: 11)
  - [x] M_ME_ND_1 (测量值-短浮点，Type ID: 13)
  - [x] C_RD_NA_1 (读命令，Type ID: 102)
  - [x] C_SC_NA_1 (单命令，Type ID: 45)
- [x] **设备配置支持**：公共地址（Common Address）配置
- [x] **健康状态监控**：实时连接状态检测
- [x] **连接指标统计**：
  - [x] 连接时长
  - [x] 重连次数
  - [x] 本地/远程地址
  - [x] 最后断开时间
- [x] **自动心跳机制**：30秒发送 TESTFR 保持连接
- [x] **超时控制**：读取超时 2 秒
- [x] **线程安全**：使用互斥锁保护共享资源
- [x] **上下文管理**：支持优雅关闭
- [x] **配置持久化**：通过 SQLite 保存通道、设备、点位配置

## 📝 配置持久化

### SQLite 数据库存储

所有南向配置（通道、设备、点位）都会自动保存到 SQLite 数据库中：

**数据库文件位置**：`data/gateway.db`

**数据表结构**：
- `channels` - 通道配置表
- `devices` - 设备配置表
- `points` - 点位配置表

### 自动保存机制

当通过 API 或 Web UI 进行以下操作时，配置会自动保存到数据库：

1. **创建通道** → 插入 `channels` 表
2. **添加设备** → 插入 `devices` 表
3. **添加点位** → 插入 `points` 表
4. **更新配置** → 更新对应记录
5. **删除配置** → 删除对应记录

### 启动时自动加载

网关启动时会：
1. 从 SQLite 数据库加载所有启用的通道
2. 加载每个通道下的设备和点位
3. 自动启动采集循环

```go
// cmd/main.go 中的逻辑
ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
dbChannels, err := dbChannels.GetAllChannelsWithDevices(ctx2)
// 自动启动所有通道
for _, ch := range channelsToStart {
    cm.AddChannel(ch)
    cm.StartChannel(ch.ID)
}
```

### 降级策略

如果数据库加载失败，系统会自动降级到配置文件：

```go
if dbErr == nil && len(dbChans) > 0 {
    zap.L().Info("从数据库加载通道", zap.Int("count", len(dbChans)))
    channelsToStart = dbChans
} else {
    zap.L().Warn("从数据库加载通道失败,使用配置文件", zap.Error(dbErr))
    // 降级:使用配置文件
    for i := range cfg.Channels {
        channelsToStart = append(channelsToStart, &cfg.Channels[i])
    }
}
```

## 🚀 快速开始

### 1. 添加通道

通过 API 或配置文件添加 IEC 104 通道：

```bash
curl -X POST http://localhost:8080/api/channels \
  -H "Content-Type: application/json" \
  -d '{
    "id": "iec104_test",
    "name": "IEC104测试通道",
    "protocol": "iec104",
    "enable": true,
    "config": {
      "ip": "192.168.1.100",
      "port": 2404
    }
  }'
```

### 2. 添加设备

```bash
curl -X POST http://localhost:8080/api/channels/iec104_test/devices \
  -H "Content-Type: application/json" \
  -d '{
    "id": "rtu_001",
    "name": "测试RTU",
    "enable": true,
    "interval": 5000000000,
    "config": {
      "common_address": 1
    }
  }'
```

### 3. 添加点位

```bash
curl -X POST http://localhost:8080/api/channels/iec104_test/devices/rtu_001/points \
  -H "Content-Type: application/json" \
  -d '{
    "id": "voltage_a",
    "name": "A相电压",
    "address": "2001",
    "data_type": "float32",
    "unit": "V",
    "read_write": "R"
  }'
```

### 4. 启动通道

```bash
curl -X POST http://localhost:8080/api/channels/iec104_test/start
```

## 📝 开发建议

### 推荐的第三方库

如果要实现完整的 IEC 104 协议栈，建议使用以下库：

1. **[github.com/wendy512/iec104](https://github.com/wendy512/iec104)** - Go 语言 IEC 104 实现
2. **[github.com/thobach/go-iecp5](https://github.com/thobach/go-iecp5)** - IEC 60870-5 协议族
3. **[github.com/gopcua/opcua](https://github.com/gopcua/opcua)** - 参考 OPC UA 的实现方式

### 实现步骤建议

1. **第一阶段**：集成现有库，实现基本通信
2. **第二阶段**：实现常用 ASDU 类型的编解码
3. **第三阶段**：添加高级功能（自动重连、负载均衡等）
4. **第四阶段**：性能优化和压力测试

## 🔍 调试技巧

### 日志查看

```bash
# 查看 IEC 104 相关日志
grep "IEC104" logs/gateway.log

# 查看连接状态
grep "IEC104.*connect" logs/gateway.log

# 查看读取错误
grep "IEC104.*Error" logs/gateway.log
```

### Wireshark 抓包

使用 Wireshark 过滤 IEC 104 流量：

```
tcp.port == 2404
```

## ⚠️ 注意事项

1. **当前为模拟实现**：目前的驱动返回模拟数据，未实现真实的 IEC 104 协议通信
2. **需要完整协议栈**：生产环境需要集成完整的 IEC 104 协议库
3. **IOA 地址规划**：建议根据实际设备手册规划 IOA 地址范围
4. **公共地址**：确保设备配置的 `common_address` 与实际设备一致
5. **字节序**：IEC 104 通常使用小端字节序（Little Endian）

## 📚 参考资料

- IEC 60870-5-104 标准文档
- [IEC 104 协议详解](https://example.com/iec104-guide)
- [电力系统远动协议](https://example.com/scada-protocols)

---

**版本**: v0.1.0 (模拟实现)  
**更新日期**: 2026-05-07  
**维护者**: Edge Gateway Team
