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
// Las cuatro reglas canónicas son aceptadas por la parte global:
// persistent (recurso protegido), project (archivo de proyecto), include y
// exclude (exclusiones globales). Todas se aplican uniformemente a todos los
// proyectos del nodo (INV-16: aislamiento por proyecto, reglas globales).
export const APP_RULES = ['persistent', 'project', 'include', 'exclude'];
export const APP_RULE_LABELS = {
    persistent: t('server.rule_persistent'),
    project: t('server.rule_project'),
    include: t('server.rule_include'),
    exclude: t('server.rule_exclude'),
};

function ruleLabel(rule) {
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
    return APP_RULES.includes(raw) ? raw : null;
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

export function extensionRulesControlHtml(rules = {}) {
    const entries = parseRulesResponse(rules);
    const rows = Object.keys(entries).sort().map(ext => `
        <li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml(ext)}">
            <code>${escapeHtml(ext)}</code>
            <span class="text-secondary">${escapeHtml(ruleLabel(entries[ext]))}</span>
            <button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="${escapeHtml(t('settings.extension_rule_remove_title', { ext }))}">${escapeHtml(t('settings.extension_rule_remove'))}</button>
        </li>`).join('');
    return `<div class="net-status-block" id="app-extension-rules-block">
    <div class="net-status-row"><span class="net-status-label">${escapeHtml(t('settings.extension_rules_title'))}</span></div>
    <div class="net-status-detail u-flex-wrap u-gap-2">
        <input id="app-rule-ext" class="rounded border bg-bg text-sm u-p-2 u-min-w-120" placeholder=".MP4" aria-label="${escapeHtml(t('projects.extension_rule_ext_aria'))}" maxlength="16">
        <select id="app-rule-value" class="rounded border bg-bg text-sm u-p-2" aria-label="${escapeHtml(t('projects.extension_rule_aria'))}">
            ${APP_RULES.map(rule => `<option value="${rule}">${escapeHtml(ruleLabel(rule))}</option>`).join('')}
        </select>
        <button type="button" id="app-rule-add" class="btn btn-primary btn-sm">${escapeHtml(t('projects.extension_rule_add'))}</button>
    </div>
    <ul class="u-list-none u-p-0 mt-2" id="app-rules-list">${rows || `<li class="text-secondary">${escapeHtml(t('settings.extension_rule_none'))}</li>`}</ul>
    <p class="text-secondary text-xs mt-1">${escapeHtml(t('projects.extension_rules_example_prefix'))} <code>.MP4</code> → ${escapeHtml(t('projects.extension_rules_example_body'))}</p>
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
