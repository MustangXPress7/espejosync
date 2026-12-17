/**
 * Users Feature - Invitations module
 * Handles creating, accepting, and managing invitations with EdDSA JWT
 */

import { api } from '../../core/api.js';
import { copyToClipboard } from '../../core/clipboard.js';
import { t, getLocale, translateError } from '../../lib/i18n.js';
import { events, EventType, emitToast, emitConfirm } from '../../core/events.js';
import { signal, computed } from '../../core/store.js';
import { 
	getOrCreateIdentity, 
	createInvitationToken, 
	parseInvitationUrl, 
	buildInvitationUrl,
	verifyJWT,
	importPublicKey,
} from '../../lib/crypto.js';

// State
const pendingInvites = signal<any[]>([]);
const sentInvites = signal<any[]>([]);
const isLoading = signal(false);
const isCreating = signal(false);
const createForm = signal({
	projectId: 0,
	folderPath: '/',
	access: 'rw' as 'rw' | 'ro',
	targetUserId: '', // optional - for direct invite
});

// Initialize
export async function initInvitations() {
	await loadPendingInvites();
	await loadSentInvites();
	
	// Listen for invite events
	events.on(EventType.NETWORK_INVITE_RECEIVED, async (data: any) => {
		await loadPendingInvites();
	});
}

async function loadPendingInvites() {
	isLoading.set(true);
	try {
		const data = await api.invites.pending();
		pendingInvites.set(data || []);
	} catch (error) {
		console.error('Failed to load pending invites:', error);
	} finally {
		isLoading.set(false);
	}
}

async function loadSentInvites() {
	try {
		// For now, we'll get this from projects invites
		// This would need a proper API endpoint
	} catch (error) {
		console.error('Failed to load sent invites:', error);
	}
}

// Getters
export function getPendingInvites() {
	return pendingInvites;
}

export function getSentInvites() {
	return sentInvites;
}

export function getIsLoading() {
	return isLoading;
}

export function getIsCreating() {
	return isCreating;
}

export function getCreateForm() {
	return createForm;
}

export function setCreateForm(form: Partial<typeof createForm.value>) {
	createForm.set({ ...createForm(), ...form });
}

// Create invitation
export async function createInvitation(projectId: number, options: {
	folderPath?: string;
	access?: 'rw' | 'ro';
	targetUserId?: string;
} = {}) {
	const { folderPath = '/', access = 'rw', targetUserId } = options;
	
	isCreating.set(true);
	
	try {
		// Get our global identity
		const identity = await getOrCreateIdentity();
		
		// Get project name
		const project = await api.projects.get(projectId);
		if (!project) throw new Error(t('error.project_not_found'));
		
		// Create JWT token
		const token = await createInvitationToken({
			issuerUserId: identity.userId,
			targetUserId,
			projectId,
			projectName: project.name,
			access,
			folderPath,
		}, identity.privateKey);
		
		// Build invitation URL
		const inviteUrl = buildInvitationUrl(token, identity.userId);
		
		// Also create server-side invite for tracking
		const serverInvite = await api.projects.invites.create(projectId, {
			folder_path: folderPath,
			access,
			target_user_id: targetUserId ? parseInt(targetUserId.replace(/\D/g, ''), 10) : undefined,
		});
		
		// Add to sent invites
		sentInvites.set([...sentInvites(), {
			...serverInvite,
			token,
			url: inviteUrl,
			created_at: new Date().toISOString(),
		}]);
		
		emitToast('success', t('users.invite_created'));
		
		return { token, url: inviteUrl, serverInvite };
	} catch (error: any) {
		console.error('Failed to create invitation:', error);
		emitToast('error', translateError(error.data?.error || error) || t('users.invite_create_error'));
		throw error;
	} finally {
		isCreating.set(false);
	}
}

// Copy invitation URL through the single clipboard helper (INV-12). The toast
// follows the real outcome: no ack, no "copiado" claim.
export async function copyInvitationUrl(url: string) {
	try {
		await copyToClipboard(url);
		emitToast('success', t('users.invite_link_copied'));
	} catch (error) {
		emitToast('error', t('users.invite_link_copy_error'));
	}
}

// Accept invitation
export async function acceptInvitation(token: string, displayName?: string) {
	try {
		// Verify token locally first
		const parsed = parseInvitationUrl(`espejosync://join?token=${token}&peer_id=check`);
		if (!parsed) throw new Error(t('users.invalid_token'));
		
		// The token is a JWT - we need the issuer's public key to verify
		// For now, we'll let the server verify and accept
		const response = await api.join.accept(token, displayName);
		
		emitToast('success', t('users.invite_accepted'));
		
		// Reload pending
		await loadPendingInvites();
		
		// Notify contact sync
		events.emit(EventType.NETWORK_INVITE_RECEIVED, { token });
		
		return response;
	} catch (error: any) {
		console.error('Failed to accept invitation:', error);
		emitToast('error', translateError(error.data?.error || error) || t('users.invite_accept_error'));
		throw error;
	}
}

// Reject invitation
export async function rejectInvitation(token: string) {
	emitConfirm({
		title: t('users.reject_invite_title'),
		message: t('users.reject_invite_confirm'),
		confirmLabel: t('users.reject'),
		onConfirm: async () => {
			try {
				await api.invites.reject(token);
				emitToast('success', t('users.invite_rejected'));
				await loadPendingInvites();
			} catch (error: any) {
				emitToast('error', translateError(error.data?.error || error) || t('users.invite_reject_error'));
			}
		},
	});
}

// Accept pending invite from list
export async function acceptPendingInvite(invite: any) {
	await acceptInvitation(invite.token);
}

// Reject pending invite from list
export async function rejectPendingInvite(invite: any) {
	await rejectInvitation(invite.token);
}

// Verify invitation token (local verification)
export async function verifyInvitationToken(token: string, issuerPublicKey: CryptoKey): Promise<any> {
	try {
		const payload = await verifyJWT(token, issuerPublicKey);
		return payload;
	} catch (error) {
		return null;
	}
}

// Get invitation URL for sharing
export function getInvitationUrl(token: string, issuerUserId: string): string {
	return buildInvitationUrl(token, issuerUserId);
}

// Parse invitation from URL (e.g., from deep link)
export function parseInvitationFromUrl(url: string) {
	return parseInvitationUrl(url);
}

// Handle deep link
export async function handleDeepLink(url: string) {
	const parsed = parseInvitationUrl(url);
	if (!parsed) return false;
	
	// Show confirmation modal
	emitConfirm({
		title: t('users.join_project_title'),
		message: t('users.join_project_confirm'),
		confirmLabel: t('users.join'),
		onConfirm: () => acceptInvitation(parsed.token),
	});
	
	return true;
}

// Check if URL is an invitation link
export function isInvitationUrl(url: string): boolean {
	return parseInvitationUrl(url) !== null;
}

// Cleanup
export function destroy() {
	pendingInvites.set([]);
	sentInvites.set([]);
	isLoading.set(false);
	isCreating.set(false);
	createForm.set({ projectId: 0, folderPath: '/', access: 'rw', targetUserId: '' });
}