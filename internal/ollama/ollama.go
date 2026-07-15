// Package ollama provides a thin HTTP client for the Ollama API.
// It supports streaming chat completion via a channel of Chunk values.
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultHost  = "http://localhost:11434"
	DefaultModel = "kimi-k2.7:cloud"
	chatPath     = "/api/chat"
	tagsPath     = "/api/tags"
)

// Chunk is one piece of a streaming chat response. The stream is complete
// when Done is true. If Err is non-nil the stream failed and no further
// chunks should be expected.
type Chunk struct {
	Content string
	Done    bool
	Err     error
}

// Client talks to an Ollama server.
type Client struct {
	Host       string
	Model      string
	HTTPClient *http.Client
}

// New returns a Client using the provided host and model. Empty values are
// filled from OLLAMA_HOST and IMPROMPTU_MODEL environment variables, then from
// the package defaults.
func New(host, model string) *Client {
	if host == "" {
		host = os.Getenv("OLLAMA_HOST")
		if host == "" {
			host = DefaultHost
		}
	}
	host = strings.TrimRight(host, "/")

	if model == "" {
		model = os.Getenv("IMPROMPTU_MODEL")
		if model == "" {
			model = DefaultModel
		}
	}

	return &Client{
		Host:       host,
		Model:      model,
		HTTPClient: &http.Client{Timeout: 0},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool           `json:"stream"`
}

type chatResponse struct {
	Model   string      `json:"model"`
	Message chatMessage `json:"message"`
	Done    bool        `json:"done"`
	Error   string      `json:"error,omitempty"`
}

// Chat streams a chat completion from Ollama. The returned channel is closed
// when the stream ends, after either a Done chunk or an error chunk.
func (c *Client) Chat(ctx context.Context, system, user string) <-chan Chunk {
	out := make(chan Chunk, 64)

	go func() {
		defer close(out)

		payload := chatRequest{
			Model: c.Model,
			Messages: []chatMessage{
				{Role: "system", Content: system},
				{Role: "user", Content: user},
			},
			Stream: true,
		}
		body, err := json.Marshal(payload)
		if err != nil {
			sendChunk(ctx, out, Chunk{Err: fmt.Errorf("marshal chat request: %w", err)})
			return
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Host+chatPath, bytes.NewReader(body))
		if err != nil {
			sendChunk(ctx, out, Chunk{Err: fmt.Errorf("create chat request: %w", err)})
			return
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.httpClient().Do(req)
		if err != nil {
			sendChunk(ctx, out, Chunk{Err: c.wrapRequestError(err)})
			return
		}
		defer resp.Body.Close()

		if err := c.checkResponseError(resp); err != nil {
			sendChunk(ctx, out, Chunk{Err: err})
			return
		}

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			if ctx.Err() != nil {
				sendChunk(ctx, out, Chunk{Err: ctx.Err()})
				return
			}
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}

			var cr chatResponse
			if err := json.Unmarshal(line, &cr); err != nil {
				sendChunk(ctx, out, Chunk{Err: fmt.Errorf("parse Ollama response: %w (line: %q)", err, limitString(string(line), 200))})
				return
			}

			if cr.Error != "" {
				sendChunk(ctx, out, Chunk{Err: c.errorFromMessage(cr.Error)})
				return
			}

			if cr.Message.Content != "" {
				sendChunk(ctx, out, Chunk{Content: cr.Message.Content})
			}

			if cr.Done {
				sendChunk(ctx, out, Chunk{Done: true})
				return
			}
		}

		if err := scanner.Err(); err != nil {
			if ctx.Err() != nil {
				sendChunk(ctx, out, Chunk{Err: ctx.Err()})
				return
			}
			sendChunk(ctx, out, Chunk{Err: fmt.Errorf("read Ollama stream: %w", err)})
			return
		}

		// Stream ended without an explicit done marker; signal completion.
		sendChunk(ctx, out, Chunk{Done: true})
	}()

	return out
}

func sendChunk(ctx context.Context, ch chan<- Chunk, chunk Chunk) bool {
	select {
	case ch <- chunk:
		return true
	case <-ctx.Done():
		return false
	}
}

// ListModels returns the names of models available on the Ollama server.
// It is useful for checking that the server is reachable and that the
// configured model exists.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Host+tagsPath, nil)
	if err != nil {
		return nil, fmt.Errorf("create list-models request: %w", err)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, c.wrapRequestError(err)
	}
	defer resp.Body.Close()

	if err := c.checkResponseError(resp); err != nil {
		return nil, err
	}

	var tr struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("decode model list from %s: %w", c.Host, err)
	}

	names := make([]string, 0, len(tr.Models))
	for _, m := range tr.Models {
		if m.Name != "" {
			names = append(names, m.Name)
		}
	}
	return names, nil
}

func (c *Client) checkResponseError(resp *http.Response) error {
	if resp.StatusCode < 300 {
		return nil
	}

	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024))
	text := string(msg)
	isModelNotFound := resp.StatusCode == http.StatusNotFound ||
		(strings.Contains(text, "model") && strings.Contains(text, "not found"))

	if isModelNotFound {
		return fmt.Errorf("ollama model %q not found at %s; run `ollama pull %s`", c.Model, c.Host, c.Model)
	}

	return fmt.Errorf("ollama returned HTTP %d from %s: %s", resp.StatusCode, resp.Request.URL.Redacted(), limitString(text, 200))
}

func (c *Client) wrapRequestError(err error) error {
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return fmt.Errorf("ollama is not responding at %s; is the server running?", c.Host)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("ollama request to %s timed out; is the server running?", c.Host)
	}
	return fmt.Errorf("ollama request to %s failed: %w", c.Host, err)
}

func (c *Client) errorFromMessage(msg string) error {
	low := strings.ToLower(msg)
	if strings.Contains(low, "model") && strings.Contains(low, "not found") {
		return fmt.Errorf("ollama model %q not found at %s; run `ollama pull %s`", c.Model, c.Host, c.Model)
	}
	return fmt.Errorf("ollama error: %s", msg)
}

func limitString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// Reachable returns nil if the Ollama server responds to /api/tags within the
// given timeout. It is a convenience wrapper around ListModels.
func (c *Client) Reachable(ctx context.Context, timeout time.Duration) error {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	_, err := c.ListModels(ctx)
	return err
}
