package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"jmap-pwa/internal/crypto"
	"jmap-pwa/internal/httpapi"
	"jmap-pwa/internal/jmap"
)

const testAllowlistHost = "jmap.example.org"

func newTestVault(t *testing.T) *crypto.Vault {
	t.Helper()
	vault, err := crypto.NewVault("test-secret-key-for-httpapi", false)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	return vault
}

func newTestProxy(t *testing.T) *jmap.Proxy {
	t.Helper()
	p, err := jmap.NewProxy(testAllowlistHost, "", newTestVault(t), "")
	if err != nil {
		t.Fatalf("NewProxy: %v", err)
	}
	return p
}

func newTestServer(t *testing.T) (http.Handler, *crypto.Vault) {
	t.Helper()
	staticFS := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><body>Enveloppe</body></html>")},
	}
	vault := newTestVault(t)
	handler := httpapi.NewHandler(httpapi.Config{
		Vault:    vault,
		Proxy:    newTestProxy(t),
		StaticFS: staticFS,
		Version:  "1.1.0-test",
	})
	return handler, vault
}

// sameOrigin marque une requête de test comme venant du même site (E3),
// comme le ferait un vrai navigateur sur une requête même origine.
func sameOrigin(req *http.Request) *http.Request {
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	return req
}

func TestVersionEndpoint(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["version"] != "1.1.0-test" {
		t.Fatalf("version = %q, want %q", body["version"], "1.1.0-test")
	}
}

func TestListAccountsEmptyAndInvalidCreatePayload(t *testing.T) {
	h, _ := newTestServer(t)

	listReq := httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /api/accounts status = %d, want %d", listRec.Code, http.StatusOK)
	}
	var accounts []crypto.PublicAccount
	if err := json.Unmarshal(listRec.Body.Bytes(), &accounts); err != nil {
		t.Fatalf("unmarshal accounts: %v", err)
	}
	if len(accounts) != 0 {
		t.Fatalf("got %d accounts, want 0", len(accounts))
	}

	badReq := sameOrigin(httptest.NewRequest(http.MethodPost, "/api/accounts", bytes.NewBufferString("{invalid-json")))
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)

	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/accounts invalid JSON status = %d, want %d", badRec.Code, http.StatusBadRequest)
	}
}

func TestDeleteAccountWithSealedVaultCookie(t *testing.T) {
	h, vault := newTestServer(t)

	cookieRec := httptest.NewRecorder()
	err := vault.Save(cookieRec, []crypto.Account{
		{ID: "acc-1", Label: "Perso", Username: "boris@mallach.fr", Host: "https://" + testAllowlistHost},
		{ID: "acc-2", Label: "Pro", Username: "admin@mallach.fr", Host: "https://" + testAllowlistHost},
	})
	if err != nil {
		t.Fatalf("vault.Save: %v", err)
	}
	setCookie := cookieRec.Header().Get("Set-Cookie")
	if setCookie == "" {
		t.Fatal("expected Set-Cookie header from vault.Save")
	}

	delReq := sameOrigin(httptest.NewRequest(http.MethodDelete, "/api/accounts/acc-1", nil))
	delReq.Header.Set("Cookie", setCookie)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)

	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/accounts/acc-1 status = %d, want %d", delRec.Code, http.StatusNoContent)
	}
}

func TestStaticSPAFallback(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/unknown-route", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("SPA fallback status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("Enveloppe")) {
		t.Fatalf("unexpected SPA body: %q", rec.Body.String())
	}
}

func TestOidcStartIsPostOnly(t *testing.T) {
	h, _ := newTestServer(t)

	getReq := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/start?host=jmap.example.org", nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET oidc/start status = %d, want 405", getRec.Code)
	}
}

