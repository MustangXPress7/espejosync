package server

// Cloudflare credentials.json validation (18-02, D-18-05/D-18-07): the single
// validator used by both the named-tunnel save gate and the readiness payload,
// so banner-time truth equals save-time truth. It accepts the real cloudflared
// file (AccountTag / TunnelID / TunnelSecret, case-insensitive keys, optional
// UTF-8 BOM) and rejects malformed content with actionable Spanish errors.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

const (
	// credentialsMaxSize clamps the credentials file read (D-18-07 size edge):
	// anything over 1 MiB is rejected before any parsing.
	credentialsMaxSize = 1 << 20
)

// credentialsHint is the user-facing nudge shared by the save gate and the
// 18-02 wizard tooltips ("Se genera con 'cloudflared tunnel create ...'").
const credentialsHint = "Se genera con 'cloudflared tunnel create <nombre>' y vive en ~/.cloudflared/<tunnel-id>.json."

var (
	credentialsTunnelIDRe   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	credentialsAccountTagRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// cloudflareCredentials mirrors the real credentials.json Cloudflare emits.
// Keys are matched canonically (case- and underscore-insensitive) via
// UnmarshalJSON, so PascalCase "TunnelID"/"AccountTag"/"TunnelSecret" (the
// actual cloudflared file shape) and lowercase "tunnel_id" etc. both work.
type cloudflareCredentials struct {
	TunnelID     string `json:"tunnel_id"`
	AccountTag   string `json:"account_tag"`
	TunnelSecret string `json:"tunnel_secret"`
}

// canonicalKey folds a JSON key for comparison: lowercase, no underscores.
// "TunnelID" → "tunnelid"; "account_tag" → "accounttag".
func canonicalKey(k string) string {
	return strings.ReplaceAll(strings.ToLower(k), "_", "")
}

// UnmarshalJSON populates the struct from any key casing. Go's built-in
// matching is case-insensitive but underscore-sensitive, so "TunnelID" would
// never hit the json tag "tunnel_id"; a canonical-key scan fixes that while
// tolerating arbitrary mixed casing users may hand-edit in.
func (c *cloudflareCredentials) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	take := func(norm string, dst *string) {
		if *dst != "" {
			return
		}
		for k, raw := range m {
			if canonicalKey(k) == norm {
				if json.Unmarshal(raw, dst) == nil {
					return
				}
			}
		}
	}
	take("tunnelid", &c.TunnelID)
	take("accounttag", &c.AccountTag)
	take("tunnelsecret", &c.TunnelSecret)
	return nil
}

// validateCredentialsJSON validates the raw bytes of a credentials.json file
// and returns the tunnel ID on success. It strips an optional UTF-8 BOM,
// clamps size to 1 MiB, and returns Spanish errors naming the offending field.
func validateCredentialsJSON(data []byte) (string, error) {
	errf := func(msg string) (string, error) {
		return "", fmt.Errorf("credentials.json inválido: %s", msg)
	}
	if len(data) > credentialsMaxSize {
		return errf("el archivo de credenciales supera 1 MB")
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM
	var c cloudflareCredentials
	if err := json.Unmarshal(data, &c); err != nil {
		return errf("no es JSON válido")
	}
	if c.TunnelID == "" {
		return errf("falta tunnel_id")
	}
	if !credentialsTunnelIDRe.MatchString(c.TunnelID) {
		return errf("tunnel_id debe ser un UUID")
	}
	if c.AccountTag == "" {
		return errf("falta account_tag")
	}
	if !credentialsAccountTagRe.MatchString(c.AccountTag) {
		return errf("account_tag debe ser 32 caracteres hexadecimales")
	}
	if c.TunnelSecret == "" {
		return errf("falta tunnel_secret")
	}
	secret, err := base64.StdEncoding.DecodeString(c.TunnelSecret)
	if err != nil {
		return errf("tunnel_secret debe ser base64 válido")
	}
	if len(secret) < 32 {
		return errf("tunnel_secret debe ser base64 de al menos 32 bytes")
	}
	return c.TunnelID, nil
}