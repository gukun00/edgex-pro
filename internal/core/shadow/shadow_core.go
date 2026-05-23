// Package shadow implements the shadow device pattern for unified data management.
// It provides real-time device state caching, version control, WAL-based persistence,
// and virtual device computation capabilities.
package shadow

import (
	"crypto/sha256"
	"edge-gateway/internal/model"
	"edge-gateway/internal/storage"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

const (
	// WALBucket is the bucket name for Write-Ahead Log records
	WALBucket = "shadow_wal"
	// ShadowDeviceBucket is the bucket name for shadow devices
	ShadowDeviceBucket = "shadow_devices"
	// VirtualDeviceBucket is the bucket name for virtual devices
	VirtualDeviceBucket = "virtual_devices"
)

// ShadowSubscriber is a callback function type for shadow device updates
type ShadowSubscriber func(deviceID string, points map[string]model.ShadowPoint)

// ShadowCore is the core engine managing real and virtual shadow devices
type ShadowCore struct {
	mu sync.RWMutex

	realShadows    map[string]*model.ShadowDevice
	virtualShadows map[string]*model.VirtualDevice

	walOffset uint64
	walStore  *storage.Storage

	// ✅ 新增: WAL 启用开关(默认 true,可配置为 false 使用纯内存模式)
	walEnabled bool

	subscribers []ShadowSubscriber
	subMu       sync.RWMutex

	versionCounter uint64

	optimizer *ShadowDeviceOptimizer

	stopChan chan struct{}
	wg       sync.WaitGroup
}

// NewShadowCore creates a new ShadowCore instance
func NewShadowCore(store *storage.Storage) *ShadowCore {
	return NewShadowCoreWithConfig(store, true) // 默认启用 WAL
}

// NewShadowCoreWithConfig creates a ShadowCore with custom configuration
func NewShadowCoreWithConfig(store *storage.Storage, enableWAL bool) *ShadowCore {
	sc := &ShadowCore{
		realShadows:    make(map[string]*model.ShadowDevice),
		virtualShadows: make(map[string]*model.VirtualDevice),
		walStore:       store,
		walEnabled:     enableWAL, // ✅ 配置 WAL 是否启用
		subscribers:    make([]ShadowSubscriber, 0),
		optimizer:      NewShadowDeviceOptimizer(),
		stopChan:       make(chan struct{}),
	}

	// ✅ 仅在启用 WAL 时才恢复
	if sc.walEnabled && sc.walStore != nil {
		sc.recoverFromWAL()
	} else {
		log.Println("[ShadowCore] Started in pure memory mode (WAL disabled)")
	}

	return sc
}

// Global shadow core instance accessible across packages
var globalShadowCore *ShadowCore

// SetGlobalShadowCore sets the shared shadow core instance
func SetGlobalShadowCore(sc *ShadowCore) {
	globalShadowCore = sc
}

// GetGlobalShadowCore returns the shared shadow core instance
func GetGlobalShadowCore() *ShadowCore {
	return globalShadowCore
}

// Start starts the shadow core background tasks
func (sc *ShadowCore) Start() {
	sc.wg.Add(1)
	go sc.walCompactionLoop()
	log.Println("[ShadowCore] Started")
}

// Stop stops the shadow core
func (sc *ShadowCore) Stop() {
	close(sc.stopChan)
	sc.wg.Wait()
	log.Println("[ShadowCore] Stopped")
}

// recoverFromWAL recovers shadow device state from WAL records
func (sc *ShadowCore) recoverFromWAL() {
	if !sc.walEnabled || sc.walStore == nil {
		return
	}

	startTime := time.Now()

	// ✅ 优化: 流式处理,边读取边应用,避免中间存储
	var recordCount int
	sc.walStore.LoadAll(WALBucket, func(k, v []byte) error {
		var record model.WALRecord
		if err := json.Unmarshal(v, &record); err != nil {
			return nil // 跳过损坏记录
		}

		// 立即应用,无需等待全部加载完成
		sc.applyWALRecord(record)

		// 更新 offset
		if record.Offset >= sc.walOffset {
			sc.walOffset = record.Offset + 1
		}

		recordCount++
		return nil
	})

	elapsed := time.Since(startTime)
	log.Printf("[ShadowCore] Recovered %d WAL records in %v", recordCount, elapsed)
}

// applyWALRecord applies a single WAL record to memory state
func (sc *ShadowCore) applyWALRecord(record model.WALRecord) {
	switch record.EventType {
	case "shadow-write":
		var device model.ShadowDevice
		if err := json.Unmarshal(record.Payload, &device); err == nil {
			sc.realShadows[device.ShadowDeviceID] = &device
		}
	case "virtual-update":
		var device model.VirtualDevice
		if err := json.Unmarshal(record.Payload, &device); err == nil {
			sc.virtualShadows[device.VirtualDeviceID] = &device
		}
	}
}

// walCompactionLoop periodically compacts WAL records
func (sc *ShadowCore) walCompactionLoop() {
	defer sc.wg.Done()

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-sc.stopChan:
			return
		case <-ticker.C:
			sc.compactWAL()
		}
	}
}

