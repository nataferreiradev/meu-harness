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

type Message struct {
	Role Role
	Text string
}

type Request struct {
	System   string
	Messages []Message
}

// Chunk é um pedaço da resposta em streaming. Usage só vem preenchido no
// último chunk.
type Chunk struct {
	Text  string
	Usage *Usage
}

type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Model é sem estado: o harness é dono do histórico e manda tudo a cada
// chamada. Isso é o que permite, mais adiante, compactar contexto,
// injetar resultados de ferramentas, etc.
type Model interface {
	Name() string
	Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error]
}
