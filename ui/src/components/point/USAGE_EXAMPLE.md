# PointConfigDialog 使用示例

## 基本用法

在 PointList.vue 中使用新的组件化配置对话框：

```vue
<template>
  <!-- 点位配置对话框 -->
  <a-modal 
    v-model:visible="pointDialog.visible" 
    :width="800" 
    :mask-closable="false"
    @ok="submitPoint"
  >
    <template #title>
      <span>{{ pointDialog.isEdit ? "编辑点位" : "新增点位" }}</span>
    </template>

    <a-form :model="pointDialog.form" layout="vertical">
      <!-- 基础字段 -->
      <a-row :gutter="16">
        <a-col :span="12">
          <a-form-item field="id" label="点位ID">
            <a-input v-model="pointDialog.form.id" :disabled="pointDialog.isEdit" />
          </a-form-item>
        </a-col>
        <a-col :span="12">
          <a-form-item field="name" label="点位名称">
            <a-input v-model="pointDialog.form.name" />
          </a-form-item>
        </a-col>
      </a-row>

      <!-- 协议特定配置 - 使用动态组件 -->
      <PointConfigDialog
        :protocol="channelProtocol"
        :point-data="pointDialog.form"
        @update:point-data="handlePointDataUpdate"
      />

      <!-- Modbus 高级设置（仅 Modbus 协议显示） -->
      <a-collapse v-if="isModbusProtocol">
        <a-collapse-item header="高级设置">
          <!-- 数据格式、公式等配置 -->
        </a-collapse-item>
      </a-collapse>
    </a-form>
  </a-modal>
</template>

<script setup>
import { ref, computed } from 'vue'
import { PointConfigDialog } from '@/components/point'

const pointDialog = ref({
  visible: false,
  isEdit: false,
  form: {
    id: '',
    name: '',
    address: '',
    register_type: 3,
    register_index: 0,
    // ... other fields
  }
})

const channelProtocol = ref('modbus-tcp')

// Check if current protocol is Modbus
const isModbusProtocol = computed(() => {
  return channelProtocol.value?.startsWith('modbus')
})

// Handle point data updates from protocol components
const handlePointDataUpdate = (updatedData) => {
  pointDialog.form = { ...pointDialog.form, ...updatedData }
}

const submitPoint = async () => {
  // Validate and submit
  try {
    if (pointDialog.isEdit) {
      await updatePoint(pointDialog.form)
    } else {
      await createPoint(pointDialog.form)
    }
    pointDialog.visible = false
  } catch (error) {
    console.error('Failed to save point:', error)
  }
}
</script>
```

## 组件说明

### PointConfigDialog

主配置对话框组件，根据协议类型动态加载对应的配置组件。

**Props:**
- `protocol` (String, required): 协议名称，如 'modbus-tcp', 'bacnet-ip' 等
- `pointData` (Object, required): 点位数据对象

**Events:**
- `update:pointData`: 当协议组件更新数据时触发

**支持的协议:**
- Modbus TCP/RTU: 显示寄存器类型、索引、数据类型等配置
- BACnet IP: 显示对象类型和实例 ID
- DLT645: 显示设备地址和数据标识
- OPC UA, S7, Ethernet/IP 等: 显示简单地址输入框

## 迁移步骤

### 1. 导入组件

```javascript
import { PointConfigDialog } from '@/components/point'
```

### 2. 替换协议特定代码

将 PointList.vue 中的协议特定模板代码：

```vue
<!-- 旧代码 -->
<template v-if="channelProtocol.startsWith('modbus')">
  <a-col :span="12">
    <a-form-item field="registerType" label="寄存器类型">
      <a-select v-model="pointDialog.registerType" ... />
    </a-form-item>
  </a-col>
  <!-- 更多字段... -->
</template>
```

替换为：

```vue
<!-- 新代码 -->
<PointConfigDialog
  :protocol="channelProtocol"
  :point-data="pointDialog.form"
  @update:point-data="handlePointDataUpdate"
/>
```

### 3. 添加数据更新处理函数

```javascript
const handlePointDataUpdate = (updatedData) => {
  pointDialog.form = { ...pointDialog.form, ...updatedData }
}
```

### 4. 保留通用字段

以下字段仍然需要在主对话框中定义：
- 点位 ID (`id`)
- 点位名称 (`name`)
- 数据类型 (`datatype`) - 如果需要
- 读写权限 (`readwrite`) - 如果需要
- 公式配置 (`read_formula`, `write_formula`) - 仅 Modbus

## 优势

1. **代码分离**: 每个协议的配置逻辑独立
2. **易于维护**: 修改某个协议不影响其他协议
3. **可扩展**: 新增协议只需创建新组件并注册到 protocolMapping.js
4. **可测试**: 每个组件可以单独测试
5. **减少主文件体积**: PointList.vue 可以从 3600+ 行减少到 ~2000 行

## 注意事项

1. **保持 API 兼容**: 确保新组件产生的数据结构与后端 API 兼容
2. **验证逻辑**: 某些验证逻辑可能需要从主对话框移到协议组件中
3. **样式一致性**: 确保新组件的样式与现有 UI 保持一致
4. **渐进式迁移**: 可以先在一个协议上测试，确认无误后再迁移其他协议
