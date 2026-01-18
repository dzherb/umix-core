package model

import (
	"time"

	"github.com/google/uuid"
)

type ReleasePage struct {
	ID           uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
	UserID       uuid.UUID
	Slug         string
	Artist       string
	Title        string
	CoverMediaID uuid.UUID
	Links        []string
}
