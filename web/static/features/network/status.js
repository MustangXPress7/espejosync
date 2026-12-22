/**
 * Network Feature - Status module (22.9-05)
 * Pure network-status builders + topbar indicator renderer, extracted from app.js.
 * Every label derives from the /api/network/status payload; nothing invented.
 */

// Pure escape for strings that reach innerHTML: the canonical complete
// escapeHtml from lib/escape.js (24.14-01), re-exported for existing
// consumers/tests of this module.
import { escapeHtml } from '../../lib/escape.js';
import { t, getLocale } from '../../lib/i18n.js';
export { escapeHtml };

// Pure: (mode, healthy) -> indicator label. Kept as a fallback copy
// only; the canonical label now comes from active_route.label (D-08).
export function networkStatusText(mode, healthy) {
    switch (mode) {
        case 'LAN':
            return healthy ? t('network.status_lan_ok') : t('network.status_lan_no_ip');
        case 'Tailcat':
            return healthy ? t('network.status_tailcat_ok') : t('network.status_tailcat_reconnecting');
        case 'Relay':
            return healthy ? t('network.status_relay_ok') : t('network.status_relay_no_connection');
        default:
            return t('network.status_unknown');
    }
}

// Pure: the single canonical view the three renders share. Nothing is derived
// from addresses or from a client regex — the backend owns the route truth.
export function activeRouteView(data) {
    const route = data && data.active_route ? data.active_route : null;
    return {
        id: route && route.id ? String(route.id) : 'unknown',
        state: route && route.state ? String(route.state) : 'down',
        healthy: !!(route && route.healthy),
        label: route && route.label ? String(route.label) : t('network.status_unknown'),
        reason: route && route.reason ? String(route.reason) : '',
    };
}

// Translate known backend-provided route labels/reasons to the active locale.
// Backend may send Spanish labels; keep the original as fallback.
const BACKEND_LABEL_ES_TO_KEY = {
    'Conectado (LAN)': 'network.status_lan_ok',
    'Conectado (Tailcat)': 'network.status_tailcat_ok',
    'Conectado (Relay)': 'network.status_relay_ok',
    'Sin IP': 'network.status_lan_no_ip',
    'Reconectando...': 'network.status_tailcat_reconnecting',
    'Sin conexi?n': 'network.status_relay_no_connection',
    'Desconocido': 'network.status_unknown',
};
const BACKEND_REASON_ES_TO_KEY = {
    'comprobado localmente': 'network.reason_checked_locally',
    'ruta local disponible': 'network.reason_local_route_available',
};
export function translateNetworkLabel(label, routeId, routeHealthy, data) {
    const key = BACKEND_LABEL_ES_TO_KEY[String(label || '').trim()];
    if (key) return t(key);
    if (label) return String(label);
    const idToMode = { lan: 'LAN', tailcat: 'Tailcat', relay: 'Relay' };
    const mode = idToMode[routeId];
    if (mode) return networkStatusText(mode, routeHealthy);
    return t('network.status_unknown');
}
export function translateNetworkReason(reason) {
    const key = BACKEND_REASON_ES_TO_KEY[String(reason || '').trim()];
    if (key) return t(key);
    return reason || '';
}

// Pure: RFC3339 -> localized string (same semantics as the app.js original).
export function formatStatusLastCheck(iso) {
    const date = new Date(iso);
    return date.toLocaleString(getLocale());
}

// 23.17.1 (A5/T-23.17.1-01): buildStatusDetailsHtml was removed. Arbitrary
// `details` keys must never be turned into HTML; the modal paints only the
// escaped canonical label and the short backend reason.

// Module-owned last snapshot (replaces window._lastUnifiedStatus).
let lastUnifiedStatus = null;

export function getLastUnifiedStatus() {
    return lastUnifiedStatus;
}

