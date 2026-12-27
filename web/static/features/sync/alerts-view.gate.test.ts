import { describe, it, expect, beforeEach } from 'vitest';
import { activityActionLabel } from './alerts-view.js';
import { setLang, t } from '../../lib/i18n.js';

describe('25.6 alerts-view action labels (P-01 / D-25.6-15)', () => {
  beforeEach(() => {
    setLang('es', { persistLocal: false });
  });

  it('maps known actions to i18n labels', () => {
    expect(activityActionLabel('upload')).toBe(t('sync.action_upload'));
    expect(activityActionLabel('contact_request_accepted')).toBe(t('sync.contact_request_accepted'));
  });

  it('returns generic fallback for unknown actions (no mixed-language leak)', () => {
    const label = activityActionLabel('weird_backend_event');
    expect(label).toBe(t('sync.activity_fallback'));
    expect(label).not.toContain('weird_backend_event');
    expect(label).not.toMatch(/Project locked|weird/i);
  });

  it('maps project lock/force actions to Spanish labels (25.6-25/26)', () => {
    expect(activityActionLabel('project_locked')).toBe(t('sync.action_project_locked'));
    expect(activityActionLabel('project_unlocked')).toBe(t('sync.action_project_unlocked'));
    expect(activityActionLabel('project_force_sync')).toBe(t('sync.action_project_force_sync'));
    expect(activityActionLabel('force_push')).toBe(t('sync.action_force_push'));
    expect(activityActionLabel('project_locked')).not.toMatch(/Project locked/);
  });

  it('falls back safely for empty/missing action', () => {
    expect(activityActionLabel('')).toBe(t('sync.activity_fallback'));
    expect(activityActionLabel(undefined)).toBe(t('sync.activity_fallback'));
    expect(activityActionLabel(null)).toBe(t('sync.activity_fallback'));
  });

  it('returns English generic fallback for unknown action when lang is en (no mixed lang)', () => {
    setLang('en', { persistLocal: false });
    const label = activityActionLabel('weird_backend_event');
    expect(label).toBe(t('sync.activity_fallback'));
    expect(label).not.toMatch(/Notificación/);
  });
});