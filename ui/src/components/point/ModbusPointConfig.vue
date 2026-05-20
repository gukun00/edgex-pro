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
            v-model="localAddress" 
            disabled
            :tooltip="'自动生成 (例如: 40001)'"
          />
        </a-form-item>
      </a-col>
    </a-row>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  registerType: {
    type: [String, Number],
    default: 3
  },
  registerIndex: {
    type: Number,
    default: 0
  },
  address: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['update:registerType', 'update:registerIndex', 'update:address'])

// Register types
const registerTypes = [
  { label: '线圈 (Coil)', value: 0 },
  { label: '离散输入 (Discrete Input)', value: 1 },
  { label: '保持寄存器 (Holding Register)', value: 3 },
  { label: '输入寄存器 (Input Register)', value: 4 }
]

// Local state
const localRegisterType = ref(props.registerType)
const localRegisterIndex = ref(props.registerIndex)
const localAddress = ref(props.address)
const registerIndexError = ref('')

// Watch for prop changes
watch(() => props.registerType, (val) => {
  localRegisterType.value = val
})

watch(() => props.registerIndex, (val) => {
  localRegisterIndex.value = val
})

watch(() => props.address, (val) => {
  localAddress.value = val
})

// Get min register index based on type
const getRegisterIndexMin = () => {
  const typeMap = { 0: 0, 1: 0, 3: 0, 4: 0 }
  return typeMap[localRegisterType.value] || 0
}

// Get max register index based on type
const getRegisterIndexMax = () => {
  const typeMap = { 0: 65535, 1: 65535, 3: 65535, 4: 65535 }
  return typeMap[localRegisterType.value] || 65535
}

// Update address when register type or index changes
const updateAddress = () => {
  // Modbus address format: slaveId:registerType:registerIndex
  // For now, just use the register index as the address
  const address = String(localRegisterIndex.value)
  localAddress.value = address
  emit('update:address', address)
}

const handleRegisterTypeChange = () => {
  emit('update:registerType', localRegisterType.value)
  updateAddress()
}

const handleRegisterIndexChange = () => {
  emit('update:registerIndex', localRegisterIndex.value)
  updateAddress()
}

// Initialize address on mount
if (!localAddress.value) {
  updateAddress()
}
</script>

<style scoped>
.modbus-point-config {
  width: 100%;
}
</style>
