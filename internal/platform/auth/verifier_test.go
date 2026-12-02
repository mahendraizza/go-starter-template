package auth

import (
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"uuid"
)

func signToken(t *testing.T, secret paseto.V4AsymmetricSecretKey, mutate func(*paseto.Token)) string {
	t.Helper()
	token := paseto.NewToken()
	now := time.Now()
	token.SetSubject("user-1")
	token.SetIssuer("iss")
	token.SetAudience("aud")
	token.SetIssuedAt(now)
	token.SetNotBefore(now.Add(-time.Minute))
	token.SetExpiration(now.Add(time.Hour))
	token.SetJti(uuid.NewV7().String())
	token.SetString("tid", uuid.NewV7().String())
	if err := token.Set("scopes", []string{"orders:read"}); err != nil {
		t.Fatal(err)
	}
	token.SetFooter([]byte(`{"kid":"k1"}`))
	if mutate != nil {
		mutate(&token)
	}
	return token.V4Sign(secret, nil)
}

func newVerifier(t *testing.T, secret paseto.V4AsymmetricSecretKey) *Verifier {
	t.Helper()
	keyring, err := NewKeyringFromSingle("k1", secret.Public().ExportHex())
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewVerifier(keyring, "iss", "aud")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerify(t *testing.T) {
	secret := paseto.NewV4AsymmetricSecretKey()
	v := newVerifier(t, secret)
	claims, err := v.Verify(signToken(t, secret, nil))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Subject != "user-1" || !claims.HasScope("orders:read") || claims.TenantID == "" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestVerifyRejectsExpired(t *testing.T) {
	secret := paseto.NewV4AsymmetricSecretKey()
	v := newVerifier(t, secret)
	token := signToken(t, secret, func(tok *paseto.Token) {
		past := time.Now().Add(-2 * time.Hour)
		tok.SetIssuedAt(past)
		tok.SetNotBefore(past)
		tok.SetExpiration(time.Now().Add(-time.Hour))
	})
	if _, err := v.Verify(token); err == nil {
		t.Fatal("expected expired token to fail")
	}
}

func TestVerifyRejectsUnknownKid(t *testing.T) {
	secret := paseto.NewV4AsymmetricSecretKey()
	v := newVerifier(t, secret)
	token := signToken(t, secret, func(tok *paseto.Token) {
		tok.SetFooter([]byte(`{"kid":"other"}`))
	})
	if _, err := v.Verify(token); err == nil {
		t.Fatal("expected unknown kid to fail")
	}
}

func TestVerifyRejectsMissingClaims(t *testing.T) {
	secret := paseto.NewV4AsymmetricSecretKey()
	v := newVerifier(t, secret)
	token := paseto.NewToken()
	token.SetIssuer("iss")
	token.SetAudience("aud")
	token.SetExpiration(time.Now().Add(time.Hour))
	token.SetNotBefore(time.Now().Add(-time.Minute))
	token.SetIssuedAt(time.Now())
	token.SetFooter([]byte(`{"kid":"k1"}`))
	signed := token.V4Sign(secret, nil)
	if _, err := v.Verify(signed); err == nil {
		t.Fatal("expected missing claims to fail")
	}
}
