/**
 * 23.17.1 Nyquist GAP-01 (INV-12): the single clipboard copier, shared by the
 * legacy app and the feature modules. There is deliberately no execCommand
 * fallback: a failed write rejects so callers can report the failure instead
 * of claiming a copy that never happened.
 */

export function copyToClipboard(text: string): Promise<void> {
	if (!navigator.clipboard || typeof navigator.clipboard.writeText !== 'function') {
		return Promise.reject(new Error('Portapapeles no disponible'));
	}
	return navigator.clipboard.writeText(text);
}
