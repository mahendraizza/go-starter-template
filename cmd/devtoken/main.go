package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"aidanwoods.dev/go-paseto"
	"uuid"
)

func main() {
	if os.Getenv("APP_ENV") == "production" {
		fmt.Fprintln(os.Stderr, "devtoken refuses to run with APP_ENV=production")
		os.Exit(1)
	}

	tenant := flag.String("tenant", uuid.NewV7().String(), "tenant id (tid claim)")
	subject := flag.String("sub", "dev-user", "subject claim")
	scopesRaw := flag.String("scopes", "orders:read,orders:write", "comma-separated scopes")
	ttl := flag.Duration("ttl", time.Hour, "token lifetime")
	kid := flag.String("kid", "dev-1", "key id stored in the PASETO footer")
	existingKey := flag.String("key", "", "existing V4 asymmetric secret key hex (reuse one keypair)")
	flag.Parse()

	scopes := make([]string, 0)
	for _, s := range strings.Split(*scopesRaw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			scopes = append(scopes, s)
		}
	}

	var secret paseto.V4AsymmetricSecretKey
	if *existingKey != "" {
		var err error
		secret, err = paseto.NewV4AsymmetricSecretKeyFromHex(*existingKey)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parse key: %v\n", err)
			os.Exit(1)
		}
	} else {
		secret = paseto.NewV4AsymmetricSecretKey()
	}
	public := secret.Public()

	fmt.Printf("AUTH_KEY_ID=%s\n", *kid)
	fmt.Printf("AUTH_PUBLIC_KEY=%s\n", public.ExportHex())
	fmt.Printf("AUTH_PRIVATE_KEY=%s\n", secret.ExportHex())

	token := paseto.NewToken()
	now := time.Now()
	token.SetSubject(*subject)
	token.SetIssuer("go-service-starter")
	token.SetAudience("go-service-starter-api")
	token.SetIssuedAt(now)
	token.SetNotBefore(now)
	token.SetExpiration(now.Add(*ttl))
	token.SetJti(uuid.NewV7().String())
	token.SetString("tid", *tenant)
	if err := token.Set("scopes", scopes); err != nil {
		fmt.Fprintf(os.Stderr, "set scopes: %v\n", err)
		os.Exit(1)
	}
	token.SetFooter([]byte(fmt.Sprintf(`{"kid":%q}`, *kid)))

	fmt.Printf("TENANT_ID=%s\n", *tenant)
	fmt.Printf("TOKEN=%s\n", token.V4Sign(secret, nil))
}
