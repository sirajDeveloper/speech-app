package telegram

import (
	"context"
	"strings"

	tele "gopkg.in/telebot.v3"

	"speech-app/internal/application"
)

type Handler struct {
	Commands *application.Commands
	Jobs     chan<- application.Job
}

func (h *Handler) OnText(c tele.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}
	sender := c.Sender()
	if sender == nil {
		return nil
	}
	ctx := context.Background()
	reply, handled := h.Commands.Handle(ctx, sender.ID, c.Chat().ID, msg.Text)
	if !handled {
		return nil
	}
	if isStartCommand(msg.Text) {
		_, err := c.Bot().Send(c.Chat(), reply, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
		return err
	}
	return sendChunks(c, reply)
}

func isStartCommand(raw string) bool {
	s := strings.TrimSpace(raw)
	if i := strings.IndexByte(s, ' '); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	return strings.EqualFold(s, "/start")
}

func (h *Handler) OnVoice(c tele.Context) error {
	msg := c.Message()
	if msg == nil || msg.Voice == nil {
		return nil
	}
	sender := c.Sender()
	if sender == nil {
		return nil
	}
	_ = c.Send("Обрабатываю голосовое сообщение…")
	j := application.Job{
		Kind:        application.JobKindTranscribe,
		ChatID:      c.Chat().ID,
		TelegramUID: sender.ID,
		FileID:      msg.Voice.FileID,
		Mime:        msg.Voice.MIME,
	}
	select {
	case h.Jobs <- j:
	default:
		return c.Send("Очередь переполнена, попробуйте позже.")
	}
	return nil
}

func (h *Handler) OnAudio(c tele.Context) error {
	msg := c.Message()
	if msg == nil || msg.Audio == nil {
		return nil
	}
	sender := c.Sender()
	if sender == nil {
		return nil
	}
	_ = c.Send("Обрабатываю аудио…")
	j := application.Job{
		Kind:        application.JobKindTranscribe,
		ChatID:      c.Chat().ID,
		TelegramUID: sender.ID,
		FileID:      msg.Audio.FileID,
		Mime:        msg.Audio.MIME,
	}
	select {
	case h.Jobs <- j:
	default:
		return c.Send("Очередь переполнена, попробуйте позже.")
	}
	return nil
}

func sendChunks(c tele.Context, text string) error {
	parts := SplitMessage(text)
	for _, p := range parts {
		if _, err := c.Bot().Send(c.Chat(), p); err != nil {
			return err
		}
	}
	return nil
}
