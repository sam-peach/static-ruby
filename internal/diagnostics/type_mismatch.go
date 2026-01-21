package diagnostics

import (
	"fmt"

	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/symbols"
	"github.com/sampeach/static-ruby/internal/types"
)

// TypeMismatchChecker detects type mismatch issues.
type TypeMismatchChecker struct {
	engine *Engine
}

// NewTypeMismatchChecker creates a new type mismatch checker.
func NewTypeMismatchChecker(engine *Engine) *TypeMismatchChecker {
	return &TypeMismatchChecker{engine: engine}
}

// CheckCall checks method call arguments for type mismatches.
func (c *TypeMismatchChecker) CheckCall(node *prism.CallNode) []Diagnostic {
	var diagnostics []Diagnostic

	methodName := node.Name

	// Check for impossible type comparisons
	if diag := c.checkComparisonOperation(node); diag != nil {
		diagnostics = append(diagnostics, *diag)
	}

	var methodSym *symbols.Symbol

	if node.Receiver != nil {
		receiverType := c.engine.InferType(node.Receiver)
		if classType, ok := receiverType.(*types.ClassType); ok {
			methodSym = c.lookupMethod(classType.Name, methodName)
		}
	} else {
		methodSym = c.engine.CurrentScope().LookupMethod(methodName)
	}

	if methodSym == nil {
		return diagnostics
	}

	methodType, ok := methodSym.Type.(*types.MethodType)
	if !ok {
		return nil
	}

	if node.Arguments == nil {
		requiredCount := c.countRequiredParams(methodType.Params)
		if requiredCount > 0 {
			loc := c.engine.nodeLocation(node)
			diagnostics = append(diagnostics, Diagnostic{
				Message:  fmt.Sprintf("method '%s' expects %d argument(s) but got 0", methodName, requiredCount),
				Severity: SeverityError,
				Location: loc,
				Code:     "wrong-arg-count",
				Source:   "static-ruby",
			})
		}
		return diagnostics
	}

	if node.Arguments == nil {
		return nil
	}

	argList := node.Arguments.Arguments

	requiredCount := c.countRequiredParams(methodType.Params)
	maxCount := len(methodType.Params)
	hasRest := c.hasRestParam(methodType.Params)

	if len(argList) < requiredCount {
		loc := c.engine.nodeLocation(node)
		diagnostics = append(diagnostics, Diagnostic{
			Message:  fmt.Sprintf("method '%s' expects at least %d argument(s) but got %d", methodName, requiredCount, len(argList)),
			Severity: SeverityError,
			Location: loc,
			Code:     "wrong-arg-count",
			Source:   "static-ruby",
		})
		return diagnostics
	}

	if !hasRest && len(argList) > maxCount {
		loc := c.engine.nodeLocation(node)
		diagnostics = append(diagnostics, Diagnostic{
			Message:  fmt.Sprintf("method '%s' expects at most %d argument(s) but got %d", methodName, maxCount, len(argList)),
			Severity: SeverityError,
			Location: loc,
			Code:     "wrong-arg-count",
			Source:   "static-ruby",
		})
		return diagnostics
	}

	for i, arg := range argList {
		if i >= len(methodType.Params) {
			break
		}

		param := methodType.Params[i]
		if param.Rest || param.KeyRest {
			continue
		}

		argType := c.engine.InferType(arg)
		expectedType := param.Type

		if _, unknown := expectedType.(types.UnknownType); unknown {
			continue
		}

		if !argType.IsAssignableTo(expectedType) {
			loc := c.engine.nodeLocation(arg)
			diagnostics = append(diagnostics, Diagnostic{
				Message: fmt.Sprintf(
					"argument %d has type '%s' but parameter '%s' expects '%s'",
					i+1, argType.String(), param.Name, expectedType.String(),
				),
				Severity: SeverityError,
				Location: loc,
				Code:     "type-mismatch",
				Source:   "static-ruby",
			})
		}
	}

	return diagnostics
}

// CheckLocalVarWrite checks variable assignments for type mismatches.
func (c *TypeMismatchChecker) CheckLocalVarWrite(node *prism.LocalVariableWriteNode) []Diagnostic {
	var diagnostics []Diagnostic

	name := node.Name
	valueType := c.engine.InferType(node.Value)

	sym := c.engine.CurrentScope().LookupVariable(name)
	if sym == nil {
		return nil
	}

	declaredType := sym.Type

	if _, unknown := declaredType.(types.UnknownType); unknown {
		return nil
	}

	if !valueType.IsAssignableTo(declaredType) {
		loc := c.engine.nodeLocation(node)
		diagnostics = append(diagnostics, Diagnostic{
			Message: fmt.Sprintf(
				"cannot assign '%s' to variable '%s' with type '%s'",
				valueType.String(), name, declaredType.String(),
			),
			Severity: SeverityError,
			Location: loc,
			Code:     "type-mismatch",
			Source:   "static-ruby",
		})
	}

	return diagnostics
}

