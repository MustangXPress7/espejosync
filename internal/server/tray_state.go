package server

// TraySnapshot is the in-process state source for the system tray. It has no
// HTTP route and no authentication: the tray lives in this process, so calling
// a localhost endpoint would only add a socket and a gate cookie for nothing.
// The backend decides normal/alerta; the tray only paints it (Q24-04).

import (
	"regexp"
)

// TrayState is the backend verdict plus the short text the icon shows. State
// is the canonical "normal" or "alerta"; anything else would be a new state
// outside the beta contract.
type TrayState struct {
	State   string
	Tooltip string
}

// derpLimited mirrors showDerpLimitedWarning in
// web/static/features/network/status.js: the icon and the web UI must agree on
// what counts as a connectivity problem. Go's regexp uses an inline (?i)
// flag instead of the JavaScript /i suffix.
var derpLimited = regexp.MustCompile(`(?i)derp|rate.?limit|l[ií]mite|retransm`)

// TraySnapshot derives the tray state from the same NetworkStatus the UI
// reads. checkSubsystems() is consulted so an unfinished boot cannot raise a
// connectivity alarm before the network handler has settled on a mode.
func (s *Server) TraySnapshot() TrayState {
	st := TrayState{State: "normal"}
	reason := ""

	if s.checkSubsystems().Network && s.network != nil {
		ns := s.network.GetStatus()
		switch {
		case ns.TailcatError != "" && derpLimited.MatchString(ns.TailcatError):
			st.State = "alerta"
			reason = "conectividad limitada"
		case ns.TunnelURL != "" && !ns.TunnelHealthy:
			st.State = "alerta"
			reason = "túnel caído"
		case ns.Relay.Enabled && !ns.Relay.Running:
			st.State = "alerta"
			reason = "relay detenido"
		}
	}

	st.Tooltip = trayTooltip(Version, st.State, reason)
	return st
}

// trayTooltip keeps szTip's 127-character ceiling and never includes a path,
// URL or address — only the single version literal and a short Spanish reason.
func trayTooltip(version, state, reason string) string {
	const maxTip = 127
	tip := "EspejoSync " + version
	if state == "alerta" && reason != "" {
		tip += " — " + reason
	}
	if len(tip) > maxTip {
		tip = tip[:maxTip]
	}
	return tip
}
