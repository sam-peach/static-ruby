package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	prism "github.com/danielgatis/go-ruby-prism/parser"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"

	"github.com/sampeach/static-ruby/internal/symbols"
	"github.com/sampeach/static-ruby/internal/types"
)

// Use prism to avoid unused import error
var _ prism.Node

func (s *Server) handleHover(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.HoverParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	line := int(params.Position.Line) + 1
	col := int(params.Position.Character)

	path := uriToPath(uri)
	sym := s.symbolTable.FindSymbolAt(path, line, col)

	if sym == nil {
		return reply(ctx, nil, nil)
	}

	// Build hover content
	var content strings.Builder

	// Type information
	content.WriteString("```ruby\n")
	content.WriteString(formatSymbol(sym))
	content.WriteString("\n```")

	// Documentation
	if sym.DocComment != "" {
		content.WriteString("\n\n---\n\n")
		content.WriteString(formatDocComment(sym.DocComment))
	}

	hover := protocol.Hover{
		Contents: protocol.MarkupContent{
			Kind:  protocol.Markdown,
			Value: content.String(),
		},
		Range: &protocol.Range{
			Start: protocol.Position{
				Line:      uint32(sym.Location.StartLine - 1),
				Character: uint32(sym.Location.StartColumn),
			},
			End: protocol.Position{
				Line:      uint32(sym.Location.EndLine - 1),
				Character: uint32(sym.Location.EndColumn),
			},
		},
	}

	return reply(ctx, hover, nil)
}

func (s *Server) handleDefinition(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.DefinitionParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	line := int(params.Position.Line) + 1
	col := int(params.Position.Character)

	path := uriToPath(uri)
	sym := s.symbolTable.FindSymbolAt(path, line, col)

	if sym == nil {
		return reply(ctx, nil, nil)
	}

	// If this is a reference, go to definition
	targetSym := sym
	if sym.Definition != nil {
		targetSym = sym.Definition
	}

	// Find the file containing the definition
	var defURI string
	for filePath, fileInfo := range s.symbolTable.Files {
		for _, fileSym := range fileInfo.Symbols {
			if fileSym == targetSym {
				defURI = pathToURI(filePath)
				break
			}
		}
		if defURI != "" {
			break
		}
	}

	if defURI == "" {
		defURI = uri // Same file
	}

	location := protocol.Location{
		URI: protocol.DocumentURI(defURI),
		Range: protocol.Range{
			Start: protocol.Position{
				Line:      uint32(targetSym.Location.StartLine - 1),
				Character: uint32(targetSym.Location.StartColumn),
			},
			End: protocol.Position{
				Line:      uint32(targetSym.Location.EndLine - 1),
				Character: uint32(targetSym.Location.EndColumn),
			},
		},
	}

	return reply(ctx, location, nil)
}

func (s *Server) handleReferences(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.ReferenceParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	line := int(params.Position.Line) + 1
	col := int(params.Position.Character)

	path := uriToPath(uri)
	sym := s.symbolTable.FindSymbolAt(path, line, col)

	if sym == nil {
		return reply(ctx, []protocol.Location{}, nil)
	}

	// Get definition (may be self)
	defSym := sym
	if sym.Definition != nil {
		defSym = sym.Definition
	}

	var locations []protocol.Location

	// Include definition if requested
	if params.Context.IncludeDeclaration {
		for filePath, fileInfo := range s.symbolTable.Files {
			for _, fileSym := range fileInfo.Symbols {
				if fileSym == defSym {
					locations = append(locations, protocol.Location{
						URI: protocol.DocumentURI(pathToURI(filePath)),
						Range: protocol.Range{
							Start: protocol.Position{
								Line:      uint32(defSym.Location.StartLine - 1),
								Character: uint32(defSym.Location.StartColumn),
							},
							End: protocol.Position{
								Line:      uint32(defSym.Location.EndLine - 1),
								Character: uint32(defSym.Location.EndColumn),
							},
						},
					})
					break
				}
			}
		}
	}

	// Add all references
	for _, ref := range defSym.References {
		for filePath, fileInfo := range s.symbolTable.Files {
			for _, fileSym := range fileInfo.Symbols {
				if fileSym == ref {
					locations = append(locations, protocol.Location{
						URI: protocol.DocumentURI(pathToURI(filePath)),
						Range: protocol.Range{
							Start: protocol.Position{
								Line:      uint32(ref.Location.StartLine - 1),
								Character: uint32(ref.Location.StartColumn),
							},
							End: protocol.Position{
								Line:      uint32(ref.Location.EndLine - 1),
								Character: uint32(ref.Location.EndColumn),
							},
						},
					})
					break
				}
			}
		}
	}

	return reply(ctx, locations, nil)
}

func (s *Server) handleCompletion(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.CompletionParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	line := int(params.Position.Line) + 1
	col := int(params.Position.Character)

	doc := s.documents.Get(uri)
	if doc == nil {
		return reply(ctx, nil, nil)
	}

	// Get the line content up to cursor
	lines := strings.Split(doc.Content, "\n")
	if line > len(lines) {
		return reply(ctx, nil, nil)
	}

	lineContent := lines[line-1]
	if col > len(lineContent) {
		col = len(lineContent)
	}
	prefix := lineContent[:col]

	var items []protocol.CompletionItem

	// Determine completion context
	if strings.HasSuffix(prefix, ".") || strings.HasSuffix(prefix, "&.") {
		// Method completion
		items = s.getMethodCompletions(uri, line, col)
	} else if strings.HasSuffix(prefix, "::") {
		// Constant completion
		items = s.getConstantCompletions()
	} else if strings.HasSuffix(prefix, "@") || strings.Contains(prefix, "@") {
		// Instance variable completion
		items = s.getInstanceVarCompletions(uri)
	} else {
		// Variable/method completion
		items = s.getLocalCompletions(uri, line, col)
	}

	result := protocol.CompletionList{
		IsIncomplete: false,
		Items:        items,
	}

	return reply(ctx, result, nil)
}

