package diagnostics

import (
	"strings"

	"github.com/sampeach/static-ruby/internal/parser"
)

// Suppression represents a diagnostic suppression directive.
type Suppression struct {
	Line  int      // Line where the suppression applies
	Codes []string // Diagnostic codes to suppress (empty means all)
}

// SuppressionMap tracks diagnostic suppressions in a file.
type SuppressionMap struct {
	// ByLine maps line numbers to suppressions that apply to that line
	ByLine map[int]*Suppression
}

// BuildSuppressionMap parses comments for suppression directives.
// Supports:
//   - # static-ruby:disable           (suppress all on next line)
//   - # static-ruby:disable code      (suppress specific code on next line)
//   - # static-ruby:disable code1,code2 (suppress multiple codes)
//   - code # static-ruby:disable      (suppress all on same line - inline)
func BuildSuppressionMap(comments []parser.Comment) *SuppressionMap {
	sm := &SuppressionMap{
		ByLine: make(map[int]*Suppression),
	}

	for _, c := range comments {
		directive := parseSuppressionDirective(c.Text)
		if directive == nil {
			continue
		}

		// Determine which line(s) the suppression applies to
		commentLine := c.Location.StartLine

		// Check if this is an inline comment (comment at end of a code line)
		// vs a standalone comment line. For simplicity, we apply to:
		// - Same line for inline comments
		// - Next line for standalone comments
		// We'll apply to the comment's line and the next line
		sm.addSuppression(commentLine, directive.Codes)
		sm.addSuppression(commentLine+1, directive.Codes)
	}

	return sm
}

func (sm *SuppressionMap) addSuppression(line int, codes []string) {
	existing := sm.ByLine[line]
	if existing == nil {
		sm.ByLine[line] = &Suppression{
			Line:  line,
			Codes: codes,
		}
		return
	}

	// Merge with existing suppression
	if len(existing.Codes) == 0 || len(codes) == 0 {
		// If either suppresses all, the result suppresses all
		existing.Codes = nil
		return
	}

	// Merge code lists
	codeSet := make(map[string]bool)
	for _, c := range existing.Codes {
		codeSet[c] = true
	}
	for _, c := range codes {
		codeSet[c] = true
	}

	var merged []string
	for c := range codeSet {
		merged = append(merged, c)
	}
	existing.Codes = merged
}

// parseSuppressionDirective parses a comment for suppression directives.
func parseSuppressionDirective(text string) *Suppression {
	// Remove leading # and whitespace
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "#") {
		text = strings.TrimSpace(text[1:])
	}

	// Check for static-ruby:disable directive
	prefix := "static-ruby:disable"
	if !strings.HasPrefix(text, prefix) {
		return nil
	}

	// Extract codes after the directive
	rest := strings.TrimSpace(text[len(prefix):])

	if rest == "" {
		// Disable all
		return &Suppression{Codes: nil}
	}

	// Parse comma-separated codes
	var codes []string
	for _, code := range strings.Split(rest, ",") {
		code = strings.TrimSpace(code)
		if code != "" {
			codes = append(codes, code)
		}
	}

	return &Suppression{Codes: codes}
}

// IsSuppressed checks if a diagnostic should be suppressed.
func (sm *SuppressionMap) IsSuppressed(diag Diagnostic) bool {
	if sm == nil {
		return false
	}

	suppression := sm.ByLine[diag.Location.StartLine]
	if suppression == nil {
		return false
	}

	// Empty codes means suppress all
	if len(suppression.Codes) == 0 {
		return true
	}

	// Check if this diagnostic's code is in the suppression list
	for _, code := range suppression.Codes {
		if code == diag.Code {
			return true
		}
	}

	return false
}

// FilterDiagnostics removes suppressed diagnostics from the list.
func (sm *SuppressionMap) FilterDiagnostics(diags []Diagnostic) []Diagnostic {
	if sm == nil {
		return diags
	}

	var result []Diagnostic
	for _, d := range diags {
		if !sm.IsSuppressed(d) {
			result = append(result, d)
		}
	}
	return result
}