// DOM: the ONLY render of the network label. Topbar and modal read this same
// snapshot; the menu copies the painted text (app.js syncMenuConnectionState).
export function updateNetworkStatusIndicator(data) {
    const indicator = document.getElementById('net-status-indicator');
    const dot = document.getElementById('topbar-net-status-dot');
    const text = document.getElementById('topbar-net-status-text');

    if (!indicator || !dot || !text) return;

    // Remove existing mode classes — DERP/direct are gone from the payload
    // and from the client (D-10).
    indicator.classList.remove('lan', 'tailcat', 'relay', 'error');

    const view = activeRouteView(data);
    const cssClass = ['lan', 'tailcat', 'relay'].includes(view.id) ? view.id : 'error';
    indicator.classList.add(cssClass);

    // Escaped label at the render boundary. Translate known backend labels;
    // keep backend label as fallback to preserve the original semantics.
    const displayLabel = translateNetworkLabel(view.label, view.id, view.healthy, data);
    const displayReason = translateNetworkReason(view.reason);
    text.innerHTML = escapeHtml(displayLabel);
    indicator.setAttribute('title', displayReason || displayLabel);

    // Store the raw snapshot for the modal (the indicator is the click target).
    lastUnifiedStatus = data;
}

// ---------------------------------------------------------------------------
// Q25-03 security warnings (22.9-06). Every condition reads ONLY the
// /api/network (+ readiness) payload — never client-invented state (D-11/D-12).
// Copy is single-sourced here; the owner reviews tone without touching
// conditions.
// ---------------------------------------------------------------------------

// One-line Spanish copy with an action (owner-review pending).
export const WARN_PLAIN_HTTP = t('network.warn_plain_http');
export const WARN_TUNNEL_CLEARTEXT = t('network.warn_tunnel_cleartext');
export const WARN_DERP_LIMITED = t('network.warn_derp_limited');

// The backend emits `tls` as bool, but '' / '0' / 0 / absent all mean
// inactive too (Q25-03 boundary assumption, verified in the smoke).
export function isTlsInactive(tls) {
    return tls === false || tls === 0 || tls === '' || tls === '0' || tls === 'false' || tls == null;
}

// Q25-03 TLS warnings read published /api/network fields directly. These are
// security notices, NOT transport deciders: the single route label comes from
// active_route only (D-08). The old named deciders were removed so no consumer
// can re-derive the visible route from a URL or an address.
function tailcatServing(data) {
    return !!(data && data.tailcat_enabled);
}

// (a) plain HTTP with no tunnel/relay serving: credentials are readable.
export function showPlainHttpWarning(data) {
    return isTlsInactive(data ? data.tls : undefined) && !tailcatServing(data);
}

// (b) tunnel active without HTTPS: credentials travel in the clear.
export function showTunnelCleartextWarning(data) {
    return tailcatServing(data) && isTlsInactive(data ? data.tls : undefined);
}

// (c) tailcat limited: fires on the payload's tailcat_error text mentioning
// DERP / rate-limit (the only error vocabulary the backend emits for the
// embedded tunnel — see tailcat.go Snapshot sources). Any other error keeps
// the generic 'Error: ...' hint and does NOT show the DERP copy.
export function showDerpLimitedWarning(data) {
    const err = data && data.tailcat_error ? String(data.tailcat_error) : '';
    return err !== '' && /derp|rate.?limit|l[ií]mite|retransm/i.test(err);
}

// DOM: toggle the three warning boxes from a /api/network payload.
// Depends only on document + payload. Returns {id: visible} for smoke.
export function paintSecurityWarnings(data) {
    const pairs = [
        ['warn-plain-http', t('network.warn_plain_http'), showPlainHttpWarning(data)],
        ['warn-tunnel-cleartext', t('network.warn_tunnel_cleartext'), showTunnelCleartextWarning(data)],
        ['warn-derp-limited', t('network.warn_derp_limited'), showDerpLimitedWarning(data)],
    ];
    const result = {};
    for (const [id, copy, visible] of pairs) {
        const box = typeof document !== 'undefined' ? document.getElementById(id) : null;
        if (box) {
            box.hidden = !visible;
            if (visible) {
                const label = box.querySelector('.lan-mode-badge') || box;
                label.textContent = copy;
            }
        }
        result[id] = visible;
    }
    return result;
}
