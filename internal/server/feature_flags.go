package server

import (
	"encoding/json"
	"net/http"
)

// handleFeatureFlags returns the current feature flags configuration.
// GET /api/settings/feature-flags
func (s *Server) handleFeatureFlags(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// Default feature flags (can be extended from config.yaml or database)
	flags := map[string]any{
		// Core modules
		"use_new_api": true,
		"use_new_events": true,
		"use_new_store": true,
		"use_new_router": true,
		
		// Identity & crypto
		"use_global_identity": true,
		"use_ed25519_invites": true,
		
		// Features
		"use_new_profile": true,
		"use_new_contacts": true,
		"use_new_invitations": true,
		
		// Sync
		"use_sentenciador": true,
		"use_conflict_modal": true,
		"use_legacy_incoming": false,
		"use_legacy_outgoing": false,
		
		// Projects
		"use_new_project_list": true,
		"use_new_project_detail": true,
		
		// Network
		"use_new_peers": true,
		"use_new_shares": true,
		"use_new_tunnel": true,
		
		// UI
		"use_new_modal": true,
		"use_new_toast": true,
		"use_new_confirm": true,
		"use_new_diff": true,
		
		// Feature flags for rollback (from plan)
		"sentenciador_enabled": true,
		"global_identity_enabled": true,
		"corona_enabled": true,
	}

	// Override from database if any custom flags exist
	if customFlags, err := s.database.GetSetting("feature_flags"); err == nil && customFlags != "" {
		var custom map[string]any
		if json.Unmarshal([]byte(customFlags), &custom) == nil {
			for k, v := range custom {
				flags[k] = v
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flags)
}