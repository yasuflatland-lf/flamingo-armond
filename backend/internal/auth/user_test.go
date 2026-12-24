package auth

import (
	"context"
	"testing"
)

func TestUserFrom_EmptyContext(t *testing.T) {
	if got := UserFrom(context.Background()); got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}

func TestWithUser_Roundtrip(t *testing.T) {
	u := &AuthUser{Sub: "uuid-1"}
	ctx := withUser(context.Background(), u)
	got := UserFrom(ctx)
	if got != u {
		t.Fatalf("expected same pointer, got %+v", got)
	}
}
