package edge

import (
	"testing"
)

func TestEvaluateThreshold(t *testing.T) {
	tests := []struct {
		Name      string
		Condition string
		Env       map[string]any
		Want      bool
		WantErr   bool
	}{
		{
			Name:      "Simple True",
			Condition: "v > 10",
			Env:       map[string]any{"v": 11.0},
			Want:      true,
			WantErr:   false,
		},
		{
			Name:      "Simple False",
			Condition: "v > 10",
			Env:       map[string]any{"v": 9.0},
			Want:      false,
			WantErr:   false,
		},
		{
			Name:      "Multi Var Success",
			Condition: "t1 > 1 && t2 > 3",
			Env:       map[string]any{"t1": 2.0, "t2": 4.0},
			Want:      true,
			WantErr:   false,
		},
		{
			Name:      "Multi Var Fail",
			Condition: "t1 > 1 && t2 > 3",
			Env:       map[string]any{"t1": 2.0, "t2": 1.0},
			Want:      false,
			WantErr:   false,
		},
		{
			Name:      "String Comparison",
			Condition: `status == "OK"`,
			Env:       map[string]any{"status": "OK"},
			Want:      true,
			WantErr:   false,
		},
		{
			Name:      "Invalid Syntax",
			Condition: "v >",
			Env:       map[string]any{"v": 10},
			Want:      false,
			WantErr:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := evaluateThreshold(tc.Condition, tc.Env)
			if (err != nil) != tc.WantErr {
				t.Errorf("evaluateThreshold() error = %v, wantErr %v", err, tc.WantErr)
				return
			}
			if got != tc.Want {
				t.Errorf("evaluateThreshold() = %v, want %v", got, tc.Want)
			}
		})
	}
}

func TestEvaluateCalculation(t *testing.T) {
	tests := []struct {
		Name       string
		Expression string
		Env        map[string]any
		WantErr    bool
	}{
		{
			Name:       "Basic Addition",
			Expression: "v + 1",
			Env:        map[string]any{"v": 10.0},
			WantErr:    false,
		},
		{
			Name:       "Multiplication",
			Expression: "v * 2",
			Env:        map[string]any{"v": 5.0},
			WantErr:    false,
		},
		{
			Name:       "Complex Expression",
			Expression: "(t1 + t2) / 2",
			Env:        map[string]any{"t1": 10.0, "t2": 20.0},
			WantErr:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.Name, func(t *testing.T) {
			result, err := evaluateCalculation(tc.Expression, tc.Env)
			if (err != nil) != tc.WantErr {
				t.Errorf("evaluateCalculation() error = %v, wantErr %v", err, tc.WantErr)
				return
			}
			if !tc.WantErr && result == nil {
				t.Errorf("evaluateCalculation() returned nil result")
			}
		})
	}
}
