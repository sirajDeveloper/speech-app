package application

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"speech-app/internal/ports"
)

type Commands struct {
	Users    ports.Users
	Meetings ports.Meetings
	Enqueue  func(Job) bool
}

func (c *Commands) Handle(ctx context.Context, telegramUID, chatID int64, raw string) (reply string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	cmd, args := splitCommandLine(raw)
	switch cmd {
	case "/start":
		return c.cmdStart(ctx, telegramUID)
	case "/list":
		return c.cmdList(ctx, telegramUID)
	case "/get":
		return c.cmdGet(ctx, telegramUID, args)
	case "/find":
		return c.cmdFind(ctx, telegramUID, args)
	case "/chat":
		return c.cmdChat(ctx, chatID, telegramUID, args)
	default:
		return "Команды: /start /list /get <id> /find <слово> /chat [id] <вопрос>", true
	}
}

func (c *Commands) cmdStart(ctx context.Context, telegramUID int64) (string, bool) {
	if _, err := c.Users.Ensure(ctx, telegramUID); err != nil {
		return fmt.Sprintf("ошибка: %v", err), true
	}
	return "Вы зарегистрированы. Отправьте голосовое или аудио для транскрипции и сводки.", true
}

func (c *Commands) cmdList(ctx context.Context, telegramUID int64) (string, bool) {
	userID, err := c.Users.Ensure(ctx, telegramUID)
	if err != nil {
		return fmt.Sprintf("ошибка: %v", err), true
	}
	list, err := c.Meetings.List(ctx, userID)
	if err != nil {
		return fmt.Sprintf("ошибка: %v", err), true
	}
	if len(list) == 0 {
		return "Пока нет сохранённых встреч.", true
	}
	var b strings.Builder
	b.WriteString("Ваши встречи (новые сверху):\n")
	for _, m := range list {
		b.WriteString(fmt.Sprintf("#%d — %s\n", m.ID, m.CreatedAt.Format("2006-01-02 15:04")))
	}
	return strings.TrimRight(b.String(), "\n"), true
}

func (c *Commands) cmdGet(ctx context.Context, telegramUID int64, args string) (string, bool) {
	args = strings.TrimSpace(args)
	if args == "" {
		return "Укажите id: /get 1", true
	}
	id, err := strconv.ParseInt(args, 10, 64)
	if err != nil {
		return "Некорректный id встречи.", true
	}
	userID, err := c.Users.Ensure(ctx, telegramUID)
	if err != nil {
		return fmt.Sprintf("ошибка: %v", err), true
	}
	m, err := c.Meetings.Get(ctx, userID, id)
	if err != nil {
		return fmt.Sprintf("не найдено: %v", err), true
	}
	return fmt.Sprintf("Встреча #%d (%s)\n\nСводка:\n%s\n\nТранскрипт:\n%s",
		m.ID, m.CreatedAt.Format("2006-01-02 15:04"), m.Summary, m.Transcript), true
}

func (c *Commands) cmdFind(ctx context.Context, telegramUID int64, args string) (string, bool) {
	q := strings.TrimSpace(args)
	if q == "" {
		return "Укажите слово: /find дедлайн", true
	}
	userID, err := c.Users.Ensure(ctx, telegramUID)
	if err != nil {
		return fmt.Sprintf("ошибка: %v", err), true
	}
	list, err := c.Meetings.Search(ctx, userID, q)
	if err != nil {
		return fmt.Sprintf("ошибка: %v", err), true
	}
	if len(list) == 0 {
		return "Ничего не найдено.", true
	}
	var b strings.Builder
	b.WriteString("Найдено:\n")
	for _, m := range list {
		preview := m.Transcript
		if len([]rune(preview)) > 120 {
			preview = string([]rune(preview)[:120]) + "…"
		}
		b.WriteString(fmt.Sprintf("#%d — %s\n%s\n\n", m.ID, m.CreatedAt.Format("2006-01-02 15:04"), preview))
	}
	return strings.TrimSpace(b.String()), true
}

func (c *Commands) cmdChat(ctx context.Context, chatID, telegramUID int64, args string) (string, bool) {
	args = strings.TrimSpace(args)
	if args == "" {
		return "Задайте вопрос: /chat 4 о чём договорились? или без id встречи: /chat как оформить итог?", true
	}
	fields := strings.Fields(args)
	var meetingID int64
	var question string
	if len(fields) >= 2 {
		if id, err := strconv.ParseInt(fields[0], 10, 64); err == nil && id > 0 {
			meetingID = id
			question = strings.TrimSpace(strings.Join(fields[1:], " "))
		}
	}
	if meetingID > 0 && question == "" {
		return fmt.Sprintf("Укажите вопрос: /chat %d ваш вопрос", meetingID), true
	}
	if meetingID == 0 {
		question = args
	}
	if strings.TrimSpace(question) == "" {
		return "Пустой вопрос.", true
	}
	if meetingID > 0 {
		userID, err := c.Users.Ensure(ctx, telegramUID)
		if err != nil {
			return fmt.Sprintf("ошибка: %v", err), true
		}
		if _, err := c.Meetings.Get(ctx, userID, meetingID); err != nil {
			return fmt.Sprintf("встреча #%d не найдена или нет доступа.", meetingID), true
		}
	}
	j := Job{
		Kind:        JobKindChat,
		ChatID:      chatID,
		TelegramUID: telegramUID,
		MeetingID:   meetingID,
		Question:    question,
	}
	if c.Enqueue != nil && c.Enqueue(j) {
		return "Запрос отправлен ассистенту, ответ придёт в этом чате.", true
	}
	return "Очередь переполнена, попробуйте позже.", true
}

func splitCommandLine(text string) (cmd string, args string) {
	text = strings.TrimSpace(text)
	idx := strings.IndexByte(text, ' ')
	if idx < 0 {
		return strings.ToLower(trimBotSuffix(text)), ""
	}
	head := strings.TrimSpace(text[:idx])
	tail := strings.TrimSpace(text[idx+1:])
	return strings.ToLower(trimBotSuffix(head)), tail
}

func trimBotSuffix(s string) string {
	if i := strings.IndexByte(s, '@'); i >= 0 {
		return s[:i]
	}
	return s
}
