// Package inference provides type inference for Ruby code.
package inference

import (
	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/symbols"
	"github.com/sampeach/static-ruby/internal/types"
	"github.com/sampeach/static-ruby/internal/yard"
)

// Engine performs type inference on Ruby code.
type Engine struct {
	Table      *symbols.Table
	YardParser *yard.Parser
	TypeParser *yard.TypeParser

	// Current context during inference
	currentFile  *symbols.FileInfo
	currentScope *symbols.Scope
	flow         *FlowState
}

// NewEngine creates a new type inference engine.
func NewEngine(table *symbols.Table) *Engine {
	return &Engine{
		Table:      table,
		YardParser: yard.NewParser(),
		TypeParser: yard.NewTypeParser(),
	}
}

// InferFile runs type inference on a file.
func (e *Engine) InferFile(path string, result *parser.ParseResult) {
	e.currentFile = e.Table.GetFile(path)
	e.currentScope = e.currentFile.Scope
	e.flow = NewFlowState()

	// First pass: collect YARD type annotations
	e.collectYARDTypes()

	// Second pass: infer types from expressions
	e.inferNode(result.AST)
}

// collectYARDTypes processes YARD comments and applies type information.
func (e *Engine) collectYARDTypes() {
	for _, sym := range e.currentFile.Symbols {
		if sym.DocComment == "" {
			continue
		}

		doc := e.YardParser.Parse(sym.DocComment)

		switch sym.Kind {
		case symbols.SymbolMethod:
			e.applyMethodTypes(sym, doc)
		case symbols.SymbolVariable, symbols.SymbolInstanceVar, symbols.SymbolClassVar:
			if doc.Type != nil {
				sym.Type = e.TypeParser.Parse(doc.Type.Type)
			}
		}
	}
}

// applyMethodTypes applies YARD type information to a method symbol.
func (e *Engine) applyMethodTypes(sym *symbols.Symbol, doc *yard.DocComment) {
	if sym.Scope == nil {
		return
	}

	// Apply parameter types
	for _, paramTag := range doc.Params {
		if paramSym := sym.Scope.LookupVariable(paramTag.Name); paramSym != nil {
			if paramTag.Type != "" {
				paramSym.Type = e.TypeParser.Parse(paramTag.Type)
			}
		}
	}

	// Apply return type
	if doc.Return != nil && doc.Return.Type != "" {
		returnType := e.TypeParser.Parse(doc.Return.Type)

		// Build method type
		var params []types.Param
		for _, paramTag := range doc.Params {
			params = append(params, types.Param{
				Name: paramTag.Name,
				Type: e.TypeParser.Parse(paramTag.Type),
			})
		}

		sym.Type = &types.MethodType{
			Params:     params,
			ReturnType: returnType,
		}
	}
}

// InferNode infers types for a node (public API for diagnostics).
func (e *Engine) InferNode(node prism.Node) types.Type {
	return e.inferNode(node)
}

