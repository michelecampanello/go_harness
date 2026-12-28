package llm

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"localharness/internal/config"
)

type usage struct {
	Input  int `json:"prompt_tokens"`
	Output int `json:"completion_tokens"`
}

type chunk struct {
	Usage   *usage          `json:"usage"`
	Error   json.RawMessage `json:"error"`
	Choices []struct {
		Finish string `json:"finish_reason"`
		Delta  struct {
			Content   string `json:"content"`
			Reasoning string `json:"reasoning_content"`
			Calls     []struct {
				Index int `json:"index"`
				ToolCall
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

func (c *Client) readStream(r io.Reader) (Message, string, error) {
	scanner := bufio.NewScanner(io.LimitReader(r, int64(config.RunnerSettings().ResponseBytes)))
	scanner.Buffer(make([]byte, min(4096, config.RunnerSettings().ResponseBytes)), config.RunnerSettings().ResponseBytes)
	var content, reasoning strings.Builder
	var calls []ToolCall
	var finish string
	var tokens usage
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			if finish == "" {
				break
			}
			c.record(tokens)
			return Message{Role: "assistant", Content: content.String(), Reasoning: reasoning.String(), ToolCalls: calls}, finish, nil
		}
		var event chunk
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return Message{}, "", fmt.Errorf("evento SSE non valido: %w", err)
		}
		if event.Error != nil && string(event.Error) != "null" {
			return Message{}, "", fmt.Errorf("runner: %.1000s", event.Error)
		}
		if event.Usage != nil {
			tokens = *event.Usage
		}
		if len(event.Choices) == 0 {
			continue
		}
		choice := event.Choices[0]
		if choice.Finish != "" {
			finish = choice.Finish
		}
		d := choice.Delta
		reasoning.WriteString(d.Reasoning)
		if d.Content != "" {
			content.WriteString(d.Content)
			if c.OnText != nil {
				c.OnText(d.Content)
			}
		}
		for _, part := range d.Calls {
			if part.Index < 0 || part.Index >= 8 {
				return Message{}, "", fmt.Errorf("indice tool non valido")
			}
			for len(calls) <= part.Index {
				calls = append(calls, ToolCall{Type: "function"})
			}
			call := &calls[part.Index]
			call.ID += part.ID
			call.Function.Name += part.Function.Name
			call.Function.Arguments += part.Function.Arguments
		}
	}
	if err := scanner.Err(); err != nil {
		return Message{}, "", err
	}
	return Message{}, "", fmt.Errorf("stream incompleto, turno non salvato")
}

func (c *Client) record(u usage) {
	c.Meter.Requests++
	c.Meter.Input += u.Input
	c.Meter.Output += u.Output
}
