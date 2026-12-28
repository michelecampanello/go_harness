package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"localharness/internal/config"
)

type Client struct {
	Endpoint    string
	Model       string
	HTTP        *http.Client
	Thinking    bool
	Meter       Stats
	Window      int
	OnText      func(string)
	OnStreamEnd func()
}

func NewClient(model string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Client{
		Endpoint: config.RunnerSettings().Endpoint,
		Model:    model,
		HTTP: &http.Client{Transport: transport, Timeout: time.Duration(config.RunnerSettings().TimeoutSeconds) * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (c *Client) Complete(ctx context.Context, history []Message, tools []ToolSpec) (Message, string, error) {
	history, limit, err := fitRequest(history, tools, c.Window)
	if err != nil {
		return Message{}, "", err
	}
	var options map[string]bool
	if c.OnText != nil {
		options = map[string]bool{"include_usage": true}
	}
	choice := ""
	if len(tools) > 0 {
		choice = "auto"
	}
	payload := struct {
		Options    map[string]bool `json:"stream_options,omitempty"`
		Model      string          `json:"model"`
		Messages   []Message       `json:"messages"`
		Tools      []ToolSpec      `json:"tools,omitempty"`
		ToolChoice string          `json:"tool_choice,omitempty"`
		Stream     bool            `json:"stream"`
		MaxTokens  int             `json:"max_tokens"`
		Template   map[string]bool `json:"chat_template_kwargs"`
	}{options, c.Model, history, tools, choice, c.OnText != nil, limit, map[string]bool{"enable_thinking": c.Thinking}}
	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Message{}, "", fmt.Errorf("richiesta al runner locale: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK && strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		if c.OnStreamEnd != nil {
			defer c.OnStreamEnd()
		}
		return c.readStream(res.Body)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, int64(config.RunnerSettings().ResponseBytes)))
	if err != nil {
		return Message{}, "", err
	}
	if res.StatusCode != http.StatusOK {
		return Message{}, "", fmt.Errorf("HTTP %d: %.2000s", res.StatusCode, raw)
	}
	var out struct {
		Usage   usage `json:"usage"`
		Choices []struct {
			Message      Message `json:"message"`
			FinishReason string  `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Message{}, "", err
	}
	if len(out.Choices) == 0 {
		return Message{}, "", fmt.Errorf("risposta senza choices")
	}
	c.record(out.Usage)
	m := out.Choices[0].Message
	m.Role = "assistant"
	return m, out.Choices[0].FinishReason, nil
}
