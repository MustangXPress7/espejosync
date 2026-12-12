// 24.14-04 (D-24.14-06): network/readiness/TLS bodies and their pollers
// moved verbatim out of app.js. handle + function travel together: each
// poller owns its interval handle in this module and clears it before
// restarting (same intervals/gates as before, D-24.14-07). The shell still
// orchestrates the Q6 boot order and only invokes the imported start*
// functions at step 12 (after syncServerMode). No new interval opens here.

import { apiRaw } from '../../core/api.js';
import { copyToClipboard } from '../../core/clipboard.js';
import { escapeHtml } from '../../lib/escape.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { showToast } from '../../ui/toast.js';
import { trapFocus } from '../../ui/modal-dropdown.js';
import { renderRelay } from './relay.js';
import { updateNetworkStatusIndicator, getLastUnifiedStatus, formatStatusLastCheck, paintSecurityWarnings } from './status.js';
import { activeTabId } from '../ui/app-tabs.js';
import { loadDashboard } from '../projects/projects-dashboard.js';

// 24.14-04 Task 1 transitional bridge: loadContacts still lives in app.js
// until Task 2 moves the users domain; it crosses via the pre-existing
// window.loadContacts assignment (dies with that slice in Task 2).
function loadContactsBridge() {
    const w = (typeof window !== 'undefined') ? window : null;
    return (w && typeof w.loadContacts === 'function') ? w.loadContacts() : Promise.resolve();
}

let readinessPollInterval = null;
let networkStatusPollInterval = null;
let dashboardPollInterval = null;

