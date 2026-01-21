package symbols

import (
	prism "github.com/danielgatis/go-ruby-prism/parser"
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/types"
)

// Indexer builds symbol tables from Ruby ASTs.
type Indexer struct {
	Table       *Table
	currentFile *FileInfo
	scopeStack  []*Scope
	commentMap  *parser.CommentMap
	visibility  Visibility
	source      string
}

// NewIndexer creates a new indexer.
func NewIndexer(table *Table) *Indexer {
	return &Indexer{
		Table:      table,
		visibility: VisibilityPublic,
	}
}

// IndexFile indexes a single Ruby file.
// This clears any existing symbol information for the file before re-indexing.
func (idx *Indexer) IndexFile(path string, result *parser.ParseResult) error {
	// Clear existing file data to ensure fresh analysis
	idx.currentFile = idx.Table.ClearFile(path)
	idx.commentMap = parser.BuildCommentMap(result.Comments)
	idx.currentFile.CommentMap = idx.commentMap
	idx.scopeStack = []*Scope{idx.currentFile.Scope}
	idx.visibility = VisibilityPublic
	idx.source = result.Source

	// Walk the AST
	idx.indexNode(result.AST)

	return nil
}

// nodeLocation returns the location of a node with proper line numbers.
func (idx *Indexer) nodeLocation(node prism.Node) parser.Location {
	return parser.NodeLocationWithSource(node, idx.source)
}

// currentScope returns the current scope.
func (idx *Indexer) currentScope() *Scope {
	if len(idx.scopeStack) == 0 {
		return idx.Table.GlobalScope
	}
	return idx.scopeStack[len(idx.scopeStack)-1]
}

// pushScope pushes a new scope onto the stack.
func (idx *Indexer) pushScope(scope *Scope) {
	idx.scopeStack = append(idx.scopeStack, scope)
}

// popScope pops the current scope from the stack.
func (idx *Indexer) popScope() {
	if len(idx.scopeStack) > 1 {
		idx.scopeStack = idx.scopeStack[:len(idx.scopeStack)-1]
	}
}

// indexNode dispatches to the appropriate indexing method.
func (idx *Indexer) indexNode(node prism.Node) {
	if node == nil {
		return
	}

	switch n := node.(type) {
	case *prism.ProgramNode:
		idx.indexProgram(n)
	case *prism.ClassNode:
		idx.indexClass(n)
	case *prism.ModuleNode:
		idx.indexModule(n)
	case *prism.DefNode:
		idx.indexDef(n)
	case *prism.SingletonClassNode:
		idx.indexSingletonClass(n)
	case *prism.LocalVariableWriteNode:
		idx.indexLocalVarWrite(n)
	case *prism.InstanceVariableWriteNode:
		idx.indexInstanceVarWrite(n)
	case *prism.ClassVariableWriteNode:
		idx.indexClassVarWrite(n)
	case *prism.GlobalVariableWriteNode:
		idx.indexGlobalVarWrite(n)
	case *prism.ConstantWriteNode:
		idx.indexConstantWrite(n)
	case *prism.ConstantPathWriteNode:
		idx.indexConstantPathWrite(n)
	case *prism.CallNode:
		idx.indexCall(n)
	case *prism.StatementsNode:
		idx.indexStatements(n)
	case *prism.BeginNode:
		idx.indexBegin(n)
	case *prism.IfNode:
		idx.indexIf(n)
	case *prism.UnlessNode:
		idx.indexUnless(n)
	case *prism.WhileNode:
		idx.indexWhile(n)
	case *prism.UntilNode:
		idx.indexUntil(n)
	case *prism.CaseNode:
		idx.indexCase(n)
	case *prism.BlockNode:
		idx.indexBlock(n)
	case *prism.LambdaNode:
		idx.indexLambda(n)
	default:
		// For other nodes, just visit children
		idx.indexChildren(node)
	}
}

// indexChildren indexes all child nodes.
func (idx *Indexer) indexChildren(node prism.Node) {
	for _, child := range node.ChildNodes() {
		idx.indexNode(child)
	}
}

func (idx *Indexer) indexProgram(node *prism.ProgramNode) {
	idx.indexNode(node.Statements)
}

func (idx *Indexer) indexStatements(node *prism.StatementsNode) {
	for _, stmt := range node.Body {
		idx.indexNode(stmt)
	}
}

