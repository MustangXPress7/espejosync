/**
 * 24.17-01: i18n module contract (D-24.17-04).
 * Parity, interpolation, resolution, DOM apply, and backend error translation.
 */
// @vitest-environment jsdom

import { describe, it, expect, beforeEach } from 'vitest';
import {
	DICTS,
	t,
	applyI18n,
	initI18n,
	getLang,
	setLang,
	getLocale,
	resolveInitialLang,
	translateError,
	ERROR_MAP,
} from './i18n.js';

describe('i18n dictionaries', () => {
	it('es/en have identical key sets and no empty values', () => {
		const esKeys = Object.keys(DICTS.es).sort();
		const enKeys = Object.keys(DICTS.en).sort();
		expect(enKeys).toEqual(esKeys);
		for (const lang of ['es', 'en'] as const) {
			for (const [key, value] of Object.entries(DICTS[lang])) {
				expect(typeof value, `${lang}:${key} type`).toBe('string');
				expect((value as string).trim().length, `${lang}:${key} non-empty`).toBeGreaterThan(0);
			}
		}
	});
});

describe('t()', () => {
	beforeEach(() => {
		localStorage.clear();
		initI18n({ stored: 'es', navigatorLanguage: 'es-ES' });
	});

	it('interpolates {{name}} params', () => {
		// use a key that exists; fallback to synthetic check via injected temp key
		const dict = DICTS.es as Record<string, string>;
		const prev = dict['__test.greet'];
		dict['__test.greet'] = 'Hola {{name}}';
		(DICTS.en as Record<string, string>)['__test.greet'] = 'Hello {{name}}';
		expect(t('__test.greet', { name: 'X' }, 'es')).toBe('Hola X');
		expect(t('__test.greet', { name: 'X' }, 'en')).toBe('Hello X');
		if (prev === undefined) delete dict['__test.greet'];
		delete (DICTS.en as Record<string, string>)['__test.greet'];
	});

	it('falls back to es then key name for missing keys', () => {
		expect(t('this.key.does.not.exist', {}, 'en')).toBe('this.key.does.not.exist');
		// key present only in es falls back to es
		(DICTS.es as Record<string, string>)['__test.only_es'] = 'Solo ES';
		expect(t('__test.only_es', {}, 'en')).toBe('Solo ES');
		delete (DICTS.es as Record<string, string>)['__test.only_es'];
	});
});

describe('resolveInitialLang', () => {
	it('stored value wins', () => {
		expect(resolveInitialLang({ stored: 'en', navigatorLanguage: 'es-ES' })).toBe('en');
		expect(resolveInitialLang({ stored: 'es', navigatorLanguage: 'en-US' })).toBe('es');
	});

	it('browser en-* resolves to en when no stored value', () => {
		expect(resolveInitialLang({ stored: null, navigatorLanguage: 'en-US' })).toBe('en');
		expect(resolveInitialLang({ stored: null, navigatorLanguage: 'en' })).toBe('en');
		expect(resolveInitialLang({ stored: '', navigatorLanguage: 'en-GB' })).toBe('en');
	});

	it('defaults to es otherwise', () => {
		expect(resolveInitialLang({ stored: null, navigatorLanguage: 'es-ES' })).toBe('es');
		expect(resolveInitialLang({ stored: null, navigatorLanguage: 'fr-FR' })).toBe('es');
		expect(resolveInitialLang({ stored: null, navigatorLanguage: '' })).toBe('es');
	});
});

describe('applyI18n', () => {
	beforeEach(() => {
		localStorage.clear();
		initI18n({ stored: 'en', navigatorLanguage: 'es-ES' });
		document.body.innerHTML = '';
	});

	it('applies data-i18n, placeholder, title and aria-label', () => {
		document.body.innerHTML = `
			<span id="a" data-i18n="toast.close">Cerrar</span>
			<input id="b" data-i18n-placeholder="gate.master_password" placeholder="x" />
			<button id="c" data-i18n-title="toast.close" data-i18n-aria-label="toast.close" title="x" aria-label="x">X</button>
		`;
		applyI18n(document);
		expect((document.getElementById('a') as HTMLElement).textContent).toBe(DICTS.en['toast.close']);
		expect((document.getElementById('b') as HTMLInputElement).placeholder).toBe(DICTS.en['gate.master_password']);
		const btn = document.getElementById('c') as HTMLButtonElement;
		expect(btn.title).toBe(DICTS.en['toast.close']);
		expect(btn.getAttribute('aria-label')).toBe(DICTS.en['toast.close']);
	});

	it('uses textContent (no HTML interpretation)', () => {
		(DICTS.en as Record<string, string>)['__test.html'] = '<b>Bold</b>';
		(DICTS.es as Record<string, string>)['__test.html'] = '<b>Negrita</b>';
		document.body.innerHTML = '<span id="h" data-i18n="__test.html"></span>';
		applyI18n(document);
		const el = document.getElementById('h') as HTMLElement;
		expect(el.textContent).toBe('<b>Bold</b>');
		expect(el.querySelector('b')).toBeNull();
		delete (DICTS.en as Record<string, string>)['__test.html'];
		delete (DICTS.es as Record<string, string>)['__test.html'];
	});
});

describe('translateError', () => {
	it('maps known backend errors to English in en mode', () => {
		initI18n({ stored: 'en', navigatorLanguage: 'en-US' });
		expect(translateError('invalid request', 'en')).toBe(DICTS.en['error.invalid_request']);
		expect(translateError('solo el operador', 'en')).toBe(DICTS.en['error.operator_only']);
		expect(translateError({ message: 'method not allowed' }, 'en')).toBe(DICTS.en['error.method_not_allowed']);
	});

	it('returns generic English fallback for unknown error in en (no Spanish leak)', () => {
		initI18n({ stored: 'en', navigatorLanguage: 'en-US' });
		const out = translateError('algo salió mal en español', 'en');
		expect(out).toBe(DICTS.en['error.generic']);
		expect(out).not.toMatch(/á|é|í|ó|ú|ñ|salió/i);
	});

	it('preserves raw/Spanish in es mode for unknown errors', () => {
		initI18n({ stored: 'es', navigatorLanguage: 'es-ES' });
		expect(translateError('algo salió mal', 'es')).toBe('algo salió mal');
		expect(translateError('', 'es')).toBe(DICTS.es['error.generic']);
	});

	it('exposes ERROR_MAP for inventoried main-flow strings', () => {
		expect(ERROR_MAP['invalid request']).toBe('error.invalid_request');
		expect(ERROR_MAP['solo el operador']).toBe('error.operator_only');
	});
});

describe('getLocale/setLang', () => {
	beforeEach(() => {
		localStorage.clear();
		document.documentElement.lang = 'es';
	});

	it('setLang updates state, html lang, localStorage and locale', () => {
		initI18n({ stored: 'es', navigatorLanguage: 'es-ES' });
		setLang('en');
		expect(getLang()).toBe('en');
		expect(getLocale()).toBe('en-US');
		expect(document.documentElement.lang).toBe('en');
		expect(localStorage.getItem('espejosync.lang')).toBe('en');
		setLang('es');
		expect(getLocale()).toBe('es-ES');
	});
});
