package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatModel interface {
	reply(context.Context, []message) (string, error)
}

type ollamaClient struct {
	endpoint  string
	modelName string
	client    *http.Client
}

type ollamaRequest struct {
	Model    string         `json:"model"`
	Messages []message      `json:"messages"`
	Stream   bool           `json:"stream"`
	Options  map[string]int `json:"options"`
}

type ollamaResponse struct {
	Message message `json:"message"`
	Done    bool    `json:"done"`
	Error   string  `json:"error"`
}

func newOllama(rawURL, model string, timeout time.Duration) (*ollamaClient, error) {
	base, err := url.Parse(rawURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" {
		return nil, errors.New("OLLAMA_URL must be an HTTP(S) URL")
	}
	return &ollamaClient{
		endpoint:  base.JoinPath("api", "chat").String(),
		modelName: model,
		client:    &http.Client{Timeout: timeout},
	}, nil
}

func (o *ollamaClient) reply(ctx context.Context, messages []message) (string, error) {
	input := ollamaRequest{
		Model:    o.modelName,
		Messages: messages,
		Stream:   false,
		Options: map[string]int{
			"num_ctx":     4096,
			"num_predict": 256,
		},
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Ollama returned HTTP %d", resp.StatusCode)
	}
	const maxResponse = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxResponse {
		return "", errors.New("Ollama response exceeds 1 MiB")
	}
	var result ollamaResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("decode Ollama response: %w", err)
	}
	reply := strings.TrimSpace(result.Message.Content)
	if result.Error != "" || !result.Done || result.Message.Role != "assistant" || reply == "" {
		return "", errors.New("Ollama did not return a complete assistant message")
	}
	return reply, nil
}