func TestCSRFGuard(t *testing.T) {
	h, _ := newTestServer(t)

	// POST cross-site sans indice même-origine ni JSON → refusé.
	crossSite := httptest.NewRequest(http.MethodDelete, "/api/accounts/acc-1", nil)
	crossRec := httptest.NewRecorder()
	h.ServeHTTP(crossRec, crossSite)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("cross-site DELETE status = %d, want 403", crossRec.Code)
	}

	// Origin d'un autre site → refusé même avec JSON.
	forged := httptest.NewRequest(http.MethodPost, "/api/accounts", bytes.NewBufferString("{}"))
	forged.Header.Set("Content-Type", "application/json")
	forged.Header.Set("Origin", "https://evil.example.net")
	forgedRec := httptest.NewRecorder()
	h.ServeHTTP(forgedRec, forged)
	if forgedRec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST status = %d, want 403", forgedRec.Code)
	}

	// Origin même hôte → accepté.
	ok := httptest.NewRequest(http.MethodPost, "/api/accounts", bytes.NewBufferString("{}"))
	ok.Header.Set("Content-Type", "application/json")
	ok.Header.Set("Origin", "http://example.com")
	ok.Host = "example.com"
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, ok)
	if okRec.Code == http.StatusForbidden {
		t.Fatalf("same-origin POST was refused: %d", okRec.Code)
	}

	// Sans Origin/Sec-Fetch-Site : text/plain refusé, application/json accepté.
	plain := httptest.NewRequest(http.MethodPost, "/api/accounts", bytes.NewBufferString("x=1"))
	plain.Header.Set("Content-Type", "text/plain")
	plainRec := httptest.NewRecorder()
	h.ServeHTTP(plainRec, plain)
	if plainRec.Code != http.StatusForbidden {
		t.Fatalf("text/plain POST status = %d, want 403", plainRec.Code)
	}
}

func TestRateLimitedOidcStart(t *testing.T) {
	h, _ := newTestServer(t)
	// La limite est 10/min (burst 10) : la 11e requête doit être refusée.
	for i := 0; i < 10; i++ {
		req := sameOrigin(httptest.NewRequest(http.MethodPost, "/api/auth/oidc/start?host="+testAllowlistHost, nil))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d was rate limited too early", i+1)
		}
	}
	req := sameOrigin(httptest.NewRequest(http.MethodPost, "/api/auth/oidc/start?host="+testAllowlistHost, nil))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("rate-limited oidc/start status = %d, want 302 redirect", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !bytes.Contains([]byte(loc), []byte("tentatives")) {
		t.Fatalf("expected rate-limit redirect, got %q", loc)
	}
}

func TestClientIPWithTrustedProxy(t *testing.T) {
	_, trusted, _ := net.ParseCIDR("10.0.0.0/8")

	// Connexion directe (non proxy) : X-Forwarded-For ignoré.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.7:1234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := httpapi.ClientIPForTest(req, []*net.IPNet{trusted}); got.String() != "203.0.113.7" {
		t.Fatalf("direct client with forged XFF: got %s, want 203.0.113.7", got)
	}

	// Connexion depuis un proxy de confiance : on prend la première adresse
	// non trusted en partant de la droite.
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "10.0.0.5:1234"
	req2.Header.Set("X-Forwarded-For", "1.2.3.4, 10.0.0.9, 10.0.0.5")
	if got := httpapi.ClientIPForTest(req2, []*net.IPNet{trusted}); got.String() != "1.2.3.4" {
		t.Fatalf("proxied client: got %s, want 1.2.3.4", got)
	}

	// Tout XFF trusted → on retombe sur RemoteAddr.
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "10.0.0.5:1234"
	req3.Header.Set("X-Forwarded-For", "10.0.0.9")
	if got := httpapi.ClientIPForTest(req3, []*net.IPNet{trusted}); got.String() != "10.0.0.5" {
		t.Fatalf("all-trusted XFF: got %s, want 10.0.0.5", got)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	nets := httpapi.ParseTrustedProxies("10.0.0.1, 192.168.0.0/16, ::1")
	if len(nets) != 3 {
		t.Fatalf("got %d nets, want 3", len(nets))
	}
	if !nets[0].Contains(net.ParseIP("10.0.0.1")) {
		t.Fatal("single IP should become /32 net")
	}
	if !nets[2].Contains(net.ParseIP("::1")) {
		t.Fatal("IPv6 loopback should be parsed")
	}
	if got := httpapi.ParseTrustedProxies(""); got != nil {
		t.Fatalf("empty CSV should give nil, got %v", got)
	}
}

func TestOidcEndpointWhenUnconfigured(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/config", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code >= http.StatusInternalServerError {
		t.Fatalf("unexpected 5xx on /api/auth/oidc/config: %d", rec.Code)
	}
}
