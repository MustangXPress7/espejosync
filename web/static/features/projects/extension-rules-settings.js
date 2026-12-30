/**
 * extension-rules-settings — menú de reglas por extensión para toda la
 * aplicación, integrado en la sección General del Nodo (23.19-10, tarea 1).
 * esbuild lo inlinea en dist/app.js.
 *
 * Las cuatro reglas canónicas son aceptadas: persistent (marca como recurso
 * protegido), project (clasifica como archivo de proyecto), include y exclude
 * (exclusiones globales). El valor confirmado solo cambia tras un 2xx (INV-12).
 * Un fallo revierte la lista al último estado durable y muestra el error en
 * español.
 */

import { escapeHtml } from '../../lib/escape.js';
import { t } from '../../lib/i18n.js';

export const EXTENSION_RULES_ENDPOINT = '/api/settings/extension-rules';
export const EXTENSION_RULES_SCAN_ENDPOINT = '/api/settings/extension-rules/scan';
// Las cuatro reglas canónicas son aceptadas por la parte global:
// persistent (recurso protegido), project (archivo de proyecto), include y
// exclude (exclusiones globales). Todas se aplican uniformemente a todos los
// proyectos del nodo (INV-16: aislamiento por proyecto, reglas globales).
// UI: include/exclude ocultas (24.21-gap, feedback owner). Backend acepta las 4.
// UI: include/exclude ocultas. 'none' = sin categoria (quita regla).
export const APP_RULES = ['none', 'persistent', 'project'];
const ALL_APP_RULES = ['persistent', 'project', 'include', 'exclude'];
export const APP_RULE_LABELS = {
    none: t('settings.extension_rule_none'),
    persistent: t('server.rule_persistent'),
    project: t('server.rule_project'),
    include: t('server.rule_include'),
    exclude: t('server.rule_exclude'),
};

function ruleLabel(rule) {
    if (rule === 'none' || !rule) return t('settings.extension_rule_none');
    if (rule === 'persistent') return t('server.rule_persistent');
    if (rule === 'project') return t('server.rule_project');
    return APP_RULE_LABELS[rule] || String(rule || '');
}

const VALID_EXT = /^\.[A-Za-z0-9_-]{1,15}$/;

export function normalizeExt(raw) {
    const value = String(raw || '').trim().toLowerCase();
    return VALID_EXT.test(value) ? value : null;
}

export function normalizeAppRule(raw) {
    return ALL_APP_RULES.includes(raw) ? raw : null;
}

export function parseRulesResponse(data) {
    const source = (data && data.rules) || data || {};
    const rules = {};
    Object.keys(source).forEach(rawExt => {
        const rule = normalizeAppRule(source[rawExt]);
        const ext = normalizeExt(rawExt);
        if (rule && ext) rules[ext] = rule;
    });
    return rules;
}

export function buildRulesBody(rules) {
    return { rules: parseRulesResponse(rules) };
}

export function extensionRulesControlHtml(_rules = {}) {
    // GAP-1 (24.21): se retira la entrada manual legacy (input/select/Añadir y listado).
    // Se mantiene solo el acceso a "Reglas de archivos" (escaneo global) como única
    // superficie en settings-general (INV-18: superficie retirada nombrada).
    return `<div class="net-status-block" id="app-extension-rules-block">
    <div class="net-status-row"><span class="net-status-label">${escapeHtml(t('settings.extension_rules_title'))}</span></div>
    <div class="net-status-detail u-flex-wrap u-gap-2">
        <button type="button" id="app-rule-scan" class="btn btn-secondary btn-sm" title="${escapeHtml(t('settings.extension_rule_scan_title'))}">${escapeHtml(t('settings.extension_rule_scan'))}</button>
    </div>
    <p class="text-secondary text-xs mt-1">${escapeHtml(t('settings.extension_rule_scan_hint'))}</p>
</div>`;
}

