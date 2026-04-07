package telegram

import (
	"context"
	"io"
	"path/filepath"
	"strings"

	tele "gopkg.in/telebot.v3"

	"speech-app/internal/ports"
)

type FileLoader struct {
	Bot *tele.Bot
}

var _ ports.TelegramAudioLoader = (*FileLoader)(nil)

func (f *FileLoader) DownloadTelegramFile(ctx context.Context, telegramFileID string) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	file := &tele.File{FileID: telegramFileID}
	rc, err := f.Bot.File(file)
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, "", err
	}
	mime := mimeFromPath(file.FilePath)
	return data, mime, nil
}

func mimeFromPath(p string) string {
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".wav":
		return "audio/wav"
	default:
		return ""
	}
}