// Network
export async function loadNetwork() {
    try {
        const response = await apiRaw('/api/network');
        const data = await response.json();
        // Local read of the published mode field for the invite-host hint only;
        // never dumped into a visible element (D-12/A5).
        const networkMode = data['mode'];

        const statusDot = document.getElementById('net-status-dot');
        const statusText = document.getElementById('net-status-text');
        if (statusDot) statusDot.className = 'net-status-row-indicator ok';
        if (statusText) statusText.textContent = 'Servidor activo';

        document.getElementById('net-lan-ip').textContent = data.lan_ip || '---';
        const urlEl = document.getElementById('net-external-url');
        if (data.external_url) {
            urlEl.innerHTML = `<a href="${data.external_url}" target="_blank" style="color:var(--accent)">${data.external_url}</a>`;
        } else {
            urlEl.textContent = '---';
        }

        // 0.10.3 — LAN invite host override (Tailscale): refresh the persisted
        // value, the effective host and a short hint on where it comes from.
        const inviteHostInput = document.getElementById('lan-invite-host');
        if (inviteHostInput) {
            const saved = data.lan_invite_host || '';
            if (inviteHostInput.value !== saved || document.activeElement !== inviteHostInput) {
                inviteHostInput.value = saved;
            }
            const hint = document.getElementById('invite-host-hint');
            const dot = document.getElementById('invite-host-dot');
            if (hint) {
                const eff = data.invite_host ? data.invite_host : '';
                if (networkMode === 'lan') {
                    hint.textContent = saved
                        ? `Puesto a mano: los colaboradores usan "${saved}".`
                        : `Automático: ahora mismo "${eff}". Si usas Tailscale y necesitas una URL fija, escribe aquí el hostname del tailnet (p.ej. maquina.tailnet.ts.net).`;
                } else {
                    hint.textContent = 'Solo aplica en modo LAN (sin túnel de internet activo).';
                }
                hint.style.color = 'var(--text-secondary)';
            }
            if (dot) dot.className = saved ? 'net-status-row-indicator ok' : 'net-status-row-indicator';
        }

        // 23.17.1 (A10): the tunnel-activity decider and its dependent raw-URL
        // branches were removed. The active route is published by the backend
        // as active_route.label and painted by status.js only.

        // 0.10.3 — embedded tailcat tunnel status (control-plane-free, embeds
        // a capability address for collaborators behind NAT).
        const tcStatus = document.getElementById('net-tailcat-status-text');
        const tcAddr = document.getElementById('net-tailcat-addr');
        const tcBtn = document.getElementById('btn-toggle-tailcat');
        const tcHint = document.getElementById('net-tailcat-hint');
        if (tcStatus) {
            const tcOn = !!data.tailcat_enabled;
            tcStatus.textContent = tcOn ? 'Activo' : (data.tailcat_addr ? 'Detenido (misma dirección)' : 'Inactivo');
            tcStatus.style.color = tcOn ? 'var(--accent)' : 'var(--text-secondary)';
        }
        if (tcAddr) tcAddr.value = data.tailcat_addr || '';
        if (tcBtn) {
            const tcOn = !!data.tailcat_enabled;
            tcBtn.textContent = tcOn ? 'Detener' : 'Iniciar';
            tcBtn.className = tcOn ? 'btn btn-sm btn-danger net-internet-btn' : 'btn btn-sm btn-primary net-internet-btn';
        }
        if (tcHint) {
            if (data.tailcat_error) {
                tcHint.textContent = 'Error: ' + data.tailcat_error;
                tcHint.style.color = 'var(--danger, #f44336)';
            } else if (data.tailcat_addr) {
                // 23.18-15 (INV-14): the route is automatic; no manual step to ask for.
                tcHint.textContent = 'Tailcat activo: la ruta se elige automáticamente desde la invitación firmada.';
                tcHint.style.color = 'var(--text-secondary)';
            } else {
                tcHint.textContent = 'Crea un túnel Tailcat embebido (sin cuenta, sin instalación) para permitir la colaboración desde Internet.';
                tcHint.style.color = 'var(--text-secondary)';
            }
        }

        const tlsDot = document.getElementById('tls-badge-dot');
        const tlsInline = document.getElementById('tls-badge-inline');
        if (data.tls) {
            if (tlsDot) tlsDot.className = 'net-status-row-indicator ok';
            if (tlsInline) { tlsInline.textContent = 'Activo'; tlsInline.style.color = 'var(--accent)'; }
        } else {
            if (tlsDot) tlsDot.className = 'net-status-row-indicator';
            if (tlsInline) { tlsInline.textContent = 'Inactivo'; tlsInline.style.color = 'var(--text-secondary)'; }
        }


        // 23.17.1 (A2/A10): the raw tunnel-status dump, the FRP/Pangolin
        // branches and the LAN-only notice/assistant gate are gone. Route truth
        // comes from active_route; no transport is derived from a URL here.

        renderRelay(data.relay);

        paintSecurityWarnings(data);


    } catch (e) { console.error('Network error:', e); }
    loadTLSStatus();
    loadFirewallDiagnostics();
    loadReadiness();
    
    // 27c-gap: load unified network status for topbar indicator
    loadUnifiedStatus();


    // 22.5-A1: load contacts in the Conexiones tab
    loadContactsBridge();

    // D-17: the role sync runs once at boot after the views are mounted, never
    // here. Re-running it from loadNetwork() repainted owner columns mid-flight.
}

// 27c-gap: Unified network status for topbar indicator and modal. The backend
// owns the route truth (active_route); pass the raw payload to the only renderer.
export async function loadUnifiedStatus() {
    try {
        const response = await apiRaw('/api/network/status');
        const data = await response.json();
        updateNetworkStatusIndicator(data);
    } catch (e) {
        console.error('Unified status error:', e);
        // Show error state on indicator
        const indicator = document.getElementById('net-status-indicator');
        if (indicator) {
            indicator.className = 'net-status-indicator error';
            const dot = document.getElementById('topbar-net-status-dot');
            const text = document.getElementById('topbar-net-status-text');
            if (dot) dot.style.background = 'var(--error)';
            if (text) { text.textContent = 'Error de red'; text.style.color = 'var(--error)'; }
        }
    }
}

