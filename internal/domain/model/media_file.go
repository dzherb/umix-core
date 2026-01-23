package model

import (
	"time"

	"github.com/google/uuid"
)

type MediaFile struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UserID    uuid.UUID
	MimeType  string
	SizeBytes int64
}

type MediaFileUpload struct {
	UploadID uuid.UUID
	Upload   struct {
		URL       string
		Method    string
		Headers   map[string]string
		ExpiresAt time.Time
	}
}
