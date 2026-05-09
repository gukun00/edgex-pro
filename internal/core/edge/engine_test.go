package edge

import (
	"context"
	"edge-gateway/internal/core/pipeline"
	"edge-gateway/internal/model"
	"testing"
	"time"
)

// TestDeviceWriter is a mock for testing device write operations
type TestDeviceWriter struct {
	WriteCount int
	LastValue  any
}

func (m *TestDeviceWriter) WritePoint(channelID, deviceID, pointID string, value any) error {
	m.WriteCount++
	m.LastValue = value
	return nil
}

func (m *TestDeviceWriter) ReadPoint(channelID, deviceID, pointID string) (model.Value, error) {
	return model.Value{Value: 0}, nil
}

func TestEdgeAction_DirectWrite(t *testing.T) {
	e := NewEngine(nil, nil, nil)
	mockWriter := &TestDeviceWriter{}
	e.SetDeviceWriter(mockWriter)

	// Action without expression, only value config
	action := model.RuleAction{
		Type: "device_control",
		Config: map[string]any{
			"channel_id": "ch1",
			"device_id":  "dev1",
			"point_id":   "p1",
			"value":      "123", // Static value
		},
	}

	val := model.Value{Value: 10}
	env := map[string]any{"v": 10}

	err := e.executeSingleAction(context.Background(), "rule1", action, val, env)
	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	if mockWriter.WriteCount != 1 {
		t.Errorf("Expected 1 write, got %d", mockWriter.WriteCount)
	}
	if mockWriter.LastValue != "123" {
		t.Errorf("Expected value '123', got %v", mockWriter.LastValue)
	}
}

func TestEdgeAction_DirectWrite_Fallback(t *testing.T) {
	e := NewEngine(nil, nil, nil)
	mockWriter := &TestDeviceWriter{}
	e.SetDeviceWriter(mockWriter)

	// Action without expression and without value config -> use triggering value
	action := model.RuleAction{
		Type: "device_control",
		Config: map[string]any{
			"channel_id": "ch1",
			"device_id":  "dev1",
			"point_id":   "p1",
		},
	}

	val := model.Value{Value: 999}
	env := map[string]any{"v": 999}

	err := e.executeSingleAction(context.Background(), "rule1", action, val, env)
	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	if mockWriter.WriteCount != 1 {
		t.Errorf("Expected 1 write, got %d", mockWriter.WriteCount)
	}
	if mockWriter.LastValue != 999 {
		t.Errorf("Expected value 999, got %v", mockWriter.LastValue)
	}
}

func TestEdgeAction_FrequencyLimit(t *testing.T) {
	e := NewEngine(nil, nil, nil)
	mockWriter := &TestDeviceWriter{}
	e.SetDeviceWriter(mockWriter)

	ruleID := "rule_freq"
	// Initialize state
	e.stateMu.Lock()
	e.ruleStates[ruleID] = &model.RuleRuntimeState{
		RuleID: ruleID,
	}
	e.stateMu.Unlock()

	action := model.RuleAction{
		Type: "device_control",
		Config: map[string]any{
			"channel_id": "ch1",
			"device_id":  "dev1",
			"point_id":   "p1",
			"value":      "test",
			"interval":   "100ms", // Limit
		},
	}
	actions := []model.RuleAction{action}

	val := model.Value{Value: 1}
	env := map[string]any{}

	// 1st Execution: Should pass
	e.executeActions(ruleID, actions, val, env)
	time.Sleep(10 * time.Millisecond) // Wait for goroutine

	if mockWriter.WriteCount != 1 {
		t.Errorf("First execution failed. Writes: %d", mockWriter.WriteCount)
	}

	// 2nd Execution (Immediate): Should be skipped
	e.executeActions(ruleID, actions, val, env)
	time.Sleep(10 * time.Millisecond)

	if mockWriter.WriteCount != 1 {
		t.Errorf("Second execution should be skipped. Writes: %d", mockWriter.WriteCount)
	}

	// Wait for interval
	time.Sleep(100 * time.Millisecond)

	// 3rd Execution: Should pass
	e.executeActions(ruleID, actions, val, env)
	time.Sleep(10 * time.Millisecond)

	if mockWriter.WriteCount != 2 {
		t.Errorf("Third execution failed. Writes: %d", mockWriter.WriteCount)
	}
}

