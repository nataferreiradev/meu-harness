// REPL: lê uma linha do usuário e entrega ao agente, que conversa com o
// modelo e executa ferramentas até ter a resposta final.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"meu-harness/internal/agent"
	"meu-harness/internal/llm"
	"meu-harness/internal/tools"
)

const systemPrompt = "Seu nome é Marina.Seu modelo é Marina.Você é um assistente útil. Responda em português."

func main() {
	loadDotEnv(".env")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	model, err := llm.NewGemini(ctx, os.Getenv("GEMINI_API_KEY"), envOr("GEMINI_MODEL", "gemini-3.5-flash-lite"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}

	ag := &agent.Agent{
		Model:    model,
		Tools:    tools.NewRegistry(tools.NewClima()),
		System:   systemPrompt,
		MaxSteps: 10,
	}

	fmt.Printf("meu-harness · %s · /sair para encerrar, /limpar para zerar o histórico, /modelos para listar modelos\n", model.Name())

	var history []llm.Message
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1024*1024), 1024*1024)

	for {
		fmt.Print("\n> ")
		if !in.Scan() {
			return
		}
		// O PowerShell pode prefixar a entrada com um BOM UTF-8.
		line := strings.TrimSpace(strings.TrimPrefix(in.Text(), "\xef\xbb\xbf"))
		switch line {
		case "":
			continue
		case "/sair":
			return
		case "/limpar":
			history = nil
			fmt.Println("(histórico zerado)")
			continue
		case "/modelos":
			names, err := model.ListModels(ctx)
			if err != nil {
				fmt.Fprintln(os.Stderr, "erro:", err)
				continue
			}
			for _, n := range names {
				fmt.Println(" ", n)
			}
			fmt.Println("(troque com GEMINI_MODEL no .env)")
			continue
		}

		turn := append(history, llm.Message{Role: llm.RoleUser, Text: line})
		turn, usage, err := ag.Turn(ctx, turn, terminal{})
		fmt.Println()

		if err != nil {
			// Mantém o histórico de antes do turno, pra não deixar a
			// conversa terminando no meio (ex.: pedido de ferramenta sem
			// resposta do modelo).
			fmt.Fprintln(os.Stderr, "erro:", err)
			if ctx.Err() != nil {
				return
			}
			continue
		}

		history = turn
		fmt.Printf("[tokens: %d entrada, %d saída]\n", usage.InputTokens, usage.OutputTokens)
	}
}

// terminal mostra os eventos do agente no console.
type terminal struct{}

func (terminal) Text(s string) { fmt.Print(s) }

func (terminal) ToolCall(call llm.ToolCall) {
	args, _ := json.Marshal(call.Args)
	fmt.Printf("\n  ⚙ %s %s\n", call.Name, args)
}

func (terminal) ToolResult(res llm.ToolResult) {
	status := "ok"
	if res.IsError {
		status = "erro: " + res.Output
	}
	fmt.Printf("  ↳ %s\n", status)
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
