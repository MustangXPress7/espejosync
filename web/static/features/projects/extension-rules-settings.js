/**
 * extension-rules-settings — menú nuevo en la configuración del Nodo para
 * decidir, por extensión, qué cae en persistente / include / exclude a nivel de
 * aplicación (23.19-10, tarea 1). esbuild lo inlinea en dist/app.js.
 *
 * El valor confirmado sólo cambia tras un 2xx (INV-12). Un fallo revierte la
 * lista al último estado durable y muestra el error en español.
 */

export const EXTENSION_RULES_ENDPOINT = '/api/settings/extension-rules';
// 23.19-10 (owner): only two meaningful destinations for an extension — it is
// either a persistent resource or a normal project file. "include"/"exclude"
// belong to per-file exclusions, not to this menu.
export const APP_RULES = ['persistent', 'project'];
export const APP_RULE_LABELS = {
    persistent: 'Persistente',
    project: 'Proyecto',
};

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

function escapeHtml(value) {
    const div = document.createElement('div');
    div.textContent = String(value ?? '');
    return div.innerHTML;
}

export function extensionRulesControlHtml(rules = {}) {
    const entries = parseRulesResponse(rules);
    const rows = Object.keys(entries).sort().map(ext => `
        <li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml(ext)}">
            <code>${escapeHtml(ext)}</code>
            <span class="text-secondary">${escapeHtml(APP_RULE_LABELS[entries[ext]])}</span>
            <button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="Quitar regla de ${escapeHtml(ext)}">Quitar</button>
        </li>`).join('');
    return `<div class="net-status-block" id="app-extension-rules-block">
    <div class="net-status-row"><span class="net-status-label">Reglas por extensión (aplicación)</span></div>
    <div class="net-status-detail u-flex-wrap u-gap-2">
        <input id="app-rule-ext" class="rounded border bg-bg text-sm u-p-2 u-min-w-120" placeholder=".MP4" aria-label="Extensión (por ejemplo .MP4)" maxlength="16">
        <select id="app-rule-value" class="rounded border bg-bg text-sm u-p-2" aria-label="Regla">
            ${APP_RULES.map(rule => `<option value="${rule}">${APP_RULE_LABELS[rule]}</option>`).join('')}
        </select>
        <button type="button" id="app-rule-add" class="btn btn-primary btn-sm">Añadir regla</button>
    </div>
    <ul class="u-list-none u-p-0 mt-2" id="app-rules-list">${rows || '<li class="text-secondary">Sin reglas globales</li>'}</ul>
    <p class="text-secondary text-xs mt-1">Ejemplo: <code>.MP4</code> → Persistente hace que todos los vídeos de esa extensión se guarden como recursos persistentes; Proyecto los trata como archivos del proyecto. Puedes sobreescribirlo archivo por archivo en el proyecto.</p>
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
                    <span class="text-secondary">${escapeHtml(APP_RULE_LABELS[confirmed[ext]])}</span>
                    <button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="Quitar regla de ${escapeHtml(ext)}">Quitar</button>
                </li>`).join('')
            : '<li class="text-secondary">Sin reglas globales</li>';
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
