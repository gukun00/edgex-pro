<template>
  <div class="modbus-point-config">
    <a-row :gutter="16">
      <a-col :span="12">
        <a-form-item field="registerType" label="寄存器类型">
          <a-select 
            v-model="localRegisterType" 
            :options="registerTypes"
            @change="handleRegisterTypeChange"
          />
        </a-form-item>
      </a-col>
      <a-col :span="12">
        <a-form-item field="registerIndex" label="寄存器索引">
          <a-input-number 
            v-model="localRegisterIndex" 
            :min="getRegisterIndexMin()"
            :max="getRegisterIndexMax()"
            :error-message="registerIndexError"
            @change="handleRegisterIndexChange"
          />
        </a-form-item>
      </a-col>
      <a-col :span="12">
        <a-form-item field="address" label="Modbus 地址">
          <a-input 
            v-model="form.address" 
            disabled
            :tooltip="'自动生成 (例如: 40001)'"
          />
        </a-form-item>
      </a-col>
    </a-row>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  form: {
    type: Object,
    required: true
  },
  registerType: {
    type: [String, Number],
    default: ''
  },
  registerIndex: {
    type: Number,
    default: 0
  },
  registerIndexError: {
    type: String,
    default: ''
  }
})

const emit = defineEmits([
  'update:registerType',
  'update:registerIndex',
  'update:address'
])

// Modbus 寄存器类型选项
const registerTypes = [
  { label: '线圈 (Coil)', value: 'coil' },
  { label: '离散输入 (Discrete Input)', value: 'discrete_input' },
  { label: '保持寄存器 (Holding Register)', value: 'holding_register' },
  { label: '输入寄存器 (Input Register)', value: 'input_register' }
]

// 本地状态
const localRegisterType = computed({
  get: () => props.registerType,
  set: (val) => emit('update:registerType', val)
})

const localRegisterIndex = computed({
  get: () => props.registerIndex,
  set: (val) => emit('update:registerIndex', val)
})

// 根据寄存器类型获取最小值
const getRegisterIndexMin = () => {
  const type = props.registerType
  if (type === 'coil' || type === 'discrete_input') {
    return 0
  }
  return 0
}

// 根据寄存器类型获取最大值
const getRegisterIndexMax = () => {
  const type = props.registerType
  if (type === 'coil' || type === 'discrete_input') {
    return 65535
  }
  return 65535
}

// 处理寄存器类型变化
const handleRegisterTypeChange = (value) => {
  props.form.register_type = value
  updateAddress()
}

// 处理寄存器索引变化
const handleRegisterIndexChange = () => {
  updateAddress()
}

// 更新 Modbus 地址
const updateAddress = () => {
  const type = props.registerType
  const index = props.registerIndex
  
  let prefix = ''
  switch (type) {
    case 'coil':
      prefix = '0'
      break
    case 'discrete_input':
      prefix = '1'
      break
    case 'holding_register':
      prefix = '4'
      break
    case 'input_register':
      prefix = '3'
      break
    default:
      prefix = '4'
  }
  
  // Modbus 地址格式：前缀 + 5位数字（从1开始）
  const address = `${prefix}${String(index + 1).padStart(5, '0')}`
  props.form.address = address
  emit('update:address', address)
}
</script>

<style scoped>
.modbus-point-config {
  width: 100%;
}
</style>