func (s *Server) getMethodCompletions(uri string, line, col int) []protocol.CompletionItem {
	var items []protocol.CompletionItem

	// Get all methods from symbol table
	for _, sym := range s.symbolTable.SymbolsByKind(symbols.SymbolMethod) {
		item := protocol.CompletionItem{
			Label:  sym.Name,
			Kind:   protocol.CompletionItemKindMethod,
			Detail: formatTypeShort(sym.Type),
		}

		if sym.DocComment != "" {
			item.Documentation = &protocol.MarkupContent{
				Kind:  protocol.Markdown,
				Value: formatDocComment(sym.DocComment),
			}
		}

		items = append(items, item)
	}

	return items
}

func (s *Server) getConstantCompletions() []protocol.CompletionItem {
	var items []protocol.CompletionItem

	// Get all classes and modules
	for _, sym := range s.symbolTable.SymbolsByKind(symbols.SymbolClass) {
		items = append(items, protocol.CompletionItem{
			Label: sym.Name,
			Kind:  protocol.CompletionItemKindClass,
		})
	}

	for _, sym := range s.symbolTable.SymbolsByKind(symbols.SymbolModule) {
		items = append(items, protocol.CompletionItem{
			Label: sym.Name,
			Kind:  protocol.CompletionItemKindModule,
		})
	}

	for _, sym := range s.symbolTable.SymbolsByKind(symbols.SymbolConstant) {
		items = append(items, protocol.CompletionItem{
			Label:  sym.Name,
			Kind:   protocol.CompletionItemKindConstant,
			Detail: formatTypeShort(sym.Type),
		})
	}

	return items
}

func (s *Server) getInstanceVarCompletions(uri string) []protocol.CompletionItem {
	var items []protocol.CompletionItem

	for _, sym := range s.symbolTable.SymbolsByKind(symbols.SymbolInstanceVar) {
		items = append(items, protocol.CompletionItem{
			Label:  sym.Name,
			Kind:   protocol.CompletionItemKindField,
			Detail: formatTypeShort(sym.Type),
		})
	}

	return items
}

func (s *Server) getLocalCompletions(uri string, line, col int) []protocol.CompletionItem {
	var items []protocol.CompletionItem

	path := uriToPath(uri)
	fileInfo := s.symbolTable.Files[path]
	if fileInfo == nil {
		return items
	}

	// Add local variables
	for _, sym := range fileInfo.Symbols {
		if sym.Kind == symbols.SymbolVariable || sym.Kind == symbols.SymbolParameter {
			items = append(items, protocol.CompletionItem{
				Label:  sym.Name,
				Kind:   protocol.CompletionItemKindVariable,
				Detail: formatTypeShort(sym.Type),
			})
		}
	}

	// Add methods in scope
	for _, sym := range fileInfo.Symbols {
		if sym.Kind == symbols.SymbolMethod {
			items = append(items, protocol.CompletionItem{
				Label:  sym.Name,
				Kind:   protocol.CompletionItemKindMethod,
				Detail: formatTypeShort(sym.Type),
			})
		}
	}

	return items
}

// formatSymbol formats a symbol for display.
func formatSymbol(sym *symbols.Symbol) string {
	switch sym.Kind {
	case symbols.SymbolMethod:
		if mt, ok := sym.Type.(*types.MethodType); ok {
			return fmt.Sprintf("def %s%s", sym.Name, formatMethodType(mt))
		}
		return fmt.Sprintf("def %s", sym.Name)
	case symbols.SymbolClass:
		return fmt.Sprintf("class %s", sym.Name)
	case symbols.SymbolModule:
		return fmt.Sprintf("module %s", sym.Name)
	case symbols.SymbolVariable, symbols.SymbolParameter:
		return fmt.Sprintf("%s: %s", sym.Name, sym.Type.String())
	case symbols.SymbolInstanceVar:
		return fmt.Sprintf("%s: %s", sym.Name, sym.Type.String())
	case symbols.SymbolClassVar:
		return fmt.Sprintf("%s: %s", sym.Name, sym.Type.String())
	case symbols.SymbolConstant:
		return fmt.Sprintf("%s = %s", sym.Name, sym.Type.String())
	default:
		return sym.Name
	}
}

// formatMethodType formats a method type signature.
func formatMethodType(mt *types.MethodType) string {
	var params []string
	for _, p := range mt.Params {
		params = append(params, fmt.Sprintf("%s: %s", p.Name, p.Type.String()))
	}
	return fmt.Sprintf("(%s) -> %s", strings.Join(params, ", "), mt.ReturnType.String())
}

// formatTypeShort formats a type briefly.
func formatTypeShort(t types.Type) string {
	if t == nil {
		return ""
	}
	return t.String()
}

// formatDocComment formats a YARD doc comment for display.
func formatDocComment(doc string) string {
	// Remove # prefixes and clean up
	lines := strings.Split(doc, "\n")
	var cleaned []string
	for _, line := range lines {
		line = strings.TrimPrefix(line, "#")
		line = strings.TrimSpace(line)
		cleaned = append(cleaned, line)
	}
	return strings.Join(cleaned, "\n")
}
