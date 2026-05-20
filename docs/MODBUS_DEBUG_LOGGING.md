# Modbus 驱动调试日志说明

## 概述

本次更新为 Modbus 驱动增加了详细的结构化日志,帮助快速定位数据读取失败的问题。所有日志均以 `[Modbus]` 前缀标识,便于过滤和搜索。

---

## 日志层级与场景

### 1️⃣ **分组阶段日志** (Grouping Phase)

在点位被组织成读取组时产生,用于验证分组逻辑是否正确。

#### 日志格式

```
[Modbus] Created group in valid block: regType=HOLDING_REGISTER, startOffset=0, count=10 (covers 0-9), points=5
[Modbus]   - Point temp_sensor at address 40001
[Modbus]   - Point pressure at address 40003
[Modbus]   - Point humidity at address 40005
[Modbus]   - Point flow_rate at address 40007
[Modbus]   - Point level at address 40009
```

#### 关键信息

- **regType**: 寄存器类型 (HOLDING_REGISTER / INPUT_REGISTER)
- **startOffset**: 起始协议地址
- **count**: 读取的寄存器数量 (覆盖范围,不是实际点数)
- **covers**: 地址覆盖范围 [start-end]
- **points**: 该组包含的实际点位数量

#### 排查要点

✅ **正常情况**: `count >= points` (因为可能有空地址间隙)  
❌ **异常情况**: `count` 远大于 `points`,说明地址分布稀疏,应减小 `batch_size`

---

### 2️⃣ **采集周期开始日志** (Cycle Start)

```
[Modbus] Starting read cycle: totalPoints=20, activePoints=18, groups=4
```

#### 含义

- **totalPoints**: 配置文件中定义的所有点位
- **activePoints**: 本次实际尝试读取的点位 (排除冷却期中的点位)
- **groups**: 优化后的读取组数量

#### 排查要点

如果 `activePoints < totalPoints`,说明有些点位处于冷却期(之前连续失败),需要检查之前的错误日志。

---

### 3️⃣ **批量读取日志** (Batch Read)

#### 成功场景

```
[Modbus] Reading group: regType=HOLDING_REGISTER, startOffset=0, count=10, points=5
[Modbus] Group read SUCCESS: received 20 bytes for 10 registers (expected 20 bytes)
```

#### 失败场景

```
[Modbus] Reading group: regType=HOLDING_REGISTER, startOffset=0, count=10, points=5
[Modbus] Group read FAILED: regType=HOLDING_REGISTER, startOffset=0, count=10, error=context deadline exceeded, duration=5.002s
[Modbus] Group read timed out for HOLDING_REGISTER (offset=0, count=10), skipping fallback to avoid blocking
```

或

```
[Modbus] Group read FAILED: regType=HOLDING_REGISTER, startOffset=0, count=10, error=illegal data address, duration=0.050s
[Modbus] Attempting per-point fallback for 5 points in group (startOffset=0)
```

#### 排查要点

| 错误类型 | 可能原因 | 解决方案 |
|---------|---------|---------|
| `timeout` | 网络延迟、设备离线、总线拥堵 | 检查网络连接,增加超时时间 |
| `illegal data address` | 地址不存在、基址配置错误 | 启用探针探测有效地址范围 |
| `crc error` | 电磁干扰、接线松动 | 检查物理层连接 |

---

### 4️⃣ **单点回退读取日志** (Fallback Read)

当批量读取失败后,系统会逐个点位重试:

```
[Modbus] Fallback reading point temp_sensor: address=40001, offset=0, regCount=1
[Modbus] Point temp_sensor fallback read SUCCESS: value=25.5, quality=Good

[Modbus] Fallback reading point invalid_point: address=40099, offset=98, regCount=1
[Modbus] Point invalid_point fallback read FAILED: error=illegal data address
```

#### 排查要点

如果批量读取失败但单点读取成功,说明:
- 设备不支持大跨度连续读取
- 中间存在未实现的寄存器地址

**建议**: 减小 `batch_size` 配置参数

---

### 5️⃣ **点位解码日志** (Point Decode)

#### 成功解码

```
[Modbus] Decoding point temp_sensor: address=40001, protocolOffset=0, byteOffset=0, byteLength=2, totalBytes=20
[Modbus] Point temp_sensor DECODE SUCCESS: value=25.5, quality=Good, rawBytes=[0x00 0xFF]
```

#### 失败解码 - 字节长度不匹配

```
[Modbus] Decoding point pressure: address=40005, protocolOffset=4, byteOffset=8, byteLength=2, totalBytes=10
[Modbus] Point pressure DECODE FAILED: byte range [8:10] exceeds buffer size 10. Possible causes: device returned fewer registers than requested, or address gap in device
```

**分析**:
- 期望读取 10 个寄存器 (20字节),实际只收到 10 字节
- 点位 `pressure` 在偏移量 8 处,需要 2 字节,但缓冲区只有 10 字节
- **结论**: 设备返回的数据被截断

#### 失败解码 - 数据类型错误

```
[Modbus] Decoding point flow_rate: address=40007, protocolOffset=6, byteOffset=12, byteLength=4, totalBytes=20
[Modbus] Point flow_rate DECODE FAILED: dataType=float32, rawBytes=[0x00 0x00 0x00 0x00], error=invalid float32 encoding
```

