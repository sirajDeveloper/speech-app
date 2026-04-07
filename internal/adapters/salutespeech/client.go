package salutespeech

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"speech-app/internal/ports"
)

type Client struct {
	HTTP     *http.Client
	RESTBase string
}

var _ ports.SaluteREST = (*Client)(nil)

func (c *Client) UploadFile(ctx context.Context, accessToken string, audio []byte, contentType string) (string, error) {
	base := strings.TrimRight(c.RESTBase, "/")
	url := base + "/data:upload"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(audio))
	if err != nil {
		return "", err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("upload %d: %s", res.StatusCode, truncate(body, 300))
	}
	id := extractRequestFileID(body)
	if id == "" {
		return "", fmt.Errorf("no request_file_id in response")
	}
	return id, nil
}

func (c *Client) CreateRecognitionTask(ctx context.Context, accessToken, fileID, language, audioContentType string) (string, error) {
	base := strings.TrimRight(c.RESTBase, "/")
	reqURL := base + "/speech:async_recognize"
	if language == "" {
		language = "ru-RU"
	}
	enc, rate := audioEncodingFromContentType(audioContentType)
	payload := map[string]any{
		"request_file_id": fileID,
		"options": map[string]any{
			"model":                  "general",
			"audio_encoding":         enc,
			"sample_rate":            rate,
			"language":               language,
			"enable_profanity_filter":  false,
			"hypotheses_count":       1,
			"no_speech_timeout":      "7s",
			"max_speech_timeout":     "20s",
			"channels_count":         1,
			"hints": map[string]any{
				"words":           []string{},
				"enable_letters":  false,
				"eou_timeout":     "1s",
			},
			"speaker_separation_options": map[string]any{
				"enable":                   false,
				"enable_only_main_speaker": false,
				"count":                    1,
			},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(b))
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
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("async %d: %s", res.StatusCode, truncate(body, 300))
	}
	taskID := extractTaskID(body)
	if taskID == "" {
		return "", fmt.Errorf("no task id in response")
	}
	return taskID, nil
}

func (c *Client) GetTask(ctx context.Context, accessToken, taskID string) (string, string, error) {
	base := strings.TrimRight(c.RESTBase, "/")
	u, err := url.Parse(base + "/task:get")
	if err != nil {
		return "", "", err
	}
	q := u.Query()
	q.Set("id", taskID)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", "", fmt.Errorf("task %d: %s", res.StatusCode, truncate(body, 300))
	}
	st, rf := extractTaskState(body)
	return st, rf, nil
}

func (c *Client) DownloadResult(ctx context.Context, accessToken, responseFileID string) ([]byte, error) {
	base := strings.TrimRight(c.RESTBase, "/")
	u, err := url.Parse(base + "/data:download")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("response_file_id", responseFileID)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream, application/json, */*")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("download %d: %s", res.StatusCode, truncate(body, 300))
	}
	return body, nil
}

func extractRequestFileID(b []byte) string {
	var root map[string]json.RawMessage
	if json.Unmarshal(b, &root) != nil {
		return ""
	}
	if raw, ok := root["request_file_id"]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	if raw, ok := root["result"]; ok {
		var inner map[string]json.RawMessage
		if json.Unmarshal(raw, &inner) == nil {
			if raw2, ok := inner["request_file_id"]; ok {
				var s string
				if json.Unmarshal(raw2, &s) == nil {
					return s
				}
			}
			if raw2, ok := inner["id"]; ok {
				var s string
				if json.Unmarshal(raw2, &s) == nil {
					return s
				}
			}
		}
	}
	return ""
}

func extractTaskID(b []byte) string {
	var root map[string]json.RawMessage
	if json.Unmarshal(b, &root) != nil {
		return ""
	}
	if raw, ok := root["id"]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	if raw, ok := root["result"]; ok {
		var inner map[string]json.RawMessage
		if json.Unmarshal(raw, &inner) == nil {
			if raw2, ok := inner["id"]; ok {
				var s string
				if json.Unmarshal(raw2, &s) == nil {
					return s
				}
			}
		}
	}
	return ""
}

func extractTaskState(b []byte) (state string, responseFile string) {
	var root map[string]json.RawMessage
	if json.Unmarshal(b, &root) != nil {
		return "", ""
	}
	var scan func(map[string]json.RawMessage)
	scan = func(m map[string]json.RawMessage) {
		for k, raw := range m {
			kl := strings.ToLower(k)
			if kl == "status" || kl == "state" {
				var s string
				if json.Unmarshal(raw, &s) == nil && s != "" && state == "" {
					state = s
				}
			}
			if strings.Contains(kl, "response") && strings.Contains(kl, "file") {
				var s string
				if json.Unmarshal(raw, &s) == nil && s != "" {
					responseFile = s
				}
			}
			var nested map[string]json.RawMessage
			if json.Unmarshal(raw, &nested) == nil {
				scan(nested)
			}
		}
	}
	scan(root)
	if raw, ok := root["result"]; ok {
		var inner map[string]json.RawMessage
		if json.Unmarshal(raw, &inner) == nil {
			scan(inner)
		}
	}
	return state, responseFile
}

func truncate(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func audioEncodingFromContentType(contentType string) (encoding string, sampleRate int) {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	switch {
	case strings.Contains(ct, "ogg"), strings.Contains(ct, "opus"):
		return "OPUS", 48000
	case strings.Contains(ct, "mpeg"), strings.Contains(ct, "mp3"):
		return "MP3", 48000
	case strings.Contains(ct, "wav"):
		return "WAV", 16000
	case strings.Contains(ct, "webm"):
		return "OPUS", 48000
	default:
		return "OPUS", 48000
	}
}
