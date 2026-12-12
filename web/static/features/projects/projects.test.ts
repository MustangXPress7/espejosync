/**
 * 24.14-03 Task 2 (D-24.14-06): minimal source-reading gate for the
 * projects/tabs migration. Created minimal in Task 2 and EXTENDED in
 * Task 3; it pins only the Task 2 contracts here: app-tabs.js carries
 * zero inline on*= handlers, the detail-rules global read is gone, the
 * bulk-search input/keydown delegation lives in projects-actions with
 * the real event target, and changes.js receives the two document
 * CustomEvents that replace the shell-global openers.
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const read = (rel: string) => readFileSync(resolve(root, rel), 'utf8');
const appTabs = read('web/static/features/ui/app-tabs.js');
const projectsActions = read('web/static/features/projects/projects-actions.js');
const changes = read('web/static/features/sync/changes.js');

const onStar = (src: string) => (src.match(/\son(click|input|change|keydown|keyup|submit|focus|blur)\s*=/g) || []).length;

describe('projects domain gate — Task 2 minimum (24.14-03)', () => {
	it('app-tabs.js has zero inline on*= attributes', () => {
		expect(onStar(appTabs), 'app-tabs.js must carry no on*= handler strings').toBe(0);
	});

	it('detail rules resolve by direct import, never by the window global', () => {
		expect(appTabs).not.toContain('window.initProjectDetailRules');
		expect(appTabs).toContain("import { initProjectDetailRules } from '../projects/detail.js';");
		expect(appTabs).toContain('initProjectDetailRules(projectId, container);');
	});

	it('bulk search delegates input/keydown with the real event target in projects-actions', () => {
		expect(projectsActions).toContain("document.addEventListener('input'");
		expect(projectsActions).toContain("closest('[data-bulk-search]')");
		expect(projectsActions).toContain('filesBulkSearch(el.dataset.tabId || activeTabId, t.value)');
		expect(projectsActions).toContain("document.addEventListener('keydown'");
		expect(projectsActions).toContain("ev.key !== 'Escape'");
		expect(projectsActions).toContain('filesBulkSearchKey(ev, el.dataset.tabId || activeTabId)');
	});

	it('changes.js receives espejo:open-changes and espejo:crown-transfer on document', () => {
		expect(changes).toContain("document.addEventListener('espejo:open-changes'");
		expect(changes).toContain("document.addEventListener('espejo:crown-transfer'");
		expect(changes).toContain('initChanges(projectId, role)');
		expect(changes).toContain('requestCrownTransfer();');
	});
});
