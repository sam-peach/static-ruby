// Package types defines the type system for Ruby static analysis.
package types

// Type represents a Ruby type in the analyzer.
type Type interface {
	// String returns the string representation of the type.
	String() string
	// Equal returns true if this type is exactly equal to other.
	Equal(other Type) bool
	// IsAssignableTo returns true if a value of this type can be assigned to a variable of type other.
	IsAssignableTo(other Type) bool
}

// NilType represents Ruby's nil value.
type NilType struct{}

func (n NilType) String() string {
	return "nil"
}

func (n NilType) Equal(other Type) bool {
	_, ok := other.(NilType)
	return ok
}

func (n NilType) IsAssignableTo(other Type) bool {
	if n.Equal(other) {
		return true
	}
	// nil is assignable to any union that contains nil
	if u, ok := other.(*UnionType); ok {
		for _, t := range u.Types {
			if _, isNil := t.(NilType); isNil {
				return true
			}
		}
	}
	return false
}

// Nil is the singleton nil type.
var Nil = NilType{}

// PrimitiveType represents Ruby's built-in primitive types.
type PrimitiveType struct {
	Name string
}

func (p *PrimitiveType) String() string {
	return p.Name
}

func (p *PrimitiveType) Equal(other Type) bool {
	if op, ok := other.(*PrimitiveType); ok {
		return p.Name == op.Name
	}
	return false
}

func (p *PrimitiveType) IsAssignableTo(other Type) bool {
	if p.Equal(other) {
		return true
	}
	// Check if assignable to a union type
	if u, ok := other.(*UnionType); ok {
		for _, t := range u.Types {
			if p.IsAssignableTo(t) {
				return true
			}
		}
	}
	return false
}

// ClassType represents a Ruby class instance, optionally with type arguments.
type ClassType struct {
	Name     string
	TypeArgs []Type
}

func (c *ClassType) String() string {
	if len(c.TypeArgs) == 0 {
		return c.Name
	}
	args := ""
	for i, arg := range c.TypeArgs {
		if i > 0 {
			args += ", "
		}
		args += arg.String()
	}
	return c.Name + "<" + args + ">"
}

