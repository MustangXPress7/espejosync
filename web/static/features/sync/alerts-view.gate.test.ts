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

  it('humanizes unknown actions with notification prefix (no raw snake_case)', () => {
    const label = activityActionLabel('weird_backend_event');
    expect(label).toBe(t('sync.unknown_activity', { type: 'Weird backend event' }));
    expect(label).toContain('Weird backend event');
    expect(label).not.toBe('weird_backend_event');
    expect(label).not.toContain('weird_backend_event');
  });

  it('falls back safely for empty/missing action', () => {
    expect(activityActionLabel('')).toBe(t('sync.activity_fallback'));
    expect(activityActionLabel(undefined)).toBe(t('sync.activity_fallback'));
    expect(activityActionLabel(null)).toBe(t('sync.activity_fallback'));
  });

  it('returns English unknown fallback when lang is en', () => {
    setLang('en', { persistLocal: false });
    const label = activityActionLabel('weird_backend_event');
    expect(label).toBe(t('sync.unknown_activity', { type: 'Weird backend event' }));
    expect(label).toContain('Weird backend event');
  });
});