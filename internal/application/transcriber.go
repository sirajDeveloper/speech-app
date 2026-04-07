package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"speech-app/internal/ports"
	"speech-app/internal/textextract"
)

type Transcriber struct {
	Salute    ports.SaluteREST
	PollEvery time.Duration
	MaxWait   time.Duration
}

func (t *Transcriber) Transcribe(ctx context.Context, accessToken string, audio []byte, contentType string) (string, error) {
	fileID, err := t.Salute.UploadFile(ctx, accessToken, audio, contentType)
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	taskID, err := t.Salute.CreateRecognitionTask(ctx, accessToken, fileID, "ru-RU", contentType)
	if err != nil {
		return "", fmt.Errorf("task: %w", err)
	}
	deadline := time.Now().Add(t.MaxWait)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}
		state, rf, err := t.Salute.GetTask(ctx, accessToken, taskID)
		if err != nil {
			return "", err
		}
		switch strings.ToUpper(strings.TrimSpace(state)) {
		case "DONE", "COMPLETED", "SUCCESS":
			if rf == "" {
				return "", fmt.Errorf("empty response_file_id")
			}
			data, err := t.Salute.DownloadResult(ctx, accessToken, rf)
			if err != nil {
				return "", err
			}
			return textextract.FromSaluteRecognitionJSON(data), nil
		case "ERROR", "FAILED", "CANCELED", "CANCELLED":
			return "", fmt.Errorf("recognition %s", state)
		}
		time.Sleep(t.PollEvery)
	}
	return "", fmt.Errorf("recognition timeout")
}
