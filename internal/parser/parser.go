// Package parser provides a wrapper around the go-ruby-prism Ruby parser.
package parser

import (
	"context"

	prism "github.com/danielgatis/go-ruby-prism/parser"
)

// Parser wraps the Prism Ruby parser.
type Parser struct{}

// New creates a new Parser instance.
func New() *Parser {
	return &Parser{}
}

// ParseResult contains the result of parsing Ruby source code.
type ParseResult struct {
	AST      prism.Node
	Comments []Comment
	Errors   []ParseError
	Source   string // Original source code for line number computation
}

// Comment represents a Ruby comment with its location.
type Comment struct {
	Text     string
	Location Location
}

// ParseError represents a parsing error.
type ParseError struct {
	Message  string
	Location Location
}

// Location represents a position in source code.
type Location struct {
	StartLine   int
	StartColumn int
	EndLine     int
	EndColumn   int
	StartOffset int
	EndOffset   int
}

// Parse parses Ruby source code and returns the AST with comments.
func (p *Parser) Parse(source string) (*ParseResult, error) {
	ctx := context.Background()
	prismParser, err := prism.NewParser(ctx)
	if err != nil {
		return nil, err
	}
	defer prismParser.Close(ctx)

	result, err := prismParser.Parse(ctx, []byte(source))
	if err != nil {
		return nil, err
	}

	parseResult := &ParseResult{
		AST:      result.Value,
		Comments: convertComments(result.Comments, source),
		Errors:   convertErrors(result.Errors, source),
		Source:   source,
	}

	return parseResult, nil
}

// ParseFile parses a Ruby file and returns the AST with comments.
func (p *Parser) ParseFile(filename string, source string) (*ParseResult, error) {
	return p.Parse(source)
}

// convertComments converts prism comments to our comment type.
func convertComments(comments []prism.Comment, source string) []Comment {
	result := make([]Comment, 0, len(comments))
	for _, c := range comments {
		loc := offsetToLocation(c.Location.StartOffset, c.Location.StartOffset+c.Location.Length, source)
		result = append(result, Comment{
			Text:     extractText(source, c.Location.StartOffset, c.Location.Length),
			Location: loc,
		})
	}
	return result
}

// convertErrors converts prism errors to our error type.
func convertErrors(errors []prism.ParseError, source string) []ParseError {
	result := make([]ParseError, 0, len(errors))
	for _, e := range errors {
		loc := offsetToLocation(e.Location.StartOffset, e.Location.StartOffset+e.Location.Length, source)
		result = append(result, ParseError{
			Message:  e.Message,
			Location: loc,
		})
	}
	return result
}

// extractText extracts text from source at given offset and length.
func extractText(source string, offset, length int) string {
	if offset < 0 || offset >= len(source) {
		return ""
	}
	end := offset + length
	if end > len(source) {
		end = len(source)
	}
	return source[offset:end]
}

// offsetToLocation converts byte offsets to line/column locations.
func offsetToLocation(startOffset, endOffset int, source string) Location {
	loc := Location{
		StartOffset: startOffset,
		EndOffset:   endOffset,
		StartLine:   1,
		StartColumn: 0,
		EndLine:     1,
		EndColumn:   0,
	}

	line := 1
	col := 0
	for i := 0; i < len(source) && i <= endOffset; i++ {
		if i == startOffset {
			loc.StartLine = line
			loc.StartColumn = col
		}
		if i == endOffset {
			loc.EndLine = line
			loc.EndColumn = col
			break
		}
		if source[i] == '\n' {
			line++
			col = 0
		} else {
			col++
		}
	}

	return loc
}

// NodeLocation extracts location information from a Prism node.
// Note: This requires source code to compute line numbers. Use NodeLocationWithSource instead.
func NodeLocation(node prism.Node) Location {
	loc := node.GetLocation()
	return Location{
		StartOffset: loc.StartOffset,
		EndOffset:   loc.StartOffset + loc.Length,
		StartLine:   1,
		EndLine:     1,
	}
}

// NodeLocationWithSource extracts location information from a Prism node with proper line numbers.
func NodeLocationWithSource(node prism.Node, source string) Location {
	loc := node.GetLocation()
	return offsetToLocation(loc.StartOffset, loc.StartOffset+loc.Length, source)
}

// GetNodeLocation gets location for a node using the parse result's source.
func (r *ParseResult) GetNodeLocation(node prism.Node) Location {
	loc := node.GetLocation()
	return offsetToLocation(loc.StartOffset, loc.StartOffset+loc.Length, r.Source)
}

// LocationFromPrism converts a prism Location to our Location type.
func LocationFromPrism(loc prism.Location) Location {
	return Location{
		StartOffset: loc.StartOffset,
		EndOffset:   loc.StartOffset + loc.Length,
		StartLine:   1,
		EndLine:     1,
	}
}
