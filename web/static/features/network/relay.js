/**
 * Network Feature - Relay module (22.9-05)
 * Pure relay-state builders + relay panel renderer, extracted from app.js.
 * Every branch derives from the /api/network relay payload; nothing invented.
 */

import { t } from '../../lib/i18n.js';
import { escapeText } from '../../lib/escape.js';

// Pure: relay payload -> panel HTML. '' when there is nothing to show.
export function buildRelayStatusHtml(relay) {
    if (!relay) return '';
    if (relay.running) {
        const pid = relay.pid ? ' (pid ' + relay.pid + ')' : '';
        const dash = relay.dashboard_port ? ('http://127.0.0.1:' + relay.dashboard_port) : t('network.relay_disabled');
        let resolvedNote = '';
        if (relay.resolved_addrs && relay.resolved_addrs.length) {
            const domain = escapeText(String(relay.subdomain_host || ''));
            const addrs = escapeText(relay.resolved_addrs.join(', '));
            resolvedNote = '<div class="stat-label" style="color:#e6a23c;margin-top:var(--space-2);">' + escapeText(t('network.relay_dns_warning_title')) + '</div>' +
                '<div class="text-secondary" style="font-size:var(--fs-xs);">' + escapeText(t('network.relay_dns_warning_line1')) + ' <code>' + domain + '</code> → <code>' + addrs + '</code>.<br>' + escapeText(t('network.relay_dns_warning_line1b')) + '</div>' +
                '<div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">' + escapeText(t('network.relay_dns_warning_line2')) + '</div>';
        }
        return '<div class="stat-card">' +
            '<div class="stat-label">' + escapeText(t('network.relay_active')) + pid + '</div>' +
            '<div class="stat-value">' + escapeText(String(relay.bind_addr || '')) + ':' + escapeText(String(relay.bind_port ?? '')) + ' &middot; vhost :' + escapeText(String(relay.vhost_http_port ?? '')) + '</div>' +
            '<div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">' +
            escapeText(t('network.relay_base_domain')) + ': <code>' + escapeText(String(relay.subdomain_host || '')) + '</code><br>' +
            'Token: <code>' + escapeText(String(relay.token || '')) + '</code><br>' +
            'Dashboard: ' + escapeText(dash) + '</div>' + resolvedNote + '</div>';
    } else if (relay.enabled) {
        return '<div class="text-secondary" style="font-size:var(--fs-xs);">' + t('network.relay_configured_pending') + '</div>';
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
    if (allowPorts) ports.push(t('network.relay_additional_ports') + ': ' + allowPorts);
    return t('network.relay_expose_warning') + ' ' + t('network.relay_ports_label') + ': ' + ports.join(', ') + '.';
}
