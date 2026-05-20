/**
 * Protocol configuration component mapping
 * Maps protocol names to their corresponding Vue components
 */

// Import components directly to avoid circular dependency
import ModbusPointConfig from './ModbusPointConfig.vue'
import BacnetPointConfig from './BacnetPointConfig.vue'
import Dlt645PointConfig from './Dlt645PointConfig.vue'
import SimpleAddressConfig from './SimpleAddressConfig.vue'

// Protocol to component mapping
export const protocolComponentMap = {
  // Modbus protocols
  'modbus-tcp': ModbusPointConfig,
  'modbus-rtu-over-tcp': ModbusPointConfig,
  'modbus-rtu': ModbusPointConfig,
  
  // BACnet
  'bacnet-ip': BacnetPointConfig,
  
  // DLT645
  'dlt645': Dlt645PointConfig,
  
  // Simple address protocols (OPC UA, S7, Ethernet/IP, etc.)
  'opc-ua': SimpleAddressConfig,
  's7': SimpleAddressConfig,
  'ethernet-ip': SimpleAddressConfig,
  'mitsubishi-slmp': SimpleAddressConfig,
  'omron-fins': SimpleAddressConfig,
  
  // Default fallback
  'default': SimpleAddressConfig
}

// Protocol-specific configurations
export const protocolConfigs = {
  'modbus-tcp': {
    label: 'Modbus TCP',
    hasAdvancedSettings: true,
    hasFormulas: true
  },
  'modbus-rtu-over-tcp': {
    label: 'Modbus RTU Over TCP',
    hasAdvancedSettings: true,
    hasFormulas: true
  },
  'modbus-rtu': {
    label: 'Modbus RTU',
    hasAdvancedSettings: true,
    hasFormulas: true
  },
  'bacnet-ip': {
    label: 'BACnet IP',
    hasAdvancedSettings: false,
    hasFormulas: false
  },
  'opc-ua': {
    label: 'OPC UA',
    hasAdvancedSettings: false,
    hasFormulas: false
  },
  's7': {
    label: 'S7',
    hasAdvancedSettings: false,
    hasFormulas: false
  },
  'ethernet-ip': {
    label: 'EtherNet/IP',
    hasAdvancedSettings: false,
    hasFormulas: false
  },
  'mitsubishi-slmp': {
    label: 'Mitsubishi SLMP',
    hasAdvancedSettings: false,
    hasFormulas: false
  },
  'omron-fins': {
    label: 'Omron FINS',
    hasAdvancedSettings: false,
    hasFormulas: false
  },
  'dlt645': {
    label: 'DL/T645',
    hasAdvancedSettings: false,
    hasFormulas: false
  }
}

/**
 * Get the appropriate component for a protocol
 * @param {string} protocol - The protocol name
 * @returns {Component} The Vue component for the protocol
 */
export function getProtocolComponent(protocol) {
  return protocolComponentMap[protocol] || protocolComponentMap.default
}

/**
 * Get protocol configuration info
 * @param {string} protocol - The protocol name
 * @returns {Object} Protocol configuration
 */
export function getProtocolConfig(protocol) {
  return protocolConfigs[protocol] || {
    label: protocol,
    hasAdvancedSettings: false,
    hasFormulas: false
  }
}

/**
 * Get all available protocols
 * @returns {Array} Array of protocol objects
 */
export function getAvailableProtocols() {
  return Object.entries(protocolConfigs).map(([value, config]) => ({
    value,
    ...config
  }))
}
