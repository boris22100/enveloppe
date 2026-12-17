package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"jmap-pwa/internal/crypto"
	"jmap-pwa/internal/httpapi"
	"jmap-pwa/internal/jmap"
)

//go:embed all:static
var staticFS embed.FS

var appVersion = "1.1.0"

// exampleSecrets : valeurs d'exemple documentées qui ne doivent jamais
// protéger un coffre en production (item transverse 4 de l'audit).
var exampleSecrets = []string{
	"remplace_moi_par_une_chaine_aleatoire_longue",
	"remplacez_moi_par_une_chaine_aleatoire_longue",
	"ci-e2e-secret-2026-enveloppe",
	"ci-lighthouse-secret-2026-enveloppe",
	"changeme",
	"change-me",
	"secret",
	"supersecret",
	"my-secret",
	"session-secret",
}

func resolveVersion() string {
	if v := strings.TrimSpace(os.Getenv("APP_VERSION")); v != "" {
		return v
	}
	return appVersion
}

func isExampleSecret(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		return false
	}
	for _, ex := range exampleSecrets {
		if v == ex {
			return true
		}
	}
	return false
}

func rejectExampleSecret(name, value string) {
	if isExampleSecret(value) {
		log.Fatalf("%s : la valeur d'exemple est refusée au démarrage, générez un secret unique (ex. `openssl rand -hex 32`)", name)
	}
}

func main() {
	secret := os.Getenv("SESSION_SECRET")
	if len(secret) < 16 {
		log.Fatal("SESSION_SECRET doit contenir au moins 16 caractères")
	}
	rejectExampleSecret("SESSION_SECRET", secret)
	publicAppURL := os.Getenv("PUBLIC_APP_URL")
	secureCookie := strings.HasPrefix(publicAppURL, "https://") || publicAppURL == ""
	oidcClientSecret := strings.TrimSpace(os.Getenv("OIDC_CLIENT_SECRET"))
	rejectExampleSecret("OIDC_CLIENT_SECRET", oidcClientSecret)
	oidcIssuer := strings.TrimSpace(os.Getenv("OIDC_ISSUER"))
	// E4 : un secret client global ne doit jamais partir vers un issuer
	// découvert dynamiquement depuis un hôte choisi par l'utilisateur.
	if oidcClientSecret != "" && oidcIssuer == "" {
		log.Fatal("OIDC_CLIENT_SECRET est renseigné sans OIDC_ISSUER : fixez OIDC_ISSUER pour épingler le token_endpoint, ou retirez le secret")
	}

	vault, err := crypto.NewVault(secret, secureCookie)
	if err != nil {
		log.Fatal(err)
	}
	proxy, err := jmap.NewProxy(os.Getenv("ALLOWED_JMAP_SERVERS"), oidcIssuer, vault, oidcClientSecret)
	if err != nil {
		log.Fatal(err)
	}
	subFS, _ := fs.Sub(staticFS, "static")

	// E6 : X-Forwarded-For / X-Forwarded-Proto ne sont honorés que pour les
	// connexions venant de ces CIDR (reverse proxy de confiance déclaré).
	trustedProxies := httpapi.ParseTrustedProxies(os.Getenv("TRUSTED_PROXY_CIDRS"))

	handler := httpapi.NewHandler(httpapi.Config{
		Vault:            vault,
		Proxy:            proxy,
		StaticFS:         subFS,
		OIDCClientSecret: oidcClientSecret,
		Version:          resolveVersion(),
		TrustedProxies:   trustedProxies,
	})

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := port
	if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}
	log.Printf("Enveloppe BFF démarré sur %s", addr)
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second, // E6 : corps plafonné par MaxBytesReader par route
		IdleTimeout:       120 * time.Second,
		// WriteTimeout volontairement non fixé : il couperait les flux SSE /events.
	}
	log.Fatal(srv.ListenAndServe())
}