// CheckReturn checks return statements for type mismatches.
func (c *TypeMismatchChecker) CheckReturn(node *prism.ReturnNode) []Diagnostic {
	var diagnostics []Diagnostic

	methodScope := c.findMethodScope()
	if methodScope == nil {
		return nil
	}

	var methodSym *symbols.Symbol
	for _, sym := range c.engine.Table.AllSymbols() {
		if sym.Kind == symbols.SymbolMethod && sym.Scope == methodScope {
			methodSym = sym
			break
		}
	}

	if methodSym == nil {
		return nil
	}

	methodType, ok := methodSym.Type.(*types.MethodType)
	if !ok {
		return nil
	}

	expectedType := methodType.ReturnType

	if _, unknown := expectedType.(types.UnknownType); unknown {
		return nil
	}

	var returnType types.Type = types.Nil
	if node.Arguments != nil {
		args := node.Arguments.Arguments
		if len(args) == 1 {
			returnType = c.engine.InferType(args[0])
		} else if len(args) > 1 {
			var elemTypes []types.Type
			for _, arg := range args {
				elemTypes = append(elemTypes, c.engine.InferType(arg))
			}
			returnType = types.Array(types.Union(elemTypes...))
		}
	}

	if !returnType.IsAssignableTo(expectedType) {
		loc := c.engine.nodeLocation(node)
		diagnostics = append(diagnostics, Diagnostic{
			Message: fmt.Sprintf(
				"return type '%s' does not match declared return type '%s'",
				returnType.String(), expectedType.String(),
			),
			Severity: SeverityError,
			Location: loc,
			Code:     "return-type-mismatch",
			Source:   "static-ruby",
		})
	}

	return diagnostics
}

// CheckMethodReturnType checks the method's inferred return type against its declaration.
func (c *TypeMismatchChecker) CheckMethodReturnType(node *prism.DefNode, sym *symbols.Symbol) []Diagnostic {
	var diagnostics []Diagnostic

	methodType, ok := sym.Type.(*types.MethodType)
	if !ok {
		return nil
	}

	declaredReturnType := methodType.ReturnType

	if _, unknown := declaredReturnType.(types.UnknownType); unknown {
		return nil
	}

	var inferredReturnType types.Type = types.Nil
	if node.Body != nil {
		inferredReturnType = c.engine.InferType(node.Body)
	}

	if !inferredReturnType.IsAssignableTo(declaredReturnType) {
		loc := c.engine.nodeLocation(node)
		diagnostics = append(diagnostics, Diagnostic{
			Message: fmt.Sprintf(
				"method '%s' returns '%s' but is declared to return '%s'",
				node.Name, inferredReturnType.String(), declaredReturnType.String(),
			),
			Severity: SeverityWarning,
			Location: loc,
			Code:     "return-type-mismatch",
			Source:   "static-ruby",
		})
	}

	return diagnostics
}

func (c *TypeMismatchChecker) lookupMethod(className, methodName string) *symbols.Symbol {
	if classSym := c.engine.Table.GlobalScope.LookupConstant(className); classSym != nil && classSym.Scope != nil {
		if methodSym := classSym.Scope.LookupMethod(methodName); methodSym != nil {
			return methodSym
		}
	}

	if classSym := c.engine.CurrentScope().LookupConstant(className); classSym != nil && classSym.Scope != nil {
		if methodSym := classSym.Scope.LookupMethod(methodName); methodSym != nil {
			return methodSym
		}
	}

	return nil
}

func (c *TypeMismatchChecker) countRequiredParams(params []types.Param) int {
	count := 0
	for _, p := range params {
		if !p.Optional && !p.Rest && !p.KeyRest {
			count++
		}
	}
	return count
}

func (c *TypeMismatchChecker) hasRestParam(params []types.Param) bool {
	for _, p := range params {
		if p.Rest {
			return true
		}
	}
	return false
}

func (c *TypeMismatchChecker) findMethodScope() *symbols.Scope {
	scope := c.engine.CurrentScope()
	for scope != nil {
		if scope.Kind == symbols.ScopeMethod {
			return scope
		}
		scope = scope.Parent
	}
	return nil
}

