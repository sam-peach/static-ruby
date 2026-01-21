# Static Ruby Architecture

This document describes how the static analyzer works, its components, and how they interact.

## Overview

Static Ruby is a type checker for Ruby that uses YARD documentation annotations to infer and validate types. It consists of two main tools:

- **`static-ruby`** - CLI tool for CI/CD integration
- **`static-ruby-lsp`** - Language Server Protocol implementation for IDE integration

## Analysis Pipeline

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Parser    │ ──▶ │   Indexer   │ ──▶ │  Inference  │ ──▶ │ Diagnostics │
│  (Prism)    │     │  (Symbols)  │     │   (Types)   │     │  (Errors)   │
└─────────────┘     └─────────────┘     └─────────────┘     └─────────────┘
```

### 1. Parsing (`internal/parser`)

The parser wraps [go-ruby-prism](https://github.com/danielgatis/go-ruby-prism), a Go binding for Ruby's official Prism parser.

```go
p := parser.New()
result, err := p.Parse(source)
// result.AST      - Prism AST
// result.Comments - Extracted comments for YARD parsing
// result.Errors   - Syntax errors
// result.Source   - Original source for location mapping
```

Key files:
- `parser.go` - Parser wrapper and location utilities
- `comments.go` - Comment extraction and mapping

### 2. Symbol Indexing (`internal/symbols`)

The indexer walks the AST and builds a symbol table containing all definitions:

- Classes and modules
- Methods (with visibility)
- Variables (local, instance, class, global)
- Constants
- Parameters

```go
symbolTable := symbols.NewTable()
indexer := symbols.NewIndexer(symbolTable)
indexer.IndexFile(path, parseResult)
```

#### Scope Hierarchy

Scopes are nested and track different kinds of definitions:

```
GlobalScope
└── FileScope (module-level)
    └── ClassScope (Foo)
        └── MethodScope (bar)
            └── BlockScope (each do |x|)
```

Each scope maintains separate maps for:
- `Variables` - local variables
- `Methods` - method definitions
- `Constants` - class/module constants
- `InstanceVars` - @variables
- `ClassVars` - @@variables

Key files:
- `table.go` - Global symbol table
- `scope.go` - Scope hierarchy and lookups
- `indexer.go` - AST walker that populates symbols

### 3. Type Inference (`internal/inference`)

The inference engine assigns types to symbols and expressions.

#### Two-Pass Approach

**Pass 1: YARD Collection**
```ruby
# @param name [String] the user's name
# @return [Integer] the length
def greet(name)
  name.length
end
```

YARD tags are parsed and applied to method symbols before inference runs.

**Pass 2: Expression Inference**

For each expression, the engine infers its type:

```go
func (e *Engine) inferNode(node prism.Node) types.Type {
    switch n := node.(type) {
    case *prism.IntegerNode:
        return types.Integer
    case *prism.StringNode:
        return types.String
    case *prism.CallNode:
        return e.inferCall(n)
    // ...
    }
}
```

#### Flow-Sensitive Typing

The `FlowState` tracks type narrowing through control flow:

```ruby
x = get_user()  # x: User | nil

if x.nil?
  # x: nil (narrowed)
else
  # x: User (narrowed, nil removed)
end
```

Flow state also tracks constant values for dead branch detection:

```ruby
x = 10          # flow.SetConstant("x", {Type: Integer, Value: 10})

if x == nil     # EvaluateCondition returns ConditionAlwaysFalse
  # dead branch
end
```

Key files:
- `engine.go` - Main inference logic
- `flow.go` - Flow-sensitive state tracking
- `condition.go` - Static condition evaluation

### 4. Diagnostics (`internal/diagnostics`)

The diagnostics engine runs checkers that detect issues:

```go
diagEngine := diagnostics.NewEngine(symbolTable, inferEngine)
diags := diagEngine.CheckFile(path, parseResult)
```

#### Available Checkers

**NilSafetyChecker** (`nil_safety.go`)
- Detects method calls on potentially nil values
- Suggests safe navigation (`&.`) when appropriate

```ruby
user = find_user(id)  # User | nil
user.name             # Error: method 'name' called on potentially nil value
user&.name            # OK: safe navigation
```

**TypeMismatchChecker** (`type_mismatch.go`)
- Wrong argument counts
- Type mismatches in arguments
- Return type mismatches
- Incompatible comparisons

```ruby
# @param x [Integer]
def foo(x); end

foo("string")  # Error: argument 1 has type 'String' but parameter 'x' expects 'Integer'
```

**DeadBranchChecker** (`dead_branch.go`)
- Detects branches that can never execute
- Uses constant value tracking from flow state

```ruby
x = "hello"
if x > 5        # Error: comparison '>' between incompatible types 'String' and 'Integer'
  # unreachable
end
```

#### Suppression

Diagnostics can be suppressed with comments:

```ruby
# static-ruby:disable
user.name  # No warning

