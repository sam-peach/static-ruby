package symbols

import (
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/types"
)

// Table is the main symbol table for a Ruby program.
type Table struct {
	// Global scope is the root of all scopes
	GlobalScope *Scope

	// Files maps file paths to their file-level information
	Files map[string]*FileInfo

	// GlobalVars stores global variables ($foo)
	GlobalVars map[string]*Symbol

	// TopLevelConstants stores constants defined at the top level
	TopLevelConstants map[string]*Symbol
}

// FileInfo contains symbol information for a single file.
type FileInfo struct {
	Path       string
	Scope      *Scope
	Symbols    []*Symbol
	CommentMap *parser.CommentMap
}

// NewTable creates a new symbol table.
func NewTable() *Table {
	global := NewScope(ScopeGlobal, "", nil)
	return &Table{
		GlobalScope:       global,
		Files:             make(map[string]*FileInfo),
		GlobalVars:        make(map[string]*Symbol),
		TopLevelConstants: make(map[string]*Symbol),
	}
}

// GetFile returns the file info for the given path, creating it if needed.
func (t *Table) GetFile(path string) *FileInfo {
	if info, ok := t.Files[path]; ok {
		return info
	}
	info := &FileInfo{
		Path:  path,
		Scope: NewScope(ScopeModule, "", t.GlobalScope),
	}
	t.Files[path] = info
	return info
}

// ClearFile resets file info for re-indexing, preserving the FileInfo pointer.
func (t *Table) ClearFile(path string) *FileInfo {
	info := t.GetFile(path)
	info.Symbols = nil
	info.Scope = NewScope(ScopeModule, "", t.GlobalScope)
	info.CommentMap = nil
	return info
}

// DefineGlobalVar defines a global variable.
func (t *Table) DefineGlobalVar(name string, sym *Symbol) {
	t.GlobalVars[name] = sym
}

// LookupGlobalVar looks up a global variable.
func (t *Table) LookupGlobalVar(name string) *Symbol {
	return t.GlobalVars[name]
}

// DefineTopLevelConstant defines a top-level constant.
func (t *Table) DefineTopLevelConstant(name string, sym *Symbol) {
	t.TopLevelConstants[name] = sym
}

// LookupTopLevelConstant looks up a top-level constant.
func (t *Table) LookupTopLevelConstant(name string) *Symbol {
	return t.TopLevelConstants[name]
}

// ResolveConstantPath resolves a constant path like "Foo::Bar::Baz".
func (t *Table) ResolveConstantPath(path []string, fromScope *Scope) *Symbol {
	if len(path) == 0 {
		return nil
	}

	// Start from the given scope and work up
	current := fromScope
	for current != nil {
		sym := current.LookupConstant(path[0])
		if sym != nil {
			// Found the first part, now resolve the rest
			return t.resolveRemainingPath(sym, path[1:])
		}
		current = current.Parent
	}

	// Try top-level
	if sym := t.TopLevelConstants[path[0]]; sym != nil {
		return t.resolveRemainingPath(sym, path[1:])
	}

	return nil
}

func (t *Table) resolveRemainingPath(sym *Symbol, remaining []string) *Symbol {
	if len(remaining) == 0 {
		return sym
	}

	// sym should be a class or module with its own scope
	if sym.Scope == nil {
		return nil
	}

	nextSym := sym.Scope.LookupConstant(remaining[0])
	if nextSym == nil {
		return nil
	}

	return t.resolveRemainingPath(nextSym, remaining[1:])
}

// FindSymbolAt finds the symbol at the given location.
func (t *Table) FindSymbolAt(path string, line, column int) *Symbol {
	fileInfo := t.Files[path]
	if fileInfo == nil {
		return nil
	}

	for _, sym := range fileInfo.Symbols {
		loc := sym.Location
		if loc.StartLine <= line && line <= loc.EndLine {
			if line == loc.StartLine && column < loc.StartColumn {
				continue
			}
			if line == loc.EndLine && column > loc.EndColumn {
				continue
			}
			return sym
		}
	}

	return nil
}

// AllSymbols returns all symbols in the table.
func (t *Table) AllSymbols() []*Symbol {
	var result []*Symbol
	for _, file := range t.Files {
		result = append(result, file.Symbols...)
	}
	return result
}

// SymbolsByKind returns all symbols of a given kind.
func (t *Table) SymbolsByKind(kind SymbolKind) []*Symbol {
	var result []*Symbol
	for _, sym := range t.AllSymbols() {
		if sym.Kind == kind {
			result = append(result, sym)
		}
	}
	return result
}

// AddBuiltinClass adds a built-in Ruby class to the global scope.
func (t *Table) AddBuiltinClass(name string, classType types.Type) *Symbol {
	sym := &Symbol{
		Name:       name,
		Kind:       SymbolClass,
		Type:       classType,
		Scope:      t.GlobalScope,
		Visibility: VisibilityPublic,
	}
	t.GlobalScope.DefineConstant(name, sym)
	return sym
}

// AddBuiltinMethod adds a built-in method to a class scope.
func (t *Table) AddBuiltinMethod(className, methodName string, methodType *types.MethodType) *Symbol {
	classSym := t.GlobalScope.LookupConstant(className)
	if classSym == nil {
		return nil
	}

	sym := &Symbol{
		Name:       methodName,
		Kind:       SymbolMethod,
		Type:       methodType,
		Scope:      classSym.Scope,
		Visibility: VisibilityPublic,
	}

	if classSym.Scope != nil {
		classSym.Scope.DefineMethod(methodName, sym)
	}

	return sym
}
