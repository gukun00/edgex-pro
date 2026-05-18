<template>
  <div class="dlt645-point-config">
    <a-row :gutter="16">
      <a-col :span="12">
        <a-form-item field="dlt645DeviceAddr" label="设备地址">
          <a-input 
            v-model="localDeviceAddr" 
            :tooltip="'通常与设备配置一致'"
            @update:model-value="handleDeviceAddrChange"
          />
        </a-form-item>
      </a-col>
      <a-col :span="12">
        <a-form-item field="dlt645DataID" label="数据标识 (DI)">
          <a-input 
            v-model="localDataID" 
            placeholder="02-01-01-00" 
            :tooltip="'格式: XX-XX-XX-XX'"
            @update:model-value="handleDataIDChange"
          />
        </a-form-item>
      </a-col>
      <a-col :span="24">
        <a-form-item field="address" label="完整地址">
          <a-input 
            v-model="localAddress" 
            readonly 
            :tooltip="'格式: 设备地址#数据标识'"
          />
        </a-form-item>
      </a-col>
    </a-row>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  dlt645DeviceAddr: {
    type: String,
    default: ''
  },
  dlt645DataID: {
    type: String,
    default: ''
  },
  address: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['update:dlt645DeviceAddr', 'update:dlt645DataID', 'update:address'])

// Local state
const localDeviceAddr = ref(props.dlt645DeviceAddr)
const localDataID = ref(props.dlt645DataID)
const localAddress = ref(props.address)

// Watch for prop changes
watch(() => props.dlt645DeviceAddr, (val) => {
  localDeviceAddr.value = val
})

watch(() => props.dlt645DataID, (val) => {
  localDataID.value = val
})

watch(() => props.address, (val) => {
  localAddress.value = val
})

// Update address when device addr or data ID changes
const updateAddress = () => {
  const newAddress = `${localDeviceAddr.value}#${localDataID.value}`
  localAddress.value = newAddress
  emit('update:address', newAddress)
}

const handleDeviceAddrChange = (value) => {
  emit('update:dlt645DeviceAddr', value)
  updateAddress()
}

const handleDataIDChange = (value) => {
  emit('update:dlt645DataID', value)
  updateAddress()
}

// Initialize address on mount
if (!localAddress.value && (localDeviceAddr.value || localDataID.value)) {
  updateAddress()
}
</script>

<style scoped>
.dlt645-point-config {
  width: 100%;
}
</style>
