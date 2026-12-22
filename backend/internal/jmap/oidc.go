package jmap

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

type OIDCConfig struct {
	Issuer                          string   `json:"issuer"`
	AuthorizationEndpoint           string   `json:"authorization_endpoint"`
	TokenEndpoint                   string   `json:"token_endpoint"`
	ScopesSupported                 []string `json:"scopes_supported"`
	ClientIDMetadataDocumentSupport bool     `json:"client_id_metadata_document_supported"`
}

type OIDCTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
}

func truncateLogBody(b []byte, max int) string {
	s := strings.TrimSpace(string(b))
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if len(s) > max {
		return s[:max] + "...(tronqué)"
	}
	return s
}

func inspectJWTClaims(tok string) any {
	if tok == "" {
		return "empty"
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return "opaque"
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "opaque"
	}
	var all map[string]any
	if err := json.Unmarshal(raw, &all); err != nil {
		return "opaque"
	}
	safeKeys := []string{"iss", "aud", "sub", "email", "preferred_username", "scope", "azp", "exp", "iat"}
	out := make(map[string]any, len(safeKeys))
	for _, k := range safeKeys {
		if v, ok := all[k]; ok {
			out[k] = v
		}
	}
	return out
}

func (p *Proxy) NormalizeHost(raw string) string {
	h := strings.TrimSpace(raw)
	if h == "" {
		return ""
	}
	if !strings.HasPrefix(h, "http://") && !strings.HasPrefix(h, "https://") {
		h = "https://" + h
	}
	return strings.TrimRight(h, "/")
}

func (p *Proxy) validateOIDCEndpoint(rawURL string) bool {
	if !p.IsSafeExternalURL(rawURL) {
		return false
	}
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == "https"
}

func (p *Proxy) DiscoverOIDC(rawHost string) (*OIDCConfig, error) {
	host := p.NormalizeHost(rawHost)
	if p.oidcIssuer != "" {
		host = p.oidcIssuer
	}
	if !p.IsSafeExternalURL(host) {
		slog.Warn("OIDC discovery refusée : serveur non autorisé", "requested_host", rawHost, "resolved_host", host)
		return nil, errors.New("serveur non autorisé")
	}
	issuerBase := host
	if p.oidcIssuer != "" {
		if !p.IsSafeExternalURL(p.oidcIssuer) {
			slog.Warn("OIDC discovery refusée : issuer OIDC non autorisé", "oidc_issuer", p.oidcIssuer)
			return nil, errors.New("issuer OIDC non autorisé")
		}
		issuerBase = p.oidcIssuer
	}
	endpoint := issuerBase + "/.well-known/openid-configuration"
	slog.Debug("OIDC discovery en cours", "requested_host", rawHost, "discovery_url", endpoint)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		slog.Warn("OIDC discovery erreur réseau", "discovery_url", endpoint, "err", err)
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		slog.Warn("OIDC discovery statut HTTP invalide",
			"discovery_url", endpoint,
			"status", resp.StatusCode,
			"body", truncateLogBody(body, 512),
		)
		return nil, errors.New("OIDC non disponible sur ce serveur")
	}
	var cfg OIDCConfig
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cfg); err != nil {
		slog.Warn("OIDC discovery JSON invalide", "discovery_url", endpoint, "err", err)
		return nil, err
	}
	if !p.validateOIDCEndpoint(cfg.AuthorizationEndpoint) || !p.validateOIDCEndpoint(cfg.TokenEndpoint) {
		slog.Warn("OIDC discovery rejetée : endpoints invalides ou non autorisés",
			"issuer_base", issuerBase,
			"authorization_endpoint", cfg.AuthorizationEndpoint,
			"token_endpoint", cfg.TokenEndpoint,
		)
		return nil, errors.New("endpoints OIDC invalides ou non sécurisés")
	}
	issuerHost := strings.ToLower(hostnameOf(issuerBase))
	for name, ep := range map[string]string{"authorization": cfg.AuthorizationEndpoint, "token": cfg.TokenEndpoint} {
		u, err := url.Parse(ep)
		if err != nil || strings.ToLower(u.Hostname()) != issuerHost {
			slog.Warn("OIDC discovery rejetée : endpoint hors de l'issuer déclaré",
				"endpoint_name", name,
				"endpoint_url", ep,
				"issuer_host", issuerHost,
			)
			return nil, fmt.Errorf("endpoint OIDC %s hors de l'issuer déclaré", name)
		}
	}

	slog.Debug("OIDC discovery réussie",
		"issuer", cfg.Issuer,
		"authorization_endpoint", cfg.AuthorizationEndpoint,
		"token_endpoint", cfg.TokenEndpoint,
		"scopes_supported", cfg.ScopesSupported,
		"cimd", cfg.ClientIDMetadataDocumentSupport,
	)
	return &cfg, nil
}