// inferNode infers types for a node and its children.
func (e *Engine) inferNode(node prism.Node) types.Type {
	if node == nil {
		return types.Nil
	}

	switch n := node.(type) {
	case *prism.ProgramNode:
		return e.inferProgram(n)
	case *prism.IntegerNode:
		return types.Integer
	case *prism.FloatNode:
		return types.Float
	case *prism.StringNode:
		return types.String
	case *prism.InterpolatedStringNode:
		return types.String
	case *prism.SymbolNode:
		return types.Symbol
	case *prism.TrueNode:
		return types.TrueClass
	case *prism.FalseNode:
		return types.FalseClass
	case *prism.NilNode:
		return types.Nil
	case *prism.ArrayNode:
		return e.inferArray(n)
	case *prism.HashNode:
		return e.inferHash(n)
	case *prism.RangeNode:
		return e.inferRange(n)
	case *prism.RegularExpressionNode:
		return types.Regexp()
	case *prism.LambdaNode:
		return types.Proc()
	case *prism.LocalVariableReadNode:
		return e.inferLocalVarRead(n)
	case *prism.LocalVariableWriteNode:
		return e.inferLocalVarWrite(n)
	case *prism.InstanceVariableReadNode:
		return e.inferInstanceVarRead(n)
	case *prism.InstanceVariableWriteNode:
		return e.inferInstanceVarWrite(n)
	case *prism.ClassVariableReadNode:
		return e.inferClassVarRead(n)
	case *prism.ClassVariableWriteNode:
		return e.inferClassVarWrite(n)
	case *prism.GlobalVariableReadNode:
		return e.inferGlobalVarRead(n)
	case *prism.ConstantReadNode:
		return e.inferConstantRead(n)
	case *prism.CallNode:
		return e.inferCall(n)
	case *prism.IfNode:
		return e.inferIf(n)
	case *prism.UnlessNode:
		return e.inferUnless(n)
	case *prism.CaseNode:
		return e.inferCase(n)
	case *prism.WhileNode:
		return e.inferWhile(n)
	case *prism.BeginNode:
		return e.inferBegin(n)
	case *prism.StatementsNode:
		return e.inferStatements(n)
	case *prism.ClassNode:
		return e.inferClass(n)
	case *prism.ModuleNode:
		return e.inferModule(n)
	case *prism.DefNode:
		return e.inferDef(n)
	case *prism.AndNode:
		return e.inferAnd(n)
	case *prism.OrNode:
		return e.inferOr(n)
	case *prism.ParenthesesNode:
		if n.Body != nil {
			return e.inferNode(n.Body)
		}
		return types.Nil
	default:
		return types.Unknown
	}
}

func (e *Engine) inferProgram(node *prism.ProgramNode) types.Type {
	return e.inferNode(node.Statements)
}

func (e *Engine) inferStatements(node *prism.StatementsNode) types.Type {
	var lastType types.Type = types.Nil
	for _, stmt := range node.Body {
		lastType = e.inferNode(stmt)
	}
	return lastType
}

func (e *Engine) inferArray(node *prism.ArrayNode) types.Type {
	var elemTypes []types.Type
	for _, elem := range node.Elements {
		elemTypes = append(elemTypes, e.inferNode(elem))
	}

	if len(elemTypes) == 0 {
		return types.Array(types.Unknown)
	}

	first := elemTypes[0]
	allSame := true
	for _, t := range elemTypes[1:] {
		if !t.Equal(first) {
			allSame = false
			break
		}
	}

	if allSame {
		return types.Array(first)
	}

	return types.Array(types.Union(elemTypes...))
}

func (e *Engine) inferHash(node *prism.HashNode) types.Type {
	var keyTypes, valueTypes []types.Type

	for _, elem := range node.Elements {
		if assoc, ok := elem.(*prism.AssocNode); ok {
			keyTypes = append(keyTypes, e.inferNode(assoc.Key))
			valueTypes = append(valueTypes, e.inferNode(assoc.Value))
		}
	}

	if len(keyTypes) == 0 {
		return types.Hash(types.Unknown, types.Unknown)
	}

	keyType := e.unifyTypes(keyTypes)
	valueType := e.unifyTypes(valueTypes)

	return types.Hash(keyType, valueType)
}

func (e *Engine) inferRange(node *prism.RangeNode) types.Type {
	var elemType types.Type = types.Unknown

	if node.Left != nil {
		elemType = e.inferNode(node.Left)
	} else if node.Right != nil {
		elemType = e.inferNode(node.Right)
	}

	return types.Range(elemType)
}

func (e *Engine) inferLocalVarRead(node *prism.LocalVariableReadNode) types.Type {
	name := node.Name

	if t := e.flow.GetType(name); t != nil {
		return t
	}

	if sym := e.currentScope.LookupVariable(name); sym != nil {
		return sym.Type
	}

	return types.Unknown
}

