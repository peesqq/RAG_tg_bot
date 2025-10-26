package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const baseURL = "https://openrouter.ai/api/v1"

type Client struct {
	Key     string
	HTTPRef string
	XTitle  string
	HTTP    *http.Client
}

func New(key, ref, title string) *Client {
	return &Client{
		Key:     key,
		HTTPRef: ref,
		XTitle:  title,
		HTTP:    &http.Client{Timeout: 300 * time.Second},
	}
}

// ---------- Embeddings (локально через Ollama) ----------

func (c *Client) WarmupOllama(ctx context.Context, model string) {
	reqBody := map[string]any{
		"model":    model,
		"input":    []string{"warmup"},
		"truncate": true,
	}
	b, _ := json.Marshal(reqBody)

	req, _ := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:11434/api/embed", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")

	// намеренно игнорируем ошибку и ответ
	c.HTTP.Do(req)
}

func (c *Client) Embeddings(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	url := "http://127.0.0.1:11434/api/embed"

	reqBody := map[string]any{
		"model":    model,
		"input":    inputs,
		"truncate": true,
	}
	b, _ := json.Marshal(reqBody)

	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama embed %d: %s", resp.StatusCode, string(body))
	}

	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Embeddings, nil
}

// ---------- Chat (через OpenRouter) ----------

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature float32       `json:"temperature,omitempty"`
}

type ChatResponse struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
}

func (c *Client) Chat(ctx context.Context, model string, messages []ChatMessage, temperature float32) (string, error) {
	body, _ := json.Marshal(ChatRequest{
		Model:       model,
		Messages:    messages,
		Temperature: temperature,
	})

	req, _ := http.NewRequestWithContext(ctx, "POST", baseURL+"/chat/completions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Key)
	if c.HTTPRef != "" {
		req.Header.Set("HTTP-Referer", c.HTTPRef)
	}
	if c.XTitle != "" {
		req.Header.Set("X-Title", c.XTitle)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("chat status %d: %s", resp.StatusCode, string(body))
	}

	var cr ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return "", err
	}
	if len(cr.Choices) == 0 {
		return "", errors.New("no choices")
	}
	return cr.Choices[0].Message.Content, nil
}
