package parser

import (
	"sort"
)

// CommentMap associates comments with their target line numbers.
type CommentMap struct {
	// ByLine maps line numbers to comments on that line
	ByLine map[int][]Comment
	// BeforeLine maps line numbers to comments that appear immediately before
	BeforeLine map[int][]Comment
}

// BuildCommentMap creates a map of comments organized by their position.
func BuildCommentMap(comments []Comment) *CommentMap {
	cm := &CommentMap{
		ByLine:     make(map[int][]Comment),
		BeforeLine: make(map[int][]Comment),
	}

	// Sort comments by start line
	sorted := make([]Comment, len(comments))
	copy(sorted, comments)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Location.StartLine < sorted[j].Location.StartLine
	})

	for _, c := range sorted {
		line := c.Location.StartLine
		cm.ByLine[line] = append(cm.ByLine[line], c)

		// Comments on line N are "before" line N+1
		cm.BeforeLine[line+1] = append(cm.BeforeLine[line+1], c)
	}

	return cm
}

// GetCommentsAbove returns all comments immediately above the given line.
// It collects consecutive comment lines, stopping at any gap.
func (cm *CommentMap) GetCommentsAbove(line int) []Comment {
	var result []Comment

	// Walk backwards from the line before
	currentLine := line - 1
	for {
		comments, ok := cm.ByLine[currentLine]
		if !ok {
			break
		}
		// Prepend comments (we're walking backwards)
		result = append(comments, result...)
		currentLine--
	}

	return result
}

// GetCommentsBefore returns comments that appear immediately before the given line.
func (cm *CommentMap) GetCommentsBefore(line int) []Comment {
	return cm.BeforeLine[line]
}

// GetInlineComment returns the comment on the same line, if any.
func (cm *CommentMap) GetInlineComment(line int) *Comment {
	comments := cm.ByLine[line]
	if len(comments) > 0 {
		return &comments[0]
	}
	return nil
}

// IsYARDComment returns true if the comment looks like a YARD documentation comment.
func IsYARDComment(text string) bool {
	// YARD comments start with # and contain @ tags
	if len(text) < 2 {
		return false
	}
	// Check for @ tag pattern
	for i := 0; i < len(text)-1; i++ {
		if text[i] == '@' && (i == 0 || text[i-1] == ' ' || text[i-1] == '#') {
			return true
		}
	}
	return false
}
