package llm

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"time"

	"google.golang.org/genai"
)

type Gemini struct {
	client *genai.Client
	model  string
}

func NewGemini(ctx context.Context, apiKey, model string) (*Gemini, error) {
	if apiKey == "" {
		return nil, errors.New("GEMINI_API_KEY não definida")
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, err
	}
	return &Gemini{client: client, model: model}, nil
}

func (g *Gemini) Name() string { return "gemini/" + g.model }

var retryDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}

// isTransient diz se vale tentar de novo: 429 (rate limit) e 5xx
// (sobrecarga do servidor). 4xx restantes são erro nosso.
func isTransient(err error) bool {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == 429 || apiErr.Code >= 500
	}
	return false
}

// ListModels devolve os modelos que aceitam generateContent com esta chave.
func (g *Gemini) ListModels(ctx context.Context) ([]string, error) {
	var names []string
	for m, err := range g.client.Models.All(ctx) {
		if err != nil {
			return nil, err
		}
		if slices.Contains(m.SupportedActions, "generateContent") {
			names = append(names, strings.TrimPrefix(m.Name, "models/"))
		}
	}
	return names, nil
}

// toGeminiContents traduz o nosso histórico para o formato do Gemini.
// No Gemini cada mensagem é um Content com uma lista de Parts; texto,
// pedido de função e resposta de função são tipos diferentes de Part.
func toGeminiContents(msgs []Message) []*genai.Content {
	contents := make([]*genai.Content, 0, len(msgs))
	for _, m := range msgs {
		var parts []*genai.Part
		if m.Text != "" {
			parts = append(parts, genai.NewPartFromText(m.Text))
		}
		for _, call := range m.ToolCalls {
			parts = append(parts, &genai.Part{
				FunctionCall:     &genai.FunctionCall{ID: call.ID, Name: call.Name, Args: call.Args},
				ThoughtSignature: call.Signature,
			})
		}
		for _, res := range m.ToolResults {
			// Convenção do Gemini: chave "output" para sucesso, "error" para falha.
			key := "output"
			if res.IsError {
				key = "error"
			}
			parts = append(parts, &genai.Part{
				FunctionResponse: &genai.FunctionResponse{
					ID:       res.CallID,
					Name:     res.Name,
					Response: map[string]any{key: res.Output},
				},
			})
		}
		if len(parts) > 0 {
			contents = append(contents, genai.NewContentFromParts(parts, genai.Role(m.Role)))
		}
	}
	return contents
}

func toGeminiTools(specs []ToolSpec) []*genai.Tool {
	if len(specs) == 0 {
		return nil
	}
	decls := make([]*genai.FunctionDeclaration, 0, len(specs))
	for _, s := range specs {
		decls = append(decls, &genai.FunctionDeclaration{
			Name:                 s.Name,
			Description:          s.Description,
			ParametersJsonSchema: s.Parameters,
		})
	}
	return []*genai.Tool{{FunctionDeclarations: decls}}
}

func (g *Gemini) Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		contents := toGeminiContents(req.Messages)

		cfg := &genai.GenerateContentConfig{Tools: toGeminiTools(req.Tools)}
		if req.System != "" {
			cfg.SystemInstruction = genai.NewContentFromText(req.System, genai.RoleUser)
		}

		var usage *genai.GenerateContentResponseUsageMetadata
		for attempt := 0; ; attempt++ {
			sent := false
			var streamErr error
			for resp, err := range g.client.Models.GenerateContentStream(ctx, g.model, contents, cfg) {
				if err != nil {
					streamErr = err
					break
				}
				if resp.UsageMetadata != nil {
					usage = resp.UsageMetadata
				}
				if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
					continue
				}
				// Percorremos as Parts (em vez de resp.Text()) para pegar
				// também os pedidos de função e suas assinaturas.
				for _, p := range resp.Candidates[0].Content.Parts {
					var chunk Chunk
					switch {
					case p.FunctionCall != nil:
						chunk.ToolCall = &ToolCall{
							ID:        p.FunctionCall.ID,
							Name:      p.FunctionCall.Name,
							Args:      p.FunctionCall.Args,
							Signature: p.ThoughtSignature,
						}
					case p.Text != "" && !p.Thought:
						chunk.Text = p.Text
					default:
						continue
					}
					sent = true
					if !yield(chunk, nil) {
						return
					}
				}
			}
			if streamErr == nil {
				break
			}
			// Só dá pra repetir se nada foi enviado ainda; senão o texto
			// sairia duplicado.
			if sent || attempt >= len(retryDelays) || !isTransient(streamErr) {
				yield(Chunk{}, streamErr)
				return
			}
			select {
			case <-time.After(retryDelays[attempt]):
			case <-ctx.Done():
				yield(Chunk{}, ctx.Err())
				return
			}
		}

		if usage != nil {
			yield(Chunk{Usage: &Usage{
				InputTokens:  int(usage.PromptTokenCount),
				OutputTokens: int(usage.CandidatesTokenCount),
			}}, nil)
		}
	}
}