func TestEngine_StateLogic(t *testing.T) {
	// Setup
	pl := pipeline.NewDataPipeline(10)
	e := NewEngine(pl, nil, func(rules []model.EdgeRule) error { return nil })
	e.Start()
	defer e.Stop()

	// Define Rule
	rule := model.EdgeRule{
		ID:          "rule-state-test",
		Name:        "Test Rule",
		Type:        "state",
		Enable:      true,
		TriggerMode: "always",
		Sources: []model.RuleSource{
			{Alias: "t1", ChannelID: "ch1", DeviceID: "dev1", PointID: "p1"},
		},
		Condition: "t1 > 10",
		State: &model.StateConfig{
			Duration: "100ms",
			Count:    3,
		},
		Actions: []model.RuleAction{
			{Type: "log"},
		},
	}

	e.LoadRules([]model.EdgeRule{rule})

	// Helper to feed value
	feed := func(val float64) {
		v := model.Value{
			ChannelID: "ch1",
			DeviceID:  "dev1",
			PointID:   "p1",
			Value:     val,
			TS:        time.Now(),
		}
		e.handleValue(v)
		time.Sleep(10 * time.Millisecond) // Wait for worker
	}

	// 1. Initial State
	states := e.GetRuleStates()
	if len(states) != 0 {
		// Rule state is created on first execution
	}

	// 2. Feed value that meets condition (1st time)
	feed(20.0)
	states = e.GetRuleStates()
	if states["rule-state-test"] == nil {
		t.Fatal("Rule state not created")
	}
	if states["rule-state-test"].CurrentStatus == "ALARM" {
		t.Fatal("Rule should not trigger yet (Count 1, Dur < 100ms)")
	}

	// 3. Feed value (2nd time)
	feed(20.0)
	states = e.GetRuleStates()
	if states["rule-state-test"].CurrentStatus == "ALARM" {
		t.Fatal("Rule should not trigger yet (Count 2, Dur < 100ms)")
	}

	// 4. Feed value (3rd time) - Count met, Duration not met
	feed(20.0)
	states = e.GetRuleStates()
	if states["rule-state-test"].CurrentStatus == "ALARM" {
		t.Fatal("Rule should not trigger yet (Count 3, Dur < 100ms)")
	}

	// 5. Wait for Duration
	time.Sleep(150 * time.Millisecond)

	// 6. Feed value (4th time) - Both met
	feed(20.0)
	states = e.GetRuleStates()
	if states["rule-state-test"].CurrentStatus != "ALARM" {
		t.Fatalf("Rule SHOULD trigger now (Count 4, Dur > 100ms). Status: %s", states["rule-state-test"].CurrentStatus)
	}

	// 7. Feed value that fails condition -> Reset
	feed(5.0)
	states = e.GetRuleStates()
	if states["rule-state-test"].CurrentStatus == "ALARM" {
		// Depending on implementation, ALARM might stick if not "on_change" or if logic keeps it.
		// But evaluateState resets ConditionStart/Count when condition fails.
		// And executeRule sets status to NORMAL if triggered=false.
		t.Fatal("Rule should reset to NORMAL")
	}

	// 8. Feed value meeting condition again (1st time after reset)
	feed(20.0)
	states = e.GetRuleStates()
	if states["rule-state-test"].ConditionCount != 1 {
		t.Fatalf("ConditionCount should be 1, got %d", states["rule-state-test"].ConditionCount)
	}
}
