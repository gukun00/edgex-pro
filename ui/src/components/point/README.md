# 南向点位配置组件

## 概述

这个目录包含了按协议分离的南向点位配置组件，用于替代 PointList.vue 中的大型单体对话框。

## 目录结构

```
src/components/point/
├── PointConfigDialog.vue      # 主配置对话框（动态组件加载器）
├── ModbusPointConfig.vue      # Modbus 协议配置
├── BacnetPointConfig.vue      # BACnet 协议配置
├── Dlt645PointConfig.vue      # DLT645 协议配置
├── SimpleAddressConfig.vue    # 简单地址配置（OPC UA, S7等）
├── protocolMapping.js         # 协议到组件的映射工具
├── index.js                   # 统一导出
├── USAGE_EXAMPLE.md           # 使用示例文档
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

## 已完成的组件

### ✅ PointConfigDialog.vue
主配置对话框组件，根据协议类型动态加载对应的配置组件。

**特性：**
- 动态组件加载（使用 Vue 的 `<component :is="...">`）
- 自动映射协议到对应组件
- 统一的数据流管理
- 支持所有已实现的协议

**使用方式：**
```vue
<PointConfigDialog
  :protocol="channelProtocol"
  :point-data="pointDialog.form"
  @update:point-data="handlePointDataUpdate"
/>
```

### ✅ ModbusPointConfig.vue
Modbus 协议专用配置组件。

**支持的协议：**
- modbus-tcp
- modbus-rtu-over-tcp
- modbus-rtu

**配置项：**
- 寄存器类型（线圈、离散输入、保持寄存器等）
- 寄存器索引（带范围验证）
- 数据类型（INT16, UINT16, INT32, FLOAT等）
- 字节序和字序配置
- 自动地址生成

**Props:**
- `registerType`: 寄存器类型
- `registerIndex`: 寄存器索引
- `datatype`: 数据类型
- `byteOrder`: 字节序
- `wordOrder`: 字序
- `address`: 完整地址

**Events:**
- `update:registerType`
- `update:registerIndex`
- `update:datatype`
- `update:byteOrder`
- `update:wordOrder`
- `update:address`

### ✅ BacnetPointConfig.vue
BACnet IP 协议专用配置组件。

**配置项：**
- 对象类型（AI, AO, AV, BI, BO, BV, MSI, MSO, MSV）
- 实例 ID
- 自动生成地址（格式：`Type:Instance`）

**Props:**
- `bacnetType`: BACnet 对象类型
- `bacnetInstance`: 实例 ID
- `address`: 生成的地址

**Events:**
- `update:bacnetType`
- `update:bacnetInstance`
- `update:address`

### ✅ Dlt645PointConfig.vue
DL/T645 协议专用配置组件。

**配置项：**
- 设备地址
- 数据标识（DI）
- 自动生成完整地址（格式：`设备地址#数据标识`）

**Props:**
- `dlt645DeviceAddr`: 设备地址
- `dlt645DataID`: 数据标识
- `address`: 完整地址

**Events:**
- `update:dlt645DeviceAddr`
- `update:dlt645DataID`
- `update:address`

### ✅ SimpleAddressConfig.vue
通用简单地址配置组件，用于只需要单个地址字段的协议。

**支持的协议：**
- opc-ua (Node ID)
- s7 (S7 地址)
- ethernet-ip (Tag 名称)
- mitsubishi-slmp (三菱地址)
- omron-fins (欧姆龙地址)

**特性：**
- 可自定义标签、占位符和提示
- 简单的双向数据绑定

**Props:**
- `address`: 地址值
- `label`: 字段标签（可选）
- `placeholder`: 占位符（可选）
- `tooltip`: 提示信息（可选）

**Events:**
- `update:address`

### ✅ protocolMapping.js
协议映射工具，提供协议到组件的动态映射。

**导出函数：**
- `getProtocolComponent(protocol)`: 获取协议对应的组件
- `getProtocolConfig(protocol)`: 获取协议配置信息
- `getAvailableProtocols()`: 获取所有可用协议列表

**使用示例：**
```javascript
import { getProtocolComponent } from './protocolMapping'

const component = getProtocolComponent('modbus-tcp')
// 返回 ModbusPointConfig 组件
```

## 迁移计划

### 第一阶段（已完成）✅
- ✅ 创建组件目录结构
- ✅ 实现 ModbusPointConfig 作为示例
- ✅ 实现 BacnetPointConfig
- ✅ 实现 Dlt645PointConfig
- ✅ 实现 SimpleAddressConfig（用于 OPC UA, S7等）
- ✅ 创建 protocolMapping.js 映射工具
- ✅ 创建 PointConfigDialog 主对话框
- ✅ 创建索引文件和文档

### 第二阶段（进行中）⏳
- ⏳ 在 PointList.vue 中集成 PointConfigDialog
- ⏳ 测试所有协议功能完整性
- ⏳ 优化组件接口和性能

### 第三阶段（待开始）
- ⏳ 逐步删除 PointList.vue 中的旧代码
- ⏳ 完善文档和注释
- ⏳ 添加单元测试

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