export function showNetworkStatusModal() {
    const data = getLastUnifiedStatus();
    if (!data) return;
    
    const modal = document.getElementById('network-status-modal');
    if (!modal) return;
    
    // Update modal content from the same canonical route the topbar paints.
    // No raw mode/details dump: the backend owns the label and the reason (D-12/A5).
    const active_route = (data && data.active_route) ? data.active_route : {};
    const modeEl = document.getElementById('net-modal-mode');
    const healthyEl = document.getElementById('net-modal-healthy');
    const lastCheckEl = document.getElementById('net-modal-lastcheck');
    const fallbacksEl = document.getElementById('net-modal-fallbacks');
    const detailsEl = document.getElementById('net-modal-details');

    if (modeEl) {
        modeEl.textContent = escapeHtml(active_route.label || 'Desconocido');
        if (active_route.reason) modeEl.title = escapeHtml(active_route.reason);
    }
    if (healthyEl) {
        healthyEl.textContent = data.healthy ? 'Saludable' : 'Con problemas';
        healthyEl.style.color = data.healthy ? 'var(--success)' : 'var(--error)';
    }
    if (lastCheckEl) {
        // Format RFC3339 to readable
        lastCheckEl.textContent = formatStatusLastCheck(data.last_check);
    }
    if (fallbacksEl) fallbacksEl.textContent = data.fallback_count ?? 0;
    
    // Short backend reason only — never build HTML from arbitrary detail keys.
    if (detailsEl) {
        const reason = active_route.reason || '';
        detailsEl.textContent = reason;
        detailsEl.style.display = reason ? 'block' : 'none';
    }

    modal.classList.add('active');
    trapFocus(modal);
}

export async function refreshNetworkStatus() {
    await loadUnifiedStatus();
    showToast('Estado actualizado', 'info');
}

export async function forceNetworkReconnect() {
    // Cut the tunnel; the single dialer falls back to the LAN route.
    try {
        await networkAction('stop');
        showToast('Túnel desconectado: ahora se usa la ruta LAN. Para volver a Internet, inicia el túnel desde Conexión.', 'info');
        await loadUnifiedStatus();
    } catch (e) {
        showToast('Error al desconectar el túnel', 'error');
    }
}

export async function loadTLSStatus() {
    try {
        const resp = await apiRaw('/api/network/transport');
        if (!resp.ok) return;
        const data = await resp.json();
        const badge = document.getElementById('tls-badge');
        const badgeInline = document.getElementById('tls-badge-inline');
        const regenBtn = document.getElementById('btn-tls-regenerate');
        const dlBtn = document.getElementById('btn-tls-download-ca');
        const customDiv = document.getElementById('tls-custom-certs');
        
        function setTLS(ok) {
            if (badge) {
                badge.textContent = ok ? 'TLS: ✅' : 'TLS: ❌';
                badge.style.background = ok ? 'rgba(76,175,80,0.2)' : 'rgba(244,67,54,0.2)';
                badge.style.color = ok ? '#4caf50' : '#f44336';
                badge.style.border = ok ? '1px solid #4caf50' : '1px solid #f44336';
            }
            if (badgeInline) {
                badgeInline.textContent = ok ? 'Activo' : 'Inactivo';
                badgeInline.style.color = ok ? 'var(--success, #4caf50)' : 'var(--danger, #f44336)';
            }
            if (ok) {
                if (regenBtn) regenBtn.classList.remove('u-js-hidden'); regenBtn.style.display = '';
                if (dlBtn) dlBtn.classList.remove('u-js-hidden'); dlBtn.style.display = '';
                if (customDiv) customDiv.style.display = 'block';
            }
        }

        try {
            const caResp = await apiRaw('/api/cert/ca');
            if (caResp.status === 404) {
                setTLS(false);
            } else {
                setTLS(caResp.ok);
            }
        } catch (_) {
            setTLS(false);
        }
    } catch (_) { /* ignore */ }
}

export async function regenerateTLSCert() {
    if (!await ConfirmationModal.show('¿Regenerar certificado TLS autofirmado? Esto invalidará el certificado actual.')) return;
    const btn = document.getElementById('btn-tls-regenerate');
    const orig = btn.textContent;
    btn.textContent = 'Regenerando...';
    btn.disabled = true;
    try {
        const resp = await apiRaw('/api/network/tls/regenerate', { method: 'POST' });
        if (resp.ok) {
            showToast('Certificado TLS regenerado', 'success');
            loadTLSStatus();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || 'desconocido'), 'error');
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        btn.textContent = orig;
        btn.disabled = false;
    }
}

