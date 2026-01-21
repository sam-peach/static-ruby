package diagnostics

import (
	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/inference"
)

// DeadBranchChecker detects unreachable code in conditional branches.
type DeadBranchChecker struct {
	engine *Engine
}

// NewDeadBranchChecker creates a new dead branch checker.
func NewDeadBranchChecker(engine *Engine) *DeadBranchChecker {
	return &DeadBranchChecker{engine: engine}
}

// CheckIf checks an if statement for dead branches.
func (c *DeadBranchChecker) CheckIf(node *prism.IfNode) []Diagnostic {
	var diagnostics []Diagnostic

	// Check the main condition, passing the diagnostics engine's flow state
	result := c.engine.Inference.EvaluateCondition(node.Predicate, c.engine.Flow())

	switch result {
	case inference.ConditionAlwaysFalse:
		// The if-branch will never execute
		if node.Statements != nil {
			loc := c.engine.nodeLocation(node.Predicate)
			diagnostics = append(diagnostics, Diagnostic{
				Message:  "condition is always false; branch will never execute",
				Severity: SeverityError,
				Location: loc,
				Code:     "dead-branch",
				Source:   "static-ruby",
			})
		}
	case inference.ConditionAlwaysTrue:
		// The else-branch will never execute (if present)
		if node.Subsequent != nil {
			loc := c.engine.nodeLocation(node.Predicate)
			diagnostics = append(diagnostics, Diagnostic{
				Message:  "condition is always true; else branch will never execute",
				Severity: SeverityError,
				Location: loc,
				Code:     "dead-branch",
				Source:   "static-ruby",
			})
		}
	}

	// Check elsif chains
	diagnostics = append(diagnostics, c.checkElsifChain(node.Subsequent)...)

	return diagnostics
}

// checkElsifChain recursively checks elsif branches.
func (c *DeadBranchChecker) checkElsifChain(node prism.Node) []Diagnostic {
	if node == nil {
		return nil
	}

	var diagnostics []Diagnostic

	switch n := node.(type) {
	case *prism.IfNode:
		// This is an elsif
		result := c.engine.Inference.EvaluateCondition(n.Predicate, c.engine.Flow())

		switch result {
		case inference.ConditionAlwaysFalse:
			if n.Statements != nil {
				loc := c.engine.nodeLocation(n.Predicate)
				diagnostics = append(diagnostics, Diagnostic{
					Message:  "condition is always false; branch will never execute",
					Severity: SeverityError,
					Location: loc,
					Code:     "dead-branch",
					Source:   "static-ruby",
				})
			}
		case inference.ConditionAlwaysTrue:
			if n.Subsequent != nil {
				loc := c.engine.nodeLocation(n.Predicate)
				diagnostics = append(diagnostics, Diagnostic{
					Message:  "condition is always true; else branch will never execute",
					Severity: SeverityError,
					Location: loc,
					Code:     "dead-branch",
					Source:   "static-ruby",
				})
			}
		}

		// Continue checking the chain
		diagnostics = append(diagnostics, c.checkElsifChain(n.Subsequent)...)
	}

	return diagnostics
}

// CheckUnless checks an unless statement for dead branches.
func (c *DeadBranchChecker) CheckUnless(node *prism.UnlessNode) []Diagnostic {
	var diagnostics []Diagnostic

	result := c.engine.Inference.EvaluateCondition(node.Predicate, c.engine.Flow())

	switch result {
	case inference.ConditionAlwaysTrue:
		// unless true => body never executes
		if node.Statements != nil {
			loc := c.engine.nodeLocation(node.Predicate)
			diagnostics = append(diagnostics, Diagnostic{
				Message:  "condition is always true; unless branch will never execute",
				Severity: SeverityError,
				Location: loc,
				Code:     "dead-branch",
				Source:   "static-ruby",
			})
		}
	case inference.ConditionAlwaysFalse:
		// unless false => else never executes
		if node.ElseClause != nil {
			loc := c.engine.nodeLocation(node.Predicate)
			diagnostics = append(diagnostics, Diagnostic{
				Message:  "condition is always false; else branch will never execute",
				Severity: SeverityError,
				Location: loc,
				Code:     "dead-branch",
				Source:   "static-ruby",
			})
		}
	}

	return diagnostics
}