func (idx *Indexer) indexClass(node *prism.ClassNode) {
	name := extractConstantName(node.ConstantPath)
	loc := idx.nodeLocation(node)

	// Get doc comment
	doc := idx.getDocComment(loc.StartLine)

	sym := &Symbol{
		Name:       name,
		Kind:       SymbolClass,
		Type:       types.Class(name),
		Location:   loc,
		Visibility: VisibilityPublic,
		DocComment: doc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.currentScope().DefineConstant(name, sym)

	// Create a new scope for the class
	classScope := NewScope(ScopeClass, name, idx.currentScope())
	sym.Scope = classScope

	idx.pushScope(classScope)
	oldVis := idx.visibility
	idx.visibility = VisibilityPublic

	if node.Body != nil {
		idx.indexNode(node.Body)
	}

	idx.visibility = oldVis
	idx.popScope()
}

func (idx *Indexer) indexModule(node *prism.ModuleNode) {
	name := extractConstantName(node.ConstantPath)
	loc := idx.nodeLocation(node)
	doc := idx.getDocComment(loc.StartLine)

	sym := &Symbol{
		Name:       name,
		Kind:       SymbolModule,
		Type:       types.Class(name),
		Location:   loc,
		Visibility: VisibilityPublic,
		DocComment: doc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.currentScope().DefineConstant(name, sym)

	moduleScope := NewScope(ScopeModule, name, idx.currentScope())
	sym.Scope = moduleScope

	idx.pushScope(moduleScope)
	oldVis := idx.visibility
	idx.visibility = VisibilityPublic

	if node.Body != nil {
		idx.indexNode(node.Body)
	}

	idx.visibility = oldVis
	idx.popScope()
}

func (idx *Indexer) indexDef(node *prism.DefNode) {
	name := node.Name
	loc := idx.nodeLocation(node)
	doc := idx.getDocComment(loc.StartLine)

	sym := &Symbol{
		Name:       name,
		Kind:       SymbolMethod,
		Type:       types.Unknown, // Will be filled by type inference
		Location:   loc,
		Visibility: idx.visibility,
		DocComment: doc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.currentScope().DefineMethod(name, sym)

	// Create method scope
	methodScope := NewScope(ScopeMethod, name, idx.currentScope())
	sym.Scope = methodScope

	idx.pushScope(methodScope)

	// Index parameters
	if node.Parameters != nil {
		idx.indexParameters(node.Parameters)
	}

	// Index body
	if node.Body != nil {
		idx.indexNode(node.Body)
	}

	idx.popScope()
}

func (idx *Indexer) indexParameters(params *prism.ParametersNode) {
	// Required parameters
	for _, req := range params.Requireds {
		if rp, ok := req.(*prism.RequiredParameterNode); ok {
			name := rp.Name
			loc := idx.nodeLocation(rp)

			sym := &Symbol{
				Name:     name,
				Kind:     SymbolParameter,
				Type:     types.Unknown,
				Location: loc,
			}

			idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
			idx.currentScope().DefineVariable(name, sym)
		}
	}

	// Optional parameters
	for _, opt := range params.Optionals {
		if op, ok := opt.(*prism.OptionalParameterNode); ok {
			name := op.Name
			loc := idx.nodeLocation(op)

			sym := &Symbol{
				Name:     name,
				Kind:     SymbolParameter,
				Type:     types.Unknown,
				Location: loc,
			}

			idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
			idx.currentScope().DefineVariable(name, sym)
		}
	}

	// Rest parameter
	if params.Rest != nil {
		if rp, ok := params.Rest.(*prism.RestParameterNode); ok {
			if rp.Name != nil {
				name := *rp.Name
				loc := idx.nodeLocation(rp)
				sym := &Symbol{
					Name:     name,
					Kind:     SymbolParameter,
					Type:     types.Array(types.Unknown),
					Location: loc,
				}
				idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
				idx.currentScope().DefineVariable(name, sym)
			}
		}
	}

	// Keyword parameters
	for _, kw := range params.Keywords {
		switch k := kw.(type) {
		case *prism.RequiredKeywordParameterNode:
			name := k.Name
			loc := idx.nodeLocation(k)
			sym := &Symbol{
				Name:     name,
				Kind:     SymbolParameter,
				Type:     types.Unknown,
				Location: loc,
			}
			idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
			idx.currentScope().DefineVariable(name, sym)
		case *prism.OptionalKeywordParameterNode:
			name := k.Name
			loc := idx.nodeLocation(k)
			sym := &Symbol{
				Name:     name,
				Kind:     SymbolParameter,
				Type:     types.Unknown,
				Location: loc,
			}
			idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
			idx.currentScope().DefineVariable(name, sym)
		}
	}

	// Block parameter
	if params.Block != nil {
		if params.Block.Name != nil {
			name := *params.Block.Name
			loc := idx.nodeLocation(params.Block)
			sym := &Symbol{
				Name:     name,
				Kind:     SymbolBlockParam,
				Type:     types.Proc(),
				Location: loc,
			}
			idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
			idx.currentScope().DefineVariable(name, sym)
		}
	}
}

func (idx *Indexer) indexSingletonClass(node *prism.SingletonClassNode) {
	scope := NewScope(ScopeSingleton, "singleton", idx.currentScope())
	idx.pushScope(scope)

	if node.Body != nil {
		idx.indexNode(node.Body)
	}

	idx.popScope()
}

func (idx *Indexer) indexLocalVarWrite(node *prism.LocalVariableWriteNode) {
	name := node.Name
	loc := idx.nodeLocation(node)

	// Check if already defined in this scope
	existing := idx.currentScope().LookupVariable(name)
	if existing == nil {
		sym := &Symbol{
			Name:     name,
			Kind:     SymbolVariable,
			Type:     types.Unknown,
			Location: loc,
		}
		idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
		idx.currentScope().DefineVariable(name, sym)
	}

	// Index the value expression
	idx.indexNode(node.Value)
}

func (idx *Indexer) indexInstanceVarWrite(node *prism.InstanceVariableWriteNode) {
	name := node.Name
	loc := idx.nodeLocation(node)

	sym := &Symbol{
		Name:     name,
		Kind:     SymbolInstanceVar,
		Type:     types.Unknown,
		Location: loc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.currentScope().DefineInstanceVar(name, sym)

	idx.indexNode(node.Value)
}

func (idx *Indexer) indexClassVarWrite(node *prism.ClassVariableWriteNode) {
	name := node.Name
	loc := idx.nodeLocation(node)

	sym := &Symbol{
		Name:     name,
		Kind:     SymbolClassVar,
		Type:     types.Unknown,
		Location: loc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.currentScope().DefineClassVar(name, sym)

	idx.indexNode(node.Value)
}

func (idx *Indexer) indexGlobalVarWrite(node *prism.GlobalVariableWriteNode) {
	name := node.Name
	loc := idx.nodeLocation(node)

	sym := &Symbol{
		Name:     name,
		Kind:     SymbolGlobalVar,
		Type:     types.Unknown,
		Location: loc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.Table.DefineGlobalVar(name, sym)

	idx.indexNode(node.Value)
}

func (idx *Indexer) indexConstantWrite(node *prism.ConstantWriteNode) {
	name := node.Name
	loc := idx.nodeLocation(node)
	doc := idx.getDocComment(loc.StartLine)

	sym := &Symbol{
		Name:       name,
		Kind:       SymbolConstant,
		Type:       types.Unknown,
		Location:   loc,
		Visibility: VisibilityPublic,
		DocComment: doc,
	}

	idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	idx.currentScope().DefineConstant(name, sym)

	idx.indexNode(node.Value)
}

func (idx *Indexer) indexConstantPathWrite(node *prism.ConstantPathWriteNode) {
	loc := idx.nodeLocation(node)

	// Extract the constant path - node.Target is already *ConstantPathNode
	cp := node.Target
	if cp.Name != nil {
		name := *cp.Name

		sym := &Symbol{
			Name:       name,
			Kind:       SymbolConstant,
			Type:       types.Unknown,
			Location:   loc,
			Visibility: VisibilityPublic,
		}

		idx.currentFile.Symbols = append(idx.currentFile.Symbols, sym)
	}

	idx.indexNode(node.Value)
}

func (idx *Indexer) indexCall(node *prism.CallNode) {
	// Check for visibility modifiers
	name := node.Name
	switch name {
	case "private":
		idx.visibility = VisibilityPrivate
	case "protected":
		idx.visibility = VisibilityProtected
	case "public":
		idx.visibility = VisibilityPublic
	case "attr_reader", "attr_writer", "attr_accessor":
		idx.indexAttrMethods(node)
	}

	// Index receiver and arguments
	if node.Receiver != nil {
		idx.indexNode(node.Receiver)
	}
	if node.Arguments != nil {
		idx.indexNode(node.Arguments)
	}
	if node.Block != nil {
		idx.indexNode(node.Block)
	}
}

func (idx *Indexer) indexAttrMethods(node *prism.CallNode) {
	if node.Arguments == nil {
		return
	}

	name := node.Name
	for _, arg := range node.Arguments.Arguments {
		if sym, ok := arg.(*prism.SymbolNode); ok {
			attrName := sym.Unescaped.Value
			loc := idx.nodeLocation(sym)

			// Create getter method
			if name == "attr_reader" || name == "attr_accessor" {
				getter := &Symbol{
					Name:       attrName,
					Kind:       SymbolMethod,
					Type:       types.Unknown,
					Location:   loc,
					Visibility: idx.visibility,
				}
				idx.currentFile.Symbols = append(idx.currentFile.Symbols, getter)
				idx.currentScope().DefineMethod(attrName, getter)
			}

			// Create setter method
			if name == "attr_writer" || name == "attr_accessor" {
				setter := &Symbol{
					Name:       attrName + "=",
					Kind:       SymbolMethod,
					Type:       types.Unknown,
					Location:   loc,
					Visibility: idx.visibility,
				}
				idx.currentFile.Symbols = append(idx.currentFile.Symbols, setter)
				idx.currentScope().DefineMethod(attrName+"=", setter)
			}

			// Create instance variable
			ivar := &Symbol{
				Name:     "@" + attrName,
				Kind:     SymbolInstanceVar,
				Type:     types.Unknown,
				Location: loc,
			}
			idx.currentFile.Symbols = append(idx.currentFile.Symbols, ivar)
			idx.currentScope().DefineInstanceVar("@"+attrName, ivar)
		}
	}
}

func (idx *Indexer) indexBegin(node *prism.BeginNode) {
	if node.Statements != nil {
		idx.indexNode(node.Statements)
	}
	if node.RescueClause != nil {
		idx.indexNode(node.RescueClause)
	}
	if node.ElseClause != nil {
		idx.indexNode(node.ElseClause)
	}
	if node.EnsureClause != nil {
		idx.indexNode(node.EnsureClause)
	}
}

func (idx *Indexer) indexIf(node *prism.IfNode) {
	idx.indexNode(node.Predicate)
	if node.Statements != nil {
		idx.indexNode(node.Statements)
	}
	if node.Subsequent != nil {
		idx.indexNode(node.Subsequent)
	}
}

func (idx *Indexer) indexUnless(node *prism.UnlessNode) {
	idx.indexNode(node.Predicate)
	if node.Statements != nil {
		idx.indexNode(node.Statements)
	}
	if node.ElseClause != nil {
		idx.indexNode(node.ElseClause)
	}
}

func (idx *Indexer) indexWhile(node *prism.WhileNode) {
	idx.indexNode(node.Predicate)
	if node.Statements != nil {
		idx.indexNode(node.Statements)
	}
}

func (idx *Indexer) indexUntil(node *prism.UntilNode) {
	idx.indexNode(node.Predicate)
	if node.Statements != nil {
		idx.indexNode(node.Statements)
	}
}

func (idx *Indexer) indexCase(node *prism.CaseNode) {
	if node.Predicate != nil {
		idx.indexNode(node.Predicate)
	}
	for _, when := range node.Conditions {
		idx.indexNode(when)
	}
	if node.ElseClause != nil {
		idx.indexNode(node.ElseClause)
	}
}

func (idx *Indexer) indexBlock(node *prism.BlockNode) {
	blockScope := NewScope(ScopeBlock, "", idx.currentScope())
	idx.pushScope(blockScope)

	if node.Parameters != nil {
		if params, ok := node.Parameters.(*prism.BlockParametersNode); ok {
			idx.indexBlockParameters(params)
		}
	}

	if node.Body != nil {
		idx.indexNode(node.Body)
	}

	idx.popScope()
}

func (idx *Indexer) indexBlockParameters(params *prism.BlockParametersNode) {
	if params.Parameters != nil {
		idx.indexParameters(params.Parameters)
	}
}

func (idx *Indexer) indexLambda(node *prism.LambdaNode) {
	blockScope := NewScope(ScopeBlock, "lambda", idx.currentScope())
	idx.pushScope(blockScope)

	if node.Parameters != nil {
		if params, ok := node.Parameters.(*prism.BlockParametersNode); ok {
			idx.indexBlockParameters(params)
		}
	}

	if node.Body != nil {
		idx.indexNode(node.Body)
	}

	idx.popScope()
}

// getDocComment extracts YARD documentation above the given line.
func (idx *Indexer) getDocComment(line int) string {
	if idx.commentMap == nil {
		return ""
	}

	comments := idx.commentMap.GetCommentsAbove(line)
	if len(comments) == 0 {
		return ""
	}

	result := ""
	for i, c := range comments {
		if i > 0 {
			result += "\n"
		}
		result += c.Text
	}
	return result
}

// extractConstantName extracts the name from a constant path node.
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
