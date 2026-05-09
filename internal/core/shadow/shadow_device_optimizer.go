package shadow

import (
	"edge-gateway/internal/model"
	"edge-gateway/internal/core/scheduler"
	"log"
	"sync"
	"time"
)

// ShadowDeviceOptimizer integrates RTT, MTU, and Gap optimization for shadow devices
type ShadowDeviceOptimizer struct {
	rttManager   *scheduler.RTTManager
	mtuManager   *scheduler.MTUManager
	gapOptimizer *scheduler.GapOptimizer
	mu           sync.RWMutex
}

// NewShadowDeviceOptimizer creates a new shadow device optimizer
func NewShadowDeviceOptimizer() *ShadowDeviceOptimizer {
	return &ShadowDeviceOptimizer{
		rttManager:   scheduler.NewRTTManager(),
		mtuManager:   scheduler.NewMTUManager(),
		gapOptimizer: scheduler.NewGapOptimizer(),
	}
}

// UpdateDeviceRTT updates device RTT and triggers related optimizations
func (sdo *ShadowDeviceOptimizer) UpdateDeviceRTT(deviceID string, rtt int64) {
	sdo.rttManager.UpdateRTT(deviceID, rtt)

	// Negotiate MTU based on RTT
	sdo.mtuManager.NegotiateMTU(deviceID, rtt)

	// Get current MTU
	mtu := sdo.mtuManager.GetCurrentMTU(deviceID)

	// Optimize Gap based on MTU and RTT
	sdo.gapOptimizer.OptimizeGap(deviceID, mtu, rtt)
}

// GetDeviceOptimization gets optimization parameters for a device
func (sdo *ShadowDeviceOptimizer) GetDeviceOptimization(deviceID string) map[string]interface{} {
	rtt := sdo.rttManager.GetEWMARTT(deviceID)
	mtu := sdo.mtuManager.GetCurrentMTU(deviceID)
	gap := sdo.gapOptimizer.GetCurrentGap(deviceID)

	return map[string]interface{}{
		"rtt": rtt,
		"mtu": mtu,
		"gap": gap,
	}
}

// UpdateShadowDeviceProfile updates communication profile of shadow device
func (sdo *ShadowDeviceOptimizer) UpdateShadowDeviceProfile(shadowDevice *model.ShadowDevice) {
	if shadowDevice == nil {
		return
	}

	deviceID := shadowDevice.PhysicalDeviceID

	rtt := sdo.rttManager.GetEWMARTT(deviceID)
	mtu := sdo.mtuManager.GetCurrentMTU(deviceID)
	gap := sdo.gapOptimizer.GetCurrentGap(deviceID)

	// Initialize communication profile if not exists
	if shadowDevice.CommunicationProfile == nil {
		shadowDevice.CommunicationProfile = &model.DeviceCommunicationProfile{
			DeviceID:        deviceID,
			ChannelID:       shadowDevice.ChannelID,
			ProtocolType:    "", // Should be obtained from device info
			LastUpdated:     time.Now(),
			RTTSamples:      []int64{},
			RTTSampleWindow: 20,
			EWMARTT:         rtt,
			CurrentMTU:      mtu,
			MaxMTU:          1500,
			MinMTU:          128,
			CurrentGap:      gap,
			MaxGap:          512,
			GapFillStrategy: 1, // 1: Linear interpolation
		}
	} else {
		// Update existing communication profile
		shadowDevice.CommunicationProfile.EWMARTT = rtt
		shadowDevice.CommunicationProfile.CurrentMTU = mtu
		shadowDevice.CommunicationProfile.CurrentGap = gap
		shadowDevice.CommunicationProfile.LastUpdated = time.Now()
	}

	// Add RTT samples
	rttSamples := sdo.rttManager.GetRTTSamples(deviceID)
	if len(rttSamples) > 0 {
		shadowDevice.CommunicationProfile.RTTSamples = rttSamples
	}
}

// GetRTTManager returns the RTT manager
func (sdo *ShadowDeviceOptimizer) GetRTTManager() *scheduler.RTTManager {
	return sdo.rttManager
}

// GetMTUManager returns the MTU manager
func (sdo *ShadowDeviceOptimizer) GetMTUManager() *scheduler.MTUManager {
	return sdo.mtuManager
}

// GetGapOptimizer returns the Gap optimizer
func (sdo *ShadowDeviceOptimizer) GetGapOptimizer() *scheduler.GapOptimizer {
	return sdo.gapOptimizer
}

// ClearDeviceData clears all optimization data for a device
func (sdo *ShadowDeviceOptimizer) ClearDeviceData(deviceID string) {
	sdo.rttManager.ClearRTTData(deviceID)
	sdo.mtuManager.ClearMTUData(deviceID)
	sdo.gapOptimizer.ClearGapData(deviceID)
}

// GetAllDevices gets all device IDs with optimization data
func (sdo *ShadowDeviceOptimizer) GetAllDevices() []string {
	// TODO: Implement logic to get all device IDs
	// Return empty list for now
	return []string{}
}

// LogDeviceOptimization logs optimization data for a device
func (sdo *ShadowDeviceOptimizer) LogDeviceOptimization(deviceID string) {
	opts := sdo.GetDeviceOptimization(deviceID)
	log.Printf("Device %s optimization: RTT=%d, MTU=%d, Gap=%d",
		deviceID, opts["rtt"], opts["mtu"], opts["gap"])
}