export async function downloadCACert() {
    try {
        const resp = await apiRaw('/api/cert/ca');
        if (!resp.ok) {
            if (resp.status === 404) {
                showToast('CA no disponible (TLS deshabilitado)', 'info');
                return;
            }
            throw new Error('No se pudo descargar CA');
        }
        const blob = await resp.blob();
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = 'ca.pem';
        a.click();
        URL.revokeObjectURL(url);
        showToast('CA descargado como ca.pem', 'success');
    } catch (e) {
        showToast('Error descargando CA: ' + e.message, 'error');
    }
}

export async function saveCustomTLSCerts(btnEl) {
    const cert = document.getElementById('tls-cert-input').value.trim();
    const key = document.getElementById('tls-key-input').value.trim();
    if (!cert || !key) {
        showToast('Certificado y clave son requeridos', 'warning');
        return;
    }

    // Basic PEM format validation
    if (!cert.includes('-----BEGIN CERTIFICATE-----')) {
        showToast('El certificado debe comenzar con -----BEGIN CERTIFICATE-----', 'warning');
        return;
    }
    if (!key.includes('-----BEGIN PRIVATE KEY-----') && !key.includes('-----BEGIN RSA PRIVATE KEY-----')) {
        showToast('La clave privada debe comenzar con -----BEGIN PRIVATE KEY----- o -----BEGIN RSA PRIVATE KEY-----', 'warning');
        return;
    }

    const btn = btnEl || null;
    const orig = btn ? btn.textContent : '';
    if (btn) { btn.textContent = 'Guardando...'; btn.disabled = true; }

    try {
        const resp = await apiRaw('/api/network/tls/custom', {
            method: 'PUT',
            body: JSON.stringify({ cert_pem: cert, key_pem: key })
        });
        if (resp.ok) {
            showToast('Certificados personalizados guardados. Reinicia el servidor para aplicar.', 'success');
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || 'No se pudo guardar'), 'error');
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        if (btn) { btn.textContent = orig; btn.disabled = false; }
    }
}

export async function loadFirewallDiagnostics() {
    try {
        const resp = await apiRaw('/api/network/firewall-status');
        if (!resp.ok) return;
        const d = await resp.json();

        const rulesEl = document.getElementById('diag-firewall-rules');
        const profileEl = document.getElementById('diag-network-profile');
        const elevEl = document.getElementById('diag-elevated');
        const discEl = document.getElementById('diag-discovery');
        const hintEl = document.getElementById('firewall-hint');

        if (rulesEl) rulesEl.textContent = d.rules_exist ? 'Reglas OK' : 'Sin reglas';
        if (profileEl) {
            if (d.network_profile === 'private') profileEl.textContent = 'Privada (OK)';
            else if (d.network_profile === 'public') profileEl.textContent = 'Pública (puede bloquear)';
            else if (d.network_profile === 'domain') profileEl.textContent = 'Dominio';
            else profileEl.textContent = d.network_profile || 'Desconocido';
            profileEl.style.color = d.network_profile === 'private' ? 'var(--success, #4caf50)' : 'var(--warning, #ff9800)';
        }
        if (elevEl) {
            elevEl.textContent = d.is_elevated ? 'Admin (OK)' : 'No admin';
            elevEl.style.color = d.is_elevated ? 'var(--success, #4caf50)' : 'var(--danger, #ef5350)';
        }
        if (discEl) discEl.textContent = 'Activo (multi cast + broadcast + HTTP)';

        // Hint contextual
        if (hintEl) {
            if (!d.rules_exist && d.is_elevated) {
                hintEl.innerHTML = 'Pulsa "Agregar Regla Firewall" para permitir conexiones entrantes.';
            } else if (!d.rules_exist && !d.is_elevated) {
                hintEl.innerHTML = 'No tienes permisos de admin. Opciones:<br>' +
                    '1. Cierra el programa, haz clic derecho &gt; "Ejecutar como administrador" y pulsa el botón.<br>' +
                    '2. O manualmente en cmd como admin: <code>netsh advfirewall firewall add rule name=EspejoSync dir=in action=allow protocol=tcp localport=' + d.port + ' program="' + (d.exe_path || 'C:\\ruta\\espejosync.exe') + '"</code>';
            } else if (d.rules_exist) {
                hintEl.innerHTML = 'Firewall configurado correctamente. Si el colaborador no conecta, revisa que ambos estén en la misma red y que la red sea "Privada".';
            }
        }
    } catch (e) { console.error('Firewall diag error:', e); }
}