**分析**:
- 原始字节全为零,可能是设备返回了无效数据
- 检查点位配置的 `data_type` 是否正确

---

### 6️⃣ **采集周期汇总日志** (Cycle Summary)

```
[Modbus] Read cycle completed: total=20, success=18, bad=2, quality=90.0%
```

#### 含义

- **total**: 本次周期尝试读取的点位总数
- **success**: 成功读取的点位数量
- **bad**: 失败的点位数量
- **quality**: 数据质量百分比

#### 排查要点

| 质量评分 | 状态 | 行动 |
|---------|------|------|
| 100% | ✅ 优秀 | 无需处理 |
| 90-99% | ⚠️ 良好 | 检查失败点位是否重要 |
| 70-89% | ❗ 一般 | 需要优化配置或检查设备 |
| <70% | 🚨 严重 | 立即排查通信问题 |

---

## 🔍 典型故障排查流程

### 场景 1: 部分点位持续失败

**症状**: 某些点位质量始终为 "Bad"

**排查步骤**:

1. 搜索日志中的失败点位:
   ```bash
   grep "Point.*DECODE FAILED" gateway.log
   ```

2. 查看具体错误:
   ```
   [Modbus] Point sensor_5 DECODE FAILED: byte range [12:14] exceeds buffer size 10
   ```

3. 检查分组日志:
   ```
   [Modbus] Created group: startOffset=0, count=5 (covers 0-4), points=3
   ```
   - 期望读取 5 个寄存器,但只有 3 个点位
   - 地址 2 和 3 可能是空的

4. **解决方案**: 
   - 方案 A: 减小 `batch_size` 到 3
   - 方案 B: 调整点位地址,使其更紧凑

---

### 场景 2: 整个组读取超时

**症状**: 大量点位同时失败,日志显示 timeout

```
[Modbus] Group read FAILED: error=context deadline exceeded, duration=5.002s
[Modbus] Group read timed out for HOLDING_REGISTER (offset=0, count=50), skipping fallback
```

**排查步骤**:

1. 检查网络设备状态:
   - Ping 设备 IP
   - 检查交换机端口状态

2. 检查并发请求:
   - 是否有多个通道同时访问同一设备?
   - 减少 `instruction_interval` 避免冲突

3. **解决方案**:
   - 增加超时时间配置
   - 减小 `batch_size` 降低单次请求负载
   - 增加轮询间隔

---

### 场景 3: Illegal Data Address 错误

**症状**: 设备返回异常码 2

```
[Modbus] Group read FAILED: error=modbus exception 2 (illegal data address)
[Modbus] Point sensor_10 fallback read FAILED: error=illegal data address
```

**排查步骤**:

1. 确认地址格式:
   ```yaml
   # 错误: 使用人类可读地址但未设置基址
   point:
     address: "40010"  # 期望协议地址 9
   
   # 正确: 直接使用协议地址
   point:
     address: "9"
   ```

2. 运行地址探针:
   ```bash
   # 调用 API 触发探针
   curl -X POST http://localhost:8080/api/v1/channels/{channel_id}/probe
   ```

3. **解决方案**:
   - 修正点位地址配置
   - 使用探针自动发现有效地址范围

---

## 📊 日志级别建议

### 开发/调试环境

保持当前详细日志级别,便于问题诊断。

### 生产环境

如果日志量过大,可以考虑:

1. **降低频率**: 只在首次分组或配置变更时输出详细信息
2. **条件日志**: 仅在出现错误时输出详细上下文
3. **采样日志**: 每 N 个周期输出一次汇总

---

## 🛠️ 日志过滤命令

### Linux/macOS

```bash
# 查看所有 Modbus 日志
tail -f gateway.log | grep "\[Modbus\]"

# 只看失败日志
tail -f gateway.log | grep "\[Modbus\].*FAILED"

# 只看特定通道
tail -f gateway.log | grep "\[Modbus\].*channel_id=modbus_tcp_1"

# 统计质量评分
grep "Read cycle completed" gateway.log | tail -20 | awk '{print $NF}'
```

### Windows PowerShell

```powershell
# 实时查看 Modbus 日志
Get-Content gateway.log -Wait | Select-String "\[Modbus\]"

# 查找失败记录
Get-Content gateway.log | Select-String "\[Modbus\].*FAILED"

# 统计最近 100 个周期的平均质量
Get-Content gateway.log | Select-String "Read cycle completed" | Select-Object -Last 100 | ForEach-Object { $_.Line -replace '.*quality=(\d+\.\d+)%.+', '$1' } | Measure-Object -Average
```

---

## 💡 最佳实践

1. **定期审查日志**: 每周检查一次质量评分趋势
2. **设置告警**: 当质量评分低于 80% 时触发告警
3. **保留历史日志**: 至少保留 7 天的日志用于回溯分析
4. **文档化配置**: 记录每个设备的 `batch_size` 和 `instruction_interval` 最优值

---

## 📝 版本历史

- **v2.4** (2026-05-20): 新增结构化调试日志,支持快速故障定位
- **v2.3**: 基础日志功能
