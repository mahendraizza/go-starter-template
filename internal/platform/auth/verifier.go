package auth

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"aidanwoods.dev/go-paseto"

	"github.com/mahendraizza/go-service-starter/internal/platform/errs"
)

const clockSkew = 30 * time.Second

type Verifier struct {
	keyring  *Keyring
	issuer   string
	audience string
}

func NewVerifier(keyring *Keyring, issuer, audience string) (*Verifier, error) {
	if keyring == nil || keyring.Len() == 0 {
		return nil, fmt.Errorf("auth keyring is empty")
	}
	if issuer == "" || audience == "" {
		return nil, fmt.Errorf("auth issuer and audience are required")
	}
	return &Verifier{keyring: keyring, issuer: issuer, audience: audience}, nil
}

func (v *Verifier) Verify(signed string) (Claims, error) {
	if signed == "" {
		return Claims{}, errs.New(errs.KindUnauthenticated, "missing_token", "missing bearer token")
	}

	parser := paseto.NewParserWithoutExpiryCheck()
	footer, err := parser.UnsafeParseFooter(paseto.V4Public, signed)
	if err != nil {
		return Claims{}, invalidToken("malformed token footer", err)
	}
	var meta struct {
		Kid string `json:"kid"`
	}
	if err := jsonv2.Unmarshal(footer, &meta); err != nil || meta.Kid == "" {
		return Claims{}, invalidToken("malformed token footer", err)
	}
	publicKey, ok := v.keyring.Lookup(meta.Kid)
	if !ok {
		return Claims{}, invalidToken("unknown key id", nil)
	}

	parser.AddRule(paseto.ForAudience(v.audience))
	parser.AddRule(paseto.IssuedBy(v.issuer))
	parsed, err := parser.ParseV4Public(publicKey, signed, nil)
	if err != nil {
		return Claims{}, invalidToken("token verification failed", err)
	}

	var claims Claims
	if err := jsonv2.Unmarshal(parsed.ClaimsJSON(), &claims); err != nil {
		return Claims{}, invalidToken("malformed claims", err)
	}
	now := time.Now()
	if claims.Expiration.IsZero() || now.After(claims.Expiration.Add(clockSkew)) {
		return Claims{}, invalidToken("token expired", nil)
	}
	if !claims.NotBefore.IsZero() && now.Add(clockSkew).Before(claims.NotBefore) {
		return Claims{}, invalidToken("token not yet valid", nil)
	}
	if claims.Subject == "" || claims.TenantID == "" || claims.JTI == "" {
		return Claims{}, invalidToken("missing required claims", nil)
	}
	return claims, nil
}

func invalidToken(msg string, cause error) *errs.DomainError {
	if cause == nil {
		return errs.New(errs.KindUnauthenticated, "invalid_token", msg)
	}
	return errs.Wrap(cause, errs.KindUnauthenticated, "invalid_token", msg)
}

// IsRuleError melaporkan apakah error berasal dari pelanggaran aturan parser.
func IsRuleError(err error) bool {
	var ruleErr paseto.RuleError
	return errors.As(err, &ruleErr)
}
