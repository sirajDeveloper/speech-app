package application

type JobKind int

const (
	JobKindTranscribe JobKind = iota + 1
	JobKindChat
)

type Job struct {
	Kind        JobKind
	ChatID      int64
	TelegramUID int64
	FileID      string
	Mime        string
	MeetingID   int64
	Question    string
}

type Outcome struct {
	ChatID int64
	Text   string
}