const READINESS_CHECK_LABELS = {
    tls_active: 'TLS activo',
    ca_installed: 'Certificado CA instalado',
    firewall_rules_exist: 'Reglas de firewall',
    invite_url_ok: 'Enlace de invitación',
    lan_ip: 'IP local visible',
    domain_configured: 'Dominio propio configurado',
    domain_expiring: 'Dominio por renovar (< 120 días)',
    domain_expired: 'Dominio expirado',
    frp_port_ok: 'Puerto 7000 accesible',
    frp_port_fail: 'Puerto 7000 no accesible',
    // 18-03 (D-18-11): Cloudflare credential chip labels — fed by the
    // cf_credentials_valid payload built in 18-02 (validateCredentialsJSON).
    cf_credentials_ok: 'Credenciales válidas',
    cf_credentials_missing: 'Falta credentials.json',
};

// Single source of truth for the readiness summary (D-06/D-07/D-16-10): the SAME derivation
// and label list feeds the Conexión panel "Falta:" line and the dashboard banner chips.
// checks are the raw per-row diagnostics; blocked/missing derive from the 4 blocking
// clauses of the frozen ready formula (network.go:1685-1687: (!tlsActive || caInstalled ||
// caStatus == "skipped") && (fwExist || !elev) && inviteOK && lanIP != "") so a healthy LAN
// install (TLS off, process non-elevated) never reports false pending steps. d.ready is ALWAYS
// backend truth (T-14-19) — this helper never recomputes ready.
// domain_configured is an informational check (D-16-10): true if tunnel_hostname is set
// OR tunnel is active with a tunnel_url that includes the tunnel_hostname. It does NOT
// block ready but appears as a chip in the amber banner when false.
// 16-05 (OQ-13): domain_expiring/domain_expired are informational checks derived from
// server-computed tunnel_hostname_expiring/tunnel_hostname_expired. When expired,
// domain_configured is overridden to false (the hostname no longer counts as configured).
export function computeReadinessSummary(d) {
    const checks = {
        tls_active: !!d.tls_active,
        ca_installed: !!(d.ca_installed || d.ca_status === 'skipped'),
        firewall_rules_exist: !!(d.firewall_rules_exist || !d.is_elevated),
        invite_url_ok: !!d.invite_url_ok,
        lan_ip: !!d.lan_ip,
        // 16-05 (OQ-13): informational expiry checks (never block ready)
        domain_expiring: !!d.tunnel_hostname_expiring,
        domain_expired: !!d.tunnel_hostname_expired,
    };

    // D-16-10: domain_configured = tunnel_hostname set OR (tunnel_active AND tunnel_url includes tunnel_hostname)
    // 16-05: overridden to false when expired (expired hostname doesn't count as configured)
    let domainConfigured = !d.tunnel_hostname_expired &&
                           (!!(d.tunnel_hostname && d.tunnel_hostname.length > 0) ||
                            !!(d.tunnel_active && d.tunnel_url && d.tunnel_hostname && d.tunnel_url.includes(d.tunnel_hostname)));
    // 18-01 (D-18-16): for provider=frp a failing (and required) port check
    // forces domain_configured false — the tunnel cannot serve without port
    // 7000 open regardless of the hostname record.
    if (d.tunnel_provider === 'frp' && d.require_frp_port_check && d.frp_port_accessible === false) {
        domainConfigured = false;
    }
    checks.domain_configured = domainConfigured;
    // 18-01 (D-18-16): informational FRP port check — true for non-FRP
    // providers or when the probe did not fail; NEVER pushed to blocked.
    checks.frp_port = (d.tunnel_provider !== 'frp' || d.frp_port_accessible !== false);
    // 18-03 (D-18-11): informational Cloudflare credential check — true for
    // non-cloudflared providers or when the saved credentials validated
    // (cf_credentials_valid from 18-02); NEVER pushed to blocked. It feeds the
    // #readiness-panel rows only (the banner chips are gone since 22.11-04).
    checks.cf_credentials = (d.tunnel_provider !== 'cloudflared' || d.cf_credentials_valid === true);

    const blocked = [];
    // Clause 1: (!tls_active || ca_installed || ca_status == 'skipped') — implies tls_active=true
    if (!(!d.tls_active || d.ca_installed || d.ca_status === 'skipped')) blocked.push('ca_installed');
    // Clause 2: (fwExist || !elev) — implies is_elevated=true
    if (!(d.firewall_rules_exist || !d.is_elevated)) blocked.push('firewall_rules_exist');
    // Clause 3: inviteOK
    if (!d.invite_url_ok) blocked.push('invite_url_ok');
    // Clause 4: lanIP != ""
    if (!d.lan_ip) blocked.push('lan_ip');
    // Note: domain_configured/domain_expiring/domain_expired are NOT added to blocked — informational only

    return {
        ready: !!d.ready,
        checks,
        blocked,
        missing: blocked.map(key => READINESS_CHECK_LABELS[key] || key),
    };
}

