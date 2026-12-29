package server

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestResolveDialablePreservesHTTPSScheme(t *testing.T) {
	dm := NewDiscoveryManager(9091)
	dm.mu.Lock()
	dm.peers["peer1"] = &DiscoveredPeer{
		DID:       "did:test:one",
		IP:        "192.168.1.50",
		Port:      9091,
		ServerURL: "https://192.168.1.10:9091", // stale private LAN IP, TLS scheme
		LastSeen:  time.Now(),
	}
	dm.mu.Unlock()

	got, _ := dm.ResolveDialable("did:test:one")
	want := "https://192.168.1.50:9091"
	if got != want {
		t.Fatalf("ResolveDialable() = %q, want %q", got, want)
	}
}

func TestResolveDialableKeepsHTTP(t *testing.T) {
	dm := NewDiscoveryManager(9091)
	dm.mu.Lock()
	dm.peers["peer1"] = &DiscoveredPeer{
		DID:       "did:test:two",
		IP:        "192.168.1.51",
		Port:      9091,
		ServerURL: "http://192.168.1.10:9091", // stale private LAN IP, plain HTTP
		LastSeen:  time.Now(),
	}
	dm.mu.Unlock()

	got, _ := dm.ResolveDialable("did:test:two")
	want := "http://192.168.1.51:9091"
	if got != want {
		t.Fatalf("ResolveDialable() = %q, want %q", got, want)
	}
}

func TestLocalNodeURLScheme(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	if got := localNodeScheme(d); got != "https" {
		t.Fatalf("localNodeScheme() tls=1 = %q, want https", got)
	}
	if got := localNodeURL(d, "127.0.0.1", 9091); got != "https://127.0.0.1:9091" {
		t.Fatalf("localNodeURL() tls=1 = %q, want https://127.0.0.1:9091", got)
	}

	if err := d.SetSetting("tls_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	if got := localNodeScheme(d); got != "http" {
		t.Fatalf("localNodeScheme() tls=0 = %q, want http", got)
	}
	if got := localNodeURL(d, "127.0.0.1", 9091); got != "http://127.0.0.1:9091" {
		t.Fatalf("localNodeURL() tls=0 = %q, want http://127.0.0.1:9091", got)
	}
}

func TestPeerLANAddrURLPreservesKnownScheme(t *testing.T) {
	if got := peerLANAddrURL("192.168.1.10", 9091, "https"); got != "https://192.168.1.10:9091" {
		t.Fatalf("known https = %q", got)
	}
	if got := peerLANAddrURL("192.168.1.10", 9091, "http"); got != "http://192.168.1.10:9091" {
		t.Fatalf("known http = %q", got)
	}
	if got := peerLANAddrURL("192.168.1.10", 9091, ""); got != "http://192.168.1.10:9091" {
		t.Fatalf("unknown default = %q", got)
	}
	if got := peerLANAddrURL("192.168.1.10", 9091, "ftp"); got != "http://192.168.1.10:9091" {
		t.Fatalf("unknown scheme fallback = %q", got)
	}
}

func TestFlipSchemeURL(t *testing.T) {
	got, ok := flipSchemeURL("http://127.0.0.1:9091/api/sync/pull?x=1")
	if !ok || got != "https://127.0.0.1:9091/api/sync/pull?x=1" {
		t.Fatalf("http->https = %q ok=%v", got, ok)
	}
	got, ok = flipSchemeURL("https://example.com:9091/path")
	if !ok || got != "http://example.com:9091/path" {
		t.Fatalf("https->http = %q ok=%v", got, ok)
	}
	if _, ok := flipSchemeURL("ftp://x"); ok {
		t.Fatal("expected ftp to be rejected")
	}
}

func TestIsSchemeMismatchErr(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{fmt.Errorf("http: server gave HTTP response to HTTPS client"), true},
		{fmt.Errorf("net/http: HTTP/1.x transport connection broken: malformed HTTP response \"\\x15\\x03...\""), true},
		{fmt.Errorf("tls: first record does not look like a TLS handshake"), true},
		{fmt.Errorf("connection refused"), false},
		{errors.New("i/o timeout"), false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := isSchemeMismatchErr(tc.err); got != tc.want {
			t.Fatalf("isSchemeMismatchErr(%v) = %v want %v", tc.err, got, tc.want)
		}
	}
}

func TestRemoteTLSConfigLoopbackPinsLocalCert(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := generateSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{LocalTLSCertPath: certPath}
	cfg, err := c.tlsConfigForRemote("https://localhost:9091", nil)
	if err != nil {
		t.Fatalf("tlsConfigForRemote: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected config")
	}
	if cfg.InsecureSkipVerify {
		t.Fatal("loopback config must not set InsecureSkipVerify")
	}
	if cfg.RootCAs == nil {
		t.Fatal("expected RootCAs")
	}

	// Mismatched server cert must be rejected by RootCAs trust.
	otherDir := t.TempDir()
	otherCert := filepath.Join(otherDir, "cert.pem")
	otherKey := filepath.Join(otherDir, "key.pem")
	if err := generateSelfSignedCert(otherCert, otherKey); err != nil {
		t.Fatal(err)
	}
	serverCert, err := tls.LoadX509KeyPair(otherCert, otherKey)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{serverCert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.(*tls.Conn).Handshake()
			conn.Close()
		}
	}()
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", ln.Addr().String(), cfg)
	if err == nil {
		conn.Close()
		t.Fatal("expected mismatched local cert to be rejected")
	}
}

func TestRemoteTLSConfigRequiresCertFP(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	c := &SyncClient{Database: d}
	// No rp/invite token context: https remote must fail with Spanish error.
	_, err := c.tlsConfigForRemote("https://203.0.113.10:9091", &db.RemoteProject{ID: 999})
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "huella") && !strings.Contains(msg, "invitación") {
		t.Fatalf("expected Spanish cert-pin error, got: %v", err)
	}
}

func TestTunnelBaseURLScheme(t *testing.T) {
	c := &SyncClient{}
	if got := c.localTunnelBaseURL(9091); got != "http://localhost:9091" {
		t.Fatalf("plain = %q", got)
	}
	c.LocalTLSCertPath = "C:/tmp/cert.pem"
	if got := c.localTunnelBaseURL(9091); got != "https://localhost:9091" {
		t.Fatalf("tls = %q", got)
	}
}
