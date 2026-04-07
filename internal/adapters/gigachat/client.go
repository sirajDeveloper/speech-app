package gigachat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"speech-app/internal/ports"
)

type Client struct {
	HTTP    *http.Client
	APIBase string
	Model   string
}

var _ ports.LLM = (*Client)(nil)

type chatReq struct {
	Model       string    `json:"model"`
	Messages    []msgPart `json:"messages"`
	Temperature float64   `json:"temperature"`
}

type msgPart struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (c *Client) Chat(ctx context.Context, accessToken, systemPrompt, userMessage string) (string, error) {
	url := strings.TrimRight(c.APIBase, "/") + "/chat/completions"
	body := chatReq{
		Model:       c.model(),
		Temperature: 0.2,
		Messages: []msgPart{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userMessage},
		},
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("gigachat %d: %s", res.StatusCode, truncate(raw, 400))
	}
	var parsed chatResp
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty choices")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func (c *Client) SummarizeMeeting(ctx context.Context, accessToken, transcript string) (string, error) {
	sys := "Ответь строго одним JSON-объектом без пояснений: {\"summary\":\"краткое резюме встречи на русском\"}."
	user := "Транскрипт встречи:\n" + transcript
	text, err := c.Chat(ctx, accessToken, sys, user)
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	var out struct {
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return text, nil
	}
	if out.Summary != "" {
		return out.Summary, nil
	}
	return text, nil
}

func (c *Client) model() string {
	if c.Model != "" {
		return c.Model
	}
	return "GigaChat"
}

func truncate(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