// 22.11-04 (D-03): renderReadinessBanner + chip Re-chequear/jump helpers deleted with the banner.


export function readinessCaLabel(status) {
    switch (status) {
        case 'installed': return 'instalado';
        case 'skipped': return 'no aplica';
        case 'failed': return 'falló — reintentar';
        case 'installing': return 'instalando…';
        default: return '';
    }
}

// 18-03 (D-18-10): optional force flag — true issues readiness?force=true
// (18-01 backend contract, re-caches the probe result). This function is the
// SINGLE render path for the banner: the 5s poll and the chip Re-chequear
// buttons both funnel through it (one code path for both).
export async function loadReadiness(force = false) {
    try {
        const url = force ? '/api/network/readiness?force=true' : '/api/network/readiness';
        const resp = await apiRaw(url);
        if (!resp.ok) {
            const summary = document.getElementById('readiness-summary');
            if (summary) summary.textContent = 'No se pudo comprobar el estado';
            return;
        }
        const d = await resp.json();

        const title = document.getElementById('readiness-title');
        const summary = document.getElementById('readiness-summary');
        if (title) {
            if (d.ready) {
                title.textContent = 'Listo para colaborar';
                title.style.color = 'var(--success, #4caf50)';
            } else {
                title.textContent = 'Faltan pasos';
                title.style.color = 'var(--error, #ef4444)';
            }
        }

        const { checks, missing } = computeReadinessSummary(d);

        document.querySelectorAll('#readiness-checks li[data-check]').forEach(li => {
            const key = li.dataset.check;
            const ok = checks[key] === true;
            li.classList.toggle('ok', ok);
            li.classList.toggle('missing', !ok);
        });

        const caDetail = document.getElementById('readiness-ca-detail');
        if (caDetail) caDetail.textContent = readinessCaLabel(d.ca_status);

        if (summary) {
            if (d.ready) {
                summary.textContent = 'El nodo puede recibir colaboraciones.';
            } else if (missing.length > 0) {
                summary.textContent = 'Falta: ' + missing.join(', ') + '.';
            } else {
                summary.textContent = 'Reinicia EspejoSync para aplicar el cambio de HTTPS.';
            }
        }

        // TLS toggle row: enable/disable HTTPS with restart_required contract
        const toggleRow = document.getElementById('tls-toggle-row');
        const enableBtn = document.getElementById('btn-tls-enable');
        const disableBtn = document.getElementById('btn-tls-disable');
        const restartBadge = document.getElementById('tls-restart-badge');
        if (toggleRow && enableBtn && disableBtn) {
            toggleRow.hidden = false;
            const pending = !!d.tls_pending_restart;
            if (restartBadge) restartBadge.hidden = !pending;
            enableBtn.style.display = (pending || d.tls_active) ? 'none' : '';
            disableBtn.style.display = (pending || !d.tls_active) ? 'none' : '';
        }

        // Admin hint: rules missing but process not elevated -> needs_admin (D-02)
        const adminHint = document.getElementById('readiness-admin-hint');
        if (adminHint) {
            const showHint = !d.firewall_rules_exist && !d.is_elevated;
            adminHint.hidden = !showHint;
            if (showHint) {
                adminHint.textContent = 'Las reglas de firewall no se aplicaron automáticamente: ejecuta la app como administrador o usa "Agregar Regla Firewall".';
            } else {
                adminHint.textContent = '';
            }
        }

        // Firewall auto-attempt diagnostic line (W3: nothing invisible)
        const fwAttempt = document.getElementById('readiness-fw-attempt');
        if (fwAttempt) {
            const fwText = {
                ok: 'Firewall configurado automáticamente.',
                needs_admin: 'El setup automático de firewall requiere permisos de administrador.',
                error: 'El intento automático de configurar el firewall falló. Agrega la regla manualmente.',
            }[d.firewall_setup_result];
            const showFw = d.firewall_setup_result === 'ok' || d.firewall_setup_result === 'needs_admin' || d.firewall_setup_result === 'error';
            fwAttempt.hidden = !showFw;
            fwAttempt.textContent = showFw ? fwText : '';
            if (showFw) {
                fwAttempt.style.color = d.firewall_setup_result === 'ok' ? 'var(--success, #4caf50)' : 'var(--warning, #fbbf24)';
            } else {
                fwAttempt.style.color = '';
            }
        }
        // 22.11-04 (D-03): banner gone — loadReadiness only paints the
        // Conexión tab panel (#readiness-panel) from this payload.
    } catch (e) { console.error('Readiness error:', e); }
}

