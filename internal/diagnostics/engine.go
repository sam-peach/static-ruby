// Package diagnostics provides error and warning detection for Ruby code.
package diagnostics

import (
	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/inference"
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/symbols"
	"github.com/sampeach/static-ruby/internal/types"
)

// Severity represents the severity of a diagnostic.
type Severity int

const (
	SeverityError Severity = iota
	SeverityWarning
	SeverityInfo
	SeverityHint
)

func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityInfo:
		return "info"
	case SeverityHint:
		return "hint"
	default:
		return "unknown"
	}
}

// Diagnostic represents a code issue.
type Diagnostic struct {
	Message  string
	Severity Severity
	Location parser.Location
	Code     string
	Source   string
	RelatedInfo []RelatedInfo
}

// RelatedInfo provides additional context for a diagnostic.
type RelatedInfo struct {
	Message  string
	Location parser.Location
	FilePath string
}

// Engine runs all diagnostic checks on Ruby code.
type Engine struct {
	Table     *symbols.Table
	Inference *inference.Engine

	currentFile  *symbols.FileInfo
	currentScope *symbols.Scope
	flow         *inference.FlowState
	source       string

	nilChecker        *NilSafetyChecker
	typeChecker       *TypeMismatchChecker
	deadBranchChecker *DeadBranchChecker
}

// NewEngine creates a new diagnostics engine.
func NewEngine(table *symbols.Table, inf *inference.Engine) *Engine {
	e := &Engine{
		Table:     table,
		Inference: inf,
	}
	e.nilChecker = NewNilSafetyChecker(e)
	e.typeChecker = NewTypeMismatchChecker(e)
	e.deadBranchChecker = NewDeadBranchChecker(e)
	return e
}

// CheckFile runs all diagnostics on a file.
func (e *Engine) CheckFile(path string, result *parser.ParseResult) []Diagnostic {
	e.currentFile = e.Table.GetFile(path)
	if e.currentFile == nil {
		return nil
	}
	e.currentScope = e.currentFile.Scope
	e.flow = inference.NewFlowState()
	e.source = result.Source

	// Build suppression map from comments
	suppressionMap := BuildSuppressionMap(result.Comments)

	var diagnostics []Diagnostic

	for _, err := range result.Errors {
		diagnostics = append(diagnostics, Diagnostic{
			Message:  err.Message,
			Severity: SeverityError,
			Location: err.Location,
			Code:     "parse-error",
			Source:   "static-ruby",
		})
	}

	diagnostics = append(diagnostics, e.checkNode(result.AST)...)

	// Filter out suppressed diagnostics
	diagnostics = suppressionMap.FilterDiagnostics(diagnostics)

	return diagnostics
}

