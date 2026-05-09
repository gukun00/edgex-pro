package edge

import (
	"edge-gateway/internal/model"
	"edge-gateway/internal/storage"
	"fmt"
	"time"
)

// evaluateWindow evaluates a window-based rule with aggregation.
func (e *Engine) evaluateWindow(rule model.EdgeRule, val model.Value, baseEnv map[string]any) (bool, model.Value, error) {
	if rule.Window == nil {
		return false, val, fmt.Errorf("missing window config")
	}

	e.stateMu.Lock()
	history := e.windows[rule.ID]
	history = append(history, val)

	// Window Logic (Simplified: Count based or Time based)
	// For now, assume Size is duration "10s" or count "10"
	// Parse Size
	sizeDur, errDur := time.ParseDuration(rule.Window.Size)
	isTimeWindow := errDur == nil

	var filtered []model.Value
	if isTimeWindow {
		cutoff := val.TS.Add(-sizeDur)
		for _, v := range history {
			if v.TS.After(cutoff) || v.TS.Equal(cutoff) {
				filtered = append(filtered, v)
			}
		}
	} else {
		// Count window
		count := 10 // Default
		fmt.Sscanf(rule.Window.Size, "%d", &count)
		if len(history) > count {
			filtered = history[len(history)-count:]
		} else {
			filtered = history
		}
	}

	e.windows[rule.ID] = filtered
	e.stateMu.Unlock()

	// Persist window data asynchronously
	go e.saveWindowData(rule.ID)

	// Aggregation
	var result float64
	var count int
	var minVal, maxVal float64
	var firstVal, lastVal float64
	var firstTime, lastTime time.Time

	for i, v := range filtered {
		f, ok := toFloat(v.Value)
		if ok {
			if i == 0 {
				minVal = f
				maxVal = f
				firstVal = f
				firstTime = v.TS
			}
			lastVal = f
			lastTime = v.TS

			switch rule.Window.AggrFunc {
			case "sum", "avg":
				result += f
			case "max":
				if f > maxVal {
					maxVal = f
				}
			case "min":
				if f < minVal {
					minVal = f
				}
			}
			count++
		}
	}

	switch rule.Window.AggrFunc {
	case "max":
		result = maxVal
	case "min":
		result = minVal
	case "avg":
		if count > 0 {
			result = result / float64(count)
		}
	case "count":
		result = float64(count)
	case "rate":
		// (Last - First) / Duration (in seconds)
		if count > 1 {
			duration := lastTime.Sub(firstTime).Seconds()
			if duration > 0 {
				result = (lastVal - firstVal) / duration
			} else {
				result = 0
			}
		} else {
			result = 0
		}
	}

	// Evaluate Condition against Result
	env := make(map[string]any)
	for k, v := range baseEnv {
		env[k] = v
	}
	env["value"] = result

	triggered, err := evaluateThreshold(rule.Condition, env)

	outputVal := val
	outputVal.Value = result

	return triggered, outputVal, err
}

// GetWindowData retrieves the current window data for a rule.
func (e *Engine) GetWindowData(ruleID string) []model.Value {
	e.stateMu.RLock()
	defer e.stateMu.RUnlock()

	if data, ok := e.windows[ruleID]; ok {
		// Return a copy
		res := make([]model.Value, len(data))
		copy(res, data)
		return res
	}
	return []model.Value{}
}

// saveWindowData persists window data to storage.
func (e *Engine) saveWindowData(ruleID string) {
	if e.store == nil {
		return
	}
	e.stateMu.RLock()
	data, ok := e.windows[ruleID]
	e.stateMu.RUnlock()

	if ok {
		e.store.SaveData(storage.BucketWindow, ruleID, data)
	}
}
