package auth

import (
	"context"
	"time"

	"uuid"
)

// Claims adalah klaim yang wajib ada pada token.
type Claims struct {
	Subject    string    `json:"sub"`
	TenantID   string    `json:"tid"`
	Scopes     []string  `json:"scopes"`
	Issuer     string    `json:"iss"`
	Audience   string    `json:"aud"`
	Expiration time.Time `json:"exp"`
	NotBefore  time.Time `json:"nbf"`
	IssuedAt   time.Time `json:"iat"`
	JTI        string    `json:"jti"`
}

func (c Claims) HasScope(scope string) bool {
	for _, s := range c.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

func (c Claims) TenantUUID() (uuid.UUID, error) {
	return uuid.Parse(c.TenantID)
}

type ctxKey struct{}

func WithClaims(ctx context.Context, claims Claims) context.Context {
	return context.WithValue(ctx, ctxKey{}, claims)
}

func FromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(ctxKey{}).(Claims)
	return claims, ok
}

func TenantID(ctx context.Context) (uuid.UUID, bool) {
	claims, ok := FromContext(ctx)
	if !ok {
		return uuid.UUID{}, false
	}
	id, err := claims.TenantUUID()
	if err != nil {
		return uuid.UUID{}, false
	}
	return id, true
}