func GeneratePKCE() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	verifier := base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func RandomState() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func BuildOIDCAuthURL(cfg *OIDCConfig, clientID, redirectURI, state, challenge string) string {
	scopes := []string{"openid"}
	if len(cfg.ScopesSupported) > 0 {
		for _, s := range cfg.ScopesSupported {
			low := strings.ToLower(s)
			if s == "openid" {
				continue
			}
			if s == "profile" || s == "email" || s == "offline_access" ||
				strings.Contains(low, "mail") || strings.Contains(low, "contact") ||
				strings.Contains(low, "calendar") || strings.Contains(low, "jmap") {
				scopes = append(scopes, s)
			}
		}
	} else {
		scopes = append(scopes, "profile", "email", "offline_access")
	}

	slog.Debug("OIDC authorization URL construite",
		"authorization_endpoint", cfg.AuthorizationEndpoint,
		"client_id", clientID,
		"redirect_uri", redirectURI,
		"scopes", scopes,
	)

	u, _ := url.Parse(cfg.AuthorizationEndpoint)
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String()
}

func (p *Proxy) ExchangeCode(tokenEndpoint, clientID, clientSecret, code, redirectURI, verifier string) (*OIDCTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	form.Set("code_verifier", verifier)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	return p.postTokenForm(tokenEndpoint, form)
}

func (p *Proxy) RefreshOIDCToken(tokenEndpoint, clientID, clientSecret, refreshToken string) (*OIDCTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", clientID)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	return p.postTokenForm(tokenEndpoint, form)
}

func (p *Proxy) postTokenForm(tokenEndpoint string, form url.Values) (*OIDCTokenResponse, error) {
	if !p.validateOIDCEndpoint(tokenEndpoint) {
		slog.Warn("OIDC token request refusée : token_endpoint non autorisé", "token_endpoint", tokenEndpoint)
		return nil, errors.New("token_endpoint OIDC non autorisé")
	}

	slog.Debug("OIDC token request envoyée",
		"token_endpoint", tokenEndpoint,
		"grant_type", form.Get("grant_type"),
		"client_id", form.Get("client_id"),
		"redirect_uri", form.Get("redirect_uri"),
		"with_client_secret", form.Get("client_secret") != "",
	)

	req, err := http.NewRequest(http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		slog.Warn("OIDC token request erreur réseau", "token_endpoint", tokenEndpoint, "err", err)
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		slog.Warn("OIDC token exchange refusé par le fournisseur",
			"token_endpoint", tokenEndpoint,
			"grant_type", form.Get("grant_type"),
			"status", resp.StatusCode,
			"provider_response", truncateLogBody(body, 512),
		)
		return nil, errors.New("échec échange token OIDC (" + resp.Status + ")")
	}
	var tok OIDCTokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tok); err != nil {
		slog.Warn("OIDC token réponse JSON invalide", "token_endpoint", tokenEndpoint, "err", err)
		return nil, err
	}
	if tok.AccessToken == "" {
		slog.Warn("OIDC token réponse sans access_token", "token_endpoint", tokenEndpoint)
		return nil, errors.New("access_token manquant dans la réponse OIDC")
	}

	slog.Debug("OIDC token exchange réussi",
		"grant_type", form.Get("grant_type"),
		"token_type", tok.TokenType,
		"expires_in", tok.ExpiresIn,
		"scope", tok.Scope,
		"has_refresh_token", tok.RefreshToken != "",
		"has_id_token", tok.IDToken != "",
		"access_token_claims", inspectJWTClaims(tok.AccessToken),
		"id_token_claims", inspectJWTClaims(tok.IDToken),
	)
	return &tok, nil
}

func ExtractUsernameFromIDToken(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		Sub               string `json:"sub"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return ""
	}
	if claims.Email != "" {
		return claims.Email
	}
	if claims.PreferredUsername != "" {
		return claims.PreferredUsername
	}
	return claims.Sub
}
