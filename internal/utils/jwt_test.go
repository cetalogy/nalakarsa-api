package utils

import (
	"github.com/google/uuid"
	"testing"
)

func TestConsecutiveRefreshTokensAreDistinct(t *testing.T) {
	user, key := uuid.New(), uuid.NewString()
	first, err := GenerateRefreshToken(user, key, 60)
	if err != nil {
		t.Fatal(err)
	}
	next, err := GenerateRefreshToken(user, key, 60)
	if err != nil {
		t.Fatal(err)
	}
	if first.Token == next.Token {
		t.Fatal("refresh token reused across sessions")
	}
}
