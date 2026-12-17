import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

// 24.14-03: the dashboard card templates + lock hydrator moved to
// projects-dashboard.js; every slice below reads the owning module.
const app = readFileSync(resolve(process.cwd(), 'web/static/features/projects/projects-dashboard.js'), 'utf8');
const css = readFileSync(resolve(process.cwd(), 'web/static/style.css'), 'utf8');

/** Body of the first CSS rule whose selector list contains `marker`. */
function ruleBody(marker: string): string {
	const at = css.indexOf(marker);
	if (at < 0) return '';
	const open = css.indexOf('{', at);
	const close = css.indexOf('}', open);
	return open >= 0 && close > open ? css.slice(open + 1, close) : '';
}

/** Selector list of that same rule — what the browser actually cascades. */
function ruleSelectors(marker: string): string[] {
	const at = css.indexOf(marker);
	if (at < 0) return [];
	const open = css.indexOf('{', at);
	const head = css.slice(css.lastIndexOf('}', at) + 1, open).replace(/\/\*[\s\S]*?\*\//g, '');
	return head.split(',').map((s) => s.trim()).filter(Boolean);
}

describe('estado de bloqueo en el dashboard del propietario', () => {
	it('la tarjeta propia muestra un badge «Bloqueado» cuando el proyecto está bloqueado', () => {
		const idx = app.indexOf('const lockBadge = isLocked');
		expect(idx, 'falta el badge de bloqueo condicionado a isLocked').toBeGreaterThan(-1);
		expect(app.slice(idx, idx + 300)).toContain('dash-lock-badge');
		expect(app.slice(idx, idx + 300)).toContain('projects.locked_badge_text');

		// El badge debe pintarse en la plantilla de la tarjeta propia, no solo
		// cambiar el color del botón candado.
		const cardAt = app.indexOf('class="dash-card project-card" data-role="owner"');
		expect(cardAt).toBeGreaterThan(-1);
		expect(app.slice(cardAt, cardAt + 1800)).toContain('${lockBadge}');
	});

	it('el candado bloqueado usa aviso y el envío desbloqueado usa acento', () => {
		const lockedLock = ruleBody('[id^="pd-btn-lock-"][aria-checked="true"] {');
		expect(lockedLock, 'falta la regla del candado bloqueado').not.toBe('');
		expect(lockedLock).toContain('var(--warning-soft)');
		expect(lockedLock).toContain('var(--warning)');
		expect(lockedLock).not.toContain('--accent-soft');

		const lockedHover = ruleBody('[id^="pd-btn-lock-"][aria-checked="true"]:hover {');
		expect(lockedHover, 'falta el hover del candado bloqueado').toContain('var(--warning)');

		const sendAccent = ruleBody('.dash-host-toggle.dash-send-accent:not(.dash-host-server) {');
		expect(sendAccent, 'falta la regla de realce del envío').not.toBe('');
		expect(sendAccent).toContain('var(--accent-soft)');

		const unlockedLock = ruleBody('[data-lock-project][aria-checked="false"],');
		expect(unlockedLock, 'falta la neutralización del candado desbloqueado').toContain('var(--surface)');
	});

	it('el aviso amarillo no alcanza a cualquier icono de la tarjeta bloqueada', () => {
		for (const generic of [
			'.dash-card[data-locked="true"] .dash-icon-btn',
			'.dash-card.is-locked .dash-icon-btn',
		]) {
			// A specific neutralizer such as `... .dash-icon-btn.btn-primary`
			// is allowed; what is banned is a rule targeting EVERY icon.
			const asRule = new RegExp(
				generic.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*[,{]',
			);
			expect(css, `regla genérica de aviso todavía presente: ${generic}`).not.toMatch(asRule);
		}

		const warning = ruleSelectors('[id^="pd-btn-lock-"][aria-checked="true"] {');
		expect(warning).toEqual([
			'.dash-card .dash-icon-btn[role="switch"][aria-checked="true"]',
			'.dash-icon-btn.is-locked',
			'.dash-icon-btn.btn-locked',
			'[id^="pd-btn-lock-"][aria-checked="true"]',
		]);
		const hover = ruleSelectors('[id^="pd-btn-lock-"][aria-checked="true"]:hover {');
		expect(hover).toEqual(warning.map((s) => `${s}:hover`));
	});

	it('un proyecto alojado se pinta como «En servidor» aunque esté bloqueado', () => {
		const at = app.indexOf('const serverToggleBtn = hasServerContactsDash');
		expect(at, 'falta la decisión del botón de servidor en la tarjeta').toBeGreaterThan(-1);
		const block = app.slice(at, at + 1400);
		const sentAt = block.indexOf('isSentToServerDash');
		const lockedAt = block.indexOf('isLocked');
		expect(sentAt).toBeGreaterThan(-1);
		expect(lockedAt, 'el bloqueo debe evaluarse después del alojamiento').toBeGreaterThan(sentAt);

		const hosted = app.match(/<button class="btn btn-success btn-sm dash-host-toggle dash-host-available dash-host-server"[^`]*`/)?.[0] || '';
		expect(hosted, 'falta la plantilla de proyecto alojado').not.toBe('');
		expect(hosted).toContain("t('projects.on_server')");
		// 24.14-03: the revoke click travels as data-action + dataset context
		// (projects-actions routes it to the same revokeFromServer body).
		expect(hosted).toContain('data-action="projects-revoke-server"');
		expect(hosted).toContain('data-project-id="${p.id}"');
		expect(hosted).not.toContain('disabled');
		expect(hosted).not.toContain('dash-send-accent');
		expect(hosted).not.toContain('is-lock-blocked');
	});

	it('el inicializador del candado coincide con el hidratador único', () => {
		const at = app.indexOf('btnLock.className = `btn');
		expect(at, 'falta el inicializador de clases del candado').toBeGreaterThan(-1);
		expect(app.slice(at, at + 110)).toContain("isLocked ? 'btn-warning dash-lock-locked is-locked' : 'btn-secondary'");

		const syncAt = app.indexOf('function syncLockedUi(');
		const sync = app.slice(syncAt, syncAt + 2600);
		expect(sync).toContain("btn.classList.toggle('btn-warning', locked)");
		expect(sync).toContain("btn.classList.toggle('btn-secondary', !locked)");
	});
});
