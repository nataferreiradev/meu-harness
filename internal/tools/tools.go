// Package tools contém as ferramentas que o modelo pode pedir para o
// harness executar.
package tools

import (
	"context"
	"fmt"

	"meu-harness/internal/llm"
)

// Tool é tudo que uma ferramenta precisa ter: a descrição que vai para o
// modelo (Spec) e o código que roda de verdade (Run).
type Tool interface {
	Spec() llm.ToolSpec
	Run(ctx context.Context, args map[string]any) (string, error)
}

// Registry guarda as ferramentas disponíveis, indexadas pelo nome.
type Registry struct {
	tools map[string]Tool
	order []string
}

func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{tools: map[string]Tool{}}
	for _, t := range tools {
		name := t.Spec().Name
		r.tools[name] = t
		r.order = append(r.order, name)
	}
	return r
}

// Specs é o que vai na requisição para o modelo saber o que pode chamar.
func (r *Registry) Specs() []llm.ToolSpec {
	specs := make([]llm.ToolSpec, 0, len(r.order))
	for _, name := range r.order {
		specs = append(specs, r.tools[name].Spec())
	}
	return specs
}

// Run executa um pedido do modelo. Nunca devolve erro Go: qualquer falha
// (ferramenta inexistente, argumento inválido, API fora do ar) vira um
// ToolResult com IsError, para o modelo ler e decidir o que fazer
// (tentar de novo, pedir outra coisa ao usuário, etc.).
func (r *Registry) Run(ctx context.Context, call llm.ToolCall) llm.ToolResult {
	res := llm.ToolResult{CallID: call.ID, Name: call.Name}

	t, ok := r.tools[call.Name]
	if !ok {
		res.Output = fmt.Sprintf("ferramenta %q não existe", call.Name)
		res.IsError = true
		return res
	}

	out, err := t.Run(ctx, call.Args)
	if err != nil {
		res.Output = err.Error()
		res.IsError = true
		return res
	}
	res.Output = out
	return res
}
