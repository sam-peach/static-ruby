package inference

import (
	"github.com/sampeach/static-ruby/internal/types"
)

// ConstantValue represents a statically known constant value.
type ConstantValue struct {
	Type  types.Type
	Value interface{} // int64, float64, string, bool, or nil
}

// FlowState tracks type narrowing through control flow.
type FlowState struct {
	// narrowedTypes maps variable names to their narrowed types
	narrowedTypes map[string]types.Type

	// constants maps variable names to their known constant values
	constants map[string]*ConstantValue

	// parent is the parent flow state (for nested scopes)
	parent *FlowState

	// isUnreachable indicates this branch is unreachable
	isUnreachable bool
}

// NewFlowState creates a new flow state.
func NewFlowState() *FlowState {
	return &FlowState{
		narrowedTypes: make(map[string]types.Type),
		constants:     make(map[string]*ConstantValue),
	}
}

// Fork creates a child flow state for a branch.
func (f *FlowState) Fork() *FlowState {
	child := &FlowState{
		narrowedTypes: make(map[string]types.Type),
		constants:     make(map[string]*ConstantValue),
		parent:        f,
	}
	// Copy current narrowings
	for k, v := range f.narrowedTypes {
		child.narrowedTypes[k] = v
	}
	// Copy current constants
	for k, v := range f.constants {
		child.constants[k] = v
	}
	return child
}

// GetType returns the narrowed type for a variable, if any.
func (f *FlowState) GetType(name string) types.Type {
	if t, ok := f.narrowedTypes[name]; ok {
		return t
	}
	if f.parent != nil {
		return f.parent.GetType(name)
	}
	return nil
}

// SetType narrows the type of a variable in the current flow.
func (f *FlowState) SetType(name string, t types.Type) {
	f.narrowedTypes[name] = t
}

// ClearType removes narrowing for a variable.
func (f *FlowState) ClearType(name string) {
	delete(f.narrowedTypes, name)
}

// SetConstant sets a known constant value for a variable.
func (f *FlowState) SetConstant(name string, cv *ConstantValue) {
	f.constants[name] = cv
}

// GetConstant returns the known constant value for a variable, if any.
func (f *FlowState) GetConstant(name string) *ConstantValue {
	if cv, ok := f.constants[name]; ok {
		return cv
	}
	if f.parent != nil {
		return f.parent.GetConstant(name)
	}
	return nil
}

// ClearConstant removes the constant value tracking for a variable.
func (f *FlowState) ClearConstant(name string) {
	delete(f.constants, name)
}

// Reset clears all narrowed types and constants.
func (f *FlowState) Reset() {
	f.narrowedTypes = make(map[string]types.Type)
	f.constants = make(map[string]*ConstantValue)
}

// MarkUnreachable marks this branch as unreachable.
func (f *FlowState) MarkUnreachable() {
	f.isUnreachable = true
}

// IsUnreachable returns true if this branch is unreachable.
func (f *FlowState) IsUnreachable() bool {
	return f.isUnreachable
}

// Merge merges two flow states from divergent branches.
// Returns a new flow state representing the state after both branches.
func Merge(then, els *FlowState) *FlowState {
	result := NewFlowState()

	// If one branch is unreachable, use the other
	if then.isUnreachable {
		for k, v := range els.narrowedTypes {
			result.narrowedTypes[k] = v
		}
		for k, v := range els.constants {
			result.constants[k] = v
		}
		return result
	}
	if els.isUnreachable {
		for k, v := range then.narrowedTypes {
			result.narrowedTypes[k] = v
		}
		for k, v := range then.constants {
			result.constants[k] = v
		}
		return result
	}

	// Collect all variables from both branches
	allVars := make(map[string]bool)
	for k := range then.narrowedTypes {
		allVars[k] = true
	}
	for k := range els.narrowedTypes {
		allVars[k] = true
	}

	// For each variable, compute the union of types from both branches
	for varName := range allVars {
		thenType := then.narrowedTypes[varName]
		elseType := els.narrowedTypes[varName]

		if thenType != nil && elseType != nil {
			if thenType.Equal(elseType) {
				result.narrowedTypes[varName] = thenType
			} else {
				result.narrowedTypes[varName] = types.Union(thenType, elseType)
			}
		}
		// If only one branch narrows, we can't safely assume the narrowing holds
	}

	// Constants are only preserved if both branches have the same value
	// (conservative approach - if branches diverge, we lose constant tracking)

	return result
}

// NarrowToNonNil narrows a type to remove nil.
func NarrowToNonNil(t types.Type) types.Type {
	if union, ok := t.(*types.UnionType); ok {
		return union.NonNilType()
	}
	// If not a union and not nil, return as-is
	if _, isNil := t.(types.NilType); isNil {
		return types.Unknown
	}
	return t
}

// NarrowToNil narrows a type to just nil.
func NarrowToNil(t types.Type) types.Type {
	if types.IsNilable(t) {
		return types.Nil
	}
	// If type can't be nil, this branch is unreachable
	return types.Nil
}
