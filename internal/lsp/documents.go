package lsp

import (
	"sync"

	"github.com/sampeach/static-ruby/internal/diagnostics"
	"github.com/sampeach/static-ruby/internal/parser"
)

// Document represents an open text document.
type Document struct {
	URI        string
	Content    string
	Version    int32
	ParsedOnce bool

	// Cached parse result
	ParseResult *parser.ParseResult

	// Cached diagnostics
	Diagnostics []diagnostics.Diagnostic
}

// DocumentStore manages open documents.
type DocumentStore struct {
	mu        sync.RWMutex
	documents map[string]*Document
}

// NewDocumentStore creates a new document store.
func NewDocumentStore() *DocumentStore {
	return &DocumentStore{
		documents: make(map[string]*Document),
	}
}

// Get returns a document by URI.
func (s *DocumentStore) Get(uri string) *Document {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.documents[uri]
}

// Open adds or updates a document.
func (s *DocumentStore) Open(uri string, content string, version int32) *Document {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc := &Document{
		URI:     uri,
		Content: content,
		Version: version,
	}
	s.documents[uri] = doc
	return doc
}

// Update updates a document's content.
func (s *DocumentStore) Update(uri string, content string, version int32) *Document {
	s.mu.Lock()
	defer s.mu.Unlock()

	if doc, ok := s.documents[uri]; ok {
		doc.Content = content
		doc.Version = version
		doc.ParseResult = nil // Invalidate cache
		doc.Diagnostics = nil
		return doc
	}

	// Create if not exists
	doc := &Document{
		URI:     uri,
		Content: content,
		Version: version,
	}
	s.documents[uri] = doc
	return doc
}

// Close removes a document.
func (s *DocumentStore) Close(uri string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.documents, uri)
}

// All returns all open documents.
func (s *DocumentStore) All() []*Document {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*Document, 0, len(s.documents))
	for _, doc := range s.documents {
		result = append(result, doc)
	}
	return result
}

// URIs returns all document URIs.
func (s *DocumentStore) URIs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]string, 0, len(s.documents))
	for uri := range s.documents {
		result = append(result, uri)
	}
	return result
}
