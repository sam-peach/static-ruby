package yard

import (
	"strings"
	"unicode"

	"github.com/sampeach/static-ruby/internal/types"
)

// TypeParser parses YARD type strings into Type objects.
type TypeParser struct{}

// NewTypeParser creates a new type parser.
func NewTypeParser() *TypeParser {
	return &TypeParser{}
}

// Parse parses a YARD type string and returns a Type.
func (p *TypeParser) Parse(typeStr string) types.Type {
	typeStr = strings.TrimSpace(typeStr)
	if typeStr == "" {
		return types.Unknown
	}

	return p.parseType(typeStr)
}

func (p *TypeParser) parseType(s string) types.Type {
	s = strings.TrimSpace(s)
	if s == "" {
		return types.Unknown
	}

	// Check for union types (A | B or A, B)
	if t := p.parseUnion(s); t != nil {
		return t
	}

	// Check for generic types (Array<String>, Hash<Symbol, String>)
	if t := p.parseGeneric(s); t != nil {
		return t
	}

	// Check for array shorthand (Array(String) or String[])
	if strings.HasSuffix(s, "[]") {
		elemType := p.parseType(strings.TrimSuffix(s, "[]"))
		return types.Array(elemType)
	}

	// Check for nilable shorthand (String?)
	if strings.HasSuffix(s, "?") {
		baseType := p.parseType(strings.TrimSuffix(s, "?"))
		return types.Nilable(baseType)
	}

	// Check for special types
	switch strings.ToLower(s) {
	case "nil":
		return types.Nil
	case "void":
		return types.Void
	case "self":
		return types.Self
	case "bool", "boolean":
		return types.Boolean
	case "true":
		return types.TrueClass
	case "false":
		return types.FalseClass
	}

	// Check for primitive types (case-insensitive match)
	switch s {
	case "Integer", "int", "Fixnum", "Bignum":
		return types.Integer
	case "Float":
		return types.Float
	case "String", "string":
		return types.String
	case "Symbol":
		return types.Symbol
	case "Numeric":
		return types.Numeric
	case "TrueClass":
		return types.TrueClass
	case "FalseClass":
		return types.FalseClass
	case "Object":
		return types.Object
	case "BasicObject":
		return types.BasicObject
	}

	// Default to class type
	return types.Class(s)
}

// parseUnion handles union types like "String | nil" or "String, Integer".
func (p *TypeParser) parseUnion(s string) types.Type {
	// First try pipe separator
	parts := p.splitUnion(s, '|')
	if len(parts) > 1 {
		var typeList []types.Type
		for _, part := range parts {
			t := p.parseType(part)
			typeList = append(typeList, t)
		}
		return types.Union(typeList...)
	}

	// Try comma separator (YARD style)
	parts = p.splitUnion(s, ',')
	if len(parts) > 1 {
		var typeList []types.Type
		for _, part := range parts {
			t := p.parseType(part)
			typeList = append(typeList, t)
		}
		return types.Union(typeList...)
	}

	return nil
}

// splitUnion splits a type string by separator, respecting nested brackets.
func (p *TypeParser) splitUnion(s string, sep rune) []string {
	var parts []string
	var current strings.Builder
	depth := 0

	for _, r := range s {
		switch r {
		case '<', '(', '[', '{':
			depth++
			current.WriteRune(r)
		case '>', ')', ']', '}':
			depth--
			current.WriteRune(r)
		case sep:
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(current.String()))
				current.Reset()
			} else {
				current.WriteRune(r)
			}
		default:
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		parts = append(parts, strings.TrimSpace(current.String()))
	}

	return parts
}

// parseGeneric handles generic types like Array<String> or Hash<Symbol, String>.
func (p *TypeParser) parseGeneric(s string) types.Type {
	// Find the opening bracket
	openIdx := strings.Index(s, "<")
	if openIdx == -1 {
		// Try parentheses style: Array(String)
		openIdx = strings.Index(s, "(")
		if openIdx == -1 {
			return nil
		}
		if !strings.HasSuffix(s, ")") {
			return nil
		}
		typeName := s[:openIdx]
		argsStr := s[openIdx+1 : len(s)-1]
		return p.buildGenericType(typeName, argsStr)
	}

	if !strings.HasSuffix(s, ">") {
		return nil
	}

	typeName := s[:openIdx]
	argsStr := s[openIdx+1 : len(s)-1]
	return p.buildGenericType(typeName, argsStr)
}

func (p *TypeParser) buildGenericType(typeName, argsStr string) types.Type {
	args := p.splitUnion(argsStr, ',')
	var typeArgs []types.Type
	for _, arg := range args {
		typeArgs = append(typeArgs, p.parseType(arg))
	}

	switch typeName {
	case "Array":
		if len(typeArgs) > 0 {
			return types.Array(typeArgs[0])
		}
		return types.Array(types.Unknown)
	case "Hash":
		if len(typeArgs) >= 2 {
			return types.Hash(typeArgs[0], typeArgs[1])
		}
		if len(typeArgs) == 1 {
			return types.Hash(types.Unknown, typeArgs[0])
		}
		return types.Hash(types.Unknown, types.Unknown)
	case "Set":
		if len(typeArgs) > 0 {
			return types.Set(typeArgs[0])
		}
		return types.Set(types.Unknown)
	case "Range":
		if len(typeArgs) > 0 {
			return types.Range(typeArgs[0])
		}
		return types.Range(types.Unknown)
	default:
		return &types.ClassType{
			Name:     typeName,
			TypeArgs: typeArgs,
		}
	}
}

// IsValidTypeName returns true if the string looks like a valid type name.
func IsValidTypeName(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}

	// Must start with uppercase letter
	r := rune(s[0])
	return unicode.IsUpper(r) || s == "nil" || s == "void" || s == "self"
}
