package jmap

import (
	"net"
	"testing"

	"jmap-pwa/internal/crypto"
)

func mustProxy(t *testing.T, allowedCSV string) *Proxy {
	t.Helper()
	vault, err := crypto.NewVault("test-secret-key-for-proxy-url", false)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	p, err := NewProxy(allowedCSV, "", vault, "")
	if err != nil {
		t.Fatalf("NewProxy(%q): %v", allowedCSV, err)
	}
	return p
}

func accountForTest() crypto.Account {
	return crypto.Account{Host: "https://mail.example.org"}
}

func TestIsSafeExternalURL(t *testing.T) {
	p := mustProxy(t, "jmap.example.org")

	if !p.IsSafeExternalURL("https://jmap.example.org/resource") {
		t.Fatalf("expected allowlisted https URL to be allowed")
	}
	if p.IsSafeExternalURL("http://127.0.0.1:8080/admin") {
		t.Fatalf("expected loopback URL to be blocked")
	}
	if p.IsSafeExternalURL("http://169.254.169.254/latest/meta-data") {
		t.Fatalf("expected link-local metadata URL to be blocked")
	}
	if p.IsSafeExternalURL("file:///etc/passwd") {
		t.Fatalf("expected file scheme to be blocked")
	}
	if p.IsSafeExternalURL("https://untrusted.example.org/api") {
		t.Fatalf("expected non-allowlisted server to be blocked")
	}

	privateURLs := []string{
		"http://10.0.0.1:8080/internal",
		"http://172.16.0.10/api",
		"http://172.31.255.254/admin",
		"http://192.168.1.1/router",
		"http://192.168.1.6:53/dns",
		"http://100.64.0.1/cgnat",
		"http://[::1]/local6",
		"http://[fe80::1]/linklocal",
		"http://[fc00::1]/ula",
		"http://0.0.0.0/unspecified",
	}
	for _, raw := range privateURLs {
		if p.IsSafeExternalURL(raw) {
			t.Fatalf("expected private/reserved URL %q to be blocked", raw)
		}
	}
}

func TestNewProxyRejectsWildcardAndEmpty(t *testing.T) {
	vault, err := crypto.NewVault("test-secret-key-for-proxy-url", false)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	for _, bad := range []string{"", "*", " , ", "example.org,*,mail.example.net"} {
		if _, err := NewProxy(bad, "", vault, ""); err == nil {
			t.Fatalf("NewProxy(%q): expected error, got nil", bad)
		}
	}
	if _, err := NewProxy("mail.example.org", "", vault, ""); err != nil {
		t.Fatalf("NewProxy with valid CSV: %v", err)
	}
}

func TestNewProxyAddsIssuerHostToAllowlist(t *testing.T) {
	vault, err := crypto.NewVault("test-secret-key-for-proxy-url", false)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	p, err := NewProxy("mail.example.org", "https://auth.example.org", vault, "")
	if err != nil {
		t.Fatalf("NewProxy: %v", err)
	}
	if !p.IsHostAllowed("https://auth.example.org") {
		t.Fatalf("expected issuer host to be implicitly allowlisted")
	}
}

func TestIsForbiddenIP(t *testing.T) {
	forbidden := []string{
		"127.0.0.1", "127.8.8.8", "::1", "0.0.0.0", "::",
		"10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1",
		"169.254.169.254", "100.64.0.1", "100.127.255.255",
		"224.0.0.1", "ff02::1", "fc00::1", "fe80::1", "255.255.255.255",
	}
	for _, s := range forbidden {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("cannot parse %q", s)
		}
		if !isForbiddenIP(ip) {
			t.Fatalf("expected %q to be forbidden", s)
		}
	}
	allowed := []string{
		"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946",
		"172.32.0.1", "100.128.0.1", // hors CGNAT
	}
	for _, s := range allowed {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("cannot parse %q", s)
		}
		if isForbiddenIP(ip) {
			t.Fatalf("expected %q to be allowed", s)
		}
	}
}

func TestPinSessionURLs(t *testing.T) {
	p := mustProxy(t, "mail.example.org")

	acc := accountForTest()
	acc.APIUrl = "https://mail.example.org/jmap/"
	acc.DownloadUrl = "https://mail.example.org/download/{accountId}/{blobId}"
	acc.UploadUrl = "https://mail.example.org/upload/{accountId}"
	acc.EventSourceUrl = "https://mail.example.org/events/"
	if err := p.PinSessionURLs(&acc); err != nil {
		t.Fatalf("PinSessionURLs with pinned host: %v", err)
	}

	acc2 := accountForTest()
	acc2.APIUrl = "https://evil.example.net/jmap/"
	if err := p.PinSessionURLs(&acc2); err == nil {
		t.Fatalf("expected cross-host apiUrl to be refused")
	}

	acc3 := accountForTest()
	acc3.APIUrl = "http://127.0.0.1/jmap/"
	if err := p.PinSessionURLs(&acc3); err == nil {
		t.Fatalf("expected loopback apiUrl to be refused")
	}
}
