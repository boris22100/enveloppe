package httpapi

import (
	"io/fs"
	"net"
	"net/http"

	"jmap-pwa/internal/crypto"
	"jmap-pwa/internal/jmap"
)

type Config struct {
	Vault            *crypto.Vault
	Proxy            *jmap.Proxy
	StaticFS         fs.FS
	OIDCClientSecret string
	Version          string
	// TrustedProxies : CIDR des reverse proxies de confiance devant l'application.
	// X-Forwarded-For n'est honoré que pour les connexions venant de ces CIDR (E6).
	TrustedProxies []*net.IPNet
}

type Server struct {
	vault            *crypto.Vault
	proxy            *jmap.Proxy
	staticFS         fs.FS
	oidcClientSecret string
	version          string
	trustedProxies   []*net.IPNet
	limiterOIDCStart *rateLimiter
	limiterDiscover  *rateLimiter
	limiterAccounts  *rateLimiter
}

func NewHandler(cfg Config) http.Handler {
	version := cfg.Version
	if version == "" {
		version = "0.10.4"
	}
	s := &Server{
		vault:            cfg.Vault,
		proxy:            cfg.Proxy,
		staticFS:         cfg.StaticFS,
		oidcClientSecret: cfg.OIDCClientSecret,
		version:          version,
		trustedProxies:   cfg.TrustedProxies,
		// E6 : limite de débit par IP sur les routes sensibles.
		limiterOIDCStart: newRateLimiter(10, 10),
		limiterDiscover:  newRateLimiter(30, 15),
		limiterAccounts:  newRateLimiter(10, 5),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("GET /oauth-client.json", s.handleOAuthClientJSON)
	mux.HandleFunc("GET /api/auth/oidc/discover", s.handleOIDCDiscover)
	// E3 : le démarrage OIDC est une mutation (écrit un cookie de transaction) :
	// POST uniquement, jamais en GET, pour empêcher l'ajout CSRF d'un compte
	// attaquant par simple ouverture d'un lien.
	mux.HandleFunc("POST /api/auth/oidc/start", s.handleOIDCStart)
	mux.HandleFunc("GET /api/auth/oidc/start", methodNotAllowed)
	mux.HandleFunc("GET /api/auth/oidc/callback", s.handleOIDCCallback)

	mux.HandleFunc("GET /api/accounts", s.handleListAccounts)
	mux.HandleFunc("POST /api/accounts", s.handleCreateAccount)
	mux.HandleFunc("DELETE /api/accounts/{id}", s.handleDeleteAccount)

	mux.HandleFunc("GET /api/jmap/{id}/session", s.handleJMAPSession)
	mux.HandleFunc("POST /api/jmap/{id}/api", s.handleJMAPAPI)
	mux.HandleFunc("POST /api/jmap/{id}/upload/{accountId}", s.handleJMAPUpload)
	mux.HandleFunc("GET /api/jmap/{id}/download/{accountId}/{blobId}/{name}", s.handleJMAPDownload)
	mux.HandleFunc("GET /api/jmap/{id}/events", s.handleJMAPEvents)

	mux.HandleFunc("POST /api/security/{id}/password", s.handleSecurityPassword)
	mux.HandleFunc("GET /api/security/{id}/app-passwords", s.handleSecurityAppPasswords)
	mux.HandleFunc("POST /api/security/{id}/app-passwords", s.handleSecurityAppPasswords)
	mux.HandleFunc("DELETE /api/security/{id}/app-passwords/{keyId}", s.handleSecurityDeleteAppPassword)

	mux.HandleFunc("/", s.handleStaticSPA)

	// Ordre des gardes : SecurityHeaders doit toujours poser les en-têtes (y
	// compris sur les 403 CSRF), csrfGuard bloque les mutations cross-site
	// (E3), timeoutGuard plafonne la durée des requêtes non-SSE (E6).
	return SecurityHeaders(s.csrfGuard(timeoutGuard(GreenMiddleware(mux))))
}

func methodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "méthode non autorisée", http.StatusMethodNotAllowed)
}
