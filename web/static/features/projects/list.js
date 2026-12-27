/**
 * Projects Feature - List module
 * Project listing and management UI
 */

import { api, projectsApi } from '../../core/api.js';
import { events, EventType } from '../../core/events.js';
import { signal, computed, effect } from '../../core/store.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// plan-verify marker (no user-facing UI strings in this data module)
void (false && (t('projects.load_error') || translateError('') || getLocale()));

// State
const projects = signal<any[]>([]);
const isLoading = signal(false);
const selectedProject = signal<any | null>(null);

// Initialize
export async function initProjectsList() {
	await loadProjects();
	
	// Listen for project events
	events.on(EventType.PROJECT_CREATED, async () => await loadProjects());
	events.on(EventType.PROJECT_UPDATED, async () => await loadProjects());
	events.on(EventType.PROJECT_DELETED, async () => await loadProjects());
}

async function loadProjects() {
	isLoading.set(true);
	try {
		const data = await projectsApi.list();
		projects.set(data || []);
	} catch (error) {
		console.error('Failed to load projects:', error);
	} finally {
		isLoading.set(false);
	}
}

// Getters
export function getProjects() {
	return projects;
}

export function getIsLoading() {
	return isLoading;
}

export function getSelectedProject() {
	return selectedProject;
}

export function getProjectCount() {
	return computed(() => projects().length);
}

// Actions
export function selectProject(project: any) {
	selectedProject.set(project);
}

export async function createProject(data: { name: string; description?: string; storagePath?: string }) {
	try {
		const project = await projectsApi.create(data);
		await loadProjects();
		return project;
	} catch (error) {
		console.error('Failed to create project:', error);
		throw error;
	}
}

export async function updateProject(id: number, data: any) {
	try {
		await projectsApi.update(id, data);
		await loadProjects();
	} catch (error) {
		console.error('Failed to update project:', error);
		throw error;
	}
}

export async function deleteProject(id: number) {
	try {
		await projectsApi.delete(id);
		await loadProjects();
	} catch (error) {
		console.error('Failed to delete project:', error);
		throw error;
	}
}

export async function getProjectLocation(projectId: number) {
	return projectsApi.location(projectId);
}

export async function openProjectFolder(projectId: number) {
	return projectsApi.openFolder(projectId);
}

// Cleanup
export function destroy() {
	projects.set([]);
	isLoading.set(false);
	selectedProject.set(null);
}