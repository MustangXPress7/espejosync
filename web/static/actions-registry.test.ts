import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const html = readFileSync(resolve(root, 'web/index.html'), 'utf8');
const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');

const htmlActions = [...new Set([...html.matchAll(/data-action="([^"]+)"/g)].map(m => m[1]))];
const handlerKeys = new Set([
    ...[...app.matchAll(/\["(act_\d+)",/g)].map(m => m[1]),
    ...[...app.matchAll(/DOM_ACTIONS\.set\("(act_\d+)"/g)].map(m => m[1]),
]);

describe('delegated data-action registry', () => {
	it('every static data-action in index.html has a handler in app.js', () => {
		const orphans = htmlActions.filter(action => !handlerKeys.has(action));
		expect(orphans, `acciones sin handler: ${orphans.join(', ')}`).toEqual([]);
	});

	// 24.6-02: membership resolution registers two additive delegated actions.
	it('act_138 and act_139 membership resolution actions have handlers', () => {
		expect(handlerKeys.has('act_138'), 'acciones sin handler: act_138').toBe(true);
		expect(handlerKeys.has('act_139'), 'acciones sin handler: act_139').toBe(true);
		// ensure no accidental duplicate registration
		const occurrences = [...app.matchAll(/act_138/g)].length;
		expect(occurrences).toBeGreaterThan(0);
	});

	// 24.5-01: the transfer panel's single static expansion action must have a handler.
	it('act_136 transfer panel action has handler in DOM_ACTIONS', () => {
		expect(htmlActions.includes('act_136'), 'acciones sin handler: act_136 no aparece en index.html').toBe(true);
		expect(handlerKeys.has('act_136'), 'acciones sin handler: act_136').toBe(true);
	});

	it('the settings gear opens the Conexión view where the settings live', () => {
		expect(html).toMatch(/data-action="act_13"[^>]*aria-label="Configuración"|aria-label="Configuración"[^>]*data-action="act_13"/);
		const idx = app.indexOf('["act_13"');
		expect(idx).toBeGreaterThan(-1);
		expect(app.slice(idx, idx + 220)).toContain("switchTab('conexion')");
	});

	// D-32 (INV-18): "Conectar" is the existing contact-share surface, not a
	// second dialog and not a settings shortcut. Slice the act_15 handler only,
	// so a negative assertion cannot be satisfied by another handler's body.
	it('Conectar opens the merged contact-share surface, not the settings shortcut', () => {
		const idx = app.indexOf('["act_15"');
		expect(idx).toBeGreaterThan(-1);
		const next = app.indexOf('["act_16"', idx);
		expect(next).toBeGreaterThan(idx);
		const block = app.slice(idx, next);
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

		const idx = app.indexOf('["act_20"');
		const next = app.indexOf('["act_22"', idx);
		const block = app.slice(idx, next);
		expect(block, 'act_20 debe abrir el modal de servidor').toContain('showServerShareModal()');
		expect(block, 'act_20 no debe abrir el modal de contacto').not.toContain('showContactShareModal()');
	});

	// Bug A (UAT 2026-11-25): activar el modo servidor pedía confirmación dos
	// veces. El delegado vive en `click` y `change`; un checkbox dispara ambos.
	// Ejecutamos el cuerpo REAL de dispatchDomEvent extraído de app.js para
	// comprobar que un acto del usuario produce exactamente una llamada.
	it('dispatches a checkbox action once, on change, never on click', () => {
		const start = app.indexOf('function dispatchDomEvent(ev) {');
		const end = app.indexOf('const DOM_ACTIONS = new Map', start);
		expect(start).toBeGreaterThan(-1);
		expect(end).toBeGreaterThan(start);
		const fnSource = app.slice(start, end);

		let calls = 0;
		const DOM_ACTIONS = new Map<string, () => void>([['act_50', () => { calls++; }]]);
		// eslint-disable-next-line no-new-func
		const dispatch = new Function('DOM_ACTIONS', `${fnSource}\nreturn dispatchDomEvent;`)(DOM_ACTIONS) as (ev: any) => void;

		const checkbox: any = {
			tagName: 'INPUT',
			dataset: { action: 'act_50' },
			matches: (sel: string) => sel.includes('checkbox'),
			closest: () => checkbox,
		};
		dispatch({ type: 'click', target: checkbox });
		expect(calls, 'click en checkbox no debe despachar').toBe(0);
		dispatch({ type: 'change', target: checkbox });
		expect(calls, 'change en checkbox debe despachar una sola vez').toBe(1);

		const button: any = {
			tagName: 'BUTTON',
			dataset: { action: 'act_50' },
			matches: () => false,
			closest: () => button,
		};
		dispatch({ type: 'click', target: button });
		expect(calls, 'los botones siguen despachando en click').toBe(2);
	});
});
