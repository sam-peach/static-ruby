// Package symbols provides symbol table and scope management for Ruby analysis.
package symbols

import (
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/types"
)

// ScopeKind represents the kind of scope.
type ScopeKind int

const (
	ScopeGlobal ScopeKind = iota
	ScopeModule
	ScopeClass
	ScopeMethod
	ScopeBlock
	ScopeSingleton
)

func (k ScopeKind) String() string {
	switch k {
	case ScopeGlobal:
		return "global"
	case ScopeModule:
		return "module"
	case ScopeClass:
		return "class"
	case ScopeMethod:
		return "method"
	case ScopeBlock:
		return "block"
	case ScopeSingleton:
		return "singleton"
	default:
		return "unknown"
	}
}

// Scope represents a lexical scope in Ruby.
type Scope struct {
	Kind     ScopeKind
	Name     string
	Parent   *Scope
	Children []*Scope

	// Symbols defined in this scope
	Variables    map[string]*Symbol
	Methods      map[string]*Symbol
	Constants    map[string]*Symbol
	InstanceVars map[string]*Symbol
	ClassVars    map[string]*Symbol

	// For class/module scopes, the type they define
	DefinedType types.Type
}

// NewScope creates a new scope with the given kind and name.
func NewScope(kind ScopeKind, name string, parent *Scope) *Scope {
	s := &Scope{
		Kind:         kind,
		Name:         name,
		Parent:       parent,
		Variables:    make(map[string]*Symbol),
		Methods:      make(map[string]*Symbol),
		Constants:    make(map[string]*Symbol),
		InstanceVars: make(map[string]*Symbol),
		ClassVars:    make(map[string]*Symbol),
	}
	if parent != nil {
		parent.Children = append(parent.Children, s)
	}
	return s
}

// FullName returns the fully qualified name of this scope.
func (s *Scope) FullName() string {
	if s.Parent == nil || s.Parent.Kind == ScopeGlobal {
		return s.Name
	}
	parentName := s.Parent.FullName()
	if parentName == "" {
		return s.Name
	}
	return parentName + "::" + s.Name
}

// DefineVariable adds a local variable to the scope.
func (s *Scope) DefineVariable(name string, sym *Symbol) {
	s.Variables[name] = sym
}

// DefineMethod adds a method to the scope.
func (s *Scope) DefineMethod(name string, sym *Symbol) {
	s.Methods[name] = sym
}

// DefineConstant adds a constant to the scope.
func (s *Scope) DefineConstant(name string, sym *Symbol) {
	s.Constants[name] = sym
}

// DefineInstanceVar adds an instance variable to the scope.
func (s *Scope) DefineInstanceVar(name string, sym *Symbol) {
	s.InstanceVars[name] = sym
}

// DefineClassVar adds a class variable to the scope.
func (s *Scope) DefineClassVar(name string, sym *Symbol) {
	s.ClassVars[name] = sym
}

// LookupVariable looks up a local variable in this scope and parent scopes.
func (s *Scope) LookupVariable(name string) *Symbol {
	if sym, ok := s.Variables[name]; ok {
		return sym
	}
	// Local variables are only visible in the defining scope and blocks
	if s.Parent != nil && (s.Kind == ScopeBlock) {
		return s.Parent.LookupVariable(name)
	}
	return nil
}

// LookupMethod looks up a method in this scope and parent scopes.
func (s *Scope) LookupMethod(name string) *Symbol {
	if sym, ok := s.Methods[name]; ok {
		return sym
	}
	if s.Parent != nil {
		return s.Parent.LookupMethod(name)
	}
	return nil
}

// LookupConstant looks up a constant in this scope and parent scopes.
func (s *Scope) LookupConstant(name string) *Symbol {
	if sym, ok := s.Constants[name]; ok {
		return sym
	}
	if s.Parent != nil {
		return s.Parent.LookupConstant(name)
	}
	return nil
}

// LookupInstanceVar looks up an instance variable.
func (s *Scope) LookupInstanceVar(name string) *Symbol {
	// Instance vars are looked up in the nearest class/module scope
	current := s
	for current != nil {
		if current.Kind == ScopeClass || current.Kind == ScopeModule {
			if sym, ok := current.InstanceVars[name]; ok {
				return sym
			}
		}
		current = current.Parent
	}
	return nil
}

// LookupClassVar looks up a class variable.
func (s *Scope) LookupClassVar(name string) *Symbol {
	current := s
	for current != nil {
		if current.Kind == ScopeClass || current.Kind == ScopeModule {
			if sym, ok := current.ClassVars[name]; ok {
				return sym
			}
		}
		current = current.Parent
	}
	return nil
}

// Symbol represents a named entity in Ruby code.
type Symbol struct {
	Name       string
	Kind       SymbolKind
	Type       types.Type
	Location   parser.Location
	Definition *Symbol    // For references, points to the definition
	References []*Symbol  // For definitions, lists all references
	Scope      *Scope     // The scope where this symbol is defined
	DocComment string     // YARD documentation if available
	Visibility Visibility // public, private, protected
}

// SymbolKind represents the kind of symbol.
type SymbolKind int

const (
	SymbolVariable SymbolKind = iota
	SymbolMethod
	SymbolClass
	SymbolModule
	SymbolConstant
	SymbolInstanceVar
	SymbolClassVar
	SymbolGlobalVar
	SymbolParameter
	SymbolBlockParam
)

func (k SymbolKind) String() string {
	switch k {
	case SymbolVariable:
		return "variable"
	case SymbolMethod:
		return "method"
	case SymbolClass:
		return "class"
	case SymbolModule:
		return "module"
	case SymbolConstant:
		return "constant"
	case SymbolInstanceVar:
		return "instance variable"
	case SymbolClassVar:
		return "class variable"
	case SymbolGlobalVar:
		return "global variable"
	case SymbolParameter:
		return "parameter"
	case SymbolBlockParam:
		return "block parameter"
	default:
		return "unknown"
	}
}

// Visibility represents Ruby method visibility.
type Visibility int

const (
	VisibilityPublic Visibility = iota
	VisibilityPrivate
	VisibilityProtected
)

func (v Visibility) String() string {
	switch v {
	case VisibilityPublic:
		return "public"
	case VisibilityPrivate:
		return "private"
	case VisibilityProtected:
		return "protected"
	default:
		return "unknown"
	}
}
