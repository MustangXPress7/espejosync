export const THEME_KEY = 'espejosync.theme';

function safeGet() {
	try { return localStorage.getItem(THEME_KEY); } catch { return null; }
}

function safeSet(value) {
	try { localStorage.setItem(THEME_KEY, value); } catch { /* ignore */ }
}

export function normalizeTheme(value) {
	return value === 'light' || value === 'dark' || value === 'system' ? value : 'system';
}

export function resolveTheme(pref = getTheme()) {
	const v = normalizeTheme(pref);
	if (v === 'light' || v === 'dark') return v;
	try {
		return window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
	} catch {
		return 'dark';
	}
}

export function getTheme() {
	return normalizeTheme(safeGet());
}

export function applyTheme(pref = getTheme()) {
	const resolved = resolveTheme(pref);
	try { document.documentElement.dataset.theme = resolved; } catch { /* ignore */ }
	return resolved;
}

export function setTheme(pref) {
	const v = normalizeTheme(pref);
	safeSet(v);
	applyTheme(v);
	return v;
}

export function initTheme() {
	const pref = getTheme();
	applyTheme(pref);
	try {
		const mql = window.matchMedia ? window.matchMedia('(prefers-color-scheme: light)') : null;
		const onChange = () => {
			if (getTheme() === 'system') applyTheme('system');
		};
		if (!mql) return pref;
		if (typeof mql.addEventListener === 'function') mql.addEventListener('change', onChange);
		else if (typeof mql.addListener === 'function') mql.addListener(onChange);
	} catch { /* ignore */ }
	return pref;
}
