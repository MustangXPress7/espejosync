/**
 * 23.17.1-11 (WR-03, D-24, INV-12): la mutación de la fila y el literal del
 * toast se deciden en un helper puro, no en ramas difíciles de verificar.
 * Módulo puro bajo test: importa la fuente directamente, sin dist.
 */

import { describe, it, expect } from 'vitest';
import {
	CONTACT_RENAME_CONFIRMED,
	CONTACT_RENAME_LOCAL,
	contactRenameOutcome,
} from './contact-rename.js';

describe('contactRenameOutcome (WR-03)', () => {
	it('confirmado con custodio: muta y dice «Nombre actualizado en el custodio»', () => {
		const outcome = contactRenameOutcome(true, true);
		expect(outcome).toEqual({
			mutateLocal: true,
			toastType: 'success',
			toastText: CONTACT_RENAME_CONFIRMED,
		});
		expect(outcome.toastText).toBe('Nombre actualizado en el custodio');
	});

	it('confirmado sin custodio: muta y dice «Nombre guardado localmente» sin prometer sincronización', () => {
		const outcome = contactRenameOutcome(true, false);
		expect(outcome).toEqual({
			mutateLocal: true,
			toastType: 'info',
			toastText: CONTACT_RENAME_LOCAL,
		});
		expect(outcome.toastText).toBe('Nombre guardado localmente');
		expect(outcome.toastText).not.toContain('se sincronizará');
	});

	it('no confirmado: no muta y no emite texto (el llamador ya mostró el error)', () => {
		const outcome = contactRenameOutcome(false, true);
		expect(outcome.mutateLocal).toBe(false);
		expect(outcome.toastText).toBe('');
	});
});
