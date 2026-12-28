package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestContextOverflow(t *testing.T) {
	for _, tc := range []struct {
		name         string
		window, size int
		rejectAgain  bool
		attempts     int
	}{
		{"smaller runner", 32768, 15000, false, 2},
		{"underestimated tokens", 4096, 8000, false, 2},
		{"bounded retry", 32768, 15000, true, 2},
		{"disabled", 0, 15000, true, 1},
		{"nothing to trim", 32768, 0, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts++
				var req struct {
					Messages []Message `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if attempts == 1 || tc.rejectAgain {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"error":{"code":400,"type":"exceed_context_size_error","n_prompt_tokens":5182,"n_ctx":4096}}`)
					return
				}
				if len(req.Messages) != 2 || req.Messages[1].Content != "ora" {
					t.Errorf("unexpected retry: %d messages", len(req.Messages))
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
			}))
			defer server.Close()
			c := NewClient("test")
			c.Window = tc.window
			c.Endpoint = server.URL
			h := []Message{{Role: "system"}, {Role: "user", Content: "prima"}, {Role: "assistant", Content: strings.Repeat("x", tc.size)}, {Role: "user", Content: "ora"}}
			if tc.size == 0 {
				h = []Message{h[0], h[3]}
			}
			m, _, err := c.Complete(context.Background(), h, nil)
			if attempts != tc.attempts || c.Window != min(tc.window, 4096) || (err != nil) != tc.rejectAgain || (err == nil && m.Content != "ok") {
				t.Fatal(attempts, c.Window, m, err)
			}
			if tc.size > 0 && len(h[2].Content) != tc.size {
				t.Fatal("cronologia modificata")
			}
		})
	}
}

func TestRunnerContextErrorWithoutCounts(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		stream, repeat, other bool
		want                  int
	}{
		{"stream", true, false, false, 2}, {"HTTP 500", false, false, false, 2}, {"bounded", true, true, false, 2}, {"other server failure", true, false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts, firstLimit := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts++
				var req struct {
					Messages []Message `json:"messages"`
					Limit    int       `json:"max_tokens"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if attempts == 1 {
					firstLimit = req.Limit
					if len(req.Messages) != 4 {
						t.Error("missing history")
					}
				} else if req.Limit >= firstLimit || len(req.Messages) != 2 || req.Messages[1].Content != "ora" {
					t.Errorf("retry: %d tokens, %d messages", req.Limit, len(req.Messages))
				}
				if tc.stream {
					w.Header().Set("Content-Type", "text/event-stream")
				}
				if attempts == 1 || tc.repeat {
					msg := "Context size has been exceeded."
					if tc.other {
						msg = "backend offline"
					}
					if tc.stream {
						fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"parziale"}}]}`)
						fmt.Fprint(w, "data: ")
					} else {
						w.WriteHeader(500)
					}
					fmt.Fprintf(w, `{"error":{"code":500,"message":%q,"type":"server_error"}}`, msg)
					return
				}
				if tc.stream {
					fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`)
					fmt.Fprintln(w, "data: [DONE]")
				} else {
					fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
				}
			}))
			defer server.Close()
			c := NewClient("test")
			c.Window = 4096
			c.Endpoint = server.URL
			retries := 0
			c.OnRetry = func() { retries++ }
			if tc.stream {
				c.OnText = func(string) {}
			}
			h := []Message{{Role: "system"}, {Role: "user", Content: "prima"}, {Role: "assistant", Content: strings.Repeat("x", 8500)}, {Role: "user", Content: "ora"}}
			m, _, err := c.Complete(context.Background(), h, nil)
			if attempts != tc.want || retries != tc.want-1 || c.Window != 4096 || (err != nil) != (tc.repeat || tc.other) || (err == nil && m.Content != "ok") || len(h[2].Content) != 8500 {
				t.Fatal(attempts, retries, m, err)
			}
		})
	}
}
