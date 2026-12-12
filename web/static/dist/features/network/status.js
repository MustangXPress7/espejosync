// web/static/lib/escape.js
function escapeText(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
function escapeAttr(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}
function escapeHtml(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

// web/static/features/network/status.js
function networkStatusText(mode, healthy) {
  switch (mode) {
    case "LAN":
      return healthy ? "Conectado (LAN)" : "Solo LAN (sin IP)";
    case "Tailcat":
      return healthy ? "Conectado (Tailcat)" : "Tailcat: Reconectando...";
    case "Relay":
      return healthy ? "Conectado (Relay)" : "Relay: Sin conexi\xF3n";
    default:
      return "Desconocido";
  }
}
function activeRouteView(data) {
  const route = data && data.active_route ? data.active_route : null;
  return {
    id: route && route.id ? String(route.id) : "unknown",
    state: route && route.state ? String(route.state) : "down",
    healthy: !!(route && route.healthy),
    label: route && route.label ? String(route.label) : "Desconocido",
    reason: route && route.reason ? String(route.reason) : ""
  };
}
function formatStatusLastCheck(iso) {
  const date = new Date(iso);
  return date.toLocaleString("es-ES");
}
var lastUnifiedStatus = null;
function getLastUnifiedStatus() {
  return lastUnifiedStatus;
}
function updateNetworkStatusIndicator(data) {
  const indicator = document.getElementById("net-status-indicator");
  const dot = document.getElementById("topbar-net-status-dot");
  const text = document.getElementById("topbar-net-status-text");
  if (!indicator || !dot || !text) return;
  indicator.classList.remove("lan", "tailcat", "relay", "error");
  const view = activeRouteView(data);
  const cssClass = ["lan", "tailcat", "relay"].includes(view.id) ? view.id : "error";
  indicator.classList.add(cssClass);
  text.innerHTML = escapeHtml(view.label);
  indicator.setAttribute("title", view.reason || view.label);
  lastUnifiedStatus = data;
}
var WARN_PLAIN_HTTP = "Est\xE1s en HTTP plano: cualquiera en tu red local puede leer el tr\xE1fico. Activa HTTPS en Configuraci\xF3n.";
var WARN_TUNNEL_CLEARTEXT = "T\xFAnel activo sin HTTPS: tus credenciales viajan en claro hasta el relay. Activa HTTPS.";
var WARN_DERP_LIMITED = "Conexi\xF3n Tailcat limitada (DERP con l\xEDmite): la velocidad puede ser baja. \xDAsalo para colaborar, no para video pesado.";
function isTlsInactive(tls) {
  return tls === false || tls === 0 || tls === "" || tls === "0" || tls === "false" || tls == null;
}
function tunnelServing(data) {
  return !!(data && (data.tunnel_url && data.tunnel_url !== "Waiting for tunnel URL..." || data.tailcat_enabled));
}
function showPlainHttpWarning(data) {
  const serving = tunnelServing(data) || !!(data && data.relay && data.relay.running);
  return isTlsInactive(data ? data.tls : void 0) && !serving;
}
function showTunnelCleartextWarning(data) {
  return tunnelServing(data) && isTlsInactive(data ? data.tls : void 0);
}
function showDerpLimitedWarning(data) {
  const err = data && data.tailcat_error ? String(data.tailcat_error) : "";
  return err !== "" && /derp|rate.?limit|l[ií]mite|retransm/i.test(err);
}
function paintSecurityWarnings(data) {
  const pairs = [
    ["warn-plain-http", WARN_PLAIN_HTTP, showPlainHttpWarning(data)],
    ["warn-tunnel-cleartext", WARN_TUNNEL_CLEARTEXT, showTunnelCleartextWarning(data)],
    ["warn-derp-limited", WARN_DERP_LIMITED, showDerpLimitedWarning(data)]
  ];
  const result = {};
  for (const [id, copy, visible] of pairs) {
    const box = typeof document !== "undefined" ? document.getElementById(id) : null;
    if (box) {
      box.hidden = !visible;
      if (visible) {
        const label = box.querySelector(".lan-mode-badge") || box;
        label.textContent = copy;
      }
    }
    result[id] = visible;
  }
  return result;
}
export {
  WARN_DERP_LIMITED,
  WARN_PLAIN_HTTP,
  WARN_TUNNEL_CLEARTEXT,
  activeRouteView,
  escapeHtml,
  formatStatusLastCheck,
  getLastUnifiedStatus,
  isTlsInactive,
  networkStatusText,
  paintSecurityWarnings,
  showDerpLimitedWarning,
  showPlainHttpWarning,
  showTunnelCleartextWarning,
  updateNetworkStatusIndicator
};
//# sourceMappingURL=status.js.map
