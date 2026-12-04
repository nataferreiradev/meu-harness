// Package llm define a fronteira entre o harness e o provedor de modelo.
// O resto do harness fala só com estes tipos; cada provedor (hoje só o
// Gemini) traduz para a sua própria API.
package llm

import (
	"context"
	"iter"
)

type Role string

const (
	RoleUser  Role = "user"
	RoleModel Role = "model"
)

// Message é uma entrada do histórico. Uma mensagem pode carregar texto,
// pedidos de ferramenta (vindos do modelo) ou resultados de ferramenta
// (devolvidos pelo harness).
type Message struct {
	Role Role
	Text string

	// Preenchido quando Role == RoleModel e o modelo quer chamar ferramentas.
	ToolCalls []ToolCall

	// Preenchido quando Role == RoleUser e o harness está devolvendo o
	// resultado das ferramentas que o modelo pediu.
	ToolResults []ToolResult
}

// ToolSpec descreve uma ferramenta para o modelo. O modelo nunca vê o
// código, só isto: nome, descrição e o JSON Schema dos argumentos. Por isso
// a descrição é, na prática, parte do prompt.
type ToolSpec struct {
	Name        string
	Description string
	Parameters  map[string]any // JSON Schema
}

// ToolCall é o modelo dizendo "execute esta função com estes argumentos".
// Quem executa é o harness, não o modelo.
type ToolCall struct {
	ID   string
	Name string
	Args map[string]any

	// Signature é um dado opaco que alguns provedores (Gemini 3+) exigem
	// receber de volta junto com o pedido no próximo turno. O harness só
	// guarda e devolve; nunca interpreta.
	Signature []byte
}

// ToolResult é a resposta do harness a um ToolCall.
type ToolResult struct {
	CallID  string
	Name    string
	Output  string
	IsError bool // erro vira informação para o modelo, não crash do harness
}

type Request struct {
	System   string
	Messages []Message
	Tools    []ToolSpec
}

// Chunk é um pedaço da resposta em streaming: texto, um pedido de
// ferramenta, ou (no último chunk) o uso de tokens.
type Chunk struct {
	Text     string
	ToolCall *ToolCall
	Usage    *Usage
}

type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Model é sem estado: o harness é dono do histórico e manda tudo a cada
// chamada. Isso é o que permite injetar resultados de ferramentas,
// compactar contexto, etc.
type Model interface {
	Name() string
	Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error]
}
