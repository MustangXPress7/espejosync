/**
 * 24.14-01 Wave 0 ratchet (D-24.14-03): app.js may only shrink.
 *
 * Eight metrics with the exact RESEARCH Q7 methods, one assertion per
 * metric against a budget. Budgets only go DOWN in later plans; raising
 * any row is a red test. Source-reading only (no DOM, no dist, no tests):
 * root from process.cwd(), reads via resolve(), like actions-registry.
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { execSync } from 'node:child_process';

const root = process.cwd();
const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
const indexHtml = readFileSync(resolve(root, 'web/index.html'), 'utf8');

function productiveFiles(): string[] {
	return execSync('git ls-files web/static/features', { encoding: 'utf8', cwd: root })
		.split(/\r?\n/)
		.filter((f) => /\.(js|ts)$/.test(f) && !f.includes('.test.') && !f.includes('dist/'));
}

function readAll(files: string[]): string {
	return files.map((f) => readFileSync(resolve(root, f), 'utf8')).join('\n');
}

const featureFiles = productiveFiles();
const featureSource = readAll(featureFiles);
const allProductive = app + '\n' + featureSource + '\n' + readAll(
	execSync('git ls-files web/static/lib web/static/ui web/static/core', { encoding: 'utf8', cwd: root })
		.split(/\r?\n/).filter((f) => /\.(js|ts)$/.test(f) && !f.includes('.test.')),
);

const countLines = (src: string) => src.split('\n').length;
const countTopLevelFunctions = (src: string) => (src.match(/^(async )?function /gm) || []).length;
const countWindowAssignApp = (src: string) =>
	src.split('\n').filter((l) => /^\s*window\.[A-Za-z_$][\w$]*\s*=/.test(l)).length;
const countWindowFeatures = (src: string) =>
	src.split('\n').filter((l) => /^\s*\(?window\)?(\.[A-Za-z_$][\w$]*|\[).*=(?![=>])/.test(l)).length;
const countOnStar = (src: string) =>
	(src.match(/\son(click|input|change|keydown|keyup|submit|focus|blur)\s*=/g) || []).length;
const countEscapeDefs = (src: string) => (src.match(/function escapeHtml/g) || []).length;
const countLocalApi = (src: string) => (src.match(/^(async )?function api\(/gm) || []).length;

// Budgets (staging by row, D-24.14-03): created at Q7 baseline; api-local
// dropped in task 1 (1 -> 0), escapeHtml in task 2 (6 -> 1), lines/functions
// lowered to the reached values in task 3 (10414/346 -> 10364/344).
// 24.14-02 Task 3: lowered to the pre-declared P02 ceilings (lines 9900,
// functions 320, windowApp 160, productive on* 60) after the files domain
// migration (final measured 9442 / 309 / 159 / 52).
// 24.14-03 Task 3: lowered to the pre-declared P03 ceilings (lines 8500,
// functions 255, windowApp 125, productive on* 38) after the
// projects/tabs/dashboard migration and the app-tabs zero-inline
// conversion (final measured 7070 / 239 / 121 / 14).
// 24.14-04 Task 3: lowered to the pre-declared P04 ceilings (lines 7500,
// functions 190, windowApp 85, productive on* 30) after the
// network/users/session migration (final measured 5488 / 189 / 78 / 8;
// windowFeatures stays 7 — lock()'s redirect rides bare location.href so
// no feature gained a window.* exposure).
// 24.14-05 Task 3: lowered to the pre-declared P05 ceilings (lines 5800,
// functions 145, windowApp 55) after the transfer-panel/actions + close-guard
// migration and 17 verified-dead window.* deletions (final measured
// 3856 / 128 / 52; windowFeatures stays 7 — no feature gained a window.*
// exposure).
// 24.14-06 Task 3: lowered to the pre-declared P06 ceilings (lines 1800,
// functions 90, windowApp 10, windowFeatures 2, productive on* 2) after the
// remaining sync/server/misc domains, the five *_Deps bags, the changes/
// conflict DOM bridges and 31 verified-dead window.* deletions (final
// measured 1105 / 6 / 2 / 0 / 1; the 2 surviving windowApp exposures are
// the toast renderer pair documented for 24.14-07 in app.js).
// 24.14-07 Task 3: FINAL exit budgets (D-24.14-02) after the approved final
// sweep (option A): bootstrap tail relocated, toast pair crossed by
// espejo:toast, DOM_ACTIONS/dispatchDomEvent/closeChangesModal/
// initConflictModalDelegation out of the shell, transitional espejo
// bridges into their owner inits, setupNavigation no-op + dead state
// deleted, last productive on* (dead peer onclick) converted to
// data-action. Final measured 448 / 0 / 0 / 0 / 0. Lines/functions budgets
// are the exit objectives themselves (strict <600 / <25 as <=599 / <=24).
const BUDGET = {
	lines: 599,
	functions: 24,
	windowApp: 0,
	windowFeatures: 0,
	onStar: 0,
	escapeHtml: 1,
	apiLocal: 0,
	indexInline: 0,
} as const;

describe('app.js shell budget ratchet (24.14-01, Q7)', () => {
	it('app.js lines within budget', () => {
		expect(countLines(app)).toBeLessThanOrEqual(BUDGET.lines);
	});
	it('app.js top-level functions within budget', () => {
		expect(countTopLevelFunctions(app)).toBeLessThanOrEqual(BUDGET.functions);
	});
	it('window.*= anchored in app.js within budget', () => {
		expect(countWindowAssignApp(app)).toBeLessThanOrEqual(BUDGET.windowApp);
	});
	it('window.*=/window[ in features/**.js within budget', () => {
		expect(countWindowFeatures(featureSource)).toBeLessThanOrEqual(BUDGET.windowFeatures);
	});
	it('productive on*= within budget (app.js + features, no dist/tests)', () => {
		expect(countOnStar(app + '\n' + featureSource)).toBeLessThanOrEqual(BUDGET.onStar);
	});
	it('escapeHtml definitions within budget', () => {
		expect(countEscapeDefs(allProductive)).toBeLessThanOrEqual(BUDGET.escapeHtml);
	});
	it('local api definition in app.js within budget', () => {
		expect(countLocalApi(app)).toBeLessThanOrEqual(BUDGET.apiLocal);
	});
	it('index.html inline handlers = 0', () => {
		expect(countOnStar(indexHtml)).toBe(BUDGET.indexInline);
	});
});
