package domain

import "testing"

func TestUser_HasDisplayName(t *testing.T) {
	blank, name := DisplayName(" \t\u2003"), DisplayName("Alice")
	for _, tc := range []struct {
		name string
		user *User
		want bool
	}{
		{"missing user", nil, false},
		{"missing name", &User{}, false},
		{"blank", &User{DisplayName: &blank}, false},
		{"named", &User{DisplayName: &name}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.user.HasDisplayName(); got != tc.want {
				t.Fatalf("HasDisplayName() = %v, want %v", got, tc.want)
			}
		})
	}
}
