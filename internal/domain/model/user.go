package model

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Session struct {
	ID            uuid.UUID
	CreatedAt     time.Time
	UserID        uuid.UUID
	LastRefreshAt time.Time
	UserAgent     string
	IP            string
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
}
