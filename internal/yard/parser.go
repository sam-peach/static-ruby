// Package yard provides parsing for YARD documentation comments.
package yard

import (
	"regexp"
	"strings"
)

// DocComment represents a parsed YARD documentation comment.
type DocComment struct {
	Description string
	Params      []ParamTag
	Return      *ReturnTag
	Type        *TypeTag
	Example     []string
	Raise       []RaiseTag
	See         []string
	Note        string
	Deprecated  string
}

// ParamTag represents a @param tag.
type ParamTag struct {
	Name        string
	Type        string
	Description string
}

// ReturnTag represents a @return tag.
type ReturnTag struct {
	Type        string
	Description string
}

// TypeTag represents a @type tag (custom extension for variable type annotations).
type TypeTag struct {
	Type string
}

// RaiseTag represents a @raise tag.
type RaiseTag struct {
	Type        string
	Description string
}

// Parser parses YARD documentation comments.
type Parser struct{}

// NewParser creates a new YARD parser.
func NewParser() *Parser {
	return &Parser{}
}

// Regular expressions for parsing YARD tags
var (
	tagPattern       = regexp.MustCompile(`^\s*#\s*@(\w+)(?:\s+(.*))?$`)
	paramPattern     = regexp.MustCompile(`^\[([^\]]+)\]\s+(\w+)(?:\s+(.*))?$`)
	simpleParamPattern = regexp.MustCompile(`^(\w+)\s+\[([^\]]+)\](?:\s+(.*))?$`)
	returnPattern    = regexp.MustCompile(`^\[([^\]]+)\](?:\s+(.*))?$`)
	typePattern      = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_:<>,\s\|]*?)(?:\s+(.*))?$`)
)

// Parse parses a YARD documentation comment.
func (p *Parser) Parse(comment string) *DocComment {
	doc := &DocComment{}

	lines := strings.Split(comment, "\n")
	var descLines []string
	inDescription := true

	for _, line := range lines {
		// Strip comment prefix
		line = strings.TrimPrefix(line, "#")
		line = strings.TrimSpace(line)

		// Check for tag
		if match := tagPattern.FindStringSubmatch("# " + line); match != nil {
			inDescription = false
			tagName := match[1]
			tagContent := ""
			if len(match) > 2 {
				tagContent = match[2]
			}

			switch tagName {
			case "param":
				if param := p.parseParam(tagContent); param != nil {
					doc.Params = append(doc.Params, *param)
				}
			case "return", "returns":
				doc.Return = p.parseReturn(tagContent)
			case "type":
				doc.Type = p.parseType(tagContent)
			case "example":
				// Example content follows on subsequent lines
			case "raise", "raises":
				if raise := p.parseRaise(tagContent); raise != nil {
					doc.Raise = append(doc.Raise, *raise)
				}
			case "see":
				doc.See = append(doc.See, tagContent)
			case "note":
				doc.Note = tagContent
			case "deprecated":
				doc.Deprecated = tagContent
			}
		} else if inDescription && line != "" {
			descLines = append(descLines, line)
		}
	}

	doc.Description = strings.Join(descLines, " ")
	return doc
}

// parseParam parses a @param tag content.
func (p *Parser) parseParam(content string) *ParamTag {
	// Try [Type] name description format
	if match := paramPattern.FindStringSubmatch(content); match != nil {
		return &ParamTag{
			Type:        match[1],
			Name:        match[2],
			Description: strings.TrimSpace(match[3]),
		}
	}

	// Try name [Type] description format (alternative YARD style)
	if match := simpleParamPattern.FindStringSubmatch(content); match != nil {
		return &ParamTag{
			Name:        match[1],
			Type:        match[2],
			Description: strings.TrimSpace(match[3]),
		}
	}

	// Try just name with no type
	parts := strings.Fields(content)
	if len(parts) > 0 {
		return &ParamTag{
			Name:        parts[0],
			Description: strings.Join(parts[1:], " "),
		}
	}

	return nil
}

// parseReturn parses a @return tag content.
func (p *Parser) parseReturn(content string) *ReturnTag {
	if match := returnPattern.FindStringSubmatch(content); match != nil {
		return &ReturnTag{
			Type:        match[1],
			Description: strings.TrimSpace(match[2]),
		}
	}

	// Just type, no description
	content = strings.TrimSpace(content)
	if content != "" {
		return &ReturnTag{Type: content}
	}

	return nil
}

// parseType parses a @type tag content.
func (p *Parser) parseType(content string) *TypeTag {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}

	// Remove brackets if present
	content = strings.TrimPrefix(content, "[")
	content = strings.TrimSuffix(content, "]")

	return &TypeTag{Type: content}
}

// parseRaise parses a @raise tag content.
func (p *Parser) parseRaise(content string) *RaiseTag {
	if match := returnPattern.FindStringSubmatch(content); match != nil {
		return &RaiseTag{
			Type:        match[1],
			Description: strings.TrimSpace(match[2]),
		}
	}

	content = strings.TrimSpace(content)
	if content != "" {
		return &RaiseTag{Type: content}
	}

	return nil
}

// ParseInlineType parses an inline type comment like "# @type String".
func (p *Parser) ParseInlineType(comment string) string {
	comment = strings.TrimPrefix(comment, "#")
	comment = strings.TrimSpace(comment)

	if !strings.HasPrefix(comment, "@type") {
		return ""
	}

	typeStr := strings.TrimPrefix(comment, "@type")
	typeStr = strings.TrimSpace(typeStr)

	return typeStr
}