# static-ruby:disable nil-safety
user.name  # Only nil-safety suppressed
```

Key files:
- `engine.go` - Diagnostic orchestration
- `nil_safety.go` - Nil safety checker
- `type_mismatch.go` - Type mismatch checker
- `dead_branch.go` - Dead branch checker
- `suppression.go` - Comment-based suppression

## Type System (`internal/types`)

### Core Types

| Type | Go Type | Example |
|------|---------|---------|
| Primitives | `*PrimitiveType` | `Integer`, `String`, `Float` |
| Classes | `*ClassType` | `Array<Integer>`, `Hash<Symbol, String>` |
| Unions | `*UnionType` | `String \| nil` |
| Methods | `*MethodType` | `(x: Integer) -> String` |
| Unknown | `UnknownType` | Gradual typing escape hatch |
| Nil | `NilType` | Ruby's `nil` |

### Type Compatibility

Types implement `IsAssignableTo(other Type) bool`:

```go
// String is assignable to String
types.String.IsAssignableTo(types.String)  // true

// String is assignable to String | nil
types.String.IsAssignableTo(types.Nilable(types.String))  // true

// Integer is NOT assignable to String
types.Integer.IsAssignableTo(types.String)  // false

// Unknown is assignable to anything (gradual typing)
types.Unknown.IsAssignableTo(types.String)  // true
```

### Category-Based Comparison

For type comparisons (not assignment), types are grouped into categories:

| Category | Types |
|----------|-------|
| numeric | Integer, Float, Numeric |
| string | String |
| symbol | Symbol |
| boolean | TrueClass, FalseClass |
| nil | nil |
| object | Other classes |

Comparisons like `<`, `>` require the same category. Equality (`==`, `!=`) checks if types could possibly be equal.

## YARD Integration (`internal/yard`)

### Supported Tags

```ruby
# Description goes here
#
# @param name [String] parameter description
# @param age [Integer, nil] optional parameter
# @return [Boolean] return description
# @raise [ArgumentError] when invalid
# @type [String] for variable annotations
```

### Type Syntax

```ruby
# Simple types
# @param x [String]

# Union types
# @param x [String, Integer]
# @param x [String | nil]      # Alternative syntax

# Generic types
# @param items [Array<String>]
# @param map [Hash<Symbol, Integer>]

# Nilable shorthand
# @param x [String, nil]
```

Key files:
- `parser.go` - YARD comment parsing
- `types.go` - Type string parsing

## LSP Integration (`internal/lsp`)

The language server provides IDE features:

- **textDocument/publishDiagnostics** - Real-time error reporting
- **textDocument/hover** - Type information on hover
- **textDocument/definition** - Go to definition
- **textDocument/completion** - Method/variable completion

The server maintains a document store for open files and re-analyzes on changes.

Key files:
- `server.go` - LSP server setup
- `handlers.go` - Request handlers
- `documents.go` - Document management

## Example: Full Analysis Flow

Given this Ruby file:

```ruby
# @param name [String]
# @return [Integer]
def greet(name)
  puts "Hello, #{name}"
  name.length
end

result = greet(42)  # Bug: passing Integer instead of String
```

**Step 1: Parse**
```
ProgramNode
└── StatementsNode
    ├── DefNode (greet)
    │   └── StatementsNode
    │       ├── CallNode (puts)
    │       └── CallNode (length)
    └── LocalVariableWriteNode (result)
        └── CallNode (greet)
```

**Step 2: Index**
```
GlobalScope
└── FileScope
    ├── Method: greet
    │   └── MethodScope
    │       └── Parameter: name
    └── Variable: result
```

**Step 3: Infer Types**
```
greet: (name: String) -> Integer  (from YARD)
name: String                       (from @param)
name.length: Integer               (built-in inference)
result: Integer                    (from return type)
```

**Step 4: Diagnose**
```
Line 9: argument 1 has type 'Integer' but parameter 'name' expects 'String'
        Code: type-mismatch
        Severity: Error
```

## Configuration

### CLI Options (`static-ruby`)

```bash
static-ruby [options] <files or directories>

Options:
  --format   text|json    Output format (default: text)
  --severity error|warning|info|hint   Minimum severity (default: hint)
  --no-color              Disable colored output
  --version               Print version
```

### VS Code Extension

```json
{
  "staticRuby.path": "/path/to/static-ruby-lsp",
  "staticRuby.enable": true,
  "staticRuby.trace.server": "off"
}
```

## Design Decisions

### Gradual Typing

The analyzer uses gradual typing - `UnknownType` is assignable to anything. This allows incremental adoption without requiring full type coverage.

### Heuristic Type Comparison

Rather than formal set-theoretic operations (intersection types, bottom types), the analyzer uses category-based heuristics for comparison checking. This is simpler and produces clearer error messages for the common cases.

### No Inheritance Hierarchy

Currently, the type system doesn't model Ruby's class hierarchy (`Integer < Numeric < Object`). This is a known limitation - `Integer` is not considered assignable to `Numeric`.

### Flow Sensitivity Scope

Flow-sensitive typing only applies within a single method. Types don't flow across method boundaries or through instance variables.
