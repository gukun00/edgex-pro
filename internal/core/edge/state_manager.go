package edge

import (
	"edge-gateway/internal/model"
	"edge-gateway/internal/storage"
	"encoding/json"
	"fmt"
	"log"
	"time"
)

// GetRuleStates returns a copy of all rule runtime states.
func (e *Engine) GetRuleStates() map[string]*model.RuleRuntimeState {
	e.stateMu.RLock()
	defer e.stateMu.RUnlock()

	copy := make(map[string]*model.RuleRuntimeState)
	for k, v := range e.ruleStates {
		// Deep copy or shallow copy? Ptr is fine if we don't modify it outside
		c := *v
		copy[k] = &c
	}
	return copy
}

// restoreState restores rule states and windows from storage.
func (e *Engine) restoreState() {
	if e.store == nil {
		return
	}
	// Restore Rule States
	e.store.LoadAll(storage.BucketRuleState, func(k, v []byte) error {
		var state model.RuleRuntimeState
		if err := json.Unmarshal(v, &state); err == nil {
			e.stateMu.Lock()
			e.ruleStates[state.RuleID] = &state
			e.stateMu.Unlock()
		}
		return nil
	})

	// Restore Windows
	e.store.LoadAll(storage.BucketWindow, func(k, v []byte) error {
		var data []model.Value
		if err := json.Unmarshal(v, &data); err == nil {
			e.stateMu.Lock()
			e.windows[string(k)] = data
			e.stateMu.Unlock()
		}
		return nil
	})
	log.Println("Edge Compute state restored from DB")
}

// saveRuleState persists a rule's runtime state to storage.
func (e *Engine) saveRuleState(ruleID string) {
	if e.store == nil {
		return
	}
	e.stateMu.RLock()
	statePtr, ok := e.ruleStates[ruleID]
	var stateCopy model.RuleRuntimeState
	if ok && statePtr != nil {
		stateCopy = *statePtr // Shallow copy to avoid race during marshal
	}
	e.stateMu.RUnlock()

	if ok && statePtr != nil {
		if err := e.store.SaveData(storage.BucketRuleState, ruleID, stateCopy); err != nil {
			log.Printf("Failed to save rule state for %s: %v", ruleID, err)
		}
	}
}

// recordMinuteSnapshot records a minute-level snapshot of rule state.
func (e *Engine) recordMinuteSnapshot(state *model.RuleRuntimeState) {
	if e.store == nil {
		return
	}

	minuteKey := time.Now().Format("2006-01-02 15:04")
	cacheKey := fmt.Sprintf("%s_%s", state.RuleID, minuteKey)

	e.bblotMu.Lock()
	snap, exists := e.minuteCache[cacheKey]
	if !exists {
		snap = &model.RuleMinuteSnapshot{
			RuleID:    state.RuleID,
			RuleName:  state.RuleName,
			Minute:    minuteKey,
			Status:    state.CurrentStatus,
			UpdatedAt: time.Now(),
		}
		e.minuteCache[cacheKey] = snap
	}

	// Update snapshot
	snap.Status = state.CurrentStatus
	snap.TriggerCount = state.TriggerCount
	snap.LastValue = state.LastValue
	snap.LastTrigger = state.LastTrigger
	snap.ErrorMessage = state.ErrorMessage
	snap.UpdatedAt = time.Now()

	// Create a copy for async saving to avoid race conditions
	snapCopy := *snap
	e.bblotMu.Unlock()

	// Persist asynchronously
	go func(snapshot model.RuleMinuteSnapshot) {
		// Use minuteKey as part of the key to ensure one record per minute per rule
		key := fmt.Sprintf("%s_%s", snapshot.RuleID, snapshot.Minute)
		if err := e.store.SaveData("bblot", key, snapshot); err != nil {
			log.Printf("Failed to save bblot snapshot: %v", err)
		}
	}(snapCopy)
}

// QueryLogs retrieves logs based on time range and optional rule ID.
func (e *Engine) QueryLogs(start, end time.Time, ruleID string) ([]model.RuleMinuteSnapshot, error) {
	if e.store == nil {
		return nil, fmt.Errorf("storage not initialized")
	}

	var logs []model.RuleMinuteSnapshot
	bucket := "bblot"

	startStr := start.Format("2006-01-02 15:04")
	endStr := end.Format("2006-01-02 15:04")

	if ruleID != "" {
		// Optimized range scan
		minKey := fmt.Sprintf("%s_%s", ruleID, startStr)
		maxKey := fmt.Sprintf("%s_%s", ruleID, endStr)

		err := e.store.LoadRange(bucket, minKey, maxKey, func(k, v []byte) error {
			var snap model.RuleMinuteSnapshot
			if err := json.Unmarshal(v, &snap); err != nil {
				return nil // Skip invalid data
			}
			logs = append(logs, snap)
			return nil
		})
		return logs, err
	}

	// Full scan and filter
	err := e.store.LoadAll(bucket, func(k, v []byte) error {
		var snap model.RuleMinuteSnapshot
		if err := json.Unmarshal(v, &snap); err != nil {
			return nil
		}
		// Filter by time range
		if snap.Minute >= startStr && snap.Minute <= endStr {
			logs = append(logs, snap)
		}
		return nil
	})

	return logs, err
}
