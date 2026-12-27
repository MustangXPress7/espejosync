// Package server provides the server-side HTTP handlers, mux, and middleware
// for the EspejoSync custody server.
package server

// MessageID identifies a user-facing message in the i18n message map.
// Messages are keyed by a stable identifier so the UI can look up the
// localized string without embedding per-call-site string literals.
type MessageID string

// Messages is the default Spanish message map. It is the single source of
// truth for user-facing strings in this package; callers should reference
// messages by MessageID rather than embedding hardcoded strings.
//
// No external i18n library is used: the map is a plain Go map, keeping the
// beta build dependency-free and easy to audit.
var Messages = map[MessageID]string{
	// Toast / notification messages (D-24.8-03 / D-24.8-05).
	MsgChangeAccepted:    "Cambio aceptado",
	MsgDownloadComplete:  "Descarga completada",
	MsgChangeRejected:    "Cambio rechazado",
	MsgSyncCompleted:     "Sincronización completada",
	MsgErrorGeneric:      "Ocurrió un error inesperado",

	// Transfer panel status labels (frontend mirror).
	MsgStatusSending:   "Enviando",
	MsgStatusReceiving: "Recibiendo",
	MsgStatusIdle:      "Sin actividad",

	// Parking / change decision messages.
	MsgChangeSent: "Cambio enviado al propietario",
	MsgChangeApplied: "Cambio aplicado",
}

// Get returns the localized message for the given MessageID, or the key
// itself when no translation is registered (fallback for missing keys).
func Get(id MessageID) string {
	if msg, ok := Messages[id]; ok {
		return msg
	}
	return string(id)
}

// Message identifiers used across the UI and server handlers.
//
// Keep this list sorted alphabetically for ease of maintenance.
const (
	MsgChangeAccepted    MessageID = "msg.change.accepted"
	MsgChangeApplied     MessageID = "msg.change.applied"
	MsgChangeRejected    MessageID = "msg.change.rejected"
	MsgChangeSent        MessageID = "msg.change.sent"
	MsgDownloadComplete  MessageID = "msg.download.complete"
	MsgErrorGeneric      MessageID = "msg.error.generic"
	MsgStatusIdle        MessageID = "msg.status.idle"
	MsgStatusReceiving   MessageID = "msg.status.receiving"
	MsgStatusSending     MessageID = "msg.status.sending"
	MsgSyncCompleted     MessageID = "msg.sync.completed"
)
