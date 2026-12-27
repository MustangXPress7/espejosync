/**
 * Regression gate for bug 24.3-3 (sentenciador-scroll).
 *
 * The Sentenciador table only scrolls when every ancestor in the flex/grid
 * chain can shrink below its content. Concretely, `.changes-modal-body`
 * (display:grid) is height-clamped by `max-height` + `overflow:hidden`, so its
 * single row track MUST be shrinkable (`minmax(0, 1fr)`); with the default
 * `auto` track the `.changes-panel` grid item sizes to content, is clipped,
 * and `.sentenciador-table-container` (overflow:auto; min-height:0) never
 * gets a constrained height, so neither native scrolling nor the explicit
 * wheel listener in changes.js has anything to scroll. Verified in Chromium
 * (60 real pending changes): scrollHeight==clientHeight on the table container
 * and wheel does nothing on the baseline; scrollable + wheel works with the
 * `grid-template-rows: minmax(0, 1fr)` track. jsdom cannot measure layout, so
 * this gate asserts the CSS contract instead of pixels.
 */

import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, it, expect } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const styleCss = readFileSync(resolve(here, '../../style.css'), 'utf8');
const changesCss = readFileSync(resolve(here, 'changes.css'), 'utf8');

function ruleBodies(source: string, selector: string): string[] {
	const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
	const re = new RegExp('(^|\\n)[ \\t]*' + escaped + '[ \\t]*\\{([^}]*)\\}', 'g');
	const bodies: string[] = [];
	let match: RegExpExecArray | null;
	while ((match = re.exec(source)) !== null) bodies.push(match[2]);
	return bodies;
}

function flat(body: string): string {
	return body.replace(/\s+/g, ' ').trim();
}

describe('sentenciador scroll gate (24.3-3)', () => {
	it('.changes-modal-body has a shrinkable grid row track inside its clamped grid', () => {
		const bodies = ruleBodies(styleCss, '.changes-modal-body').map(flat);
		expect(bodies.length, 'missing .changes-modal-body rule').toBeGreaterThan(0);
		const scope = bodies.join('\n');
		// the track that holds .changes-panel must be able to shrink to 0
		expect(scope).toMatch(/grid-template-rows:\s*minmax\(0,\s*1fr\)/);
		// and the grid stays height-clamped + clipped so scrolling happens inside
		expect(scope).toMatch(/max-height:\s*min\(76vh,\s*640px\)/);
		expect(scope).toMatch(/overflow:\s*hidden/);
		expect(scope).toMatch(/display:\s*grid/);
	});

	it('the inner panel chain can shrink to zero (min-height: 0)', () => {
		const panel = ruleBodies(styleCss, '.changes-panel').map(flat).join('\n');
		expect(panel).toMatch(/min-height:\s*0/);
		const container = ruleBodies(styleCss, '.changes-panel-incoming .changes-container').map(flat).join('\n');
		expect(container).toMatch(/min-height:\s*0/);
		const stack = ruleBodies(changesCss, '.sentenciador-stack').map(flat).join('\n');
		expect(stack).toMatch(/min-height:\s*0/);
	});

	it('.sentenciador-table-container scrolls and can shrink below content', () => {
		const scope = ruleBodies(changesCss, '.sentenciador-table-container').map(flat).join('\n');
		expect(scope).toMatch(/overflow:\s*auto/);
		expect(scope).toMatch(/min-height:\s*0/);
		expect(scope).toMatch(/flex:\s*1/);
	});
});
