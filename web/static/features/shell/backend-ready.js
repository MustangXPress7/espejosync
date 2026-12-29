import { t } from '../../lib/i18n.js';
// 24.14-07: backend-readiness splash polling, moved verbatim from app.js.
// Polls /api/health with exponential backoff until 200 (all subsystems ready).
// The splash screen in index.html is shown by default; this hides it on success.
// Hardened with: defensive DOM queries, robust response parsing, 60s hard timeout, error logging.

export async function waitForBackendReady() {
    const splash = document.getElementById('splash-screen');
    const messageEl = document.getElementById('splash-message');
    const subsystemsEl = document.getElementById('splash-subsystems');
    const delays = [1000, 2000, 4000, 8000]; // exponential backoff in ms
    const maxDelay = 30000; // cap at 30s
    const deadline = Date.now() + 60000; // hard 60s timeout
    const attemptTimeoutMs = 10000; // bound each health probe so a stalled fetch can't hang past deadline

    let attempt = 0;
    let subsystemsShown = false;
    while (true) {
        // Hard timeout: force-hide splash and continue app initialization
        if (Date.now() > deadline) {
            console.error('[waitForBackendReady] Hard timeout reached after 60s — forcing splash hide');
            if (splash) splash.classList.add('hidden');
            return;
        }

        const controller = new AbortController();
        const timer = setTimeout(() => controller.abort(), attemptTimeoutMs);
        try {
            const resp = await fetch('/api/health', { credentials: 'same-origin', signal: controller.signal });
            if (resp.ok) {
                // 200 = all subsystems ready (db_ok, storage_ok, network_ok, gate_ok, http_ok)
                // Mark all as ready, then fade out
                updateSubsystemStatus('db', true);
                updateSubsystemStatus('storage', true);
                updateSubsystemStatus('network', true);
                updateSubsystemStatus('gate', true);
                updateSubsystemStatus('http', true);
                // Brief pause to show all green, then fade out
                await new Promise(r => setTimeout(r, 300));
                if (splash) splash.classList.add('hidden');
                return;
            }
            // 503 = degraded, update individual subsystem indicators
            let data = {};
            try {
                data = await resp.json();
            } catch (parseErr) {
                console.error(`[waitForBackendReady] Attempt ${attempt + 1}: JSON parse error`, parseErr);
                data = {};
            }
            // Defensive: if response missing expected keys, treat as degraded
            const expectedKeys = ['db_ok', 'storage_ok', 'network_ok', 'gate_ok', 'http_ok'];
            const hasExpectedKeys = expectedKeys.every(k => k in data);
            if (!hasExpectedKeys) {
                console.warn(`[waitForBackendReady] Attempt ${attempt + 1}: health response missing expected keys`, data);
                data = {};
            }
            if (!subsystemsShown && subsystemsEl) {
                subsystemsEl.style.display = 'flex';
                subsystemsShown = true;
            }
            updateSubsystemStatus('db', data.db_ok);
            updateSubsystemStatus('storage', data.storage_ok);
            updateSubsystemStatus('network', data.network_ok);
            updateSubsystemStatus('gate', data.gate_ok);
            updateSubsystemStatus('http', data.http_ok);
            const failed = [];
            if (data.db_ok === false) failed.push(t('backend.subsystem_db'));
            if (data.storage_ok === false) failed.push(t('backend.subsystem_storage'));
            if (data.network_ok === false) failed.push(t('backend.subsystem_network'));
            if (data.gate_ok === false) failed.push(t('backend.subsystem_gate'));
            if (data.http_ok === false) failed.push(t('backend.subsystem_http'));
            if (messageEl) {
                const detail = failed.length ? ' (' + failed.join(', ') + ')' : '';
                messageEl.textContent = t('backend.starting') + detail;
            }
        } catch (e) {
            // Network error (backend not up yet), abort timeout, or any other caught exception
            console.error(`[waitForBackendReady] Attempt ${attempt + 1}: caught exception`, e);
            if (messageEl) {
                messageEl.textContent = t('backend.starting_connecting');
            }
            // Keep all in checking state
            updateSubsystemStatus('db', null);
            updateSubsystemStatus('storage', null);
            updateSubsystemStatus('network', null);
            updateSubsystemStatus('gate', null);
            updateSubsystemStatus('http', null);
        } finally {
            clearTimeout(timer);
        }

        // Exponential backoff
        const delay = attempt < delays.length ? delays[attempt] : maxDelay;
        await new Promise(r => setTimeout(r, delay));
        attempt++;
    }
}

const SUBSYSTEM_ICON_SVG = {
    ready: '<svg aria-hidden="true" focusable="false" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m8.5 12 2.5 2.5 4.5-5"/></svg>',
    failed: '<svg aria-hidden="true" focusable="false" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m9 9 6 6M15 9l-6 6"/></svg>',
    checking: '<svg aria-hidden="true" focusable="false" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>',
};

export function updateSubsystemStatus(key, ready) {
    const el = document.getElementById('subsystem-' + key);
    const statusEl = document.getElementById('subsystem-' + key + '-status');
    const iconEl = el ? el.querySelector('.splash-subsystem-icon') : null;
    if (!el || !statusEl || !iconEl) return;
    el.classList.remove('ready', 'failed', 'checking');
    if (ready === true) {
        el.classList.add('ready');
        iconEl.innerHTML = SUBSYSTEM_ICON_SVG.ready;
        statusEl.textContent = t('backend.ready');
    } else if (ready === false) {
        el.classList.add('failed');
        iconEl.innerHTML = SUBSYSTEM_ICON_SVG.failed;
        statusEl.textContent = t('backend.failed');
    } else {
        el.classList.add('checking');
        iconEl.innerHTML = SUBSYSTEM_ICON_SVG.checking;
        statusEl.textContent = t('backend.checking');
    }
}
