// Package agent implementa o loop agêntico: o coração do harness.
//
//	usuário pergunta
//	   └─> modelo responde ──┬─> só texto?          → fim do turno
//	                         └─> pediu ferramentas? → harness executa,
//	                             devolve os resultados e chama o modelo
//	                             de novo (volta ao topo)
//
// O modelo nunca executa nada sozinho: ele só *pede*. Quem decide se e
// como executar é o harness — é aqui que entram permissões, limites, logs.
package agent

import (
	"context"
	"fmt"
	"strings"

	"meu-harness/internal/llm"
	"meu-harness/internal/tools"
)

// Events recebe o que acontece durante o turno, para quem estiver
// mostrando ao usuário (hoje o terminal; amanhã uma UI, um log...).
type Events interface {
	Text(s string)
	ToolCall(call llm.ToolCall)
	ToolResult(res llm.ToolResult)
}

type Agent struct {
	Model  llm.Model
	Tools  *tools.Registry
	System string

	// MaxSteps limita quantas vezes o modelo é chamado num mesmo turno.
	// Sem isso, um modelo que entra em loop pedindo ferramentas gastaria
	// tokens para sempre.
	MaxSteps int
}

// Turn roda um turno completo a partir do histórico (que já deve terminar
// com a mensagem do usuário) e devolve o histórico atualizado e o total de
// tokens gastos em todos os passos.
func (a *Agent) Turn(ctx context.Context, history []llm.Message, ev Events) ([]llm.Message, llm.Usage, error) {
	var total llm.Usage

	for step := 0; step < a.MaxSteps; step++ {
		// 1. Chama o modelo com o histórico inteiro + ferramentas disponíveis.
		req := llm.Request{System: a.System, Messages: history, Tools: a.Tools.Specs()}
		reply := llm.Message{Role: llm.RoleModel}
		var text strings.Builder

		for chunk, err := range a.Model.Stream(ctx, req) {
			if err != nil {
				return history, total, err
			}
			if chunk.Text != "" {
				ev.Text(chunk.Text)
				text.WriteString(chunk.Text)
			}
			if chunk.ToolCall != nil {
				reply.ToolCalls = append(reply.ToolCalls, *chunk.ToolCall)
			}
			if chunk.Usage != nil {
				total.InputTokens += chunk.Usage.InputTokens
				total.OutputTokens += chunk.Usage.OutputTokens
			}
		}
		reply.Text = text.String()
		history = append(history, reply)

		// 2. Sem pedido de ferramenta = o modelo terminou.
		if len(reply.ToolCalls) == 0 {
			return history, total, nil
		}

		// 3. Executa cada ferramenta pedida e devolve tudo numa mensagem só.
		results := llm.Message{Role: llm.RoleUser}
		for _, call := range reply.ToolCalls {
			ev.ToolCall(call)
			res := a.Tools.Run(ctx, call)
			ev.ToolResult(res)
			results.ToolResults = append(results.ToolResults, res)
		}
		history = append(history, results)
		// ...e volta ao passo 1 para o modelo ler os resultados.
	}

	return history, total, fmt.Errorf("limite de %d passos atingido neste turno", a.MaxSteps)
}
