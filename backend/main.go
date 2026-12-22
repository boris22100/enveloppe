package main

import (
	"embed"
	"io/fs"
	"log/slog"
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

var appVersion = "1.1.1"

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

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func setupLogger() slog.Level {
	lvl := parseLogLevel(os.Getenv("LOG_LEVEL"))
	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	if strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_FORMAT")), "json") {
		h = slog.NewJSONHandler(os.Stderr, opts)
	} else {
		h = slog.NewTextHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(h))
	return lvl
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
		slog.Error("Valeur d'exemple refusée au démarrage, générez un secret unique (ex. openssl rand -hex 32)", "env", name)
		os.Exit(1)
	}
}

func main() {
	logLevel := setupLogger()

	secret := os.Getenv("SESSION_SECRET")
	if len(secret) < 16 {
		slog.Error("SESSION_SECRET doit contenir au moins 16 caractères")
		os.Exit(1)
	}
	rejectExampleSecret("SESSION_SECRET", secret)
	publicAppURL := strings.TrimSpace(os.Getenv("PUBLIC_APP_URL"))
	secureCookie := strings.HasPrefix(publicAppURL, "https://") || publicAppURL == ""
	oidcClientSecret := strings.TrimSpace(os.Getenv("OIDC_CLIENT_SECRET"))
	rejectExampleSecret("OIDC_CLIENT_SECRET", oidcClientSecret)
	oidcIssuer := strings.TrimSpace(os.Getenv("OIDC_ISSUER"))
	if oidcClientSecret != "" && oidcIssuer == "" {
		slog.Error("OIDC_CLIENT_SECRET est renseigné sans OIDC_ISSUER : fixez OIDC_ISSUER pour épingler le token_endpoint, ou retirez le secret")
		os.Exit(1)
	}

	vault, err := crypto.NewVault(secret, secureCookie)
	if err != nil {
		slog.Error("Erreur initialisation vault", "err", err)
		os.Exit(1)
	}
	allowedServers := os.Getenv("ALLOWED_JMAP_SERVERS")
	proxy, err := jmap.NewProxy(allowedServers, oidcIssuer, vault, oidcClientSecret)
	if err != nil {
		slog.Error("Erreur initialisation proxy JMAP", "err", err)
		os.Exit(1)
	}
	subFS, _ := fs.Sub(staticFS, "static")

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

	slog.Info("Enveloppe BFF démarré",
		"version", resolveVersion(),
		"addr", addr,
		"log_level", logLevel.String(),
		"public_app_url", publicAppURL,
		"allowed_jmap_servers", allowedServers,
		"oidc_issuer", oidcIssuer,
		"oidc_client_id", strings.TrimSpace(os.Getenv("OIDC_CLIENT_ID")),
		"oidc_use_cimd", strings.EqualFold(strings.TrimSpace(os.Getenv("OIDC_USE_CIMD")), "true"),
		"oidc_has_client_secret", oidcClientSecret != "",
		"trusted_proxy_cidrs", strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")),
	)

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("Arrêt serveur HTTP", "err", err)
		os.Exit(1)
	}
}
