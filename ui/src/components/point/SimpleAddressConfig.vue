<template>
  <div class="simple-address-config">
    <a-row :gutter="16">
      <a-col :span="24">
        <a-form-item field="address" :label="label">
          <a-input 
            v-model="localAddress" 
            :placeholder="placeholder"
            :tooltip="tooltip"
            @update:model-value="handleAddressChange"
          />
        </a-form-item>
      </a-col>
    </a-row>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'

const props = defineProps({
  address: {
    type: String,
    default: ''
  },
  label: {
    type: String,
    default: '地址'
  },
  placeholder: {
    type: String,
    default: ''
  },
  tooltip: {
    type: String,
    default: ''
  }
})

const emit = defineEmits(['update:address'])

// Local state
const localAddress = ref(props.address)

// Watch for prop changes
watch(() => props.address, (val) => {
  localAddress.value = val
})

const handleAddressChange = (value) => {
  emit('update:address', value)
}
</script>

<style scoped>
.simple-address-config {
  width: 100%;
}
</style>
