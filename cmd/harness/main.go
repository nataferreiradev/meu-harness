// REPL mínimo: lê uma linha, manda o histórico inteiro pro modelo e
// imprime a resposta em streaming. É a base sobre a qual o loop agêntico
// (ferramentas, permissões, contexto...) vai ser construído.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"meu-harness/internal/llm"
)

const systemPrompt = "Você é um assistente útil. Responda em português."

func main() {
	loadDotEnv(".env")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	model, err := llm.NewGemini(ctx, os.Getenv("GEMINI_API_KEY"), envOr("GEMINI_MODEL", "gemini-2.5-flash"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}

	fmt.Printf("meu-harness · %s · /sair para encerrar, /limpar para zerar o histórico\n", model.Name())

	var history []llm.Message
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1024*1024), 1024*1024)

	for {
		fmt.Print("\n> ")
		if !in.Scan() {
			return
		}
		line := strings.TrimSpace(in.Text())
		switch line {
		case "":
			continue
		case "/sair":
			return
		case "/limpar":
			history = nil
			fmt.Println("(histórico zerado)")
			continue
		}

		history = append(history, llm.Message{Role: llm.RoleUser, Text: line})

		var reply strings.Builder
		var usage *llm.Usage
		var streamErr error
		for chunk, err := range model.Stream(ctx, llm.Request{System: systemPrompt, Messages: history}) {
			if err != nil {
				streamErr = err
				break
			}
			fmt.Print(chunk.Text)
			reply.WriteString(chunk.Text)
			if chunk.Usage != nil {
				usage = chunk.Usage
			}
		}
		fmt.Println()

		if streamErr != nil {
			// Descarta a mensagem do usuário pra não deixar o histórico
			// terminando em "user" sem resposta.
			history = history[:len(history)-1]
			fmt.Fprintln(os.Stderr, "erro:", streamErr)
			if ctx.Err() != nil {
				return
			}
			continue
		}

		history = append(history, llm.Message{Role: llm.RoleModel, Text: reply.String()})
		if usage != nil {
			fmt.Printf("[tokens: %d entrada, %d saída]\n", usage.InputTokens, usage.OutputTokens)
		}
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv lê KEY=VALUE de um arquivo .env, sem sobrescrever variáveis
// que já existem no ambiente. Arquivo ausente não é erro.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
}
