// Package lsp provides the Language Server Protocol implementation.
package lsp

import (
	"context"
	"encoding/json"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"

	"github.com/sampeach/static-ruby/internal/diagnostics"
	"github.com/sampeach/static-ruby/internal/inference"
	"github.com/sampeach/static-ruby/internal/parser"
	"github.com/sampeach/static-ruby/internal/symbols"
)

// Server is the Ruby language server.
type Server struct {
	conn         jsonrpc2.Conn
	client       protocol.Client
	documents    *DocumentStore
	parser       *parser.Parser
	symbolTable  *symbols.Table
	indexer      *symbols.Indexer
	inferEngine  *inference.Engine
	diagEngine   *diagnostics.Engine

	rootURI      string
	capabilities protocol.ServerCapabilities

	logger *log.Logger
}

// NewServer creates a new language server.
func NewServer() *Server {
	symbolTable := symbols.NewTable()
	inferEngine := inference.NewEngine(symbolTable)
	diagEngine := diagnostics.NewEngine(symbolTable, inferEngine)

	return &Server{
		documents:   NewDocumentStore(),
		parser:      parser.New(),
		symbolTable: symbolTable,
		indexer:     symbols.NewIndexer(symbolTable),
		inferEngine: inferEngine,
		diagEngine:  diagEngine,
		logger:      log.New(os.Stderr, "[rubyls] ", log.LstdFlags),
	}
}

// Handler returns the JSON-RPC handler for the server.
func (s *Server) Handler(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	switch req.Method() {
	case protocol.MethodInitialize:
		return s.handleInitialize(ctx, reply, req)
	case protocol.MethodInitialized:
		return s.handleInitialized(ctx, reply, req)
	case protocol.MethodShutdown:
		return s.handleShutdown(ctx, reply, req)
	case protocol.MethodExit:
		return s.handleExit(ctx, reply, req)
	case protocol.MethodTextDocumentDidOpen:
		return s.handleDidOpen(ctx, reply, req)
	case protocol.MethodTextDocumentDidChange:
		return s.handleDidChange(ctx, reply, req)
	case protocol.MethodTextDocumentDidClose:
		return s.handleDidClose(ctx, reply, req)
	case protocol.MethodTextDocumentDidSave:
		return s.handleDidSave(ctx, reply, req)
	case protocol.MethodTextDocumentHover:
		return s.handleHover(ctx, reply, req)
	case protocol.MethodTextDocumentDefinition:
		return s.handleDefinition(ctx, reply, req)
	case protocol.MethodTextDocumentReferences:
		return s.handleReferences(ctx, reply, req)
	case protocol.MethodTextDocumentCompletion:
		return s.handleCompletion(ctx, reply, req)
	default:
		return reply(ctx, nil, nil)
	}
}

func (s *Server) handleInitialize(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.InitializeParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	s.rootURI = string(params.RootURI)
	s.logger.Printf("Initialize: rootURI=%s", s.rootURI)

	// Set up server capabilities
	s.capabilities = protocol.ServerCapabilities{
		TextDocumentSync: &protocol.TextDocumentSyncOptions{
			OpenClose: true,
			Change:    protocol.TextDocumentSyncKindFull,
			Save: &protocol.SaveOptions{
				IncludeText: true,
			},
		},
		HoverProvider:      true,
		DefinitionProvider: true,
		ReferencesProvider: true,
		CompletionProvider: &protocol.CompletionOptions{
			TriggerCharacters: []string{".", ":", "@"},
		},
	}

	result := protocol.InitializeResult{
		Capabilities: s.capabilities,
		ServerInfo: &protocol.ServerInfo{
			Name:    "rubyls",
			Version: "0.1.0",
		},
	}

	return reply(ctx, result, nil)
}

func (s *Server) handleInitialized(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	s.logger.Println("Server initialized")

	// Index workspace if we have a root URI
	if s.rootURI != "" {
		go s.indexWorkspace()
	}

	return reply(ctx, nil, nil)
}

func (s *Server) handleShutdown(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	s.logger.Println("Shutdown requested")
	return reply(ctx, nil, nil)
}

func (s *Server) handleExit(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	s.logger.Println("Exit requested")
	os.Exit(0)
	return nil
}

func (s *Server) handleDidOpen(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.DidOpenTextDocumentParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	content := params.TextDocument.Text
	version := params.TextDocument.Version

	s.logger.Printf("Document opened: %s", uri)

	doc := s.documents.Open(uri, content, version)
	s.analyzeDocument(ctx, doc)

	return reply(ctx, nil, nil)
}

func (s *Server) handleDidChange(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.DidChangeTextDocumentParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	version := params.TextDocument.Version

	// Get full content (we use full sync)
	var content string
	if len(params.ContentChanges) > 0 {
		content = params.ContentChanges[0].Text
	}

	doc := s.documents.Update(uri, content, version)
	s.analyzeDocument(ctx, doc)

	return reply(ctx, nil, nil)
}

