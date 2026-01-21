package types

// Predefined primitive types for Ruby built-ins.
var (
	Integer   = &PrimitiveType{Name: "Integer"}
	Float     = &PrimitiveType{Name: "Float"}
	String    = &PrimitiveType{Name: "String"}
	Symbol    = &PrimitiveType{Name: "Symbol"}
	TrueClass = &PrimitiveType{Name: "TrueClass"}
	FalseClass = &PrimitiveType{Name: "FalseClass"}
	Numeric   = &PrimitiveType{Name: "Numeric"}
)

// Boolean is a union of TrueClass | FalseClass.
var Boolean = &UnionType{Types: []Type{TrueClass, FalseClass}}

// Array creates an Array type with the given element type.
func Array(elemType Type) *ClassType {
	return &ClassType{
		Name:     "Array",
		TypeArgs: []Type{elemType},
	}
}

// Hash creates a Hash type with the given key and value types.
func Hash(keyType, valueType Type) *ClassType {
	return &ClassType{
		Name:     "Hash",
		TypeArgs: []Type{keyType, valueType},
	}
}

// Range creates a Range type with the given element type.
func Range(elemType Type) *ClassType {
	return &ClassType{
		Name:     "Range",
		TypeArgs: []Type{elemType},
	}
}

// Set creates a Set type with the given element type.
func Set(elemType Type) *ClassType {
	return &ClassType{
		Name:     "Set",
		TypeArgs: []Type{elemType},
	}
}

// Class creates a simple class type with no type arguments.
func Class(name string) *ClassType {
	return &ClassType{Name: name}
}

// Proc creates a Proc type.
func Proc() *ClassType {
	return &ClassType{Name: "Proc"}
}

// Regexp creates a Regexp type.
func Regexp() *ClassType {
	return &ClassType{Name: "Regexp"}
}

// Object is the root of Ruby's class hierarchy.
var Object = &ClassType{Name: "Object"}

// BasicObject is the absolute root class.
var BasicObject = &ClassType{Name: "BasicObject"}

// Void represents methods that return nothing meaningful.
type VoidType struct{}

func (v VoidType) String() string {
	return "void"
}

func (v VoidType) Equal(other Type) bool {
	_, ok := other.(VoidType)
	return ok
}

func (v VoidType) IsAssignableTo(other Type) bool {
	return v.Equal(other)
}

// Void is the singleton void type.
var Void = VoidType{}

// Self represents the self type in method signatures.
type SelfType struct{}

func (s SelfType) String() string {
	return "self"
}

func (s SelfType) Equal(other Type) bool {
	_, ok := other.(SelfType)
	return ok
}

func (s SelfType) IsAssignableTo(other Type) bool {
	// self is assignable to itself; actual resolution happens at call site
	return true
}

// Self is the singleton self type.
var Self = SelfType{}
