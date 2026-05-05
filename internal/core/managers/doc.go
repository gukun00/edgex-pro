// Package managers provides device and channel management functionality
// for the industrial edge gateway.
//
// This package contains all manager components responsible for:
//   - Channel management (Modbus, BACnet, OPC-UA, etc.)
//   - Device lifecycle and state management
//   - Edge computing rule execution
//   - Northbound communication (MQTT, HTTP, TDengine)
//   - Data persistence and storage
//   - Shadow device optimization
//   - System configuration and monitoring
//
// Key Components:
//   - ChannelManager: Manages collection channels and their devices
//   - EdgeComputeManager: Executes edge computing rules
//   - NorthboundManager: Handles upstream data transmission
//   - DeviceStorageManager: Manages device data persistence
//   - DataPipeline: Core data flow infrastructure
//   - Shadow Device Engine: Virtual device simulation and optimization
//
// Usage:
//   cm := managers.NewChannelManager(pipeline, saveFunc)
//   ecm := managers.NewEdgeComputeManager(pipeline, store, saveFunc)
//   nbm := managers.NewNorthboundManager(cfg, pipeline, cm, store)
package managers
