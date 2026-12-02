package auth

import (
	"fmt"
	"strings"

	"aidanwoods.dev/go-paseto"
)

// Keyring menyimpan public key terindeks kid.
type Keyring struct {
	keys map[string]paseto.V4AsymmetricPublicKey
}

// ParseKeyring menerima format "kid:hex,kid2:hex2".
func ParseKeyring(raw string) (*Keyring, error) {
	kr := &Keyring{keys: make(map[string]paseto.V4AsymmetricPublicKey)}
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		kid, hexKey, ok := strings.Cut(entry, ":")
		if !ok || strings.TrimSpace(kid) == "" || strings.TrimSpace(hexKey) == "" {
			return nil, fmt.Errorf("invalid keyring entry %q", entry)
		}
		kid = strings.TrimSpace(kid)
		if _, exists := kr.keys[kid]; exists {
			return nil, fmt.Errorf("duplicate key id %q", kid)
		}
		pub, err := paseto.NewV4AsymmetricPublicKeyFromHex(strings.TrimSpace(hexKey))
		if err != nil {
			return nil, fmt.Errorf("invalid public key for kid %q: %w", kid, err)
		}
		kr.keys[kid] = pub
	}
	if len(kr.keys) == 0 {
		return nil, fmt.Errorf("keyring is empty")
	}
	return kr, nil
}

// NewKeyringFromSingle membuat keyring dari satu kid + public key hex.
func NewKeyringFromSingle(kid, hexKey string) (*Keyring, error) {
	kid = strings.TrimSpace(kid)
	hexKey = strings.TrimSpace(hexKey)
	if kid == "" || hexKey == "" {
		return nil, fmt.Errorf("kid and public key are required")
	}
	return ParseKeyring(kid + ":" + hexKey)
}

func (k *Keyring) Lookup(kid string) (paseto.V4AsymmetricPublicKey, bool) {
	if k == nil {
		return paseto.V4AsymmetricPublicKey{}, false
	}
	key, ok := k.keys[kid]
	return key, ok
}

func (k *Keyring) Len() int {
	if k == nil {
		return 0
	}
	return len(k.keys)
}