// compactWAL creates snapshot records for current state
func (sc *ShadowCore) compactWAL() {
	// ✅ 如果禁用 WAL,跳过压缩
	if !sc.walEnabled || sc.walStore == nil {
		return
	}

	sc.mu.RLock()
	snapshot := make(map[string]*model.ShadowDevice)
	for k, v := range sc.realShadows {
		copy := *v
		snapshot[k] = &copy
	}
	sc.mu.RUnlock()

	for _, device := range snapshot {
		payload, err := json.Marshal(device)
		if err != nil {
			continue
		}

		hash := fmt.Sprintf("%x", sha256.Sum256(payload))[:16]
		record := model.WALRecord{
			Offset:         sc.walOffset,
			EventType:      "shadow-write",
			ShadowDeviceID: device.ShadowDeviceID,
			Version:        device.Version,
			PayloadHash:    hash,
			CreatedAt:      time.Now(),
			Payload:        payload,
		}

		key := fmt.Sprintf("%d", record.Offset)
		sc.walStore.SaveData(WALBucket, key, record)

		sc.mu.Lock()
		sc.walOffset++
		sc.mu.Unlock()
	}
}

// WriteShadowDevice writes ingress message to shadow device
func (sc *ShadowCore) WriteShadowDevice(msg model.ShadowIngressMessage) (*model.ShadowWriteResponse, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	shadowDeviceID := fmt.Sprintf("shadow-%s", msg.DeviceID)

	device, exists := sc.realShadows[shadowDeviceID]
	if !exists {
		device = &model.ShadowDevice{
			ShadowDeviceID:   shadowDeviceID,
			PhysicalDeviceID: msg.DeviceID,
			ChannelID:        msg.ChannelID,
			Version:          0,
			Points:           make(map[string]model.ShadowPoint),
		}
		sc.realShadows[shadowDeviceID] = device
	}

	sc.versionCounter++
	device.Version = sc.versionCounter
	device.UpdatedAt = time.Now()

	for _, point := range msg.Points {
		shadowPoint := model.ShadowPoint{
			Value:          point.Value,
			Unit:           point.Unit,
			Quality:        point.Quality,
			SamplePeriodMs: point.SamplePeriodMs,
			Timestamp:      msg.Timestamp,
			Version:        device.Version,
		}
		device.Points[point.PointID] = shadowPoint
	}

	// Update communication profile
	sc.optimizer.UpdateShadowDeviceProfile(device)

	if err := sc.appendWAL("shadow-write", device); err != nil {
		log.Printf("[ShadowCore] WAL append failed: %v", err)
	}

	go sc.notifySubscribers(shadowDeviceID, device.Points)

	return &model.ShadowWriteResponse{
		Success:   true,
		Version:   device.Version,
		Timestamp: device.UpdatedAt,
	}, nil
}

// UpdateDeviceRTT updates device RTT data
func (sc *ShadowCore) UpdateDeviceRTT(deviceID string, rtt int64) {
	sc.optimizer.UpdateDeviceRTT(deviceID, rtt)

	// Update shadow device communication profile
	shadowDeviceID := fmt.Sprintf("shadow-%s", deviceID)
	sc.mu.RLock()
	device, exists := sc.realShadows[shadowDeviceID]
	sc.mu.RUnlock()

	if exists {
		sc.mu.Lock()
		sc.optimizer.UpdateShadowDeviceProfile(device)
		if err := sc.appendWAL("shadow-write", device); err != nil {
			log.Printf("[ShadowCore] WAL append failed: %v", err)
		}
		sc.mu.Unlock()
	}
}

