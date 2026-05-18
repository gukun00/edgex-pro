# 南向点位配置组件

## 概述

这个目录包含了按协议分离的南向点位配置组件，用于替代 PointList.vue 中的大型单体对话框。

## 目录结构

```
src/components/point/
├── ModbusPointConfig.vue      # Modbus 协议配置
├── BacnetPointConfig.vue      # BACnet 协议配置（待实现）
├── OpcuaPointConfig.vue       # OPC UA 协议配置（待实现）
├── S7PointConfig.vue          # S7 协议配置（待实现）
├── Dlt645PointConfig.vue      # DLT645 协议配置（待实现）
├── index.js                   # 统一导出
└── README.md                  # 本文档
```

## 设计理念

### 为什么需要组件化？

1. **可维护性**：PointList.vue 已经超过 3600 行，难以维护
2. **可扩展性**：新增协议需要修改主文件，容易引入 bug
3. **可测试性**：独立组件更容易进行单元测试
4. **团队协作**：不同开发者可以并行开发不同协议

### 组件职责

每个协议配置组件负责：
- 渲染协议特定的表单字段
- 处理协议特定的验证逻辑
- 生成协议特定的地址格式
- 通过 props 和 events 与父组件通信

## 使用方法

### 在 PointConfigDialog 中使用

```vue
<template>
  <component 
    :is="protocolComponent" 
    :form="pointDialog.form"
    :register-type="pointDialog.registerType"
    :register-index="pointDialog.registerIndex"
    @update:register-type="val => pointDialog.registerType = val"
    @update:register-index="val => pointDialog.registerIndex = val"
  />
</template>

<script setup>
import { computed } from 'vue'
import { ModbusPointConfig } from '@/components/point'

const protocolComponent = computed(() => {
  const components = {
    'modbus-tcp': ModbusPointConfig,
    'modbus-rtu': ModbusPointConfig,
    // ... 其他协议
  }
  return components[props.protocol] || null
})
</script>
```

## 组件接口规范

### Props

每个协议配置组件应该接收：
- `form`: Object - 点位表单数据对象
- 协议特定的状态变量（如 registerType, registerIndex 等）

### Events

每个协议配置组件应该触发：
- `update:*` 事件来更新父组件的状态
- 地址更新时触发相应的回调

## 开发新协议组件的步骤

1. 创建新的 Vue 文件：`XXXPointConfig.vue`
2. 实现协议特定的表单字段
3. 实现地址生成逻辑
4. 在 `index.js` 中导出组件
5. 在 PointConfigDialog 中注册使用

## 示例：ModbusPointConfig

ModbusPointConfig 展示了如何：
- 使用 v-model 双向绑定
- 根据寄存器类型动态计算地址范围
- 自动生成 Modbus 地址格式
- 处理验证错误提示

## 迁移计划

### 第一阶段（已完成）
- ✅ 创建组件目录结构
- ✅ 实现 ModbusPointConfig 作为示例
- ✅ 创建索引文件和文档

### 第二阶段（进行中）
- ⏳ 在 PointList.vue 中集成第一个组件
- ⏳ 测试功能完整性
- ⏳ 优化组件接口

### 第三阶段（待开始）
- ⏳ 逐步迁移其他协议
- ⏳ 删除 PointList.vue 中的旧代码
- ⏳ 完善文档和注释

## 注意事项

1. **保持向后兼容**：确保重构后的功能与原有一致
2. **渐进式迁移**：一次迁移一个协议，确保稳定性
3. **充分测试**：每个协议迁移后都要进行全面测试
4. **文档同步**：及时更新相关文档

## 贡献指南

如果你要添加新的协议配置组件：
1. 参考 ModbusPointConfig.vue 的结构
2. 遵循相同的 props/events 命名规范
3. 添加必要的注释和文档
4. 在 index.js 中导出你的组件
