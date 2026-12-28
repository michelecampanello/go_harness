package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	Endpoint string
	Model    string
}

var httpClient = &http.Client{
	Timeout: 2 * time.Minute,
}

func (c *Client) sendMessage(messages []Message) (ChatResponse, error) {
	request := ChatRequest{
		Model:    c.Model,
		Messages: messages,
		Stream:   false,
		ChatTemplateKwargs: ChatTemplateKwargs{
			EnableThinking: false,
		},
	}

	data, err := json.Marshal(request)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("errore di serializzazione: %w", err)
	}

	start := time.Now()

	response, err := httpClient.Post(
		c.Endpoint,
		"application/json",
		bytes.NewReader(data),
	)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("richiesta HTTP fallita: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("errore di lettura: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return ChatResponse{}, fmt.Errorf(
			"errore HTTP %d: %s",
			response.StatusCode,
			body,
		)
	}

	var chatResponse ChatResponse

	if err := json.Unmarshal(body, &chatResponse); err != nil {
		return ChatResponse{}, fmt.Errorf(
			"errore di deserializzazione: %w\nRisposta ricevuta: %s",
			err,
			body,
		)
	}

	if len(chatResponse.Choices) == 0 {
		return ChatResponse{}, errors.New("il modello non ha restituito risposte")
	}

	elapsed := time.Since(start).Seconds()
	usage := chatResponse.Usage

	fmt.Printf(
		"\n[%.2fs | Input: %d | Output: %d | %.2f t/s]\n",
		elapsed,
		usage.PromptTokens,
		usage.CompletionTokens,
		float64(usage.CompletionTokens)/elapsed,
	)
	return chatResponse, nil
}