func (s *Server) handleDidClose(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.DidCloseTextDocumentParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	s.logger.Printf("Document closed: %s", uri)

	s.documents.Close(uri)

	// Clear diagnostics
	s.publishDiagnostics(ctx, uri, nil)

	return reply(ctx, nil, nil)
}

func (s *Server) handleDidSave(ctx context.Context, reply jsonrpc2.Replier, req jsonrpc2.Request) error {
	var params protocol.DidSaveTextDocumentParams
	if err := json.Unmarshal(req.Params(), &params); err != nil {
		return reply(ctx, nil, err)
	}

	uri := string(params.TextDocument.URI)
	s.logger.Printf("Document saved: %s", uri)

	// Re-analyze on save
	if doc := s.documents.Get(uri); doc != nil {
		if params.Text != "" {
			doc.Content = params.Text
		}
		s.analyzeDocument(ctx, doc)
	}

	return reply(ctx, nil, nil)
}

// analyzeDocument parses and checks a document.
func (s *Server) analyzeDocument(ctx context.Context, doc *Document) {
	path := uriToPath(doc.URI)

	// Parse
	result, err := s.parser.Parse(doc.Content)
	if err != nil {
		s.logger.Printf("Parse error: %v", err)
		return
	}
	doc.ParseResult = result

	// Index
	if err := s.indexer.IndexFile(path, result); err != nil {
		s.logger.Printf("Index error: %v", err)
	}

	// Infer types
	s.inferEngine.InferFile(path, result)

	// Check for issues
	diags := s.diagEngine.CheckFile(path, result)
	doc.Diagnostics = diags

	// Publish diagnostics
	s.publishDiagnostics(ctx, doc.URI, diags)
}

// publishDiagnostics sends diagnostics to the client.
func (s *Server) publishDiagnostics(ctx context.Context, uri string, diags []diagnostics.Diagnostic) {
	lspDiags := make([]protocol.Diagnostic, 0, len(diags))

	for _, d := range diags {
		lspDiags = append(lspDiags, protocol.Diagnostic{
			Range: protocol.Range{
				Start: protocol.Position{
					Line:      uint32(d.Location.StartLine - 1),
					Character: uint32(d.Location.StartColumn),
				},
				End: protocol.Position{
					Line:      uint32(d.Location.EndLine - 1),
					Character: uint32(d.Location.EndColumn),
				},
			},
			Severity: convertSeverity(d.Severity),
			Code:     d.Code,
			Source:   d.Source,
			Message:  d.Message,
		})
	}

	params := protocol.PublishDiagnosticsParams{
		URI:         protocol.DocumentURI(uri),
		Diagnostics: lspDiags,
	}

	// Send notification
	if s.conn != nil {
		if err := s.conn.Notify(ctx, protocol.MethodTextDocumentPublishDiagnostics, params); err != nil {
			s.logger.Printf("Failed to publish diagnostics: %v", err)
		}
	}
}

func convertSeverity(sev diagnostics.Severity) protocol.DiagnosticSeverity {
	switch sev {
	case diagnostics.SeverityError:
		return protocol.DiagnosticSeverityError
	case diagnostics.SeverityWarning:
		return protocol.DiagnosticSeverityWarning
	case diagnostics.SeverityInfo:
		return protocol.DiagnosticSeverityInformation
	case diagnostics.SeverityHint:
		return protocol.DiagnosticSeverityHint
	default:
		return protocol.DiagnosticSeverityInformation
	}
}

// indexWorkspace indexes all Ruby files in the workspace.
func (s *Server) indexWorkspace() {
	root := uriToPath(s.rootURI)
	s.logger.Printf("Indexing workspace: %s", root)

	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if info.IsDir() {
			// Skip hidden directories and vendor
			base := filepath.Base(path)
			if strings.HasPrefix(base, ".") || base == "vendor" || base == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}

		// Only process Ruby files
		if !strings.HasSuffix(path, ".rb") {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		result, err := s.parser.Parse(string(content))
		if err != nil {
			return nil
		}

		s.indexer.IndexFile(path, result)
		s.inferEngine.InferFile(path, result)

		return nil
	})

	s.logger.Println("Workspace indexing complete")
}

// SetConnection sets the JSON-RPC connection.
func (s *Server) SetConnection(conn jsonrpc2.Conn) {
	s.conn = conn
}

// uriToPath converts a file URI to a filesystem path.
func uriToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	if u.Scheme == "file" {
		return u.Path
	}
	return uri
}

// pathToURI converts a filesystem path to a file URI.
func pathToURI(path string) string {
	// Ensure absolute path
	if !filepath.IsAbs(path) {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	return "file://" + path
}
