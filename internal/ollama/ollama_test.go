package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewDefaults(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "")
	t.Setenv("IMPROMPTU_MODEL", "")
	c := New("", "")
	if c.Host != DefaultHost {
		t.Errorf("Host = %q, want %q", c.Host, DefaultHost)
	}
	if c.Model != DefaultModel {
		t.Errorf("Model = %q, want %q", c.Model, DefaultModel)
	}
}

func TestNewEnvDefaults(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "http://host-env")
	t.Setenv("IMPROMPTU_MODEL", "env-model")
	c := New("", "")
	if c.Host != "http://host-env" {
		t.Errorf("Host = %q, want %q", c.Host, "http://host-env")
	}
	if c.Model != "env-model" {
		t.Errorf("Model = %q, want %q", c.Model, "env-model")
	}
}

func TestNewExplicitOverridesEnv(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "http://host-env")
	t.Setenv("IMPROMPTU_MODEL", "env-model")
	c := New("http://explicit", "explicit")
	if c.Host != "http://explicit" {
		t.Errorf("Host = %q, want %q", c.Host, "http://explicit")
	}
	if c.Model != "explicit" {
		t.Errorf("Model = %q, want %q", c.Model, "explicit")
	}
}

func TestNewTrimsTrailingSlash(t *testing.T) {
	c := New("http://localhost:11434/", "")
	if c.Host != "http://localhost:11434" {
		t.Errorf("Host = %q, want no trailing slash", c.Host)
	}
}

func TestChatStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != chatPath {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method %q", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q", ct)
		}

		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Model != "test-model" {
			t.Errorf("Model = %q", req.Model)
		}
		if !req.Stream {
			t.Error("Stream expected to be true")
		}
		if len(req.Messages) != 2 {
			t.Fatalf("messages = %d", len(req.Messages))
		}
		if req.Messages[0].Role != "system" || req.Messages[0].Content != "sys" {
			t.Errorf("system message = %+v", req.Messages[0])
		}
		if req.Messages[1].Role != "user" || req.Messages[1].Content != "hi" {
			t.Errorf("user message = %+v", req.Messages[1])
		}

		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		lines := []chatResponse{
			{Model: "test-model", Message: chatMessage{Role: "assistant", Content: "Hello"}},
			{Model: "test-model", Message: chatMessage{Role: "assistant", Content: ", "}},
			{Model: "test-model", Message: chatMessage{Role: "assistant", Content: "world!"}, Done: true},
		}
		for _, line := range lines {
			b, _ := json.Marshal(line)
			w.Write(b)
			w.Write([]byte("\n"))
		}
	}))
	defer server.Close()

	c := New(server.URL, "test-model")
	c.HTTPClient = server.Client()
	ctx := context.Background()

	chunks := drainChat(t, c.Chat(ctx, "sys", "hi"))
	got := joinChunks(chunks)
	if got != "Hello, world!" {
		t.Errorf("content = %q, want %q", got, "Hello, world!")
	}
	if !chunks[len(chunks)-1].Done {
		t.Errorf("last chunk should be Done: %+v", chunks[len(chunks)-1])
	}
}

func TestChatModelNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error": "model 'missing' not found"}`))
	}))
	defer server.Close()

	c := New(server.URL, "missing")
	c.HTTPClient = server.Client()
	ctx := context.Background()

	chunks := drainChat(t, c.Chat(ctx, "sys", "hi"))
	if len(chunks) != 1 {
		t.Fatalf("chunks = %d", len(chunks))
	}
	if chunks[0].Err == nil {
		t.Fatal("expected error chunk")
	}
	if !strings.Contains(chunks[0].Err.Error(), "not found") {
		t.Errorf("error = %q", chunks[0].Err.Error())
	}
}

func TestChatErrorInStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":{"role":"assistant","content":"partial"}}` + "\n"))
		w.Write([]byte(`{"error":"something went wrong"}` + "\n"))
	}))
	defer server.Close()

	c := New(server.URL, "test")
	c.HTTPClient = server.Client()
	ctx := context.Background()

	chunks := drainChat(t, c.Chat(ctx, "sys", "hi"))
	got := joinChunks(chunks)
	if got != "partial" {
		t.Errorf("content = %q", got)
	}
	last := chunks[len(chunks)-1]
	if last.Err == nil {
		t.Fatal("expected error chunk")
	}
	if !strings.Contains(last.Err.Error(), "something went wrong") {
		t.Errorf("error = %q", last.Err.Error())
	}
}

func TestChatConnectionRefused(t *testing.T) {
	c := New("http://localhost:1", "test")
	c.HTTPClient = &http.Client{Timeout: 100 * time.Millisecond}
	ctx := context.Background()

	chunks := drainChat(t, c.Chat(ctx, "sys", "hi"))
	if len(chunks) != 1 || chunks[0].Err == nil {
		t.Fatalf("expected single error chunk, got %+v", chunks)
	}
	if !strings.Contains(chunks[0].Err.Error(), "not responding") {
		t.Errorf("error = %q", chunks[0].Err.Error())
	}
}

func drainChat(t *testing.T, ch <-chan Chunk) []Chunk {
	t.Helper()
	var out []Chunk
	for {
		select {
		case chunk, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, chunk)
		case <-time.After(5 * time.Second):
			t.Fatal("timed out draining chat")
		}
	}
}

func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != tagsPath {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"models":[{"name":"llama3.1"},{"name":"kimi-k2.6:cloud"}]}`))
	}))
	defer server.Close()

	c := New(server.URL, "")
	c.HTTPClient = server.Client()
	ctx := context.Background()

	names, err := c.ListModels(ctx)
	if err != nil {
		t.Fatalf("ListModels error: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("names = %v", names)
	}
	if names[0] != "llama3.1" || names[1] != "kimi-k2.6:cloud" {
		t.Errorf("names = %v", names)
	}
}

func TestReachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"models":[]}`))
	}))
	defer server.Close()

	c := New(server.URL, "")
	c.HTTPClient = server.Client()
	if err := c.Reachable(context.Background(), time.Second); err != nil {
		t.Fatalf("Reachable error: %v", err)
	}
}

func joinChunks(chunks []Chunk) string {
	var b strings.Builder
	for _, c := range chunks {
		if c.Err != nil {
			break
		}
		b.WriteString(c.Content)
	}
	return b.String()
}

func TestChatMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("not-json\n"))
	}))
	defer server.Close()

	c := New(server.URL, "test")
	c.HTTPClient = server.Client()
	ctx := context.Background()

	chunks := drainChat(t, c.Chat(ctx, "sys", "hi"))
	if len(chunks) != 1 || chunks[0].Err == nil {
		t.Fatalf("expected single error chunk, got %+v", chunks)
	}
	if !strings.Contains(chunks[0].Err.Error(), "parse") {
		t.Errorf("error = %q", chunks[0].Err.Error())
	}
}

func TestChatHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("boom"))
	}))
	defer server.Close()

	c := New(server.URL, "test")
	c.HTTPClient = server.Client()
	ctx := context.Background()

	chunks := drainChat(t, c.Chat(ctx, "sys", "hi"))
	if len(chunks) != 1 || chunks[0].Err == nil {
		t.Fatalf("expected single error chunk, got %+v", chunks)
	}
	if !strings.Contains(chunks[0].Err.Error(), "500") {
		t.Errorf("error = %q", chunks[0].Err.Error())
	}
}
