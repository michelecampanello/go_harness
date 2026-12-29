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

func TestSummarizeChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []Message
			Tools    []ToolSpec
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 2 || len(req.Tools) > 0 {
			t.Error(err, req)
			return
		}
		result := "parziale"
		if strings.Contains(req.Messages[1].Content, "FINE") {
			if !strings.Contains(req.Messages[1].Content, "parziale") {
				t.Error("sintesi precedente assente")
			}
			result = "completa"
		}
		fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, result)
	}))
	defer server.Close()
	c := NewClient("test")
	c.Endpoint = server.URL
	c.Window = 2048
	got, err := c.Summarize(context.Background(), "", []Message{{Role: "user", Content: strings.Repeat("🌍", 4000) + "FINE"}})
	if err != nil || got != "completa" || c.Meter.Requests < 2 {
		t.Fatal(got, err, c.Meter)
	}
}
