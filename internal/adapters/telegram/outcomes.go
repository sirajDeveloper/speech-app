package telegram

import (
	tele "gopkg.in/telebot.v3"

	"speech-app/internal/application"
)

func RunOutcomeSender(bot *tele.Bot, outcomes <-chan application.Outcome) {
	for o := range outcomes {
		chat := &tele.Chat{ID: o.ChatID}
		for _, part := range SplitMessage(o.Text) {
			_, _ = bot.Send(chat, part)
		}
	}
}