func (c *ClassType) Equal(other Type) bool {
	if oc, ok := other.(*ClassType); ok {
		if c.Name != oc.Name {
			return false
		}
		if len(c.TypeArgs) != len(oc.TypeArgs) {
			return false
		}
		for i, arg := range c.TypeArgs {
			if !arg.Equal(oc.TypeArgs[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *ClassType) IsAssignableTo(other Type) bool {
	if c.Equal(other) {
		return true
	}
	// Check if assignable to a union type
	if u, ok := other.(*UnionType); ok {
		for _, t := range u.Types {
			if c.IsAssignableTo(t) {
				return true
			}
		}
	}
	// TODO: Add inheritance checking
	return false
}

// UnionType represents a union of multiple types (e.g., String | nil).
type UnionType struct {
	Types []Type
}

func (u *UnionType) String() string {
	if len(u.Types) == 0 {
		return "never"
	}
	result := ""
	for i, t := range u.Types {
		if i > 0 {
			result += " | "
		}
		result += t.String()
	}
	return result
}

func (u *UnionType) Equal(other Type) bool {
	if ou, ok := other.(*UnionType); ok {
		if len(u.Types) != len(ou.Types) {
			return false
		}
		// Check that all types in u are in ou (order-independent)
		for _, t := range u.Types {
			found := false
			for _, ot := range ou.Types {
				if t.Equal(ot) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	return false
}

func (u *UnionType) IsAssignableTo(other Type) bool {
	if u.Equal(other) {
		return true
	}
	// A union is assignable to another type if all members are assignable
	if ou, ok := other.(*UnionType); ok {
		for _, t := range u.Types {
			assignable := false
			for _, ot := range ou.Types {
				if t.IsAssignableTo(ot) {
					assignable = true
					break
				}
			}
			if !assignable {
				return false
			}
		}
		return true
	}
	// Union is assignable to a single type only if all members are assignable
	for _, t := range u.Types {
		if !t.IsAssignableTo(other) {
			return false
		}
	}
	return true
}

// ContainsNil returns true if this union contains the nil type.
func (u *UnionType) ContainsNil() bool {
	for _, t := range u.Types {
		if _, isNil := t.(NilType); isNil {
			return true
		}
	}
	return false
}

// NonNilType returns the type with nil removed from the union.
// If only nil remains, returns nil type. If only one non-nil type, returns that type.
func (u *UnionType) NonNilType() Type {
	var nonNil []Type
	for _, t := range u.Types {
		if _, isNil := t.(NilType); !isNil {
			nonNil = append(nonNil, t)
		}
	}
	if len(nonNil) == 0 {
		return Nil
	}
	if len(nonNil) == 1 {
		return nonNil[0]
	}
	return &UnionType{Types: nonNil}
}

// MethodType represents the type of a Ruby method.
type MethodType struct {
	Params     []Param
	ReturnType Type
	BlockType  *BlockType // nil if method doesn't accept a block
}

func (m *MethodType) String() string {
	result := "("
	for i, p := range m.Params {
		if i > 0 {
			result += ", "
		}
		result += p.String()
	}
	result += ") -> " + m.ReturnType.String()
	if m.BlockType != nil {
		result += " " + m.BlockType.String()
	}
	return result
}

func (m *MethodType) Equal(other Type) bool {
	if om, ok := other.(*MethodType); ok {
		if len(m.Params) != len(om.Params) {
			return false
		}
		for i, p := range m.Params {
			if !p.Type.Equal(om.Params[i].Type) {
				return false
			}
		}
		if !m.ReturnType.Equal(om.ReturnType) {
			return false
		}
		if (m.BlockType == nil) != (om.BlockType == nil) {
			return false
		}
		if m.BlockType != nil && !m.BlockType.Equal(om.BlockType) {
			return false
		}
		return true
	}
	return false
}

func (m *MethodType) IsAssignableTo(other Type) bool {
	return m.Equal(other)
}

// Param represents a method parameter.
type Param struct {
	Name     string
	Type     Type
	Optional bool
	Rest     bool // true for *args
	KeyRest  bool // true for **kwargs
}

func (p Param) String() string {
	prefix := ""
	if p.Rest {
		prefix = "*"
	} else if p.KeyRest {
		prefix = "**"
	}
	suffix := ""
	if p.Optional {
		suffix = "?"
	}
	return prefix + p.Name + suffix + ": " + p.Type.String()
}

// BlockType represents a Ruby block type.
type BlockType struct {
	Params     []Param
	ReturnType Type
}

func (b *BlockType) String() string {
	result := "&("
	for i, p := range b.Params {
		if i > 0 {
			result += ", "
		}
		result += p.String()
	}
	result += ") -> " + b.ReturnType.String()
	return result
}

func (b *BlockType) Equal(other Type) bool {
	if ob, ok := other.(*BlockType); ok {
		if len(b.Params) != len(ob.Params) {
			return false
		}
		for i, p := range b.Params {
			if !p.Type.Equal(ob.Params[i].Type) {
				return false
			}
		}
		return b.ReturnType.Equal(ob.ReturnType)
	}
	return false
}

func (b *BlockType) IsAssignableTo(other Type) bool {
	return b.Equal(other)
}

// UnknownType represents a type that could not be determined.
type UnknownType struct{}

func (u UnknownType) String() string {
	return "unknown"
}

func (u UnknownType) Equal(other Type) bool {
	_, ok := other.(UnknownType)
	return ok
}

func (u UnknownType) IsAssignableTo(other Type) bool {
	// Unknown is assignable to anything (permissive for gradual typing)
	return true
}

// Unknown is the singleton unknown type.
var Unknown = UnknownType{}

// Nilable creates a union type of T | nil.
func Nilable(t Type) *UnionType {
	// If already nilable, return as-is
	if u, ok := t.(*UnionType); ok && u.ContainsNil() {
		return u
	}
	// If t is nil, just return nil
	if _, ok := t.(NilType); ok {
		return &UnionType{Types: []Type{Nil}}
	}
	return &UnionType{Types: []Type{t, Nil}}
}

// Union creates a union of the given types, flattening nested unions.
func Union(types ...Type) Type {
	var flat []Type
	seen := make(map[string]bool)

	for _, t := range types {
		if u, ok := t.(*UnionType); ok {
			for _, ut := range u.Types {
				key := ut.String()
				if !seen[key] {
					seen[key] = true
					flat = append(flat, ut)
				}
			}
		} else {
			key := t.String()
			if !seen[key] {
				seen[key] = true
				flat = append(flat, t)
			}
		}
	}

	if len(flat) == 1 {
		return flat[0]
	}
	return &UnionType{Types: flat}
}

// IsNilable returns true if the type can be nil.
func IsNilable(t Type) bool {
	if _, ok := t.(NilType); ok {
		return true
	}
	if u, ok := t.(*UnionType); ok {
		return u.ContainsNil()
	}
	return false
}
