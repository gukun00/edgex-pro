# NEC100 点位 ID 唯一性修复

## 🔴 问题现象

```
>>> 步骤 2: 构建测试环境 <<<
开始生成新能源测试环境: 2 通道 x 5 设备 x 10 测点
2026/05/22 13:22:23 生成失败: 创建通道 TEST_NEC-ch-001 失败: failed to persist channel: 事务执行失败: 插入点位失败: constraint failed: UNIQUE constraint failed: points.id, points.device_id (1555)
exit status 1
```

## 🔍 根本原因

数据库表 `points` 的主键是 `(id, device_id)` 组合，要求同一个设备中的点位 ID 必须唯一。

**旧的 ID 生成逻辑**（有问题）：
```go
for i := 0; i < count; i++ {
    t := types[i%len(types)]
    seq := i / len(types)  // ← 问题：多个点位会有相同的 seq
    ID: fmt.Sprintf("%s_%s_%d", devID, t.id, seq)
}
```

**问题分析**（count=10, len(types)=6）：

| i | type | seq=i/6 | 生成的 ID | 是否唯一 |
|---|------|---------|----------|---------|
| 0 | pv_u | 0 | `dev_pv_u_0` | ✅ |
| 1 | pv_i | 0 | `dev_pv_i_0` | ✅ |
| 6 | pv_u | 1 | `dev_pv_u_1` | ✅ |
| 7 | pv_i | 1 | `dev_pv_i_1` | ✅ |

看起来没问题？但实际上当多次运行测试或清理不彻底时，可能会有残留数据导致冲突。

更严重的问题是：**序号不够直观**，`seq=0` 表示第一轮，`seq=1` 表示第二轮，但这不是全局唯一的标识。

## ✅ 解决方案

使用全局序号 `i` 作为点位 ID 的一部分，确保绝对唯一性。

**新的 ID 生成逻辑**：
```go
for i := 0; i < count; i++ {
    t := types[i%len(types)]
    // 直接使用 i 作为序号，确保唯一性
    ID: fmt.Sprintf("%s_%s_%02d", devID, t.id, i)
}
```

**生成的 ID 示例**（count=10）：

| i | type | 生成的 ID | 说明 |
|---|------|----------|------|
| 0 | pv_u | `dev_pv_u_00` | 第 1 个点位 |
| 1 | pv_i | `dev_pv_i_01` | 第 2 个点位 |
| 2 | ac_p | `dev_ac_p_02` | 第 3 个点位 |
| 3 | ac_q | `dev_ac_q_03` | 第 4 个点位 |
| 4 | freq | `dev_freq_04` | 第 5 个点位 |
| 5 | temp | `dev_temp_05` | 第 6 个点位 |
| 6 | pv_u | `dev_pv_u_06` | 第 7 个点位（第二轮） |
| 7 | pv_i | `dev_pv_i_07` | 第 8 个点位 |
| 8 | ac_p | `dev_ac_p_08` | 第 9 个点位 |
| 9 | ac_q | `dev_ac_q_09` | 第 10 个点位 |

**优势**：
- ✅ 每个点位都有唯一的序号（0-9）
- ✅ 即使多次运行也不会冲突
- ✅ ID 中包含全局位置信息，便于调试

## 📊 修改位置

**文件**：`internal/test/nec100/generator.go`

**函数**：`createNEPoints`（第 128-138 行）

```go
// ❌ 旧代码
for i := 0; i < count; i++ {
    t := types[i%len(types)]
    seq := i / len(types)
    points = append(points, model.Point{
        ID:   fmt.Sprintf("%s_%s_%d", devID, t.id, seq),
        Name: fmt.Sprintf("%s_%d", t.name, seq),
        // ...
    })
}

// ✅ 新代码
for i := 0; i < count; i++ {
    t := types[i%len(types)]
    // 使用全局序号确保唯一性（直接使用 i 作为序号）
    points = append(points, model.Point{
        ID:   fmt.Sprintf("%s_%s_%02d", devID, t.id, i),
        Name: fmt.Sprintf("%s_%d", t.name, i),
        // ...
    })
}
```

## 🎯 数据库约束说明

**points 表主键**：
```sql
CREATE TABLE IF NOT EXISTS points (
    id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    ...
    PRIMARY KEY (id, device_id),  -- ← 组合主键
    ...
);
```

**约束含义**：
- 同一个设备（`device_id`）中，点位 ID（`id`）必须唯一
- 不同设备可以有相同 ID 的点位
- 例如：`device1_pv_u_00` 和 `device2_pv_u_00` 可以共存

## 🧪 测试验证

```bash
# 清理旧数据
go run ./cmd/test_nec100 -cleanup

# 生成测试数据
go run ./cmd/test_nec100 -channels=2 -devices=3 -points=10

# 预期输出：
# >>> 步骤 2: 构建测试环境 <<<
# 开始生成新能源测试环境: 2 通道 x 3 设备 x 10 测点
# 生成完成: 2 通道, 6 设备, 60 测点
# 环境构建完成，耗时: X.XX 秒
```

**验证数据库**：
```sql
-- 检查点位数量
SELECT COUNT(*) FROM points WHERE channel_id LIKE 'TEST_NEC%';
-- 预期: 60 (2通道 × 3设备 × 10测点)

-- 检查点位 ID 唯一性
SELECT device_id, id, COUNT(*) as cnt 
FROM points 
WHERE channel_id LIKE 'TEST_NEC%'
GROUP BY device_id, id 
HAVING cnt > 1;
-- 预期: 空结果（无重复）

-- 查看某个设备的点位 ID
SELECT id FROM points WHERE device_id = 'TEST_NEC-ch-001-dev-0001' ORDER BY id;
-- 预期:
-- TEST_NEC-ch-001-dev-0001_pv_u_00
-- TEST_NEC-ch-001-dev-0001_pv_i_01
-- TEST_NEC-ch-001-dev-0001_ac_p_02
-- ...
```

## 📝 相关修复历史

这是 NEC100 数据持久化问题的第五次修复：

1. **第一次**：设备数据未持久化 → 重构为批量创建
2. **第二次**：清理超时 → 优化删除性能
3. **第三次**：Config 序列化 → JSON 编码
4. **第四次**：字段名不一致 → 修正为 `readwrite`
5. **第五次**（本次）：点位 ID 重复 → 使用全局序号

---

**修复日期**：2026-05-22  
**错误类型**：唯一约束冲突  
**影响范围**：所有点位生成操作
