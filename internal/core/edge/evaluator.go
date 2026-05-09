package edge

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/expr-lang/expr"
)

var bitAccessRegex = regexp.MustCompile(`\b([a-zA-Z_]\w*)\.(?:bit\.)?(\d+)\b`)
var bitMapRegex = regexp.MustCompile(`^bitget\(v,\s*(\d+)\)$`)
var bitSetRegex = regexp.MustCompile(`^bitset\((\d+),\s*(\d+)\)$`)
var bitSetValueRegex = regexp.MustCompile(`^bitset\((\d+),\s*value\)$`)

// evaluateThreshold evaluates a threshold condition expression.
func evaluateThreshold(condition string, env map[string]any) (bool, error) {
	env = prepareExprEnv(env)
	condition = preprocessExpression(condition)
	program, err := expr.Compile(condition, expr.Env(env))
	if err != nil {
		return false, err
	}
	output, err := expr.Run(program, env)
	if err != nil {
		return false, err
	}
	if res, ok := output.(bool); ok {
		return res, nil
	}
	return false, fmt.Errorf("condition must return boolean")
}

// evaluateCalculation evaluates a calculation expression.
func evaluateCalculation(expression string, env map[string]any) (any, error) {
	env = prepareExprEnv(env)
	expression = preprocessExpression(expression)
	program, err := expr.Compile(expression, expr.Env(env))
	if err != nil {
		return nil, err
	}
	output, err := expr.Run(program, env)
	if err != nil {
		return nil, err
	}
	return output, nil
}

// preprocessExpression preprocesses expressions to handle bit access syntax.
func preprocessExpression(input string) string {
	return bitAccessRegex.ReplaceAllStringFunc(input, func(match string) string {
		submatches := bitAccessRegex.FindStringSubmatch(match)
		if len(submatches) == 3 {
			// Parse N
			if n, err := strconv.Atoi(submatches[2]); err == nil {
				// Convert 1-based index to 0-based, but keep 0 as 0
				bitIndex := n
				if n > 0 {
					bitIndex = n - 1
				}
				return fmt.Sprintf("bitget(%s, %d)", submatches[1], bitIndex)
			}
			return fmt.Sprintf("bitget(%s, %s)", submatches[1], submatches[2])
		}
		return match
	})
}

// prepareExprEnv prepares the expression environment with bitwise operations.
func prepareExprEnv(env map[string]any) map[string]any {
	if env == nil {
		env = make(map[string]any)
	}
	// Check if already populated to avoid re-adding
	if _, ok := env["bitand"]; ok {
		return env
	}

	env["bitand"] = func(a, b any) (int64, error) { return bitwiseOp(a, b, func(x, y int64) int64 { return x & y }) }
	env["bitor"] = func(a, b any) (int64, error) { return bitwiseOp(a, b, func(x, y int64) int64 { return x | y }) }
	env["bitxor"] = func(a, b any) (int64, error) { return bitwiseOp(a, b, func(x, y int64) int64 { return x ^ y }) }
	env["bitnot"] = func(a any) (int64, error) { return bitwiseUnary(a, func(x int64) int64 { return ^x }) }
	env["bitshl"] = func(a, b any) (int64, error) { return bitwiseOp(a, b, func(x, y int64) int64 { return x << y }) }
	env["bitshr"] = func(a, b any) (int64, error) { return bitwiseOp(a, b, func(x, y int64) int64 { return x >> y }) }

	env["bitget"] = func(val, pos any) (int64, error) {
		v, err := toInt64(val)
		if err != nil {
			return 0, err
		}
		p, err := toInt64(pos)
		if err != nil {
			return 0, err
		}
		if p < 0 || p > 63 {
			return 0, fmt.Errorf("bit position out of range")
		}
		return (v >> p) & 1, nil
	}

	env["bitset"] = func(val, pos, newBit any) (int64, error) {
		v, err := toInt64(val)
		if err != nil {
			return 0, err
		}
		p, err := toInt64(pos)
		if err != nil {
			return 0, err
		}
		b, err := toInt64(newBit)
		if err != nil {
			return 0, err
		}
		if p < 0 || p > 63 {
			return 0, fmt.Errorf("bit position out of range")
		}
		if b != 0 {
			return v | (1 << p), nil
		}
		return v &^ (1 << p), nil
	}

	return env
}

// bitwiseOp performs a binary bitwise operation.
func bitwiseOp(a, b any, op func(int64, int64) int64) (int64, error) {
	ia, err := toInt64(a)
	if err != nil {
		return 0, err
	}
	ib, err := toInt64(b)
	if err != nil {
		return 0, err
	}
	return op(ia, ib), nil
}

// bitwiseUnary performs a unary bitwise operation.
func bitwiseUnary(a any, op func(int64) int64) (int64, error) {
	ia, err := toInt64(a)
	if err != nil {
		return 0, err
	}
	return op(ia), nil
}

// toFloat converts a value to float64.
func toFloat(v any) (float64, bool) {
	switch i := v.(type) {
	case float64:
		return i, true
	case float32:
		return float64(i), true
	case int:
		return float64(i), true
	case int64:
		return float64(i), true
	case int32:
		return float64(i), true
	case uint:
		return float64(i), true
	case uint64:
		return float64(i), true
	case uint32:
		return float64(i), true
	case string:
		f, err := strconv.ParseFloat(i, 64)
		return f, err == nil
	case bool:
		if i {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

// toInt64 converts a value to int64.
func toInt64(v any) (int64, error) {
	switch val := v.(type) {
	case int:
		return int64(val), nil
	case int8:
		return int64(val), nil
	case int16:
		return int64(val), nil
	case int32:
		return int64(val), nil
	case int64:
		return val, nil
	case uint:
		return int64(val), nil
	case uint8:
		return int64(val), nil
	case uint16:
		return int64(val), nil
	case uint32:
		return int64(val), nil
	case uint64:
		return int64(val), nil
	case float32:
		return int64(val), nil
	case float64:
		return int64(val), nil
	case string:
		f, err := strconv.ParseFloat(val, 64)
		if err == nil {
			return int64(f), nil
		}
		// Try parsing as int directly if float parse fails (though float parse handles ints)
		i, err := strconv.ParseInt(val, 0, 64)
		if err == nil {
			return i, nil
		}
		return 0, fmt.Errorf("cannot convert string '%s' to int64", val)
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}