func (e *Engine) inferLocalVarWrite(node *prism.LocalVariableWriteNode) types.Type {
	name := node.Name
	valueType := e.inferNode(node.Value)

	loc := parser.NodeLocation(node)
	if e.currentFile.CommentMap != nil {
		if inlineComment := e.currentFile.CommentMap.GetInlineComment(loc.StartLine); inlineComment != nil {
			if typeStr := e.YardParser.ParseInlineType(inlineComment.Text); typeStr != "" {
				valueType = e.TypeParser.Parse(typeStr)
			}
		}
		if comments := e.currentFile.CommentMap.GetCommentsAbove(loc.StartLine); len(comments) > 0 {
			lastComment := comments[len(comments)-1]
			if typeStr := e.YardParser.ParseInlineType(lastComment.Text); typeStr != "" {
				valueType = e.TypeParser.Parse(typeStr)
			}
		}
	}

	if sym := e.currentScope.LookupVariable(name); sym != nil {
		if _, ok := sym.Type.(types.UnknownType); ok {
			sym.Type = valueType
		}
	}

	e.flow.SetType(name, valueType)

	// Track constant values for dead branch detection
	if cv := e.ExtractConstantValue(node.Value); cv != nil {
		e.flow.SetConstant(name, cv)
	} else {
		// Variable is assigned a non-constant value, clear any previous constant tracking
		e.flow.ClearConstant(name)
	}

	return valueType
}

func (e *Engine) inferInstanceVarRead(node *prism.InstanceVariableReadNode) types.Type {
	name := node.Name
	if sym := e.currentScope.LookupInstanceVar(name); sym != nil {
		return sym.Type
	}
	return types.Unknown
}

func (e *Engine) inferInstanceVarWrite(node *prism.InstanceVariableWriteNode) types.Type {
	name := node.Name
	valueType := e.inferNode(node.Value)

	if sym := e.currentScope.LookupInstanceVar(name); sym != nil {
		if _, ok := sym.Type.(types.UnknownType); ok {
			sym.Type = valueType
		}
	}

	return valueType
}

func (e *Engine) inferClassVarRead(node *prism.ClassVariableReadNode) types.Type {
	name := node.Name
	if sym := e.currentScope.LookupClassVar(name); sym != nil {
		return sym.Type
	}
	return types.Unknown
}

func (e *Engine) inferClassVarWrite(node *prism.ClassVariableWriteNode) types.Type {
	name := node.Name
	valueType := e.inferNode(node.Value)

	if sym := e.currentScope.LookupClassVar(name); sym != nil {
		if _, ok := sym.Type.(types.UnknownType); ok {
			sym.Type = valueType
		}
	}

	return valueType
}

func (e *Engine) inferGlobalVarRead(node *prism.GlobalVariableReadNode) types.Type {
	name := node.Name
	if sym := e.Table.LookupGlobalVar(name); sym != nil {
		return sym.Type
	}
	return types.Unknown
}

func (e *Engine) inferConstantRead(node *prism.ConstantReadNode) types.Type {
	name := node.Name
	if sym := e.currentScope.LookupConstant(name); sym != nil {
		return sym.Type
	}
	if sym := e.Table.LookupTopLevelConstant(name); sym != nil {
		return sym.Type
	}
	return types.Class(name)
}

