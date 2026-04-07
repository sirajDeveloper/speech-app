package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"speech-app/internal/domain"
	"speech-app/internal/errs"
	"speech-app/internal/ports"
)

type Processor struct {
	Users       ports.Users
	Meetings    ports.Meetings
	Files       ports.TelegramAudioLoader
	Tokens      *TokenCache
	Transcriber *Transcriber
	LLM         ports.LLM
}

func (p *Processor) Process(ctx context.Context, j Job) Outcome {
	switch j.Kind {
	case JobKindTranscribe:
		return p.transcribe(ctx, j)
	case JobKindChat:
		return p.chat(ctx, j)
	default:
		slog.Error("worker job", "step", "unknown_kind", "kind", j.Kind, "chat_id", j.ChatID, "telegram_user_id", j.TelegramUID)
		return Outcome{ChatID: j.ChatID, Text: "неподдерживаемая задача"}
	}
}

func logWorkerErr(job string, j Job, step string, err error) {
	slog.Error(job, "step", step, "chat_id", j.ChatID, "telegram_user_id", j.TelegramUID, "err", err)
}

func (p *Processor) transcribe(ctx context.Context, j Job) Outcome {
	userID, err := p.Users.Ensure(ctx, j.TelegramUID)
	if err != nil {
		logWorkerErr("transcribe", j, "ensure_user", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("не удалось зарегистрировать пользователя: %v", err)}
	}
	audio, mime, err := p.Files.DownloadTelegramFile(ctx, j.FileID)
	if err != nil {
		logWorkerErr("transcribe", j, "download_telegram_file", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("не удалось скачать файл из Telegram: %v", err)}
	}
	ct := j.Mime
	if strings.TrimSpace(ct) == "" {
		ct = mime
	}
	if strings.TrimSpace(ct) == "" {
		ct = http.DetectContentType(audio)
	}
	if strings.TrimSpace(ct) == "" {
		ct = "application/octet-stream"
	}
	stok, err := p.Tokens.SaluteAccessToken(ctx)
	if err != nil {
		logWorkerErr("transcribe", j, "salutespeech_oauth", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("SaluteSpeech авторизация: %v", err)}
	}
	transcript, err := p.Transcriber.Transcribe(ctx, stok, audio, ct)
	if err != nil {
		logWorkerErr("transcribe", j, "salutespeech_recognize", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("распознавание речи: %v", err)}
	}
	if strings.TrimSpace(transcript) == "" {
		return Outcome{ChatID: j.ChatID, Text: "пустая транскрипция"}
	}
	summary := ""
	transcriptNote := ""
	if p.Tokens.GigaEnabled() {
		gtok, err := p.Tokens.GigaAccessToken(ctx)
		if err != nil {
			if errors.Is(err, errs.OAuthScopeNotGranted) {
				slog.Warn("transcribe", "step", "gigachat_oauth_scope_skip", "chat_id", j.ChatID, "telegram_user_id", j.TelegramUID, "err", err)
				transcriptNote = "\n\nСводка не сделана: у GIGACHAT_AUTH_KEY в Studio нет права на запрошенный GIGACHAT_SCOPE (часто ключ только от SaluteSpeech)."
			} else {
				logWorkerErr("transcribe", j, "gigachat_oauth", err)
				return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("GigaChat авторизация: %v", err)}
			}
		} else {
			summary, err = p.LLM.SummarizeMeeting(ctx, gtok, transcript)
			if err != nil {
				logWorkerErr("transcribe", j, "gigachat_summarize", err)
				return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("сводка GigaChat: %v", err)}
			}
		}
	}
	mid, err := p.Meetings.Insert(ctx, userID, transcript, summary)
	if err != nil {
		logWorkerErr("transcribe", j, "postgres_insert_meeting", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("сохранение в базу: %v", err)}
	}
	var msg string
	if strings.TrimSpace(summary) != "" {
		msg = fmt.Sprintf("Встреча #%d сохранена.\n\nКраткая выжимка:\n%s", mid, summary)
	} else {
		msg = fmt.Sprintf("Встреча #%d сохранена.\n\nТранскрипт:\n%s%s", mid, transcript, transcriptNote)
	}
	return Outcome{ChatID: j.ChatID, Text: msg}
}

func (p *Processor) chat(ctx context.Context, j Job) Outcome {
	userID, err := p.Users.Ensure(ctx, j.TelegramUID)
	if err != nil {
		logWorkerErr("chat", j, "ensure_user", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("пользователь: %v", err)}
	}
	gtok, err := p.Tokens.GigaAccessToken(ctx)
	if err != nil {
		logWorkerErr("chat", j, "gigachat_oauth", err)
		if errors.Is(err, ErrGigaNotConfigured) {
			return Outcome{ChatID: j.ChatID, Text: "GigaChat не настроен: задайте GIGACHAT_AUTH_KEY от проекта с подключённым GigaChat в Studio."}
		}
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("GigaChat авторизация: %v", err)}
	}
	userMsg := j.Question
	if j.MeetingID > 0 {
		m, err := p.Meetings.Get(ctx, userID, j.MeetingID)
		if err != nil {
			return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("встреча #%d недоступна.", j.MeetingID)}
		}
		userMsg = meetingChatUserContent(m, j.Question)
	}
	sys := "Ты помощник по конспектам встреч. Отвечай по-русски, кратко и по делу. Если дан контекст встречи, опирайся только на него."
	ans, err := p.LLM.Chat(ctx, gtok, sys, userMsg)
	if err != nil {
		logWorkerErr("chat", j, "gigachat_chat", err)
		return Outcome{ChatID: j.ChatID, Text: fmt.Sprintf("GigaChat: %v", err)}
	}
	if strings.TrimSpace(ans) == "" {
		return Outcome{ChatID: j.ChatID, Text: "Модель вернула пустой ответ; попробуйте короче или другой вопрос."}
	}
	return Outcome{ChatID: j.ChatID, Text: ans}
}

func meetingChatUserContent(m domain.Meeting, question string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Встреча #%d (%s).\n\n", m.ID, m.CreatedAt.Format("2006-01-02 15:04")))
	if sum := strings.TrimSpace(m.Summary); sum != "" {
		b.WriteString("Сводка:\n")
		b.WriteString(sum)
		b.WriteString("\n\n")
	}
	b.WriteString("Транскрипт:\n")
	b.WriteString(strings.TrimSpace(m.Transcript))
	b.WriteString("\n\nВопрос: ")
	b.WriteString(strings.TrimSpace(question))
	return b.String()
}
