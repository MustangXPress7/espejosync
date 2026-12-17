/**
 * Sync Feature - Conflict Modal
 * 3-option modal for conflict resolution (cancel/keep_both/overwrite)
 */

import { events, EventType, emitToast } from '../../core/events.js';
import { signal, computed } from '../../core/store.js';
import { t } from '../../lib/i18n.js';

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
		return t('sync.conflict_message', { name: fileName });
	});
}

export function getConflictDetail() {
	return computed(() => {
		const data = conflictData();
		if (!data) return '';
		
		if (data.localHash && data.remoteHash) {
			return t('sync.conflict_hash_detail', {
				local: data.localHash.slice(0, 8),
				remote: data.remoteHash.slice(0, 8),
			});
		}
		return t('sync.conflict_diff_detail');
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

// 24.14-06 Task 2: no window.on* globals. index.html no longer wires these
// handlers inline; the bounded delegation in initConflictModal() above
// (data-action cancel/keep_both/overwrite inside #conflict-modal) is kept
// intact, and the static #conflict-modal buttons (data-action act_130/
// act_131 in index.html, owned by the app bundle's registry) cross over
// the DOM bridge instead of a window global. Names duplicated on purpose
// in app.js (separate bundles: never import across entries).
if (typeof document !== 'undefined') {
	document.addEventListener('espejo:conflict-keep-both', () => {
		onKeepBoth();
	});
	document.addEventListener('espejo:conflict-overwrite', () => {
		onOverwrite();
	});
}