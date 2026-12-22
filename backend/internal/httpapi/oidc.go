package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"jmap-pwa/internal/crypto"
	"jmap-pwa/internal/jmap"
)

func (s *Server) resolveProto(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if len(s.trustedProxies) > 0 && ipInNets(remoteIP(r), s.trustedProxies) {
		if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto == "https" {
			return "https"
		}
	}
	return "http"
}

func (s *Server) resolveBaseURL(r *http.Request) string {
	if pub := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_APP_URL")), "/"); pub != "" {
		return pub
	}
	return s.resolveProto(r) + "://" + r.Host
}

const oidcTxCookie = "enveloppe_oidc_tx"

type oidcTransaction struct {
	State         string `json:"state"`
	Verifier      string `json:"verifier"`
	Host          string `json:"host"`
	Label         string `json:"label"`
	Color         string `json:"color"`
	TokenEndpoint string `json:"tokenEndpoint"`
	ClientID      string `json:"clientId"`
	RedirectURI   string `json:"redirectUri"`
}

func resolveBaseURL(r *http.Request) string {
	if pub := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_APP_URL")), "/"); pub != "" {
		return pub
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
	}
	return proto + "://" + r.Host
}

func (s *Server) resolveRedirectURI(r *http.Request) string {
	return s.resolveBaseURL(r) + "/api/auth/oidc/callback"
}

func (s *Server) resolveOIDCClientID(r *http.Request) string {
	if cid := strings.TrimSpace(os.Getenv("OIDC_CLIENT_ID")); cid != "" {
		return cid
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("OIDC_USE_CIMD")), "true") {
		base := s.resolveBaseURL(r)
		if strings.HasPrefix(base, "https://") {
			return base + "/oauth-client.json"
		}
	}
	return "enveloppe"
}

func (s *Server) handleOAuthClientJSON(w http.ResponseWriter, r *http.Request) {
	base := s.resolveBaseURL(r)
	meta := map[string]any{
		"client_id":                  base + "/oauth-client.json",
		"client_name":                "Enveloppe",
		"client_uri":                 base,
		"redirect_uris":              []string{base + "/api/auth/oidc/callback"},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}
	if _, err := fs.Stat(s.staticFS, "icon-192.png"); err == nil {
		meta["logo_uri"] = base + "/icon-192.png"
	}
	WriteJSON(w, http.StatusOK, meta)
}

func (s *Server) handleOIDCDiscover(w http.ResponseWriter, r *http.Request) {
	if !s.limiterDiscover.allow(clientIP(r, s.trustedProxies).String()) {
		slog.Warn("OIDC discover rate-limited", "ip", clientIP(r, s.trustedProxies).String())
		WriteJSON(w, http.StatusTooManyRequests, map[string]any{"supported": false, "error": "trop de requêtes"})
		return
	}
	host := r.URL.Query().Get("host")
	if !s.proxy.IsHostAllowed(s.proxy.NormalizeHost(host)) {
		slog.Debug("OIDC discover refusée : hôte hors liste blanche", "host", host)
		WriteJSON(w, http.StatusOK, map[string]any{"supported": false})
		return
	}
	cfg, err := s.proxy.DiscoverOIDC(host)
	if err != nil {
		slog.Debug("OIDC discover échouée", "host", host, "err", err)
		WriteJSON(w, http.StatusOK, map[string]any{"supported": false})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"supported": true,
		"issuer":    cfg.Issuer,
		"cimd":      cfg.ClientIDMetadataDocumentSupport,
	})
}