func (e *Engine) checkNode(node prism.Node) []Diagnostic {
	if node == nil {
		return nil
	}

	var diagnostics []Diagnostic

	switch n := node.(type) {
	case *prism.ProgramNode:
		diagnostics = append(diagnostics, e.checkNode(n.Statements)...)

	case *prism.StatementsNode:
		for _, stmt := range n.Body {
			diagnostics = append(diagnostics, e.checkNode(stmt)...)
		}

	case *prism.ClassNode:
		diagnostics = append(diagnostics, e.checkClass(n)...)

	case *prism.ModuleNode:
		diagnostics = append(diagnostics, e.checkModule(n)...)

	case *prism.DefNode:
		diagnostics = append(diagnostics, e.checkDef(n)...)

	case *prism.CallNode:
		diagnostics = append(diagnostics, e.nilChecker.CheckCall(n)...)
		diagnostics = append(diagnostics, e.typeChecker.CheckCall(n)...)
		if n.Receiver != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Receiver)...)
		}
		if n.Arguments != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Arguments)...)
		}
		if n.Block != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Block)...)
		}

	case *prism.LocalVariableWriteNode:
		diagnostics = append(diagnostics, e.typeChecker.CheckLocalVarWrite(n)...)
		diagnostics = append(diagnostics, e.checkNode(n.Value)...)
		// Track constant values for dead branch detection
		if cv := e.Inference.ExtractConstantValue(n.Value); cv != nil {
			e.flow.SetConstant(n.Name, cv)
		} else {
			e.flow.ClearConstant(n.Name)
		}

	case *prism.InstanceVariableWriteNode:
		diagnostics = append(diagnostics, e.checkNode(n.Value)...)

	case *prism.IfNode:
		diagnostics = append(diagnostics, e.checkIf(n)...)

	case *prism.UnlessNode:
		diagnostics = append(diagnostics, e.checkUnless(n)...)

	case *prism.WhileNode:
		diagnostics = append(diagnostics, e.checkNode(n.Predicate)...)
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}

	case *prism.UntilNode:
		diagnostics = append(diagnostics, e.checkNode(n.Predicate)...)
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}

	case *prism.CaseNode:
		if n.Predicate != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Predicate)...)
		}
		for _, when := range n.Conditions {
			diagnostics = append(diagnostics, e.checkNode(when)...)
		}
		if n.ElseClause != nil {
			diagnostics = append(diagnostics, e.checkNode(n.ElseClause)...)
		}

	case *prism.BeginNode:
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}
		if n.RescueClause != nil {
			diagnostics = append(diagnostics, e.checkNode(n.RescueClause)...)
		}
		if n.ElseClause != nil {
			diagnostics = append(diagnostics, e.checkNode(n.ElseClause)...)
		}
		if n.EnsureClause != nil {
			diagnostics = append(diagnostics, e.checkNode(n.EnsureClause)...)
		}

	case *prism.BlockNode:
		if n.Body != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Body)...)
		}

	case *prism.LambdaNode:
		if n.Body != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Body)...)
		}

	case *prism.ArgumentsNode:
		for _, arg := range n.Arguments {
			diagnostics = append(diagnostics, e.checkNode(arg)...)
		}

	case *prism.ArrayNode:
		for _, elem := range n.Elements {
			diagnostics = append(diagnostics, e.checkNode(elem)...)
		}

	case *prism.HashNode:
		for _, elem := range n.Elements {
			diagnostics = append(diagnostics, e.checkNode(elem)...)
		}

	case *prism.AssocNode:
		diagnostics = append(diagnostics, e.checkNode(n.Key)...)
		diagnostics = append(diagnostics, e.checkNode(n.Value)...)

	case *prism.ParenthesesNode:
		if n.Body != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Body)...)
		}

	case *prism.AndNode:
		diagnostics = append(diagnostics, e.checkNode(n.Left)...)
		diagnostics = append(diagnostics, e.checkNode(n.Right)...)

	case *prism.OrNode:
		diagnostics = append(diagnostics, e.checkNode(n.Left)...)
		diagnostics = append(diagnostics, e.checkNode(n.Right)...)

	case *prism.WhenNode:
		for _, cond := range n.Conditions {
			diagnostics = append(diagnostics, e.checkNode(cond)...)
		}
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}

	case *prism.ElseNode:
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}

	case *prism.RescueNode:
		for _, exc := range n.Exceptions {
			diagnostics = append(diagnostics, e.checkNode(exc)...)
		}
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}
		if n.Subsequent != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Subsequent)...)
		}

	case *prism.EnsureNode:
		if n.Statements != nil {
			diagnostics = append(diagnostics, e.checkNode(n.Statements)...)
		}

	case *prism.ReturnNode:
		if n.Arguments != nil {
			diagnostics = append(diagnostics, e.typeChecker.CheckReturn(n)...)
			diagnostics = append(diagnostics, e.checkNode(n.Arguments)...)
		}
	}

	return diagnostics
}

func (e *Engine) checkClass(node *prism.ClassNode) []Diagnostic {
	var diagnostics []Diagnostic

	name := extractConstantName(node.ConstantPath)
	if classSym := e.currentScope.LookupConstant(name); classSym != nil && classSym.Scope != nil {
		oldScope := e.currentScope
		e.currentScope = classSym.Scope

		if node.Body != nil {
			diagnostics = append(diagnostics, e.checkNode(node.Body)...)
		}

		e.currentScope = oldScope
	}

	return diagnostics
}