export function createExtensionRulesController({ root, api, onSaved, onError, initial = {} }) {
    let confirmed = parseRulesResponse(initial);

    function paint(rules) {
        confirmed = parseRulesResponse(rules);
        const list = root && root.querySelector('#app-rules-list');
        if (!list) return;
        const entries = Object.keys(confirmed).sort();
        list.innerHTML = entries.length
            ? entries.map(ext => `
                <li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml(ext)}">
                    <code>${escapeHtml(ext)}</code>
                    <span class="text-secondary">${escapeHtml(ruleLabel(confirmed[ext]))}</span>
                    <button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="${escapeHtml(t('settings.extension_rule_remove_title', { ext }))}">${escapeHtml(t('settings.extension_rule_remove'))}</button>
                </li>`).join('')
            : `<li class="text-secondary">${escapeHtml(t('settings.extension_rule_none'))}</li>`;
    }

    async function save(next) {
        try {
            const resp = await api(EXTENSION_RULES_ENDPOINT, {
                method: 'POST',
                body: JSON.stringify(buildRulesBody(next)),
            });
            if (!resp || !resp.ok) {
                paint(confirmed);
                if (onError) onError('save');
                return null;
            }
            paint(parseRulesResponse(await resp.json()));
            if (onSaved) onSaved();
            return confirmed;
        } catch (e) {
            paint(confirmed);
            if (onError) onError('save');
            return null;
        }
    }

    return {
        async load() {
            try {
                const resp = await api(EXTENSION_RULES_ENDPOINT);
                if (!resp || !resp.ok) return confirmed;
                paint(parseRulesResponse(await resp.json()));
                return confirmed;
            } catch (e) {
                if (onError) onError('load');
                return confirmed;
            }
        },
        add(rawExt, rawRule) {
            const ext = normalizeExt(rawExt);
            const rule = normalizeAppRule(rawRule);
            if (!ext || !rule) {
                if (onError) onError('invalid');
                return Promise.resolve(null);
            }
            const next = { ...confirmed, [ext]: rule };
            return save(next);
        },
        remove(ext) {
            const next = { ...confirmed };
            delete next[normalizeExt(ext) || ext];
            return save(next);
        },
        get confirmed() {
            return confirmed;
        },
    };
}

/**
 * Abre un modal (dialog) con el escaneo global de extensiones en todos los
 * proyectos del nodo. Cada fila muestra la extensión, cuántos archivos hay y
 * en cuántos proyectos aparece, con un select para elegir la regla global que
 * se aplicará. Al confirmar, se escriben todas las reglas seleccionadas a la
 * vez en /api/settings/extension-rules.
 *
 * Diseñado como un modal separable: se inyecta en el DOM al abrirse y se
 * retira al cerrarse, así se puede reutilizar desde cualquier punto de la UI
 * sin ocupar espacio permanente en settings-general.
 *
 * Recibe { api, onSaved, onError } igual que createExtensionRulesController.
 */
