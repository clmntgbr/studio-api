package centrifugo

import (
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestGenerateConnectionToken_ChannelsClaim(t *testing.T) {
	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	mediaID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	secret := "test-secret"

	token, err := generateConnectionToken(secret, userID, []string{
		UserChannel(userID),
		MediaChannel(mediaID),
	})
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	parsed, err := jwt.Parse(token, func(t *jwt.Token) (any, error) {
		return []byte(secret), nil
	})
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatal("expected map claims")
	}
	raw, ok := claims["channels"]
	if !ok {
		t.Fatal("missing channels claim")
	}
	list, ok := raw.([]any)
	if !ok || len(list) != 2 {
		t.Fatalf("channels claim: got %#v", raw)
	}
	wantUser := UserChannel(userID)
	wantMedia := MediaChannel(mediaID)
	if list[0] != wantUser || list[1] != wantMedia {
		t.Fatalf("channels: got %v and %v want %s and %s", list[0], list[1], wantUser, wantMedia)
	}
}
