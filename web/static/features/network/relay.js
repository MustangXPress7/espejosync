/**
 * Network Feature - Relay module (22.9-05)
 * Pure relay-state builders + relay panel renderer, extracted from app.js.
 * Every branch derives from the /api/network relay payload; nothing invented.
 */

// Pure: relay payload -> panel HTML. '' when there is nothing to show.
export function buildRelayStatusHtml(relay) {
    if (!relay) return '';
    if (relay.running) {
        const pid = relay.pid ? ' (pid ' + relay.pid + ')' : '';
        const dash = relay.dashboard_port ? 'http://127.0.0.1:' + relay.dashboard_port : 'desactivado';
        let resolvedNote = '';
        if (relay.resolved_addrs && relay.resolved_addrs.length) {
            resolvedNote = '<div class="stat-label" style="color:#e6a23c;margin-top:var(--space-2);">Aviso DNS</div>' +
                '<div class="text-secondary" style="font-size:var(--fs-xs);">El dominio <code>' + relay.subdomain_host + '</code> resuelve a: <code>' +
                relay.resolved_addrs.join(', ') + '</code>.<br>Verifica que apunte al servidor de esta máquina (registro A/AAAA), si no los colaboradores no podrán llegar al relay.</div>' +
                '<div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">Comprueba que el wildcard (*.&lt;dominio&gt;) apunte también a esta máquina y que los puertos 7000 y 80 estén abiertos en router/firewall: sin ellos los colaboradores no llegarán al relay.</div>';
        }
        return '<div class="stat-card">' +
            '<div class="stat-label">Relay activo' + pid + '</div>' +
            '<div class="stat-value">' + relay.bind_addr + ':' + relay.bind_port + ' &middot; vhost :' + relay.vhost_http_port + '</div>' +
            '<div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">' +
            'Dominio base: <code>' + relay.subdomain_host + '</code><br>' +
            'Token: <code>' + relay.token + '</code><br>' +
            'Dashboard: ' + dash + '</div>' + resolvedNote + '</div>';
    } else if (relay.enabled) {
        return '<div class="text-secondary" style="font-size:var(--fs-xs);">Relay configurado y pendiente de iniciar.</div>';
    }
    return '';
}

// DOM: paint #relay-status + toggle #relay-stop-btn. Depends only on document.
export function renderRelay(relay) {
    const statusEl = document.getElementById('relay-status');
    const stopBtn = document.getElementById('relay-stop-btn');
    if (!statusEl || !relay) return;
    const prefill = !relay.running;
    const set = function(id, val) { if (!val) return; const el = document.getElementById(id); if (el && prefill) el.value = val; };
    set('relay-token', relay.token);
    set('relay-subdomain-host', relay.subdomain_host);
    set('relay-bind-addr', relay.bind_addr);
    set('relay-bind-port', relay.bind_port);
    set('relay-vhost-port', relay.vhost_http_port);
    set('relay-dashboard-port', relay.dashboard_port);
    if (stopBtn) stopBtn.style.display = relay.running ? 'inline-block' : 'none';
    statusEl.innerHTML = buildRelayStatusHtml(relay);
}

// Pure: form values -> `relay` action payload (defaults match app.js originals).
export function buildRelayStartPayload({ token, host, bindAddr, bindPort, vhostPort, dashboardPort, allowPorts }) {
    return {
        relay_token: token,
        relay_subdomain_host: host,
        relay_bind_addr: bindAddr || '0.0.0.0',
        relay_bind_port: bindPort || 7000,
        relay_vhost_http_port: vhostPort || 80,
        relay_dashboard_port: dashboardPort || 0,
        relay_allow_ports: allowPorts,
    };
}

// Q25-03 (e) (22.9-06): one-line Spanish copy + pure builder for the relay
// activation confirm dialog. Ports come from the form, which renderRelay
// prefills from the persisted relay_config when the relay is not running —
// so confirming lists the persisted bind/vhost ports, never invented state.
export const WARN_RELAY_EXPOSE = 'Este relay expone estos puertos a Internet. Solo continúa si sabes lo que haces.';
export function buildRelayConfirmMessage({ bindAddr, bindPort, vhostPort, allowPorts }) {
    const ports = ['bind ' + (bindAddr || '0.0.0.0') + ':' + (bindPort || 7000), 'vhost :' + (vhostPort || 80)];
    if (allowPorts) ports.push('adicionales: ' + allowPorts);
    return WARN_RELAY_EXPOSE + ' Puertos: ' + ports.join(', ') + '.';
}
