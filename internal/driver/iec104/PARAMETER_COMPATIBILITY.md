# IEC 104 参数兼容性说明

## 📋 问题背景

前端传递的IEC 104配置参数使用了**IEC 60870-5-104标准参数名**和**驼峰命名**，而后端驱动期望使用**完整的描述性参数名**。

### 前端传来的参数格式

```json
{
  "commonAddress": 1,      // 驼峰命名
  "t0": 30,                // IEC104标准参数名
  "timeout": 10000,        // ✅ 通用超时
  "t1": 15,                // IEC104标准参数名
  "t3": 20,                // IEC104标准参数名
  "t2": 10,                // IEC104标准参数名
  "k": 12,                 // IEC104标准参数名
  "max_retries": 3,        // ✅ 完整参数名
  "w": 8,                  // IEC104标准参数名
  "retry_interval": 1000,  // ✅ 完整参数名
  "ip": "192.168.1.1",     // ✅ 通用参数
  "port": 2404             // ✅ 通用参数
}
```

## 🔧 解决方案

后端驱动已实现**自动参数兼容**，支持以下三种命名方式：

### 1. IEC 104 标准参数名（推荐用于专业场景）

| 参数名 | 含义 | 单位 | 默认值 | 标准范围 |
|--------|------|------|--------|----------|
| `t0` | 连接建立超时 | 秒 | 30 | 1-300 |
| `t1` | 发送超时 | 秒 | 15 | 1-255 |
| `t2` | 接收超时 | 秒 | 10 | 1-255 |
| `t3` | 心跳测试间隔 | 秒 | 20 | 1-300 |
| `k` | 最大未确认帧数 | - | 12 | 1-32767 |
| `w` | 最大未接收帧数 | - | 8 | 1-32767 |

### 2. 完整描述性参数名（推荐用于配置文件）

| 参数名 | 含义 | 单位 | 默认值 |
|--------|------|------|--------|
| `connect_timeout` | TCP连接超时 | 秒 | 30 |
| `send_timeout` | 数据发送超时 | 秒 | 15 |
| `receive_timeout` | 数据接收超时 | 秒 | 10 |
| `test_interval` | 链路测试间隔 | 秒 | 20 |
| `max_unconfirmed_frames` | 最大未确认I帧数 | - | 12 |
| `max_unreceived_frames` | 最大未接收I帧数 | - | 8 |

### 3. 驼峰命名（前端友好）

| 参数名 | 对应后端参数 | 说明 |
|--------|-------------|------|
| `commonAddress` | `common_address` | 公共地址 |

## 📊 参数优先级规则

当同时提供多种命名时，按以下优先级处理：

```
完整参数名 > IEC104标准参数名 > 驼峰命名
```

**示例：**
```json
{
  "t0": 30,                    // 低优先级
  "connect_timeout": 60,       // 高优先级，最终使用 60
  "commonAddress": 1,          // 唯一选项，使用 1
  "common_address": 2          // 如果存在，优先使用 2
}
```

## 💡 使用示例

### 示例1：前端API调用（使用IEC104标准参数）

```javascript
// Vue/React 前端代码
const config = {
  ip: "192.168.1.1",
  port: 2404,
  commonAddress: 1,
  t0: 30,    // 连接超时
  t1: 15,    // 发送超时
  t2: 10,    // 接收超时
  t3: 20,    // 心跳间隔
  k: 12,     // 最大未确认帧
  w: 8,      // 最大未接收帧
  max_retries: 3,
  retry_interval: 1000
};

await axios.post('/api/channels', {
  id: "iec104_channel",
  name: "变电站通道",
  protocol: "iec104",
  enable: true,
  config: config
});
```

### 示例2：YAML配置文件（使用完整参数名）

```yaml
channels:
  - id: iec104_substation
    name: "变电站IEC104"
    protocol: iec104
    enable: true
    config:
      ip: "192.168.1.100"
      port: 2404
      common_address: 1
      connect_timeout: 30
      send_timeout: 15
      receive_timeout: 10
      test_interval: 20
      max_unconfirmed_frames: 12
      max_unreceived_frames: 8
      max_retries: 3
      retry_interval: 1000
```

### 示例3：混合使用（不推荐但支持）

```json
{
  "ip": "192.168.1.1",
  "port": 2404,
  "commonAddress": 1,        // 驼峰命名
  "t0": 30,                  // IEC104标准
  "send_timeout": 15,        // 完整参数名
  "t2": 10,                  // IEC104标准
  "test_interval": 20,       // 完整参数名
  "k": 12,                   // IEC104标准
  "max_unreceived_frames": 8 // 完整参数名
}
```

## 🔍 技术实现

在 `internal/driver/iec104/iec104.go` 的 `Init()` 函数中实现了参数兼容逻辑：

```go
// 解析连接超时（优先使用 connect_timeout，兼容 t0）
if connectTimeout, ok := cfg.Config["connect_timeout"]; ok {
    // 使用完整参数名
    d.connectTimeout = time.Duration(connectTimeout) * time.Second
} else if t0, ok := cfg.Config["t0"]; ok {
    // 降级使用IEC104标准参数名
    d.connectTimeout = time.Duration(t0) * time.Second
}
if d.connectTimeout == 0 {
    d.connectTimeout = 30 * time.Second // 默认值
}
```

同样的逻辑应用于所有参数：
- `common_address` / `commonAddress`
- `connect_timeout` / `t0`
- `send_timeout` / `t1`
- `receive_timeout` / `t2`
- `test_interval` / `t3`
- `max_unconfirmed_frames` / `k`
- `max_unreceived_frames` / `w`

## ⚠️ 注意事项

1. **参数单位一致性**
   - 超时参数（t0/t1/t2/connect_timeout等）单位为**秒**
   - `timeout` 和 `retry_interval` 单位为**毫秒**
   - 不要混淆单位！

2. **参数合理性检查**
   - 建议 `t1 < t0`（发送超时 < 连接超时）
   - 建议 `t2 < t1`（接收超时 < 发送超时）
   - 建议 `k > w`（未确认帧数 > 未接收帧数）

3. **性能调优建议**
   - 局域网环境：可适当减小超时时间（t0=10, t1=5, t2=3）
   - 广域网环境：建议增大超时时间（t0=60, t1=30, t2=20）
   - 高负载场景：可增大 k 和 w 值提升吞吐量

## 📚 参考资料

- IEC 60870-5-104:2006 标准文档
- 《电力系统远动通信协议》第5章
- [IEC 104协议详解](https://example.com/iec104-parameters)

---

**更新日期**: 2026-05-08  
**版本**: v1.1.0 (增加参数兼容性)  
**维护者**: Edge Gateway Team
