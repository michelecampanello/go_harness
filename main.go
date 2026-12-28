package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	client := Client{
		Endpoint: "http://localhost:12434/engines/v1/chat/completions",
		Model:    "ai/qwen3.5:9B-UD-Q4_K_XL",
	}

	scanner := bufio.NewScanner(os.Stdin)

	messages := []Message{}

	printWelcome(client.Model)

	for {
		printPrompt()

		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())

		if input == "" {
			continue
		}

		switch input {
		case "/exit":
			printGoodbye()
			return

		case "/clear":
			messages = nil
			fmt.Print("\033[2J\033[H")
			printWelcome(client.Model)
			continue
		}

		messages = append(messages, Message{
			Role:    "user",
			Content: input,
		})

		fmt.Printf("\n  %s✦ Sto pensando...%s", gray, reset)

		start := time.Now()

		response, err := client.sendMessage(messages)

		elapsed := time.Since(start).Seconds()

		// Cancella la scritta di attesa.
		fmt.Print("\r\033[2K")

		if err != nil {
			printError(err)
			messages = messages[:len(messages)-1]
			continue
		}

		answer := response.Choices[0].Message

		messages = append(messages, answer)

		printResponse(answer.Content)
		printStats(elapsed, response.Usage)
		printDivider()
	}

	if err := scanner.Err(); err != nil {
		printError(err)
	}

	printGoodbye()
}
