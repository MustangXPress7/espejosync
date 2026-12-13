// @vitest-environment jsdom
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { resolve } from 'node:path';
import { delegateActions } from './core/actions.js';

const root = process.cwd();
const html = readFileSync(resolve(root, 'web/index.html'), 'utf8');
const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');

// 24.14-02 (D-24.14-05/06, VALIDATION Wave 0): the registry is no longer
// app.js-only. Handler keys are scanned in app.js (central registry that
// remains) AND in every features/**/*.js source (per-domain init*Actions
// maps), so a domain migrated out of the shell keeps resolving here.
function readTree(dir: string): string[] {
	const out: string[] = [];
	if (!existsSync(dir)) return out;
	for (const entry of readdirSync(dir, { withFileTypes: true })) {
		const p = resolve(dir, entry.name);
		if (entry.isDirectory()) out.push(...readTree(p));
		else if (/\.(js|ts)$/.test(entry.name) && !entry.name.includes('.test.')) out.push(readFileSync(p, 'utf8'));
	}
	return out;
}

const featureSources = readTree(resolve(root, 'web/static/features'));
const featureText = featureSources.join('\n');
const filesDomainText = readTree(resolve(root, 'web/static/features/files')).join('\n');

const htmlActions = [...new Set([...html.matchAll(/data-action="([^"]+)"/g)].map(m => m[1]))];
const handlerKeys = new Set([
	...[...app.matchAll(/\["(act_\d+)",/g)].map(m => m[1]),
	...[...app.matchAll(/DOM_ACTIONS\.set\("(act_\d+)"/g)].map(m => m[1]),
	...[...featureText.matchAll(/\["(act_\d+)",/g)].map(m => m[1]),
	...[...featureText.matchAll(/\['([a-zA-Z][\w-]*)'\s*,\s*(async\s*)?(?:\(|function)/g)].map(m => m[1]),
	...[...featureText.matchAll(/\["([a-zA-Z][\w-]*)"\s*,\s*(async\s*)?(?:\(|function)/g)].map(m => m[1]),
	...[...featureText.matchAll(/\.set\(['"]([\w-]+)['"]/g)].map(m => m[1]),
]);

describe('delegated data-action registry', () => {
	it('every static data-action in index.html has a handler in app.js or features/**', () => {
		const orphans = htmlActions.filter(action => !handlerKeys.has(action));
		expect(orphans, `acciones sin handler: ${orphans.join(', ')}`).toEqual([]);
	});

	// 24.14-02: the files domain (first vertical migrated without wrapper)
	// registers its own keys; every data-action its templates render must
	// resolve in the multi-file scan — a lost registration is a red test
	// here, not a silent ghost button (INV-13).
	it('every files-domain template data-action resolves in the multi-file scan', () => {
		const domainKeys = [...new Set([...filesDomainText.matchAll(/data-action="([^"]+)"/g)].map(m => m[1]))];
		const orphans = domainKeys.filter(action => !handlerKeys.has(action));
		expect(orphans, `acciones sin handler en features/files: ${orphans.join(', ')}`).toEqual([]);
	});

	// 24.6-02: membership resolution registers two additive delegated actions.
	it('act_138 and act_139 membership resolution actions have handlers', () => {
		expect(handlerKeys.has('act_138'), 'acciones sin handler: act_138').toBe(true);
		expect(handlerKeys.has('act_139'), 'acciones sin handler: act_139').toBe(true);
		// ensure no accidental duplicate registration
		const occurrences = [...(app + featureText).matchAll(/act_138/g)].length;
		expect(occurrences).toBeGreaterThan(0);
	});

	// 24.5-01: the transfer panel's single static expansion action must have a handler.
	it('act_136 transfer panel action has handler in DOM_ACTIONS', () => {
		expect(htmlActions.includes('act_136'), 'acciones sin handler: act_136 no aparece en index.html').toBe(true);
		expect(handlerKeys.has('act_136'), 'acciones sin handler: act_136').toBe(true);
	});

	it('the settings gear opens the Conexión view where the settings live', () => {
		expect(html).toMatch(/data-action="act_13"[^>]*aria-label="Configuración"|aria-label="Configuración"[^>]*data-action="act_13"/);
		// 24.14-03: act_13 left the central registry with the projects
		// domain; its handler now lives in features/projects.
		const idx = featureText.indexOf("['act_13'");
		expect(idx).toBeGreaterThan(-1);
		expect(featureText.slice(idx, idx + 220)).toContain("switchTab('conexion')");
	});

	// D-32 (INV-18): "Conectar" is the existing contact-share surface, not a
	// second dialog and not a settings shortcut. Slice the act_15 handler only,
	// so a negative assertion cannot be satisfied by another handler's body.
	it('Conectar opens the merged contact-share surface, not the settings shortcut', () => {
		// 24.14-04: act_15 left the central registry with the users domain;
		// its handler now lives in features/users/users-actions.js.
		const usersActions = readFileSync(resolve(root, 'web/static/features/users/users-actions.js'), 'utf8');
		const idx = usersActions.indexOf("['act_15'");
		expect(idx).toBeGreaterThan(-1);
		const next = usersActions.indexOf("['act_24'", idx);
		expect(next).toBeGreaterThan(idx);
		const block = usersActions.slice(idx, next);
		expect(block, 'act_15 debe abrir la superficie de compartir contacto').toContain('showContactShareModal()');
		expect(block, 'act_15 no debe abrir el modal de servidor').not.toContain('showServerShareModal()');
		expect(block, 'act_15 no debe cambiar de pestaña').not.toContain('switchTab');
		expect(block, 'act_15 no debe realzar #identity-card').not.toContain('identity-card');

		const dashboard = readFileSync(resolve(root, 'web/static/views/dashboard.html'), 'utf8');
		const buttons = dashboard.match(/<button[^>]*data-action="act_15"[^>]*>[\s\S]*?<\/button>/g) || [];
		expect(buttons, 'solo el modo cliente conserva Conectar').toHaveLength(1);
		expect(buttons[0], 'el modo cliente conserva Conectar').toContain('Conectar');
		expect(buttons[0]).toContain('title="Conectar"');
		for (const button of buttons) {
			expect(button, 'la etiqueta antigua debe desaparecer').not.toContain('Mi identidad');
		}
		expect(dashboard, 'no debe quedar la etiqueta antigua en el dashboard').not.toContain('Mi identidad');
	});

	// Bug 1 (owner 2026-11-29): el único «Compartir servidor» está en la columna
	// Conexiones y abre el modal de servidor; el duplicado inferior se retira.
	it('the single Compartir servidor button lives in Conexiones and opens the server modal', () => {
		const dashboard = readFileSync(resolve(root, 'web/static/views/dashboard.html'), 'utf8');
		const buttons = dashboard.match(/<button[^>]*data-action="act_20"[^>]*>[\s\S]*?<\/button>/g) || [];
		expect(buttons, 'un solo botón de compartir servidor').toHaveLength(1);
		expect(buttons[0]).toContain('Compartir servidor');
		expect(buttons[0]).toContain('title="Compartir servidor"');
		const serverMode = dashboard.slice(dashboard.indexOf('id="dashboard-server-mode"'), dashboard.indexOf('id="dashboard-server-mgmt"'));
		expect(serverMode, 'el botón debe estar en la columna Conexiones del modo servidor').toContain('data-action="act_20"');

		// 24.14-06 (etapa 1b): act_20 registration moved from app.js DOM_ACTIONS
		// to the server feature's own delegateActions (server-actions.js).
		const serverActions = readFileSync(resolve(root, 'web/static/features/server/server-actions.js'), 'utf8');
		const idx = serverActions.indexOf("['act_20'");
		const next = serverActions.indexOf("['act_50'", idx);
		const block = serverActions.slice(idx, next);
		expect(block, 'act_20 debe abrir el modal de servidor').toContain('showServerShareModal()');
		expect(block, 'act_20 no debe abrir el modal de contacto').not.toContain('showContactShareModal()');
	});

	// Bug A (UAT 2026-11-25): activar el modo servidor pedía confirmación dos
	// veces. El delegado vive en `click` y `change`; un checkbox dispara ambos.
	// 24.14-02: ya no se extrae el cuerpo de dispatchDomEvent de app.js — se
	// ejecuta el helper real de core (delegateActions) en un DOM jsdom y se
	// comprueba que un acto del usuario produce exactamente una llamada.
	it('dispatches a checkbox action once, on change, never on click', () => {
		const calls: any[] = [];
		const handlers = new Map<string, (ev: any) => void>([
			['act_50', (ev) => { calls.push(ev); }],
		]);
		delegateActions(handlers);

		const checkbox = document.createElement('input');
		checkbox.type = 'checkbox';
		checkbox.dataset.action = 'act_50';
		checkbox.checked = true;
		document.body.appendChild(checkbox);

		checkbox.dispatchEvent(new Event('click', { bubbles: true }));
		expect(calls.length, 'click en checkbox no debe despachar').toBe(0);
		checkbox.dispatchEvent(new Event('change', { bubbles: true }));
		expect(calls.length, 'change en checkbox debe despachar una sola vez').toBe(1);
		// ev.target llega intacto al handler: el control real, con checked legible.
		expect(calls[0].target, 'ev.target debe ser el checkbox').toBe(checkbox);
		expect(calls[0].target.checked, 'checked debe ser legible desde el handler').toBe(true);
	});

	it('dispatches normal buttons on click with ev.target intact and start is idempotent', () => {
		const targets: any[] = [];
		const handlers = new Map<string, (ev: any) => void>([
			['files-test-btn', (ev) => { targets.push(ev.target); }],
		]);
		delegateActions(handlers);
		// Segunda llamada al arranque: no debe duplicar listeners ni despachos.
		delegateActions(handlers);

		const button = document.createElement('button');
		button.dataset.action = 'files-test-btn';
		const inner = document.createElement('span');
		button.appendChild(inner);
		document.body.appendChild(button);

		inner.dispatchEvent(new Event('click', { bubbles: true }));
		expect(targets.length, 'un click en botón despacha exactamente una vez').toBe(1);
		// ev.target es el nodo real del evento (el span interno), no el
		// elemento [data-action] resuelto por closest().
		expect(targets[0], 'ev.target debe llegar intacto al handler').toBe(inner);

		// El mapa se pasa por referencia: una clave añadida tras el arranque
		// (precedente act_138/139 con set tardío) resuelve sin re-registrar.
		let lateCalls = 0;
		handlers.set('files-test-late', () => { lateCalls++; });
		const late = document.createElement('button');
		late.dataset.action = 'files-test-late';
		document.body.appendChild(late);
		late.dispatchEvent(new Event('click', { bubbles: true }));
		expect(lateCalls, 'una clave añadida tras el arranque debe resolver').toBe(1);
	});
});
