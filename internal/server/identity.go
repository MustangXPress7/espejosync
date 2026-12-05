package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// IdentityHandler manages the local instance's global identity (Ed25519 keypair).
type IdentityHandler struct {
	database *db.Database
}

// NewIdentityHandler creates a new identity handler.
func NewIdentityHandler(database *db.Database) *IdentityHandler {
	return &IdentityHandler{database: database}
}

// GetOrCreateIdentity returns the local instance's identity, creating one if needed.
// The private key is stored in the database settings table.
func (h *IdentityHandler) GetOrCreateIdentity() (*crypto.Identity, error) {
	// Try to load existing private key from settings
	privKeyB64, err := h.database.GetSetting("identity_private_key")
	if err == nil && privKeyB64 != "" {
		privKey, err := base64.RawURLEncoding.DecodeString(privKeyB64)
		if err == nil {
			identity, err := crypto.LoadIdentity(privKey)
			if err == nil {
				return identity, nil
			}
		}
	}

	// Generate new identity
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		return nil, err
	}

	// Persist private key (base64 encoded)
	privKeyB64 = base64.RawURLEncoding.EncodeToString(identity.PrivateKey)
	if err := h.database.SetSetting("identity_private_key", privKeyB64); err != nil {
		return nil, err
	}

	// Also store the User ID for quick access
	if err := h.database.SetSetting("identity_user_id", identity.UserID); err != nil {
		return nil, err
	}

	return identity, nil
}

// GetIdentity returns the current identity without creating a new one.
func (h *IdentityHandler) GetIdentity() (*crypto.Identity, error) {
	privKeyB64, err := h.database.GetSetting("identity_private_key")
	if err != nil || privKeyB64 == "" {
		return nil, err // not initialized
	}

	privKey, err := base64.RawURLEncoding.DecodeString(privKeyB64)
	if err != nil {
		return nil, err
	}

	return crypto.LoadIdentity(privKey)
}

// handleIdentity returns the local instance's public identity (User ID and public key).
// GET /api/identity
func (h *IdentityHandler) handleIdentity(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	identity, err := h.GetOrCreateIdentity()
	if err != nil {
		http.Error(w, `{"error":"failed to get identity"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"user_id":    identity.UserID,
		"public_key": base64.RawURLEncoding.EncodeToString(identity.PublicKey),
	})
}

// handleIdentityPublicKey returns the raw public key for a given User ID.
// GET /api/identity/public-key?user_id=did:ed25519:...
func (h *IdentityHandler) handleIdentityPublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		http.Error(w, `{"error":"user_id required"}`, http.StatusBadRequest)
		return
	}

	pubKey, err := crypto.PublicKeyFromUserID(userID)
	if err != nil {
		http.Error(w, `{"error":"invalid user_id"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"user_id":    userID,
		"public_key": base64.RawURLEncoding.EncodeToString(pubKey),
	})
}

// IdentityConfigPath returns the identity file path for CLI/debugging purposes.
func IdentityConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".espejosync", "identity")
}