// checkComparisonOperation checks for impossible type comparisons.
func (c *TypeMismatchChecker) checkComparisonOperation(node *prism.CallNode) *Diagnostic {
	methodName := node.Name

	// Check comparison operators
	isOrderingComparison := false
	isEqualityComparison := false
	switch methodName {
	case "<", ">", "<=", ">=", "<=>":
		isOrderingComparison = true
	case "==", "!=":
		isEqualityComparison = true
	default:
		return nil
	}

	if node.Receiver == nil || node.Arguments == nil {
		return nil
	}

	if len(node.Arguments.Arguments) != 1 {
		return nil
	}

	leftType := c.engine.InferType(node.Receiver)
	rightType := c.engine.InferType(node.Arguments.Arguments[0])

	// Skip if either type is unknown
	if _, unknown := leftType.(types.UnknownType); unknown {
		return nil
	}
	if _, unknown := rightType.(types.UnknownType); unknown {
		return nil
	}

	// For ordering comparisons, check if types are comparable
	if isOrderingComparison && !c.areTypesComparable(leftType, rightType) {
		loc := c.engine.nodeLocation(node)
		return &Diagnostic{
			Message: fmt.Sprintf(
				"comparison '%s' between incompatible types '%s' and '%s'",
				methodName, leftType.String(), rightType.String(),
			),
			Severity: SeverityError,
			Location: loc,
			Code:     "incompatible-comparison",
			Source:   "static-ruby",
		}
	}

	// For equality comparisons, check if types could possibly be equal
	if isEqualityComparison && !c.typesCouldBeEqual(leftType, rightType) {
		loc := c.engine.nodeLocation(node)
		return &Diagnostic{
			Message: fmt.Sprintf(
				"comparison '%s' between incompatible types '%s' and '%s' will always be %s",
				methodName, leftType.String(), rightType.String(),
				map[string]string{"==": "false", "!=": "true"}[methodName],
			),
			Severity: SeverityError,
			Location: loc,
			Code:     "incompatible-comparison",
			Source:   "static-ruby",
		}
	}

	return nil
}

// areTypesComparable checks if two types can be meaningfully compared.
func (c *TypeMismatchChecker) areTypesComparable(left, right types.Type) bool {
	leftCategory := c.getTypeCategory(left)
	rightCategory := c.getTypeCategory(right)

	// Unknown categories are always comparable (permissive)
	if leftCategory == "unknown" || rightCategory == "unknown" {
		return true
	}

	// Same category is comparable
	if leftCategory == rightCategory {
		return true
	}

	// Numeric types are comparable with each other
	if leftCategory == "numeric" && rightCategory == "numeric" {
		return true
	}

	return false
}

// getTypeCategory returns a category for type comparison purposes.
func (c *TypeMismatchChecker) getTypeCategory(t types.Type) string {
	switch tt := t.(type) {
	case *types.PrimitiveType:
		switch tt.Name {
		case "Integer", "Float", "Numeric":
			return "numeric"
		case "String":
			return "string"
		case "Symbol":
			return "symbol"
		case "TrueClass", "FalseClass":
			return "boolean"
		}
	case types.NilType:
		return "nil"
	case *types.ClassType:
		switch tt.Name {
		case "Integer", "Float", "Numeric":
			return "numeric"
		case "String":
			return "string"
		case "Symbol":
			return "symbol"
		}
		return "object"
	case *types.UnionType:
		// For unions, check if all members are in the same category
		if len(tt.Types) == 0 {
			return "unknown"
		}
		firstCategory := c.getTypeCategory(tt.Types[0])
		for _, ut := range tt.Types[1:] {
			if c.getTypeCategory(ut) != firstCategory {
				return "mixed"
			}
		}
		return firstCategory
	}
	return "unknown"
}

// typesCouldBeEqual checks if two types could possibly be equal.
// This is used for == and != comparisons to detect impossible equality checks.
func (c *TypeMismatchChecker) typesCouldBeEqual(left, right types.Type) bool {
	// Handle union types - check if any combination could be equal
	if leftUnion, ok := left.(*types.UnionType); ok {
		for _, lt := range leftUnion.Types {
			if c.typesCouldBeEqual(lt, right) {
				return true
			}
		}
		return false
	}
	if rightUnion, ok := right.(*types.UnionType); ok {
		for _, rt := range rightUnion.Types {
			if c.typesCouldBeEqual(left, rt) {
				return true
			}
		}
		return false
	}

	// nil can only equal nil
	_, leftIsNil := left.(types.NilType)
	_, rightIsNil := right.(types.NilType)
	if leftIsNil || rightIsNil {
		return leftIsNil == rightIsNil
	}

	// Get categories for comparison
	leftCategory := c.getTypeCategory(left)
	rightCategory := c.getTypeCategory(right)

	// Unknown categories are permissive
	if leftCategory == "unknown" || rightCategory == "unknown" {
		return true
	}

	// Same category could be equal
	if leftCategory == rightCategory {
		return true
	}

	// Numeric types could be equal (1 == 1.0 is true in Ruby)
	if leftCategory == "numeric" && rightCategory == "numeric" {
		return true
	}

	// Different categories cannot be equal
	return false
}
