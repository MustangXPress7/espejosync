/**
 * Users Feature - Profile module
 * Handles user profile display and editing
 */

import { api } from '../../core/api.js';
import { t, translateError } from '../../lib/i18n.js';
import { events, EventType, emitToast } from '../../core/events.js';
import { signal, computed, effect } from '../../core/store.js';
import { getOrCreateIdentity } from '../../lib/crypto.js';

// State
const userProfile = signal<any>(null);
const isLoading = signal(false);
const isEditing = signal(false);
const editForm = signal({
	display_name: '',
});

// Initialize
export async function initProfile() {
	await loadProfile();
	
	// Listen for profile updates
	events.on(EventType.User_PROFILE_UPDATED, async () => {
		await loadProfile();
	});
	
	// Listen for auth changes
	events.on(EventType.AUTH_LOGIN, async () => {
		await loadProfile();
	});
}

async function loadProfile() {
	isLoading.set(true);
	try {
		const data = await api.user.profile();
		userProfile.set(data);
		editForm.set({ display_name: data.display_name || data.visible_name || data.username || '' });
	} catch (error) {
		console.error('Failed to load profile:', error);
		emitToast('error', t('users.profile_load_error'));
	} finally {
		isLoading.set(false);
	}
}

// Getters
export function getUserProfile() {
	return userProfile;
}

export function getIsLoading() {
	return isLoading;
}

export function getIsEditing() {
	return isEditing;
}

export function getEditForm() {
	return editForm;
}

export function getDisplayName() {
	return computed(() => {
		const profile = userProfile();
		return profile?.display_name || profile?.visible_name || profile?.username || t('users.default_name');
	});
}

export function getUserId() {
	return computed(() => userProfile()?.id);
}

export function getUsername() {
	return computed(() => userProfile()?.username);
}

export function getAvatarInitial() {
	return computed(() => {
		const profile = userProfile();
		const name = profile?.username || profile?.display_name || '?';
		return name.charAt(0).toUpperCase();
	});
}

// Actions
export function startEditing() {
	isEditing.set(true);
}

export function cancelEditing() {
	const profile = userProfile();
	editForm.set({ display_name: profile?.display_name || profile?.visible_name || profile?.username || '' });
	isEditing.set(false);
}

export async function saveProfile() {
	const form = editForm();
	if (!form.display_name.trim()) {
		emitToast('warning', t('users.name_empty_warning'));
		return;
	}
	
	isLoading.set(true);
	try {
		await api.user.updateProfile({ display_name: form.display_name.trim() });
		emitToast('success', t('users.profile_updated'));
		isEditing.set(false);
		events.emit(EventType.User_PROFILE_UPDATED);
	} catch (error: any) {
		console.error('Failed to update profile:', error);
		emitToast('error', translateError(error.data?.error || error) || t('users.profile_update_error'));
	} finally {
		isLoading.set(false);
	}
}

export async function getOrCreateGlobalIdentity() {
	try {
		const identity = await getOrCreateIdentity();
		return identity.userId;
	} catch (error) {
		console.error('Failed to get global identity:', error);
		return null;
	}
}

// Cleanup
export function destroy() {
	userProfile.set(null);
	isLoading.set(false);
	isEditing.set(false);
	editForm.set({ display_name: '' });
}