// WriteShadowPoint writes a single point to shadow device
func (sc *ShadowCore) WriteShadowPoint(req model.ShadowWriteRequest) (*model.ShadowWriteResponse, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	device, exists := sc.realShadows[req.ShadowDeviceID]
	if !exists {
		return nil, fmt.Errorf("shadow device not found: %s", req.ShadowDeviceID)
	}

	sc.versionCounter++
	device.Version = sc.versionCounter
	device.UpdatedAt = time.Now()

	shadowPoint := model.ShadowPoint{
		Value:     req.Value,
		Timestamp: req.Timestamp,
		Version:   device.Version,
		Quality:   "good",
	}
	device.Points[req.PointID] = shadowPoint

	if err := sc.appendWAL("shadow-write", device); err != nil {
		log.Printf("[ShadowCore] WAL append failed: %v", err)
	}

	go sc.notifySubscribers(req.ShadowDeviceID, device.Points)

	return &model.ShadowWriteResponse{
		Success:   true,
		Version:   device.Version,
		Timestamp: device.UpdatedAt,
	}, nil
}

// appendWAL appends a record to the Write-Ahead Log
func (sc *ShadowCore) appendWAL(eventType string, payload interface{}) error {
	// ✅ 如果禁用 WAL,直接返回成功(纯内存模式)
	if !sc.walEnabled || sc.walStore == nil {
		return nil
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	hash := fmt.Sprintf("%x", sha256.Sum256(data))[:16]

	var deviceID string
	var version uint64

	switch v := payload.(type) {
	case *model.ShadowDevice:
		deviceID = v.ShadowDeviceID
		version = v.Version
	case *model.VirtualDevice:
		deviceID = v.VirtualDeviceID
		version = v.Version
	}

	record := model.WALRecord{
		Offset:         sc.walOffset,
		EventType:      eventType,
		ShadowDeviceID: deviceID,
		Version:        version,
		PayloadHash:    hash,
		CreatedAt:      time.Now(),
		Payload:        data,
	}

	key := fmt.Sprintf("%d", record.Offset)
	if err := sc.walStore.SaveData(WALBucket, key, record); err != nil {
		return err
	}

	sc.walOffset++
	return nil
}

// GetShadowDevice retrieves a shadow device by ID
func (sc *ShadowCore) GetShadowDevice(deviceID string) (*model.ShadowDevice, error) {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	device, exists := sc.realShadows[deviceID]
	if !exists {
		return nil, fmt.Errorf("shadow device not found: %s", deviceID)
	}

	copy := *device
	return &copy, nil
}

// GetAllShadowDevices retrieves all shadow devices
func (sc *ShadowCore) GetAllShadowDevices() []*model.ShadowDevice {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	result := make([]*model.ShadowDevice, 0, len(sc.realShadows))
	for _, device := range sc.realShadows {
		copy := *device
		result = append(result, &copy)
	}
	return result
}

// GetShadowPoint retrieves a specific point from shadow device
func (sc *ShadowCore) GetShadowPoint(deviceID, pointID string) (*model.ShadowPoint, error) {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	device, exists := sc.realShadows[deviceID]
	if !exists {
		return nil, fmt.Errorf("shadow device not found: %s", deviceID)
	}

	point, exists := device.Points[pointID]
	if !exists {
		return nil, fmt.Errorf("point not found: %s", pointID)
	}

	copy := point
	return &copy, nil
}

// CompareAndSwap performs atomic compare-and-swap operation
func (sc *ShadowCore) CompareAndSwap(deviceID string, expectedVersion uint64, updates map[string]any) (*model.ShadowWriteResponse, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	device, exists := sc.realShadows[deviceID]
	if !exists {
		return nil, fmt.Errorf("shadow device not found: %s", deviceID)
	}

	if device.Version != expectedVersion {
		return &model.ShadowWriteResponse{
			Success: false,
			Version: device.Version,
			Error:   "version mismatch",
		}, nil
	}

	sc.versionCounter++
	device.Version = sc.versionCounter
	device.UpdatedAt = time.Now()

	for pointID, value := range updates {
		if point, exists := device.Points[pointID]; exists {
			point.Value = value
			point.Version = device.Version
			point.Timestamp = time.Now()
			device.Points[pointID] = point
		}
	}

	if err := sc.appendWAL("shadow-write", device); err != nil {
		log.Printf("[ShadowCore] WAL append failed: %v", err)
	}

	go sc.notifySubscribers(deviceID, device.Points)

	return &model.ShadowWriteResponse{
		Success:   true,
		Version:   device.Version,
		Timestamp: device.UpdatedAt,
	}, nil
}

// Subscribe registers a subscriber for shadow device updates
func (sc *ShadowCore) Subscribe(sub ShadowSubscriber) {
	sc.subMu.Lock()
	defer sc.subMu.Unlock()
	sc.subscribers = append(sc.subscribers, sub)
}

// notifySubscribers notifies all subscribers of device update
func (sc *ShadowCore) notifySubscribers(deviceID string, points map[string]model.ShadowPoint) {
	sc.subMu.RLock()
	subscribers := make([]ShadowSubscriber, len(sc.subscribers))
	copy(subscribers, sc.subscribers)
	sc.subMu.RUnlock()

	for _, sub := range subscribers {
		go sub(deviceID, points)
	}
}

// CheckConsistency checks consistency of shadow device data
func (sc *ShadowCore) CheckConsistency(deviceID string, t time.Time) (*model.ConsistencyCheckResult, error) {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	device, exists := sc.realShadows[deviceID]
	if !exists {
		return nil, fmt.Errorf("shadow device not found: %s", deviceID)
	}

	result := &model.ConsistencyCheckResult{
		Pass:       true,
		DiffPoints: make([]model.ShadowDiffPoint, 0),
	}

	for pointID, point := range device.Points {
		if point.Timestamp.Before(t) {
			continue
		}

		if point.Quality != "good" {
			result.Pass = false
			result.DiffPoints = append(result.DiffPoints, model.ShadowDiffPoint{
				PointID:  pointID,
				Field:    "quality",
				Expected: "good",
				Actual:   point.Quality,
			})
		}
	}

	if !result.Pass {
		result.DiffSource = "quality_check"
		result.RepairSuggest = "re-collect data from source"
	}

	return result, nil
}

// GetMetrics returns shadow core metrics
func (sc *ShadowCore) GetMetrics() map[string]interface{} {
	sc.mu.RLock()
	defer sc.mu.RUnlock()

	return map[string]interface{}{
		"real_shadow_count":    len(sc.realShadows),
		"virtual_shadow_count": len(sc.virtualShadows),
		"wal_offset":           sc.walOffset,
		"version_counter":      sc.versionCounter,
	}
}

// DeleteShadowDevice deletes a shadow device
func (sc *ShadowCore) DeleteShadowDevice(deviceID string) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	if _, exists := sc.realShadows[deviceID]; !exists {
		return fmt.Errorf("shadow device not found: %s", deviceID)
	}

	delete(sc.realShadows, deviceID)

	return nil
}

