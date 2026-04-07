package telegram

const telegramMaxMessageRunes = 4096

func SplitMessage(text string) []string {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var out []string
	for len(runes) > 0 {
		if len(runes) <= telegramMaxMessageRunes {
			out = append(out, string(runes))
			break
		}
		out = append(out, string(runes[:telegramMaxMessageRunes]))
		runes = runes[telegramMaxMessageRunes:]
	}
	return out
}