export async function networkAction(action, config = null) {
    try {
        const options = { method: 'POST' };
        if (config) {
            options.body = JSON.stringify(config);
        }
        const response = await apiRaw(`/api/network?action=${action}`, options);
        if (response.ok) {
            const data = await response.json().catch(() => ({}));
            await loadNetwork();
            // Friendly success alerts
            if (action === 'tls_enable' || action === 'tls_disable') {
                if (data.restart_required) {
                    showToast(data.message || (action === 'tls_enable' ? 'HTTPS se activará al reiniciar EspejoSync.' : 'HTTPS se desactivará al reiniciar EspejoSync.'), 'info');
                } else {
                    showToast(data.message || 'Configuración HTTPS actualizada.', 'success');
                }
                loadReadiness();
            } else if (action === 'lan') {
                // LAN is the default already; this endpoint just re-confirms the mode.
                if (data.external_url) {
                    showToast(`Modo LAN (por defecto). Tu URL para compartir:\n${data.external_url}`, 'info');
                }
            } else if (action === 'firewall') {
                if (data.needs_admin) {
                    const hint = data.hint || 'Ejecuta como administrador y vuelve a intentarlo.';
                    showToast('No se pudieron agregar las reglas de firewall:\n\n' + hint, 'warning');
                } else {
                    showToast(data.message || `Regla de firewall agregada en el puerto ${data.port}.\nEl colaborador ya debería poder conectarse.`, 'success');
                }
                loadFirewallDiagnostics();
            } else if (action === 'stop') {
                showToast('Tunnel detenido. Has vuelto a modo LAN.', 'info');
            } else if (action === 'internet' && data.tunnel_url === 'Waiting for tunnel URL...') {
                showToast('Tunnel iniciado. Esperando la URL (puede tardar unos segundos)... vuelve a la pestana Red en unos instantes.', 'info');
            } else if (action === 'internet' && data.tunnel_kind === 'named' && data.tunnel_url) {
                showToast(`Túnel nombrado iniciado: ${data.tunnel_url}`, 'success');
            } else if (action === 'frp' && data.tunnel_url === 'Waiting for tunnel URL...') {
                showToast('FRP tunnel iniciado. Esperando la URL del servidor...', 'info');
            } else if (action === 'named_tunnel') {
                showToast(data.message || 'Túnel nombrado guardado. Ya puedes pulsar Exponer servidor.', 'success');
            } else if (action === 'clear_named_tunnel') {
                showToast('Volviste al túnel quick (URL aleatoria trycloudflare.com)', 'info');
            } else if (action === 'relay') {
                showToast('Relay iniciado. Comparte token y dominio base con tus colaboradores.', 'success');
            } else if (action === 'relay_stop') {
                showToast('Relay detenido.', 'info');
            } else if (action === 'set_lan_invite_host') {
                showToast(data.message || 'Host de invitación actualizado.', data.lan_invite_host ? 'success' : 'info');
            } else if (action === 'tailcat') {
                showToast('Túnel Tailcat iniciado. La dirección se incluye en las nuevas invitaciones.', 'success');
            } else if (action === 'tailcat_stop') {
                showToast('Túnel Tailcat detenido (la dirección sigue siendo la misma para los colaboradores).', 'info');
            }
            return true;
        } else {
            let errMsg = 'Error de red';
            let hint = '';
            try {
                const err = await response.json();
                errMsg = err.error || errMsg;
                if (err.output)  errMsg += '\n\n' + err.output;
                if (err.hint)     hint = err.hint;
            } catch (_) {}
            let alertMsg = errMsg;
            if (hint) alertMsg += '\n\n→ ' + hint;
            showToast(alertMsg, 'error');
            return false;
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
        return false;
    }
}


// 0.10.3 — LAN invite host override (Tailscale). Empty host clears it and
// returns to automatic resolution (overlay IP when present, else LAN IP).
export async function saveLanInviteHost() {
    const host = document.getElementById('lan-invite-host')?.value?.trim().toLowerCase().replace(/\.$/, '') || '';
    return await networkAction('set_lan_invite_host', { host });
}


// 0.10.3 — embedded tailcat tunnel controls (network status page).
export async function toggleTailcat() {
    const btn = document.getElementById('btn-toggle-tailcat');
    const stopping = btn && btn.textContent.trim() === 'Detener';
    return await networkAction(stopping ? 'tailcat_stop' : 'tailcat');
}

export function copyTailcatAddr() {
    const input = document.getElementById('net-tailcat-addr');
    if (!input || !input.value) { showToast('Sin dirección tailcat', 'warning'); return; }
    copyToClipboard(input.value)
        .then(() => showToast('Dirección tailcat copiada', 'success'))
        .catch(() => showToast('No se pudo copiar la dirección tailcat', 'error'));
}

export function startReadinessPolling() {
    if (readinessPollInterval) clearInterval(readinessPollInterval);
    // Refresh the readiness panel live, only while the Red tab is visible
    readinessPollInterval = setInterval(() => {
        if (activeTabId === 'conexion') {
            loadReadiness().catch(() => {
                // Auth errors handled by apiRaw() redirect; other errors silently ignored
            });
        }
    }, 5000);
}

// 27c-gap: Network status polling for topbar indicator
// Polls /api/network/status every 10s to keep the indicator fresh
export function startNetworkStatusPolling() {
    if (networkStatusPollInterval) clearInterval(networkStatusPollInterval);
    networkStatusPollInterval = setInterval(() => {
        loadUnifiedStatus().catch(() => {
            // Auth errors handled by apiRaw() redirect; other errors silently ignored
        });
    }, 10000);
}

export function stopNetworkStatusPolling() {
    if (networkStatusPollInterval) {
        clearInterval(networkStatusPollInterval);
        networkStatusPollInterval = null;
    }
}

// 22.5-C1: Dashboard polling for reactive UI
// Polls remote projects and incoming shares every 10s when on dashboard tab
export function startDashboardPolling() {
    if (dashboardPollInterval) clearInterval(dashboardPollInterval);
    dashboardPollInterval = setInterval(() => {
        // 22.10-03: shares also feed Conexiones (conexion tab), not only the dashboard.
        // 22.12-20 (G-22.12-3-10): the poll must repaint the count-bearing cards
        // so pending_count (owner) and incoming_count (remote) badges stay live
        // without an F5. loadRemoteProjects() only painted connection-block
        // presence and discarded incoming_count; loadDashboard() repaints the
        // full card set including both badges. loadIncomingShares() is kept for
        // the pending-invitation toast/badge.
        if (activeTabId === 'dashboard' || activeTabId === 'conexion') {
            loadDashboard().catch(() => {});
            document.dispatchEvent(new CustomEvent('espejo:load-incoming-shares'));
        }
    }, 10000);
}

export function stopDashboardPolling() {
    if (dashboardPollInterval) {
        clearInterval(dashboardPollInterval);
        dashboardPollInterval = null;
    }
}
