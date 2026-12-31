package jwt_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/hcd233/aris-maas/internal/config"
	gatewayjwt "github.com/hcd233/aris-maas/internal/infrastructure/jwt"
)

func TestTokenBrandTransition(t *testing.T) {
	const key = "brand-transition-test-only"
	secret, ttl := config.JwtAccessTokenSecret, config.JwtAccessTokenExpired
	config.JwtAccessTokenSecret, config.JwtAccessTokenExpired = key, time.Hour
	signer := gatewayjwt.NewAccessTokenSigner()
	config.JwtAccessTokenSecret, config.JwtAccessTokenExpired = secret, ttl
	t.Parallel() // 恢复全局配置后再并行验证独立签名器。

	issued, err := signer.EncodeToken(42)
	if err != nil {
		t.Fatal(err)
	}
	_, err = jwt.Parse(issued, func(*jwt.Token) (any, error) { return []byte(key), nil },
		jwt.WithIssuer("aris-maas"), jwt.WithAudience("aris-maas"))
	if err != nil {
		t.Errorf("new token: %v", err)
	}
	for _, tc := range []struct {
		issuer, audience string
		ttl              time.Duration
		valid            bool
	}{
		{issuer: "aris-mass", audience: "aris-mass", ttl: time.Hour, valid: true},
		{issuer: "aris-maas", audience: "aris-maas", ttl: time.Hour, valid: true},
		{issuer: "aris-mass", audience: "aris-maas", ttl: time.Hour},
		{issuer: "aris-maas", audience: "aris-mass", ttl: time.Hour},
		{issuer: "other", audience: "other", ttl: time.Hour},
		{issuer: "aris-mass", audience: "aris-mass", ttl: -time.Hour},
	} {
		claims := gatewayjwt.Claims{UserID: 42, RegisteredClaims: jwt.RegisteredClaims{
			Issuer: tc.issuer, Audience: jwt.ClaimStrings{tc.audience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(tc.ttl)),
		}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
		if err != nil {
			t.Fatal(err)
		}
		id, err := signer.DecodeToken(raw)
		if (err == nil) != tc.valid || (tc.valid && id != 42) {
			t.Errorf("%+v: user %d, error %v", tc, id, err)
		}
	}
}