func (e *Engine) inferCall(node *prism.CallNode) types.Type {
	methodName := node.Name

	var receiverType types.Type = types.Unknown
	if node.Receiver != nil {
		receiverType = e.inferNode(node.Receiver)
	}

	// Check for safe navigation
	isSafeNav := node.IsSAFE_NAVIGATION()

	if classType, ok := receiverType.(*types.ClassType); ok {
		if methodSym := e.lookupMethodInClass(classType.Name, methodName); methodSym != nil {
			if methodType, ok := methodSym.Type.(*types.MethodType); ok {
				returnType := methodType.ReturnType
				if isSafeNav {
					returnType = types.Nilable(returnType)
				}
				return returnType
			}
		}
	}

	// Built-in method type inference
	switch methodName {
	case "to_s":
		return types.String
	case "to_i":
		return types.Integer
	case "to_f":
		return types.Float
	case "to_sym":
		return types.Symbol
	case "to_a":
		return types.Array(types.Unknown)
	case "to_h":
		return types.Hash(types.Unknown, types.Unknown)
	case "nil?":
		return types.Boolean
	case "class":
		return types.Class("Class")
	case "is_a?", "kind_of?", "instance_of?":
		return types.Boolean
	case "respond_to?":
		return types.Boolean
	case "send", "__send__":
		return types.Unknown
	case "new":
		if node.Receiver != nil {
			if constRead, ok := node.Receiver.(*prism.ConstantReadNode); ok {
				return types.Class(constRead.Name)
			}
		}
	case "map", "collect":
		return types.Array(types.Unknown)
	case "select", "filter", "reject":
		return receiverType
	case "find", "detect":
		if arrayType, ok := receiverType.(*types.ClassType); ok && arrayType.Name == "Array" {
			if len(arrayType.TypeArgs) > 0 {
				return types.Nilable(arrayType.TypeArgs[0])
			}
		}
		return types.Unknown
	case "first", "last":
		if arrayType, ok := receiverType.(*types.ClassType); ok && arrayType.Name == "Array" {
			if len(arrayType.TypeArgs) > 0 {
				return types.Nilable(arrayType.TypeArgs[0])
			}
		}
		return types.Unknown
	case "[]":
		if arrayType, ok := receiverType.(*types.ClassType); ok {
			switch arrayType.Name {
			case "Array":
				if len(arrayType.TypeArgs) > 0 {
					return types.Nilable(arrayType.TypeArgs[0])
				}
			case "Hash":
				if len(arrayType.TypeArgs) > 1 {
					return types.Nilable(arrayType.TypeArgs[1])
				}
			}
		}
		return types.Unknown
	case "[]=":
		return types.Unknown
	case "+", "-", "*", "/", "%":
		if types.Integer.Equal(receiverType) || types.Float.Equal(receiverType) {
			return receiverType
		}
		return types.Numeric
	case "==", "!=", "<", ">", "<=", ">=", "<=>":
		return types.Boolean
	case "<<":
		return receiverType
	}

	if types.IsNilable(receiverType) && !isSafeNav {
		return types.Unknown
	}

	return types.Unknown
}

func (e *Engine) inferIf(node *prism.IfNode) types.Type {
	e.analyzePredicate(node.Predicate, true)

	var thenType types.Type = types.Nil
	if node.Statements != nil {
		thenType = e.inferNode(node.Statements)
	}

	var elseType types.Type = types.Nil
	if node.Subsequent != nil {
		e.analyzePredicate(node.Predicate, false)
		elseType = e.inferNode(node.Subsequent)
	}

	e.flow.Reset()

	if thenType.Equal(elseType) {
		return thenType
	}
	return types.Union(thenType, elseType)
}

func (e *Engine) inferUnless(node *prism.UnlessNode) types.Type {
	e.analyzePredicate(node.Predicate, false)

	var thenType types.Type = types.Nil
	if node.Statements != nil {
		thenType = e.inferNode(node.Statements)
	}

	var elseType types.Type = types.Nil
	if node.ElseClause != nil {
		e.analyzePredicate(node.Predicate, true)
		elseType = e.inferNode(node.ElseClause)
	}

	e.flow.Reset()

	if thenType.Equal(elseType) {
		return thenType
	}
	return types.Union(thenType, elseType)
}

func (e *Engine) inferCase(node *prism.CaseNode) types.Type {
	if node.Predicate != nil {
		e.inferNode(node.Predicate)
	}

	var resultTypes []types.Type
	for _, when := range node.Conditions {
		if whenNode, ok := when.(*prism.WhenNode); ok {
			if whenNode.Statements != nil {
				resultTypes = append(resultTypes, e.inferNode(whenNode.Statements))
			}
		}
	}

	if node.ElseClause != nil {
		resultTypes = append(resultTypes, e.inferNode(node.ElseClause))
	}

	if len(resultTypes) == 0 {
		return types.Nil
	}

	return types.Union(resultTypes...)
}

func (e *Engine) inferWhile(node *prism.WhileNode) types.Type {
	e.inferNode(node.Predicate)
	if node.Statements != nil {
		e.inferNode(node.Statements)
	}
	return types.Nil
}

func (e *Engine) inferBegin(node *prism.BeginNode) types.Type {
	var resultType types.Type = types.Nil

	if node.Statements != nil {
		resultType = e.inferNode(node.Statements)
	}

	if node.RescueClause != nil {
		e.inferNode(node.RescueClause)
	}

	if node.ElseClause != nil {
		e.inferNode(node.ElseClause)
	}

	if node.EnsureClause != nil {
		e.inferNode(node.EnsureClause)
	}

	return resultType
}

