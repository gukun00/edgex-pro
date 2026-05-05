// Package scheduler provides task scheduling and performance optimization
// for industrial device data collection.
//
// This package implements intelligent scheduling strategies to optimize:
//   - Collection timing and batching
//   - Network round-trip time (RTT) monitoring
//   - Maximum transmission unit (MTU) negotiation
//   - Gap filling for missing data points
//   - Protocol-specific adaptations
//
// Key Components:
//   - CollectionScheduler: Optimizes batch read operations
//   - RTTManager: Monitors and adapts to network latency
//   - MTUManager: Negotiates optimal packet sizes
//   - GapOptimizer: Fills data gaps using interpolation
//   - DeviceAdapterManager: Protocol-specific device adapters
//   - ProtocolAdapterRegistry: Registry for protocol adapters
//
// Optimization Strategies:
//   - Adaptive batching based on device response times
//   - Exponential backoff for failed devices
//   - Dynamic timeout adjustment based on RTT
//   - Intelligent gap filling with configurable strategies
//
// Usage:
//   adapterMgr := scheduler.NewDeviceAdapterManager()
//   registry := scheduler.NewProtocolAdapterRegistry()
//   collectionSched := scheduler.NewCollectionScheduler(adapterMgr, registry)
package scheduler
