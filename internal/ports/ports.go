package ports

import (
	"context"

	"speech-app/internal/domain"
)

type Users interface {
	Ensure(ctx context.Context, telegramID int64) (internalID int64, err error)
}

type Meetings interface {
	Insert(ctx context.Context, userID int64, transcript, summary string) (meetingID int64, err error)
	List(ctx context.Context, userID int64) ([]domain.Meeting, error)
	Get(ctx context.Context, userID, meetingID int64) (domain.Meeting, error)
	Search(ctx context.Context, userID int64, term string) ([]domain.Meeting, error)
}

type OAuthClient interface {
	FetchAccessToken(ctx context.Context, oauthURL, authorizationBasic, scope string) (token string, ttlSeconds int, err error)
}

type SaluteREST interface {
	UploadFile(ctx context.Context, accessToken string, audio []byte, contentType string) (requestFileID string, err error)
	CreateRecognitionTask(ctx context.Context, accessToken, fileID, language, audioContentType string) (taskID string, err error)
	GetTask(ctx context.Context, accessToken, taskID string) (state string, responseFileID string, err error)
	DownloadResult(ctx context.Context, accessToken, responseFileID string) ([]byte, error)
}

type LLM interface {
	Chat(ctx context.Context, accessToken, systemPrompt, userMessage string) (string, error)
	SummarizeMeeting(ctx context.Context, accessToken, transcript string) (summary string, err error)
}

type TelegramAudioLoader interface {
	DownloadTelegramFile(ctx context.Context, telegramFileID string) ([]byte, string, error)
}