func (e *Engine) inferClass(node *prism.ClassNode) types.Type {
	name := extractConstantName(node.ConstantPath)
	if classSym := e.currentScope.LookupConstant(name); classSym != nil && classSym.Scope != nil {
		oldScope := e.currentScope
		e.currentScope = classSym.Scope
		if node.Body != nil {
			e.inferNode(node.Body)
		}
		e.currentScope = oldScope
	}
	return types.Nil
}

func (e *Engine) inferModule(node *prism.ModuleNode) types.Type {
	name := extractConstantName(node.ConstantPath)
	if modSym := e.currentScope.LookupConstant(name); modSym != nil && modSym.Scope != nil {
		oldScope := e.currentScope
		e.currentScope = modSym.Scope
		if node.Body != nil {
			e.inferNode(node.Body)
		}
		e.currentScope = oldScope
	}
	return types.Nil
}

func (e *Engine) inferDef(node *prism.DefNode) types.Type {
	name := node.Name
	if methodSym := e.currentScope.LookupMethod(name); methodSym != nil && methodSym.Scope != nil {
		oldScope := e.currentScope
		oldFlow := e.flow
		e.currentScope = methodSym.Scope
		e.flow = NewFlowState()

		var bodyType types.Type = types.Nil
		if node.Body != nil {
			bodyType = e.inferNode(node.Body)
		}

		if methodType, ok := methodSym.Type.(*types.MethodType); ok {
			if _, unknown := methodType.ReturnType.(types.UnknownType); unknown {
				methodType.ReturnType = bodyType
			}
		} else if _, unknown := methodSym.Type.(types.UnknownType); unknown {
			methodSym.Type = &types.MethodType{
				ReturnType: bodyType,
			}
		}

		e.currentScope = oldScope
		e.flow = oldFlow
	}
	return types.Nil
}

func (e *Engine) inferAnd(node *prism.AndNode) types.Type {
	leftType := e.inferNode(node.Left)
	rightType := e.inferNode(node.Right)
	return types.Union(leftType, rightType)
}

func (e *Engine) inferOr(node *prism.OrNode) types.Type {
	leftType := e.inferNode(node.Left)
	rightType := e.inferNode(node.Right)
	return types.Union(leftType, rightType)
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

func (e *Engine) lookupMethodInClass(className, methodName string) *symbols.Symbol {
	if classSym := e.Table.GlobalScope.LookupConstant(className); classSym != nil && classSym.Scope != nil {
		if methodSym := classSym.Scope.LookupMethod(methodName); methodSym != nil {
			return methodSym
		}
	}

	if classSym := e.currentScope.LookupConstant(className); classSym != nil && classSym.Scope != nil {
		if methodSym := classSym.Scope.LookupMethod(methodName); methodSym != nil {
			return methodSym
		}
	}

	return nil
}

func (e *Engine) unifyTypes(types_ []types.Type) types.Type {
	if len(types_) == 0 {
		return types.Unknown
	}

	if len(types_) == 1 {
		return types_[0]
	}

	first := types_[0]
	allSame := true
	for _, t := range types_[1:] {
		if !t.Equal(first) {
			allSame = false
			break
		}
	}

	if allSame {
		return first
	}

	return types.Union(types_...)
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

// Flow returns the current flow state.
func (e *Engine) Flow() *FlowState {
	return e.flow
}

// ExtractConstantValue extracts a constant value from a literal node if possible.
func (e *Engine) ExtractConstantValue(node prism.Node) *ConstantValue {
	switch n := node.(type) {
	case *prism.IntegerNode:
		return &ConstantValue{Type: types.Integer, Value: n.Value}
	case *prism.FloatNode:
		return &ConstantValue{Type: types.Float, Value: n.Value}
	case *prism.StringNode:
		return &ConstantValue{Type: types.String, Value: n.Unescaped}
	case *prism.TrueNode:
		return &ConstantValue{Type: types.TrueClass, Value: true}
	case *prism.FalseNode:
		return &ConstantValue{Type: types.FalseClass, Value: false}
	case *prism.NilNode:
		return &ConstantValue{Type: types.Nil, Value: nil}
	case *prism.SymbolNode:
		return &ConstantValue{Type: types.Symbol, Value: n.Unescaped}
	}
	return nil
}