export async function openExtensionRulesScanModal({ api, onSaved, onError } = {}) {
    const EXTENSION_RULES_SCAN_ENDPOINT = '/api/settings/extension-rules/scan';

    // Cerrar si ya hay uno abierto
    const existing = document.getElementById('extension-rules-scan-modal');
    if (existing) existing.remove();

    const modalHtml = `
    <dialog id="extension-rules-scan-modal" class="modal" role="dialog" aria-modal="true" aria-labelledby="ext-scan-title">
        <div class="modal-content u-max-w-640">
            <div class="modal-header">
                <h3 id="ext-scan-title" data-i18n="settings.extension_rule_scan_title">${escapeHtml(t('settings.extension_rule_scan_title'))}</h3>
                <button type="button" class="modal-close" data-action="ext-scan-close" aria-label="${escapeHtml(t('common.close'))}" title="${escapeHtml(t('common.close'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
            </div>
            <div class="modal-body u-p-3">
                <p class="text-secondary text-xs" data-i18n="settings.extension_rule_scan_hint">${escapeHtml(t('settings.extension_rule_scan_hint'))}</p>
                <div id="ext-scan-loading" style="display:none" class="text-secondary text-xs" data-i18n="settings.extension_rule_scan_loading">${escapeHtml(t('settings.extension_rule_scan_loading'))}</div>
                <div id="ext-scan-error" style="display:none" class="text-error text-xs"></div>
                <div id="ext-scan-list" class="mt-2 u-max-h-300 u-overflow-y-auto u-border u-radius-sm u-p-2"></div>
                <p id="ext-scan-empty" class="text-secondary text-xs mt-2" style="display:none" data-i18n="settings.extension_rule_scan_none">${escapeHtml(t('settings.extension_rule_scan_none'))}</p>
            </div>
            <div class="modal-footer">
                <button type="button" class="btn btn-secondary btn-sm" data-action="ext-scan-scan" data-i18n="settings.extension_rule_scan_rescan">${escapeHtml(t('settings.extension_rule_scan_rescan'))}</button>
                <button type="button" class="btn btn-primary btn-sm" data-action="ext-scan-apply" data-i18n="settings.extension_rule_scan_apply">${escapeHtml(t('settings.extension_rule_scan_apply'))}</button>
            </div>
        </div>
    </dialog>`;

    document.body.insertAdjacentHTML('beforeend', modalHtml);
    const modal = document.getElementById('extension-rules-scan-modal');
    const listEl = document.getElementById('ext-scan-list');
    const loadingEl = document.getElementById('ext-scan-loading');
    const errorEl = document.getElementById('ext-scan-error');
    const emptyEl = document.getElementById('ext-scan-empty');

    let scanResults = [];
    let scanPending = false;

    function paintScan(results, existingRules = {}) {
        scanResults = results;
        if (!results.length) {
            listEl.innerHTML = '';
            emptyEl.style.display = '';
            return;
        }
        emptyEl.style.display = 'none';
        listEl.innerHTML = results.map(r => {
            const ext = normalizeExt(r.ext);
            const current = (ext && existingRules[ext]) ? existingRules[ext] : 'none';
            return `
            <li class="u-flex u-items-center u-gap-2 mt-1 u-border u-radius-sm u-p-2" data-scan-ext="${escapeHtml(r.ext)}">
                <div class="u-flex-1 u-min-w-0">
                    <code>${escapeHtml(r.ext)}</code>
                    <div class="text-secondary text-xs">${escapeHtml(String(r.count ?? ''))} archivo(s) - ${escapeHtml(String((r.projects || []).length))} proyecto(s): ${escapeHtml((r.projects || []).slice(0, 3).join(', '))}${(r.projects || []).length > 3 ? ' y ' + ((r.projects || []).length - 3) + ' más' : ''}</div>
                </div>
                <select class="rounded border bg-bg text-sm u-p-2" data-scan-rule="${escapeHtml(r.ext)}">
                    ${APP_RULES.map(rule => `<option value="${rule}"${rule === current ? ' selected' : ''}>${escapeHtml(ruleLabel(rule))}</option>`).join('')}
                </select>
            </li>`;
        }).join('');
    }

    async function runScan() {
        if (scanPending) return;
        scanPending = true;
        loadingEl.style.display = '';
        errorEl.style.display = 'none';
        emptyEl.style.display = 'none';
        listEl.innerHTML = '';
        try {
            const [scanResp, rulesResp] = await Promise.all([
                api(EXTENSION_RULES_SCAN_ENDPOINT, { method: 'POST' }),
                api(EXTENSION_RULES_ENDPOINT),
            ]);
            if (!scanResp || !scanResp.ok) {
                errorEl.textContent = t('settings.extension_rule_scan_error');
                errorEl.style.display = '';
                return;
            }
            const data = await scanResp.json();
            let existing = {};
            if (rulesResp && rulesResp.ok) {
                existing = parseRulesResponse(await rulesResp.json());
            }
            paintScan((data && data.extensions) || [], existing);
        } catch (e) {
            errorEl.textContent = t('settings.extension_rule_scan_error');
            errorEl.style.display = '';
        } finally {
            scanPending = false;
            loadingEl.style.display = 'none';
        }
    }

    async function applyScan() {
        const selected = {};
        const removals = new Set();
        const ruleEls = listEl.querySelectorAll('[data-scan-rule]');
        ruleEls.forEach(el => {
            const ext = normalizeExt(el.dataset.scanRule);
            const raw = String(el.value || '');
            if (!ext) return;
            if (raw === 'none' || raw === '') { removals.add(ext); return; }
            const rule = normalizeAppRule(raw);
            if (rule) selected[ext] = rule;
        });
        if (!Object.keys(selected).length && removals.size === 0) {
            if (onError) onError('none');
            return;
        }
        try {
            // Merge with existing rules to avoid wiping extensions not present in scan.
            let existing = {};
            const getResp = await api(EXTENSION_RULES_ENDPOINT);
            if (getResp && getResp.ok) {
                existing = parseRulesResponse(await getResp.json());
            }
            const next = { ...existing, ...selected };
            removals.forEach(ext => { delete next[ext]; });
            const resp = await api(EXTENSION_RULES_ENDPOINT, {
                method: 'POST',
                body: JSON.stringify(buildRulesBody(next)),
            });
            if (!resp || !resp.ok) {
                errorEl.textContent = t('settings.extension_rule_save_error');
                errorEl.style.display = '';
                return;
            }
            await resp.json();
            if (onSaved) onSaved();
            modal.close();
            setTimeout(() => modal.remove(), 150);
        } catch (e) {
            errorEl.textContent = t('settings.extension_rule_save_error');
            errorEl.style.display = '';
        }
    }

    // Listeners
    modal.querySelector('[data-action="ext-scan-close"]').addEventListener('click', () => {
        modal.close();
        setTimeout(() => modal.remove(), 150);
    });
    modal.querySelector('[data-action="ext-scan-scan"]').addEventListener('click', runScan);
    modal.querySelector('[data-action="ext-scan-apply"]').addEventListener('click', applyScan);
    modal.addEventListener('click', (ev) => {
        if (ev.target === modal) {
            modal.close();
            setTimeout(() => modal.remove(), 150);
        }
    });
    modal.addEventListener('cancel', () => {
        setTimeout(() => modal.remove(), 150);
    });

    modal.showModal();
    await runScan();
}
