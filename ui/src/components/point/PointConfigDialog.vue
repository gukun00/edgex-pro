<template>
  <div class="point-config-dialog">
    <!-- Protocol-specific configuration -->
    <component
      :is="currentProtocolComponent"
      v-bind="protocolConfigProps"
      v-on="protocolConfigEvents"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { getProtocolComponent } from './protocolMapping.js'

const props = defineProps({
  protocol: {
    type: String,
    required: true
  },
  // Common props that might be needed by all protocols
  pointData: {
    type: Object,
    required: true
  }
})

const emit = defineEmits(['update:pointData'])

// Get the appropriate component for the current protocol
const currentProtocolComponent = computed(() => {
  return getProtocolComponent(props.protocol)
})

// Dynamically build props based on protocol
const protocolConfigProps = computed(() => {
  const baseProps = {}
  
  // Map pointData fields to component props based on protocol
  switch (props.protocol) {
    case 'modbus-tcp':
    case 'modbus-rtu-over-tcp':
    case 'modbus-rtu':
      baseProps.registerType = props.pointData.register_type
      baseProps.registerIndex = props.pointData.register_index
      baseProps.datatype = props.pointData.datatype
      baseProps.byteOrder = props.pointData.byte_order
      baseProps.wordOrder = props.pointData.word_order
      baseProps.address = props.pointData.address
      break
    
    case 'bacnet-ip':
      baseProps.bacnetType = props.pointData.bacnet_type
      baseProps.bacnetInstance = props.pointData.bacnet_instance
      baseProps.address = props.pointData.address
      break
    
    case 'dlt645':
      baseProps.dlt645DeviceAddr = props.pointData.dlt645_device_addr
      baseProps.dlt645DataID = props.pointData.dlt645_data_id
      baseProps.address = props.pointData.address
      break
    
    default:
      // For simple address protocols
      baseProps.address = props.pointData.address
      
      // Set protocol-specific labels and placeholders
      const labelMap = {
        'opc-ua': { label: 'Node ID', placeholder: 'ns=2;s=Demo.Static.Scalar.Double', tooltip: '例如: ns=2;s=Demo...' },
        's7': { label: 'S7 地址', placeholder: 'DB1.DBD0', tooltip: '例如: DB1.DBD0, M0.0' },
        'ethernet-ip': { label: 'Tag 名称', placeholder: 'Program:Main.MyTag', tooltip: '例如: Program:Main.MyTag' },
        'mitsubishi-slmp': { label: '地址', placeholder: 'D100', tooltip: '格式: D100, M0, X0, D20.2, D100.16L' },
        'omron-fins': { label: '地址', placeholder: 'CIO1.2', tooltip: '格式: CIO1.2, D100, W3.4, EM10.100' }
      }
      
      const config = labelMap[props.protocol] || { label: '地址', placeholder: '', tooltip: '' }
      baseProps.label = config.label
      baseProps.placeholder = config.placeholder
      baseProps.tooltip = config.tooltip
  }
  
  return baseProps
})

// Handle events from protocol components
const protocolConfigEvents = computed(() => {
  const events = {}
  
  switch (props.protocol) {
    case 'modbus-tcp':
    case 'modbus-rtu-over-tcp':
    case 'modbus-rtu':
      events['update:registerType'] = (value) => updatePointData('register_type', value)
      events['update:registerIndex'] = (value) => updatePointData('register_index', value)
      events['update:datatype'] = (value) => updatePointData('datatype', value)
      events['update:byteOrder'] = (value) => updatePointData('byte_order', value)
      events['update:wordOrder'] = (value) => updatePointData('word_order', value)
      events['update:address'] = (value) => updatePointData('address', value)
      break
    
    case 'bacnet-ip':
      events['update:bacnetType'] = (value) => updatePointData('bacnet_type', value)
      events['update:bacnetInstance'] = (value) => updatePointData('bacnet_instance', value)
      events['update:address'] = (value) => updatePointData('address', value)
      break
    
    case 'dlt645':
      events['update:dlt645DeviceAddr'] = (value) => updatePointData('dlt645_device_addr', value)
      events['update:dlt645DataID'] = (value) => updatePointData('dlt645_data_id', value)
      events['update:address'] = (value) => updatePointData('address', value)
      break
    
    default:
      events['update:address'] = (value) => updatePointData('address', value)
  }
  
  return events
})

// Update point data and emit to parent
const updatePointData = (field, value) => {
  emit('update:pointData', { ...props.pointData, [field]: value })
}
</script>

<style scoped>
.point-config-dialog {
  width: 100%;
}
</style>
