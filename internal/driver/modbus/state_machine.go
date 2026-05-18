package modbus

import (
	"sync"
	"time"

	"go.uber.org/zap"
)

type DeviceState string

const (
	StateOnline     DeviceState = "ONLINE"
	StateDegraded   DeviceState = "DEGRADED"
	StateOffline    DeviceState = "OFFLINE"
	StateRecovering DeviceState = "RECOVERING"
	StateProbing    DeviceState = "PROBING"
)

type DeviceStateMachine struct {
	state            DeviceState
	failCount        int
	lastSuccess      time.Time
	degradeThreshold int
	recoverThreshold int
	mu               sync.Mutex
}

func NewDeviceStateMachine() *DeviceStateMachine {
	return &DeviceStateMachine{
		state:            StateOnline,
		degradeThreshold: 3,
		recoverThreshold: 1, // Recover immediately on success, or maybe require multiple?
	}
}

func (sm *DeviceStateMachine) OnFailure() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	prevState := sm.state
	sm.failCount++
	if sm.failCount >= sm.degradeThreshold*2 {
		sm.state = StateOffline
	} else if sm.failCount >= sm.degradeThreshold {
		sm.state = StateDegraded
	}

	// 记录状态变更日志
	if sm.state != prevState {
		zap.L().Warn("[Modbus] Device state changed",
			zap.String("previous_state", string(prevState)),
			zap.String("current_state", string(sm.state)),
			zap.Int("fail_count", sm.failCount),
			zap.Int("degrade_threshold", sm.degradeThreshold),
		)

		// 如果是降级状态，提示等待重连
		if sm.state == StateDegraded {
			zap.L().Info("[Modbus] Device is in DEGRADED state, waiting for reconnect",
				zap.Int("fail_count", sm.failCount),
				zap.String("hint", "System will automatically retry connection based on channel retry policy"),
			)
		} else if sm.state == StateOffline {
			zap.L().Error("[Modbus] Device is OFFLINE, waiting for reconnect",
				zap.Int("fail_count", sm.failCount),
				zap.String("hint", "System will automatically retry connection with exponential backoff (5s -> 10s -> 20s -> ... -> 5min)"),
			)
		}
	}
}

func (sm *DeviceStateMachine) OnSuccess() {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	prevState := sm.state
	sm.failCount = 0
	sm.lastSuccess = time.Now()

	if sm.state == StateOffline || sm.state == StateDegraded {
		sm.state = StateRecovering
		// In next cycle it might become Online if stable
		// For simplicity, let's switch to Online immediately or have a recovering phase
		sm.state = StateOnline
	} else {
		sm.state = StateOnline
	}

	// 记录恢复日志
	if prevState != StateOnline && sm.state == StateOnline {
		zap.L().Info("[Modbus] Device recovered to ONLINE state",
			zap.String("previous_state", string(prevState)),
			zap.Int("fail_count_before_reset", sm.failCount),
		)
	}
}

func (sm *DeviceStateMachine) GetState() DeviceState {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.state
}

func (sm *DeviceStateMachine) SetProbing() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.state = StateProbing
}

func (sm *DeviceStateMachine) SetRunning() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.state = StateOnline
}
