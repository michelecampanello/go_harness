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
	"localharness/internal/logger"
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
	OnRetry     func()
	logger      *logger.Logger
}

func NewClient(model string) *Client {
	return NewClientWithLogger(model, logger.Stderr(logger.LevelWarn))
}

func NewClientWithLogger(model string, log *logger.Logger) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Client{
		Endpoint: config.RunnerSettings().Endpoint,
		Model:    model,
		HTTP: &http.Client{Transport: transport, Timeout: time.Duration(config.RunnerSettings().TimeoutSeconds) * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		logger: log.WithPrefix("llm"),
	}
}

func (c *Client) Complete(ctx context.Context, history []Message, tools []ToolSpec) (Message, string, error) {
	prompt, limit, err := fitRequest(history, tools, c.Window)
	if err != nil {
		return Message{}, "", err
	}
	m, finish, err := c.send(ctx, prompt, tools, limit)
	overflow, ok := err.(*contextOverflow)
	if !ok || c.Window == 0 {
		return m, finish, err
	}

	// Remember the server ceiling, but keep the token estimate correction local
	// to this request: token density varies with the content.
	if overflow.Window > 0 {
		c.Window = min(c.Window, overflow.Window)
	}
	retryWindow := c.Window
	if overflow.Window == 0 {
		// Streaming failures may give no token counts. Reduce both budgets
		// without permanently guessing a new context size.
		retryWindow -= retryWindow / 4
	} else if overflow.Input >= overflow.Window {
		reserve := config.RunnerSettings().ReserveTokens
		if retryWindow <= reserve {
			return Message{}, "", overflow
		}
		estimated := estimate(prompt) + estimate(tools)
		target := float64(retryWindow-reserve) / float64(overflow.Input)
		retryWindow = min(retryWindow, reserve+int(float64(estimated)*target)+config.RunnerSettings().PromptMargin)
	}
	shorter, retryLimit, err := fitRequest(history, tools, retryWindow)
	if overflow.Window == 0 {
		if err != nil {
			shorter, retryLimit = prompt, limit
		}
		retryLimit = min(retryLimit, max(1, limit/2))
	} else if err != nil || estimate(shorter) >= estimate(prompt) {
		return Message{}, "", overflow
	}
	if retryLimit >= limit && estimate(shorter) >= estimate(prompt) {
		return Message{}, "", overflow
	}
	if c.OnRetry != nil {
		c.OnRetry()
	}
	return c.send(ctx, shorter, tools, retryLimit)
}

type contextOverflow struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Window  int    `json:"n_ctx"`
	Input   int    `json:"n_prompt_tokens"`
}

func parseOverflow(raw json.RawMessage) *contextOverflow {
	var e contextOverflow
	if json.Unmarshal(raw, &e) != nil || e.Window < 0 {
		return nil
	}
	if e.Type == "exceed_context_size_error" || strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(e.Message), "."), "Context size has been exceeded") {
		return &e
	}
	return nil
}

func (e *contextOverflow) Error() string {
	if e.Window == 0 {
		return "contesto del runner esaurito: riduci la domanda o richiedi una risposta più breve"
	}
	return fmt.Sprintf("contesto del runner insufficiente (%d token disponibili): riduci la domanda o i dati richiesti", e.Window)
}

func (c *Client) send(ctx context.Context, history []Message, tools []ToolSpec, limit int) (Message, string, error) {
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
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusInternalServerError {
		var failure struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(raw, &failure) == nil {
			if overflow := parseOverflow(failure.Error); overflow != nil {
				return Message{}, "", overflow
			}
		}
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
