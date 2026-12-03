package llm

import (
	"context"
	"errors"
	"iter"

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

func (g *Gemini) Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		contents := make([]*genai.Content, 0, len(req.Messages))
		for _, m := range req.Messages {
			contents = append(contents, genai.NewContentFromText(m.Text, genai.Role(m.Role)))
		}

		var cfg *genai.GenerateContentConfig
		if req.System != "" {
			cfg = &genai.GenerateContentConfig{
				SystemInstruction: genai.NewContentFromText(req.System, genai.RoleUser),
			}
		}

		var usage *genai.GenerateContentResponseUsageMetadata
		for resp, err := range g.client.Models.GenerateContentStream(ctx, g.model, contents, cfg) {
			if err != nil {
				yield(Chunk{}, err)
				return
			}
			if resp.UsageMetadata != nil {
				usage = resp.UsageMetadata
			}
			if t := resp.Text(); t != "" {
				if !yield(Chunk{Text: t}, nil) {
					return
				}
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
