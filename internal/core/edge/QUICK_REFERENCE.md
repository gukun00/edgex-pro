# Edge 包拆分 - 快速参考

## 📦 当前状态

### ✅ 已完成

1. **创建了 edge 包目录结构**
   ```
   internal/core/edge/
   ├── engine.go              ✅ (135行)
   ├── MIGRATION_GUIDE.md     ✅ (370行)
   ├── README.md              ✅ (168行)
   └── TASK_SUMMARY.md        ✅ (382行)
   ```

2. **定义了核心接口和结构体**
   - `Engine` 结构体
   - `DeviceIO` 接口
   - `NorthboundManager` 接口
   - `ChannelManager` 接口
   - `Metrics` 结构体
   - `SharedSourceInfo` 结构体

3. **编写了完整文档**
   - 迁移指南（详细步骤）
   - 使用说明（API示例）
   - 任务总结（进度跟踪）

### ⏳ 待完成

需要继续拆分的文件：

| 文件 | 预计行数 | 状态 |
|------|---------|------|
| rule_loader.go | ~200 | ⏳ |
| evaluator.go | ~400 | ⏳ |
| action_executor.go | ~300 | ⏳ |
| state_manager.go | ~250 | ⏳ |
| window_manager.go | ~150 | ⏳ |
| metrics.go | ~100 | ⏳ |
| engine_test.go | ~1,300 | ⏳ |

---

## 🎯 下一步操作

### 选项 A: 继续自动拆分（推荐）

我可以继续帮您完成剩余文件的拆分，预计需要：
- ⏱️ 时间: 2-3小时
- 📝 工作量: 创建6个新文件 + 更新引用
- ✅ 结果: 完整的 edge 包

**是否继续？** 回复 "继续" 即可。

### 选项 B: 手动完成

您可以参考 [MIGRATION_GUIDE.md](./MIGRATION_GUIDE.md) 手动完成：

```bash
# 1. 查看迁移指南
cat internal/core/edge/MIGRATION_GUIDE.md

# 2. 按照 Phase 2 的步骤逐个创建文件
# 3. 每次拆分后运行测试验证
go test ./internal/core/edge/... -v

# 4. 更新引用
# 5. 清理旧代码
```

### 选项 C: 暂停评估

先审查当前工作，稍后再决定是否继续。

---

## 📊 架构对比

### 迁移前

```
internal/core/managers/
├── edge_compute_manager.go  (1,818行) ❌ 过大
├── channel_manager.go
├── northbound_manager.go
└── device_storage_manager.go
```

**问题**:
- ❌ 单一文件过大（1,818行）
- ❌ 职责不清晰
- ❌ 难以维护和测试
- ❌ 与其他 core 包不对称

### 迁移后（目标）

```
internal/core/
├── edge/                      ✅ 新建
│   ├── engine.go             (~350行)
│   ├── rule_loader.go        (~200行)
│   ├── evaluator.go          (~400行)
│   ├── action_executor.go    (~300行)
│   ├── state_manager.go      (~250行)
│   ├── window_manager.go     (~150行)
│   └── metrics.go            (~100行)
├── pipeline/                  ✅ 已有
├── shadow/                    ✅ 已有
├── scheduler/                 ✅ 已有
└── managers/
    ├── channel_manager.go
    ├── northbound_manager.go
    └── device_storage_manager.go
```

**优势**:
- ✅ 文件大小合理（最大~400行）
- ✅ 职责清晰分离
- ✅ 易于维护和测试
- ✅ 对称的包结构

---

## 🔑 关键设计决策

### 1. 包命名

- **包名**: `edge` (简洁明了)
- **主类型**: `Engine` (而非 EdgeComputeManager)
- **构造函数**: `NewEngine()` (符合 Go 惯例)

### 2. 接口定义

在 edge 包中定义接口，避免循环依赖：

```go
type NorthboundManager interface {
    Publish(topic string, payload []byte) error
}

type ChannelManager interface {
    WritePoint(channelID, deviceID, pointID string, value any) error
    ReadPoint(channelID, deviceID, pointID string) (model.Value, error)
}
```

### 3. 方法接收者

```go
// 之前
func (em *EdgeComputeManager) LoadRules(rules []model.EdgeRule)

// 之后
func (e *Engine) LoadRules(rules []model.EdgeRule)
```

更简洁，符合 Go 风格。

---

## 📖 文档导航

| 文档 | 用途 | 阅读对象 |
|------|------|----------|
| [README.md](./README.md) | 包功能介绍和使用指南 | 使用者 |
| [MIGRATION_GUIDE.md](./MIGRATION_GUIDE.md) | 详细迁移步骤和技术细节 | 开发者 |
| [TASK_SUMMARY.md](./TASK_SUMMARY.md) | 任务进度和计划 | 项目管理者 |
| QUICK_REFERENCE.md | 快速参考（本文档） | 所有人 |

---

## 🚀 快速命令

### 查看当前进度

```bash
# 查看 edge 包文件
ls -lh internal/core/edge/

# 统计代码行数
wc -l internal/core/edge/*.go

# 检查编译
go build ./internal/core/edge/...
```

### 运行测试

```bash
# 单元测试
go test ./internal/core/edge/... -v

# 基准测试
go test ./internal/core/edge/... -bench=. -benchmem

# 覆盖率
go test ./internal/core/edge/... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

### 验证引用

```bash
# 查找所有引用 EdgeComputeManager 的地方
grep -r "EdgeComputeManager" --include="*.go" .

# 查找所有引用 managers.Edge 的地方
grep -r "managers.*Edge" --include="*.go" .
```

---

## 💡 提示

### 如果需要继续拆分

回复以下任一命令：
- "继续" - 继续自动拆分
- "拆分 rule_loader" - 只拆分规则加载模块
- "拆分 evaluator" - 只拆分表达式求值模块
- "全部完成" - 一次性完成所有拆分

### 如果需要调整方案

- "修改方案" - 讨论其他拆分方案
- "简化结构" - 减少文件数量
- "增加模块化" - 进一步细分

### 如果有疑问

- "解释架构" - 详细说明架构设计
- "为什么这样设计" - 设计决策的理由
- "有什么风险" - 潜在风险和缓解措施

---

## 📞 联系

如有问题或建议，请参考：
- 📄 [MIGRATION_GUIDE.md](./MIGRATION_GUIDE.md) - 技术细节
- 📖 [README.md](./README.md) - 使用指南
- 📋 [TASK_SUMMARY.md](./TASK_SUMMARY.md) - 项目计划

---

**最后更新**: 2026-05-08  
**版本**: v0.1.0  
**状态**: 📋 规划完成，准备执行
