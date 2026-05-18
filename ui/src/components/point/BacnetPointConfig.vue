<template>
  <div class="bacnet-point-config">
    <a-row :gutter="16">
      <a-col :span="12">
        <a-form-item field="bacnetType" label="对象类型">
          <a-select 
            v-model="localBacnetType" 
            :options="bacnetObjectTypes"
            @change="handleBacnetTypeChange"
          />
        </a-form-item>
      </a-col>
      <a-col :span="12">
        <a-form-item field="bacnetInstance" label="实例 ID">
          <a-input-number 
            v-model="localBacnetInstance" 
            :min="0"
            @change="handleBacnetInstanceChange"
          />
        </a-form-item>
      </a-col>
      <a-col :span="24">
        <a-form-item field="address" label="BACnet 地址">
          <a-input 
            v-model="localAddress" 
            readonly 
            :tooltip="'格式: Type:Instance'"
          />
        </a-form-item>
      </a-col>
    </a-row>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  bacnetType: {
    type: [String, Number],
    default: ''
  },
  bacnetInstance: {
    type: Number,
    default: 0
  },
  address: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['update:bacnetType', 'update:bacnetInstance', 'update:address'])

// BACnet object types
const bacnetObjectTypes = [
  { label: 'Analog Input (AI)', value: 0 },
  { label: 'Analog Output (AO)', value: 1 },
  { label: 'Analog Value (AV)', value: 2 },
  { label: 'Binary Input (BI)', value: 3 },
  { label: 'Binary Output (BO)', value: 4 },
  { label: 'Binary Value (BV)', value: 5 },
  { label: 'Multi-state Input (MSI)', value: 13 },
  { label: 'Multi-state Output (MSO)', value: 14 },
  { label: 'Multi-state Value (MSV)', value: 19 }
]

// Local state
const localBacnetType = ref(props.bacnetType)
const localBacnetInstance = ref(props.bacnetInstance)
const localAddress = ref(props.address)

// Watch for prop changes
watch(() => props.bacnetType, (val) => {
  localBacnetType.value = val
})

watch(() => props.bacnetInstance, (val) => {
  localBacnetInstance.value = val
})

watch(() => props.address, (val) => {
  localAddress.value = val
})

// Update address when type or instance changes
const updateAddress = () => {
  const typeMap = {
    0: 'AI', 1: 'AO', 2: 'AV',
    3: 'BI', 4: 'BO', 5: 'BV',
    13: 'MSI', 14: 'MSO', 19: 'MSV'
  }
  const typeName = typeMap[localBacnetType.value] || `T${localBacnetType.value}`
  const newAddress = `${typeName}:${localBacnetInstance.value}`
  localAddress.value = newAddress
  emit('update:address', newAddress)
}

const handleBacnetTypeChange = () => {
  emit('update:bacnetType', localBacnetType.value)
  updateAddress()
}

const handleBacnetInstanceChange = () => {
  emit('update:bacnetInstance', localBacnetInstance.value)
  updateAddress()
}

// Initialize address on mount
if (!localAddress.value && localBacnetType.value !== '') {
  updateAddress()
}
</script>

<style scoped>
.bacnet-point-config {
  width: 100%;
}
</style>
