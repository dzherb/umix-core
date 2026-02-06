package model

import (
	"net/netip"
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
	IP            netip.Addr
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
}
