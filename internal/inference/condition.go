package inference

import (
	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/types"
)

// ConditionResult represents the result of statically evaluating a condition.
type ConditionResult int

const (
	// ConditionUnknown means the condition cannot be statically determined.
	ConditionUnknown ConditionResult = iota
	// ConditionAlwaysTrue means the condition is always true.
	ConditionAlwaysTrue
	// ConditionAlwaysFalse means the condition is always false.
	ConditionAlwaysFalse
)

// EvaluateCondition attempts to statically evaluate a condition node.
// Returns ConditionUnknown if the result cannot be determined at compile time.
// If flow is nil, the engine's internal flow state is used.
func (e *Engine) EvaluateCondition(node prism.Node, flow *FlowState) ConditionResult {
	if node == nil {
		return ConditionUnknown
	}

	// Use provided flow state or fall back to engine's internal state
	if flow == nil {
		flow = e.flow
	}

	switch n := node.(type) {
	case *prism.TrueNode:
		return ConditionAlwaysTrue
	case *prism.FalseNode:
		return ConditionAlwaysFalse
	case *prism.NilNode:
		return ConditionAlwaysFalse
	case *prism.CallNode:
		return e.evaluateCallCondition(n, flow)
	case *prism.LocalVariableReadNode:
		return e.evaluateVariableCondition(n, flow)
	}

	return ConditionUnknown
}

// evaluateCallCondition evaluates method call conditions like ==, !=, <, >, nil?, etc.
func (e *Engine) evaluateCallCondition(node *prism.CallNode, flow *FlowState) ConditionResult {
	methodName := node.Name

	switch methodName {
	case "==":
		return e.evaluateEquality(node, false, flow)
	case "!=":
		return e.evaluateEquality(node, true, flow)
	case "<":
		return e.evaluateNumericComparison(node, func(a, b float64) bool { return a < b }, flow)
	case ">":
		return e.evaluateNumericComparison(node, func(a, b float64) bool { return a > b }, flow)
	case "<=":
		return e.evaluateNumericComparison(node, func(a, b float64) bool { return a <= b }, flow)
	case ">=":
		return e.evaluateNumericComparison(node, func(a, b float64) bool { return a >= b }, flow)
	case "nil?":
		return e.evaluateNilCheck(node, flow)
	}

	return ConditionUnknown
}

// evaluateEquality evaluates == and != comparisons.
func (e *Engine) evaluateEquality(node *prism.CallNode, isNotEqual bool, flow *FlowState) ConditionResult {
	if node.Receiver == nil || node.Arguments == nil {
		return ConditionUnknown
	}

	if len(node.Arguments.Arguments) != 1 {
		return ConditionUnknown
	}

	leftVal := e.getConstantValue(node.Receiver, flow)
	rightVal := e.getConstantValue(node.Arguments.Arguments[0], flow)

	if leftVal == nil || rightVal == nil {
		return ConditionUnknown
	}

	isEqual := e.valuesEqual(leftVal, rightVal)

	if isNotEqual {
		isEqual = !isEqual
	}

	if isEqual {
		return ConditionAlwaysTrue
	}
	return ConditionAlwaysFalse
}

// evaluateNumericComparison evaluates <, >, <=, >= comparisons.
func (e *Engine) evaluateNumericComparison(node *prism.CallNode, compare func(a, b float64) bool, flow *FlowState) ConditionResult {
	if node.Receiver == nil || node.Arguments == nil {
		return ConditionUnknown
	}

	if len(node.Arguments.Arguments) != 1 {
		return ConditionUnknown
	}

	leftVal := e.getConstantValue(node.Receiver, flow)
	rightVal := e.getConstantValue(node.Arguments.Arguments[0], flow)

	if leftVal == nil || rightVal == nil {
		return ConditionUnknown
	}

	leftNum, leftOk := e.toFloat64(leftVal)
	rightNum, rightOk := e.toFloat64(rightVal)

	if !leftOk || !rightOk {
		return ConditionUnknown
	}

	if compare(leftNum, rightNum) {
		return ConditionAlwaysTrue
	}
	return ConditionAlwaysFalse
}

// evaluateNilCheck evaluates nil? method calls.
func (e *Engine) evaluateNilCheck(node *prism.CallNode, flow *FlowState) ConditionResult {
	if node.Receiver == nil {
		return ConditionUnknown
	}

	receiverVal := e.getConstantValue(node.Receiver, flow)
	if receiverVal == nil {
		return ConditionUnknown
	}

	// Check if the value is nil
	if _, isNil := receiverVal.Type.(types.NilType); isNil {
		return ConditionAlwaysTrue
	}

	// If we know the value is a non-nil constant, nil? is always false
	return ConditionAlwaysFalse
}

// evaluateVariableCondition evaluates a variable used directly as a condition.
func (e *Engine) evaluateVariableCondition(node *prism.LocalVariableReadNode, flow *FlowState) ConditionResult {
	cv := flow.GetConstant(node.Name)
	if cv == nil {
		return ConditionUnknown
	}

	// In Ruby, nil and false are falsy, everything else is truthy
	if _, isNil := cv.Type.(types.NilType); isNil {
		return ConditionAlwaysFalse
	}

	if cv.Type.Equal(types.FalseClass) {
		return ConditionAlwaysFalse
	}

	// Any other constant value is truthy
	return ConditionAlwaysTrue
}

// getConstantValue extracts a constant value from a node.
func (e *Engine) getConstantValue(node prism.Node, flow *FlowState) *ConstantValue {
	// First try to extract directly from literal
	if cv := e.ExtractConstantValue(node); cv != nil {
		return cv
	}

	// Try to get from variable tracking
	if varRead, ok := node.(*prism.LocalVariableReadNode); ok {
		return flow.GetConstant(varRead.Name)
	}

	return nil
}

// valuesEqual compares two constant values for equality.
func (e *Engine) valuesEqual(left, right *ConstantValue) bool {
	// nil == nil
	if left.Value == nil && right.Value == nil {
		return true
	}

	// nil != anything else
	if left.Value == nil || right.Value == nil {
		return false
	}

	// Compare by value
	switch lv := left.Value.(type) {
	case int64:
		if rv, ok := right.Value.(int64); ok {
			return lv == rv
		}
		if rv, ok := right.Value.(float64); ok {
			return float64(lv) == rv
		}
	case float64:
		if rv, ok := right.Value.(float64); ok {
			return lv == rv
		}
		if rv, ok := right.Value.(int64); ok {
			return lv == float64(rv)
		}
	case string:
		if rv, ok := right.Value.(string); ok {
			return lv == rv
		}
	case bool:
		if rv, ok := right.Value.(bool); ok {
			return lv == rv
		}
	}

	return false
}

// toFloat64 converts a constant value to float64 for numeric comparisons.
func (e *Engine) toFloat64(cv *ConstantValue) (float64, bool) {
	switch v := cv.Value.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}
