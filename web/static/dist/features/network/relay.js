// web/static/features/network/relay.js
function buildRelayStatusHtml(relay) {
  if (!relay) return "";
  if (relay.running) {
    const pid = relay.pid ? " (pid " + relay.pid + ")" : "";
    const dash = relay.dashboard_port ? "http://127.0.0.1:" + relay.dashboard_port : "desactivado";
    let resolvedNote = "";
    if (relay.resolved_addrs && relay.resolved_addrs.length) {
      resolvedNote = '<div class="stat-label" style="color:#e6a23c;margin-top:var(--space-2);">Aviso DNS</div><div class="text-secondary" style="font-size:var(--fs-xs);">El dominio <code>' + relay.subdomain_host + "</code> resuelve a: <code>" + relay.resolved_addrs.join(", ") + '</code>.<br>Verifica que apunte al servidor de esta m\xE1quina (registro A/AAAA), si no los colaboradores no podr\xE1n llegar al relay.</div><div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">Comprueba que el wildcard (*.&lt;dominio&gt;) apunte tambi\xE9n a esta m\xE1quina y que los puertos 7000 y 80 est\xE9n abiertos en router/firewall: sin ellos los colaboradores no llegar\xE1n al relay.</div>';
    }
    return '<div class="stat-card"><div class="stat-label">Relay activo' + pid + '</div><div class="stat-value">' + relay.bind_addr + ":" + relay.bind_port + " &middot; vhost :" + relay.vhost_http_port + '</div><div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">Dominio base: <code>' + relay.subdomain_host + "</code><br>Token: <code>" + relay.token + "</code><br>Dashboard: " + dash + "</div>" + resolvedNote + "</div>";
  } else if (relay.enabled) {
    return '<div class="text-secondary" style="font-size:var(--fs-xs);">Relay configurado y pendiente de iniciar.</div>';
  }
  return "";
}
function renderRelay(relay) {
  const statusEl = document.getElementById("relay-status");
  const stopBtn = document.getElementById("relay-stop-btn");
  if (!statusEl || !relay) return;
  const prefill = !relay.running;
  const set = function(id, val) {
    if (!val) return;
    const el = document.getElementById(id);
    if (el && prefill) el.value = val;
  };
  set("relay-token", relay.token);
  set("relay-subdomain-host", relay.subdomain_host);
  set("relay-bind-addr", relay.bind_addr);
  set("relay-bind-port", relay.bind_port);
  set("relay-vhost-port", relay.vhost_http_port);
  set("relay-dashboard-port", relay.dashboard_port);
  if (stopBtn) stopBtn.style.display = relay.running ? "inline-block" : "none";
  statusEl.innerHTML = buildRelayStatusHtml(relay);
}
function buildRelayStartPayload({ token, host, bindAddr, bindPort, vhostPort, dashboardPort, allowPorts }) {
  return {
    relay_token: token,
    relay_subdomain_host: host,
    relay_bind_addr: bindAddr || "0.0.0.0",
    relay_bind_port: bindPort || 7e3,
    relay_vhost_http_port: vhostPort || 80,
    relay_dashboard_port: dashboardPort || 0,
    relay_allow_ports: allowPorts
  };
}
var WARN_RELAY_EXPOSE = "Este relay expone estos puertos a Internet. Solo contin\xFAa si sabes lo que haces.";
function buildRelayConfirmMessage({ bindAddr, bindPort, vhostPort, allowPorts }) {
  const ports = ["bind " + (bindAddr || "0.0.0.0") + ":" + (bindPort || 7e3), "vhost :" + (vhostPort || 80)];
  if (allowPorts) ports.push("adicionales: " + allowPorts);
  return WARN_RELAY_EXPOSE + " Puertos: " + ports.join(", ") + ".";
}
export {
  WARN_RELAY_EXPOSE,
  buildRelayConfirmMessage,
  buildRelayStartPayload,
  buildRelayStatusHtml,
  renderRelay
};
//# sourceMappingURL=relay.js.map
