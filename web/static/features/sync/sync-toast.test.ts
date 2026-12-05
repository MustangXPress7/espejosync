import { describe, it, expect, beforeEach, vi } from 'vitest';
import {
	showSyncCompletedToast,
	setServerMode,
	isSyncToastSilenced,
	setSyncToastSilenced,
	_resetSyncToastForTests,
} from './sync-toast.js';

describe('sync-toast dedup', () => {
	let toast: ReturnType<typeof vi.fn>;

	beforeEach(() => {
		_resetSyncToastForTests();
		toast = vi.fn();
		(globalThis as any).showToast = toast;
		vi.useRealTimers();
	});

	it('first call shows toast and returns true', () => {
		expect(showSyncCompletedToast('push', 1)).toBe(true);
		expect(toast).toHaveBeenCalledTimes(1);
		expect(toast).toHaveBeenCalledWith('Sincronización completada', 'success');
	});

	it('duplicate within TTL is suppressed', () => {
		expect(showSyncCompletedToast('push', 1)).toBe(true);
		expect(showSyncCompletedToast('push', 1)).toBe(false);
		expect(toast).toHaveBeenCalledTimes(1);
	});

	it('different operation or project is not suppressed', () => {
		showSyncCompletedToast('push', 1);
		expect(showSyncCompletedToast('pull', 1)).toBe(true);
		expect(showSyncCompletedToast('push', 2)).toBe(true);
		expect(toast).toHaveBeenCalledTimes(3);
	});

	it('re-shows after TTL expires', () => {
		vi.useFakeTimers();
		showSyncCompletedToast('push', 1);
		expect(toast).toHaveBeenCalledTimes(1);
		vi.advanceTimersByTime(5001);
		expect(showSyncCompletedToast('push', 1)).toBe(true);
		expect(toast).toHaveBeenCalledTimes(2);
		vi.useRealTimers();
	});

	it('silenced in server mode suppresses toast', () => {
		setServerMode(true);
		setSyncToastSilenced(true);
		expect(showSyncCompletedToast('push', 1)).toBe(false);
		expect(toast).not.toHaveBeenCalled();
		expect(isSyncToastSilenced()).toBe(true);
	});

	it('silenced flag ignored in client mode', () => {
		setServerMode(false);
		setSyncToastSilenced(true);
		expect(showSyncCompletedToast('push', 1)).toBe(true);
		expect(toast).toHaveBeenCalledTimes(1);
	});
});