func (e *Engine) checkModule(node *prism.ModuleNode) []Diagnostic {
	var diagnostics []Diagnostic

	name := extractConstantName(node.ConstantPath)
	if modSym := e.currentScope.LookupConstant(name); modSym != nil && modSym.Scope != nil {
		oldScope := e.currentScope
		e.currentScope = modSym.Scope

		if node.Body != nil {
			diagnostics = append(diagnostics, e.checkNode(node.Body)...)
		}

		e.currentScope = oldScope
	}

	return diagnostics
}

func (e *Engine) checkDef(node *prism.DefNode) []Diagnostic {
	var diagnostics []Diagnostic

	name := node.Name
	if methodSym := e.currentScope.LookupMethod(name); methodSym != nil && methodSym.Scope != nil {
		oldScope := e.currentScope
		oldFlow := e.flow
		e.currentScope = methodSym.Scope
		e.flow = inference.NewFlowState()

		if node.Body != nil {
			diagnostics = append(diagnostics, e.checkNode(node.Body)...)
		}

		diagnostics = append(diagnostics, e.typeChecker.CheckMethodReturnType(node, methodSym)...)

		e.currentScope = oldScope
		e.flow = oldFlow
	}

	return diagnostics
}

func (e *Engine) checkIf(node *prism.IfNode) []Diagnostic {
	var diagnostics []Diagnostic

	// Check for dead branches
	diagnostics = append(diagnostics, e.deadBranchChecker.CheckIf(node)...)

	diagnostics = append(diagnostics, e.checkNode(node.Predicate)...)

	e.analyzePredicate(node.Predicate, true)

	if node.Statements != nil {
		diagnostics = append(diagnostics, e.checkNode(node.Statements)...)
	}

	e.flow.Reset()
	e.analyzePredicate(node.Predicate, false)

	if node.Subsequent != nil {
		diagnostics = append(diagnostics, e.checkNode(node.Subsequent)...)
	}

	e.flow.Reset()

	return diagnostics
}

func (e *Engine) checkUnless(node *prism.UnlessNode) []Diagnostic {
	var diagnostics []Diagnostic

	// Check for dead branches
	diagnostics = append(diagnostics, e.deadBranchChecker.CheckUnless(node)...)

	diagnostics = append(diagnostics, e.checkNode(node.Predicate)...)

	e.analyzePredicate(node.Predicate, false)

	if node.Statements != nil {
		diagnostics = append(diagnostics, e.checkNode(node.Statements)...)
	}

	e.flow.Reset()
	e.analyzePredicate(node.Predicate, true)

	if node.ElseClause != nil {
		diagnostics = append(diagnostics, e.checkNode(node.ElseClause)...)
	}

	e.flow.Reset()

	return diagnostics
}

func (e *Engine) analyzePredicate(node prism.Node, inThenBranch bool) {
	if node == nil {
		return
	}

	switch n := node.(type) {
	case *prism.CallNode:
		if n.Name == "nil?" && n.Receiver != nil {
			if varRead, ok := n.Receiver.(*prism.LocalVariableReadNode); ok {
				varName := varRead.Name
				if inThenBranch {
					e.flow.SetType(varName, types.Nil)
				} else {
					if sym := e.currentScope.LookupVariable(varName); sym != nil {
						if unionType, ok := sym.Type.(*types.UnionType); ok {
							e.flow.SetType(varName, unionType.NonNilType())
						}
					}
				}
			}
		}
	case *prism.LocalVariableReadNode:
		varName := n.Name
		if inThenBranch {
			if sym := e.currentScope.LookupVariable(varName); sym != nil {
				if unionType, ok := sym.Type.(*types.UnionType); ok {
					e.flow.SetType(varName, unionType.NonNilType())
				}
			}
		}
	}
}

func (e *Engine) InferType(node prism.Node) types.Type {
	return e.Inference.InferNode(node)
}

func (e *Engine) CurrentScope() *symbols.Scope {
	return e.currentScope
}

func (e *Engine) Flow() *inference.FlowState {
	return e.flow
}

func (e *Engine) nodeLocation(node prism.Node) parser.Location {
	return parser.NodeLocationWithSource(node, e.source)
}

func extractConstantName(node prism.Node) string {
	switch n := node.(type) {
	case *prism.ConstantReadNode:
		return n.Name
	case *prism.ConstantPathNode:
		if n.Name != nil {
			return *n.Name
		}
		return ""
	default:
		return ""
	}
}