func (s *Server) handleOIDCStart(w http.ResponseWriter, r *http.Request) {
	if !s.limiterOIDCStart.allow(clientIP(r, s.trustedProxies).String()) {
		slog.Warn("OIDC start rate-limited", "ip", clientIP(r, s.trustedProxies).String())
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("trop de tentatives, réessayez plus tard"), http.StatusFound)
		return
	}
	host := s.proxy.NormalizeHost(r.URL.Query().Get("host"))
	label := strings.TrimSpace(r.URL.Query().Get("label"))
	color := strings.TrimSpace(r.URL.Query().Get("color"))
	if color == "" {
		color = "#48B17F"
	}

	if !s.proxy.IsHostAllowed(host) {
		slog.Warn("OIDC start refusé : serveur non autorisé", "host", host)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("serveur non autorisé"), http.StatusFound)
		return
	}

	cfg, err := s.proxy.DiscoverOIDC(host)
	if err != nil {
		slog.Warn("OIDC start échec discovery", "host", host, "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}

	verifier, challenge, err := jmap.GeneratePKCE()
	if err != nil {
		http.Error(w, "erreur PKCE", http.StatusInternalServerError)
		return
	}
	state, err := jmap.RandomState()
	if err != nil {
		http.Error(w, "erreur state", http.StatusInternalServerError)
		return
	}

	clientID := s.resolveOIDCClientID(r)
	redirectURI := s.resolveRedirectURI(r)
	tx := oidcTransaction{
		State:         state,
		Verifier:      verifier,
		Host:          host,
		Label:         label,
		Color:         color,
		TokenEndpoint: cfg.TokenEndpoint,
		ClientID:      clientID,
		RedirectURI:   redirectURI,
	}
	sealed, err := s.vault.SealJSON(tx)
	if err != nil {
		http.Error(w, "erreur chiffrement OIDC", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     oidcTxCookie,
		Value:    sealed,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.vault.Secure(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})

	authURL := jmap.BuildOIDCAuthURL(cfg, clientID, redirectURI, state, challenge)
	slog.Info("Flux OIDC démarré", "jmap_host", host, "issuer", cfg.Issuer, "client_id", clientID, "redirect_uri", redirectURI)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     oidcTxCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.vault.Secure(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	if errParam := r.URL.Query().Get("error"); errParam != "" {
		desc := r.URL.Query().Get("error_description")
		if desc == "" {
			desc = errParam
		}
		slog.Warn("OIDC callback erreur fournisseur", "error", errParam, "error_description", desc)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(desc), http.StatusFound)
		return
	}

	c, err := r.Cookie(oidcTxCookie)
	if err != nil {
		slog.Warn("OIDC callback échoué : cookie transaction absent ou expiré", "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("session OIDC expirée"), http.StatusFound)
		return
	}
	var tx oidcTransaction
	if err := s.vault.OpenJSON(c.Value, &tx); err != nil {
		slog.Warn("OIDC callback échoué : cookie transaction invalide", "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("transaction OIDC invalide"), http.StatusFound)
		return
	}

	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if tx.State == "" || tx.State != state || code == "" {
		slog.Warn("OIDC callback échoué : state invalide ou code manquant", "has_code", code != "", "state_match", tx.State != "" && tx.State == state)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("vérification state OIDC échouée"), http.StatusFound)
		return
	}

	tok, err := s.proxy.ExchangeCode(tx.TokenEndpoint, tx.ClientID, s.oidcClientSecret, code, tx.RedirectURI, tx.Verifier)
	if err != nil {
		slog.Warn("OIDC callback échec ExchangeCode", "token_endpoint", tx.TokenEndpoint, "client_id", tx.ClientID, "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}

	expiresAt := time.Now().Unix() + 3600
	if tok.ExpiresIn > 0 {
		expiresAt = time.Now().Unix() + tok.ExpiresIn
	}

	idBytes := make([]byte, 6)
	_, _ = rand.Read(idBytes)

	newAcc := crypto.Account{
		ID:            hex.EncodeToString(idBytes),
		Label:         tx.Label,
		Color:         tx.Color,
		Host:          tx.Host,
		AuthType:      "oidc",
		AccessToken:   tok.AccessToken,
		RefreshToken:  tok.RefreshToken,
		TokenEndpoint: tx.TokenEndpoint,
		ClientID:      tx.ClientID,
		ExpiresAt:     expiresAt,
	}

	session, err := s.proxy.DiscoverWithAccount(nil, nil, &newAcc)
	if err != nil {
		slog.Warn("OIDC callback échec JMAP discovery avec le jeton obtenu", "jmap_host", newAcc.Host, "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}

	username := session.Username
	if username == "" {
		username = jmap.ExtractUsernameFromIDToken(tok.IDToken)
	}
	if username == "" {
		username = "Compte OIDC"
	}
	newAcc.Username = username
	if newAcc.Label == "" {
		newAcc.Label = username
	}
	newAcc.APIUrl = session.APIUrl
	newAcc.DownloadUrl = session.DownloadUrl
	newAcc.UploadUrl = session.UploadUrl
	newAcc.EventSourceUrl = session.EventSourceUrl

	if err := s.proxy.PinSessionURLs(&newAcc); err != nil {
		slog.Warn("OIDC callback rejeté par PinSessionURLs", "jmap_host", newAcc.Host, "api_url", newAcc.APIUrl, "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}

	accounts, _ := s.vault.Load(r)
	accounts = append(accounts, newAcc)
	if err := s.vault.Save(w, accounts); err != nil {
		slog.Error("OIDC callback erreur sauvegarde vault", "err", err)
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("erreur sauvegarde session"), http.StatusFound)
		return
	}

	slog.Info("Connexion OIDC réussie", "jmap_host", newAcc.Host, "username", newAcc.Username, "client_id", newAcc.ClientID)
	http.Redirect(w, r, "/", http.StatusFound)
}
