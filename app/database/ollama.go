package database

import (
	"context"
	"net/http"
	"net/url"

	"github.com/ollama/ollama/api"
)

type OllamaClient struct {
	client *api.Client
}

func NewOllamaClient(rawURL string) *OllamaClient {
	u, _ := url.Parse(rawURL)
	return &OllamaClient{client: api.NewClient(u, http.DefaultClient)}
}

func (o *OllamaClient) Chat(ctx context.Context, messages []api.Message, tools []api.Tool) (string, []api.ToolCall, error) {
	req := &api.ChatRequest{
		Model:    "qwen2.5", // or "qwen"
		Messages: messages,
		Tools:    tools, // Pass the tools to the LLM
	}

	var finalResponse string
	var toolCalls []api.ToolCall

	err := o.client.Chat(ctx, req, func(resp api.ChatResponse) error {
		finalResponse += resp.Message.Content
		if len(resp.Message.ToolCalls) > 0 {
			toolCalls = append(toolCalls, resp.Message.ToolCalls...)
		}
		return nil
	})

	return finalResponse, toolCalls, err
}
