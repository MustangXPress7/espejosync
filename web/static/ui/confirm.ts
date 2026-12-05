/**
 * UI Components - Confirm dialog
 * Promise-based confirmation dialog
 */

import { openModal, closeModal } from './modal.js';

interface ConfirmOptions {
	title: string;
	message: string;
	confirmLabel?: string;
	cancelLabel?: string;
	variant?: 'primary' | 'danger';
}

interface TwoStepConfirmOptions extends ConfirmOptions {
	step2Title?: string;
	step2Message: string;
}

/**
 * Show a confirmation dialog
 * Returns a promise that resolves to true (confirmed) or false (cancelled)
 */
export function confirm(options: ConfirmOptions): Promise<boolean> {
	return new Promise((resolve) => {
		openModal({
			title: options.title,
			content: options.message,
			actions: [
				{
					label: options.cancelLabel || 'Cancelar',
					variant: 'secondary',
					onClick: () => {
						closeModal();
						resolve(false);
					}
				},
				{
					label: options.confirmLabel || 'Confirmar',
					variant: options.variant === 'danger' ? 'danger' : 'primary',
					onClick: () => {
						closeModal();
						resolve(true);
					}
				}
			],
			onClose: () => resolve(false)
		});
	});
}

/**
 * Show a two-step confirmation (for dangerous actions)
 */
export function confirmDangerous(options: TwoStepConfirmOptions): Promise<boolean> {
	return new Promise((resolve) => {
		openModal({
			title: options.title,
			content: options.message,
			actions: [
				{
					label: options.cancelLabel || 'Cancelar',
					variant: 'secondary',
					onClick: () => {
						closeModal();
						resolve(false);
					}
				},
				{
					label: 'Continuar',
					variant: 'danger',
					onClick: () => {
						closeModal();
						// Show step 2
						openModal({
							title: options.step2Title || '¿Estás completamente seguro?',
							content: options.step2Message,
							actions: [
								{
									label: options.cancelLabel || 'Cancelar',
									variant: 'secondary',
									onClick: () => {
										closeModal();
										resolve(false);
									}
								},
								{
									label: options.confirmLabel || 'Sí, confirmar',
									variant: 'danger',
									onClick: () => {
										closeModal();
										resolve(true);
									}
								}
							],
							onClose: () => resolve(false)
						});
					}
				}
			],
			onClose: () => resolve(false)
		});
	});
}