// UpdateShadowPointDebug updates debug information for a specific point in shadow device
// This method is used by Modbus scheduler to record raw bytes, errors, and quality info
func (sc *ShadowCore) UpdateShadowPointDebug(shadowDeviceID, pointID string, rawValue []byte, parsedValue any, quality string, lastError string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	device, exists := sc.realShadows[shadowDeviceID]
	if !exists {
		// Auto-create shadow device if not exists
		device = &model.ShadowDevice{
			ShadowDeviceID:   shadowDeviceID,
			PhysicalDeviceID: strings.TrimPrefix(shadowDeviceID, "shadow-"),
			Version:          0,
			Points:           make(map[string]model.ShadowPoint),
		}
		sc.realShadows[shadowDeviceID] = device
	}

	sc.versionCounter++
	device.Version = sc.versionCounter
	device.UpdatedAt = time.Now()

	// Get existing point or create new one
	existingPoint, exists := device.Points[pointID]
	if !exists {
		existingPoint = model.ShadowPoint{
			Timestamp: time.Now(),
		}
	}

	// Update point with debug info
	updatedPoint := model.ShadowPoint{
		Value:         parsedValue,
		Quality:       quality,
		Timestamp:     time.Now(),
		Version:       device.Version,
		RawValue:      append([]byte(nil), rawValue...), // Copy to avoid mutation
		ErrorCount:    existingPoint.ErrorCount,
		LastError:     existingPoint.LastError,
		LastErrorTime: existingPoint.LastErrorTime,
	}

	// Update error tracking if quality is Bad
	if quality == "Bad" {
		updatedPoint.ErrorCount = existingPoint.ErrorCount + 1
		updatedPoint.LastError = lastError
		updatedPoint.LastErrorTime = time.Now()
	}

	device.Points[pointID] = updatedPoint

	// Append to WAL for persistence
	if err := sc.appendWAL("shadow-write", device); err != nil {
		log.Printf("[ShadowCore] WAL append failed: %v", err)
	}

	go sc.notifySubscribers(shadowDeviceID, device.Points)
}
