// @vitest-environment jsdom
import { describe, it, expect, beforeEach, vi } from 'vitest';

vi.mock('../core/api.js', () => ({ api: { post: vi.fn(), get: vi.fn() } }));
vi.mock('../lib/i18n.js', () => ({ t: (k) => k, translateError: (e) => String(e) }));

import { ConfirmationModal } from './dialogs.js';

describe('ConfirmationModal noteField (24.19-03)', () => {
	beforeEach(() => {
		document.body.innerHTML = '';
		// reset modal internal state
		ConfirmationModal._overlay = null;
		ConfirmationModal._resolve = null;
		ConfirmationModal._noteMode = false;
	});

	it('renderiza campo de nota opcional y devuelve el texto al confirmar', async () => {
		const p = ConfirmationModal.show('Enviar cambios?', {
			title: 'Enviar',
			confirmText: 'Enviar',
			noteField: { label: 'Nota (opcional)', placeholder: 'ej. nuevo etalonaje, escena 3' },
		});
		const note = document.querySelector('#confirm-note');
		expect(note).not.toBeNull();
		expect(note.getAttribute('placeholder')).toContain('nuevo etalonaje');
		note.value = 'nuevo etalonaje, escena 3';
		document.querySelector('[data-action="confirm"]').click();
		await expect(p).resolves.toBe('nuevo etalonaje, escena 3');
	});

	it('devuelve cadena vacía si confirma sin escribir nota', async () => {
		const p = ConfirmationModal.show('Enviar?', { noteField: { label: 'Nota (opcional)' } });
		document.querySelector('[data-action="confirm"]').click();
		await expect(p).resolves.toBe('');
	});

	it('devuelve null al cancelar', async () => {
		const p = ConfirmationModal.show('Enviar?', { noteField: { label: 'Nota (opcional)' } });
		document.querySelector('[data-action="cancel"]').click();
		await expect(p).resolves.toBeNull();
	});
});
