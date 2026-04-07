package domain

import "time"

type Meeting struct {
	ID         int64
	Transcript string
	Summary    string
	CreatedAt  time.Time
}
