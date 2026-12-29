package llm

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"localharness/internal/config"
)

// Estimate the serialized prompt, including tool schemas and template overhead.
// The runner's actual tokenizer may count differently.
func estimate(v any) int {
	b, _ := json.Marshal(v)
	return (len(b) + 2) / 3
}

func fitPrompt(messages []Message, tools []ToolSpec, window int) ([]Message, int, error) {
	if window == 0 {
		return messages, config.RunnerSettings().OutputTokens, nil
	}
	if len(messages) < 2 || messages[0].Role != "system" {
		return nil, 0, fmt.Errorf("cronologia non valida")
	}
	output := config.RunnerSettings().OutputTokens
	if window >= config.RunnerSettings().LargeContextThreshold {
		output = config.RunnerSettings().LargeOutputTokens
	}
	used := estimate(tools) + config.RunnerSettings().PromptMargin + estimate(messages[0]) + 6
	start := len(messages)
	var compact []Message
	for i := len(messages) - 1; i >= 1; i-- {
		if messages[i].Role != "user" {
			continue
		}
		cost := 0
		for _, m := range messages[i:start] {
			cost += estimate(m) + 6
		}
		if used+cost+config.RunnerSettings().ReserveTokens > window {
			if start == len(messages) {
				return nil, 0, fmt.Errorf("turno corrente troppo lungo per il contesto stimato di %d token, riduci la domanda o i dati richiesti", window)
			}
			// Keep the question and final answer if only the tool trace overflows.
			last := messages[start-1]
			if start-i > 2 && last.Role == "assistant" && len(last.ToolCalls) == 0 && last.Content != "" {
				pairCost := estimate(messages[i]) + estimate(last) + 12
				if used+pairCost+config.RunnerSettings().ReserveTokens <= window {
					compact = []Message{messages[i], last}
					used += pairCost
				}
			}
			break
		}
		used += cost
		start = i
	}
	if start == len(messages) {
		return nil, 0, fmt.Errorf("domanda mancante")
	}
	prompt := append([]Message{messages[0]}, compact...)
	// Keep a generation margin when the estimated prompt nearly fills the window.
	remaining := max(config.RunnerSettings().ReserveTokens, window-used-config.RunnerSettings().PromptMargin)
	return append(prompt, messages[start:]...), min(output, remaining), nil
}

// Drop only complete tool exchanges from the request, never from saved history.
func fitRequest(history []Message, tools []ToolSpec, window int) ([]Message, int, error) {
	prompt, limit, err := fitPrompt(history, tools, window)
	if err == nil {
		return prompt, limit, nil
	}
	user := len(history) - 1
	for user > 0 && history[user].Role != "user" {
		user--
	}
	if user < 1 {
		return nil, 0, err
	}
	// Walk backwards once, retaining the newest complete batches.
	used := estimate(tools) + config.RunnerSettings().PromptMargin + estimate(history[0]) + estimate(history[user]) + 12 + config.RunnerSettings().ReserveTokens
	start := len(history)
	for start > user+1 {
		i := start - 1
		cost := 0
		for i > user && history[i].Role == "tool" {
			cost += estimate(history[i]) + 6
			i--
		}
		if i <= user || history[i].Role != "assistant" || len(history[i].ToolCalls) == 0 || len(history[i].ToolCalls) != start-i-1 {
			return nil, 0, err
		}
		cost += estimate(history[i]) + 6
		if used+cost > window {
			if start == len(history) {
				request := append([]Message{history[0], history[user]}, history[i:]...)
				return shortenResults(request, tools, window)
			}
			break
		}
		used += cost
		start = i
	}
	if start == len(history) {
		return nil, 0, err
	}
	request := append([]Message{history[0], history[user]}, history[start:]...)
	return fitPrompt(request, tools, window)
}

// Only the request copy is shortened. Keep every tool ID and mark omissions.
func shortenResults(request []Message, tools []ToolSpec, window int) ([]Message, int, error) {
	original := append([]Message(nil), request...)
	maxBytes := 0
	for _, m := range original[3:] {
		maxBytes = max(maxBytes, len(m.Content))
	}
	for size := maxBytes / 2; ; size /= 2 {
		for i := 3; i < len(original); i++ {
			s := original[i].Content
			if len(s) <= size {
				continue
			}
			end := size
			for end > 0 && !utf8.RuneStart(s[end]) {
				end--
			}
			request[i].Content = s[:end] + fmt.Sprintf("\n[risultato parziale, omessi %d byte]", len(s)-end)
		}
		prompt, limit, err := fitPrompt(request, tools, window)
		if err == nil || size == 0 {
			return prompt, limit, err
		}
	}
}

// PreviewContext estimates the next request with an empty user message.
func PreviewContext(history []Message, tools []ToolSpec, window int) (used, turns, output int, err error) {
	request := append(history[:len(history):len(history)], Message{Role: "user"})
	prompt, output, err := fitPrompt(request, tools, window)
	if err != nil {
		return 0, 0, 0, err
	}
	used = estimate(tools) + config.RunnerSettings().PromptMargin
	for _, m := range prompt {
		used += estimate(m) + 6
		if m.Role == "user" {
			turns++
		}
	}
	return used, turns - 1, output, nil
}
