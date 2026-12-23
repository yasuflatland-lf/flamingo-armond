package domain

import "strings"

type User struct {
	ID          UserID
	DisplayName *DisplayName
	Bio         Bio
	AvatarURL   *string
	Version     int64
}

func (u *User) HasDisplayName() bool {
	return u != nil && u.DisplayName != nil && strings.TrimSpace(string(*u.DisplayName)) != ""
}
