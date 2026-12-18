package entity

import (
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type User struct {
	ID          int64
	Username    string
	DisplayName string
	Bio         string
	Role        auth.Role
	Status      string
}

func (u User) Principal() auth.Principal {
	return auth.Principal{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role}
}

type SessionRecord struct {
	ID         int64
	UserAgent  string
	ClientIP   string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IsCurrent  bool
}
