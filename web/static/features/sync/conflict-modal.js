/**
 * Sync Feature - Conflict Modal
 * 3-option modal for conflict resolution (cancel/keep_both/overwrite)
 */

import { events, EventType, emitToast } from '../../core/events.js';
import { signal, computed } from '../../core/store.js';

interface ConflictData {
	changeId: number;
	path: string;
	localHash?: string;
	remoteHash?: string;
	onResolve: (action: 'cancel' | 'keep_both' | 'overwrite') => void;
}

// State
const isOpen = signal(false);
const conflictData = signal<ConflictData | null>(null);

// Initialize
export function initConflictModal() {
	// Listen for conflict events
	events.on(EventType.SYNC_CONFLICT, (data: any) => {
		openConflictModal(data);
	});
	
	// Set up event delegation for modal buttons
	document.addEventListener('click', (e) => {
		const target = e.target as HTMLElement;
		const action = target.dataset.action;
		if (!action) return;
		
		const modal = document.getElementById('conflict-modal');
		if (!modal || !modal.contains(target)) return;
		
		switch (action) {
			case 'cancel':
				onCancel();
				break;
			case 'keep_both':
				onKeepBoth();
				break;
			case 'overwrite':
				onOverwrite();
				break;
		}
	});
}

// Attach to window for app.js/sentenciador.js access
if (typeof window !== 'undefined') {
	(window as any).initConflictModal = initConflictModal;
}

export function openConflictModal(data: ConflictData) {
	conflictData.set(data);
	isOpen.set(true);
	
	// Trap focus
	setTimeout(() => {
		const modal = document.getElementById('conflict-modal');
		const firstButton = modal?.querySelector('button') as HTMLElement;
		firstButton?.focus();
	}, 0);
}

export function closeConflictModal() {
	isOpen.set(false);
	conflictData.set(null);
}

export function resolveConflict(action: 'cancel' | 'keep_both' | 'overwrite') {
	const data = conflictData();
	if (data) {
		data.onResolve(action);
	}
	closeConflictModal();
}

export function getIsOpen() {
	return isOpen;
}

export function getConflictData() {
	return conflictData;
}

export function getConflictMessage() {
	return computed(() => {
		const data = conflictData();
		if (!data) return '';
		
		const fileName = data.path.split('/').pop() || data.path;
		return `Conflicto: ${fileName}`;
	});
}

export function getConflictDetail() {
	return computed(() => {
		const data = conflictData();
		if (!data) return '';
		
		if (data.localHash && data.remoteHash) {
			return `Hash local: ${data.localHash.slice(0, 8)}… ≠ Hash entrante: ${data.remoteHash.slice(0, 8)}…`;
		}
		return 'El archivo tiene diferencias entre la versión local y la entrante.';
	});
}

// Action handlers
export function onCancel() {
	resolveConflict('cancel');
}

export function onKeepBoth() {
	resolveConflict('keep_both');
}

export function onOverwrite() {
	resolveConflict('overwrite');
}

// Keyboard handling
export function handleKeydown(event: KeyboardEvent) {
	if (!isOpen()) return;
	
	switch (event.key) {
		case 'Escape':
			onCancel();
			break;
		case 'Enter':
			// Default to keep_both on Enter
			onKeepBoth();
			break;
	}
}

// Cleanup
export function destroy() {
	isOpen.set(false);
	conflictData.set(null);
}

// index.html engancha estos tres con atributos inline (`onclick="onKeepBoth()"`).
// Los scripts se cargan como `type="module"`, asi que una funcion exportada NO
// queda en `window` por el hecho de estar exportada: sin estos exports el boton
// "Mantener ambos" lanzaba ReferenceError al pulsarlo y el modal no se cerraba
// nunca. La asignacion va aqui dentro, y no en el bloque de window de app.js,
// porque el build de esbuild usa splitting:false con un entry point por modulo:
// importar este modulo desde app.js lo duplicaria en los dos bundles y cada
// listener se montaria dos veces.
window.onCancel = onCancel;
window.onKeepBoth = onKeepBoth;
window.onOverwrite = onOverwrite;