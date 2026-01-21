package diagnostics

import (
	"fmt"

	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/types"
)

// NilSafetyChecker detects potential nil dereference issues.
type NilSafetyChecker struct {
	engine *Engine
}

// NewNilSafetyChecker creates a new nil safety checker.
func NewNilSafetyChecker(engine *Engine) *NilSafetyChecker {
	return &NilSafetyChecker{engine: engine}
}

// CheckCall checks a method call for nil safety issues.
func (c *NilSafetyChecker) CheckCall(node *prism.CallNode) []Diagnostic {
	var diagnostics []Diagnostic

	if node.Receiver == nil {
		return nil
	}

	// Skip safe navigation operator
	if node.IsSAFE_NAVIGATION() {
		return nil
	}

	receiverType := c.getReceiverType(node.Receiver)

	if types.IsNilable(receiverType) {
		loc := c.engine.nodeLocation(node)
		methodName := node.Name

		if methodName == "nil?" {
			return nil
		}

		diagnostic := Diagnostic{
			Message: fmt.Sprintf(
				"method '%s' called on potentially nil receiver (type: %s)",
				methodName,
				receiverType.String(),
			),
			Severity: SeverityWarning,
			Location: loc,
			Code:     "nil-receiver",
			Source:   "static-ruby",
		}

		diagnostic.RelatedInfo = append(diagnostic.RelatedInfo, RelatedInfo{
			Message:  fmt.Sprintf("Consider using safe navigation: receiver&.%s", methodName),
			Location: loc,
		})

		diagnostics = append(diagnostics, diagnostic)
	}

	return diagnostics
}

func (c *NilSafetyChecker) getReceiverType(node prism.Node) types.Type {
	switch n := node.(type) {
	case *prism.LocalVariableReadNode:
		name := n.Name

		if t := c.engine.Flow().GetType(name); t != nil {
			return t
		}

		if sym := c.engine.CurrentScope().LookupVariable(name); sym != nil {
			return sym.Type
		}

	case *prism.InstanceVariableReadNode:
		name := n.Name
		if sym := c.engine.CurrentScope().LookupInstanceVar(name); sym != nil {
			return sym.Type
		}

	case *prism.CallNode:
		return c.engine.InferType(n)

	case *prism.NilNode:
		return types.Nil

	default:
		return c.engine.InferType(n)
	}

	return types.Unknown
}

// CheckArrayAccess checks for nil safety on array/hash access.
func (c *NilSafetyChecker) CheckArrayAccess(receiver prism.Node, loc parser.Location) *Diagnostic {
	receiverType := c.getReceiverType(receiver)

	if classType, ok := receiverType.(*types.ClassType); ok {
		switch classType.Name {
		case "Array", "Hash":
			return &Diagnostic{
				Message:  fmt.Sprintf("accessing %s element returns nilable value; consider checking for nil", classType.Name),
				Severity: SeverityHint,
				Location: loc,
				Code:     "nilable-access",
				Source:   "static-ruby",
			}
		}
	}

	return nil
}
