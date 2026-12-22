import { t } from '../../lib/i18n.js';
﻿export function getMissingMediaFromLocalChanges(payload) {
  if (!payload || !Array.isArray(payload.missing_media)) return [];
  return payload.missing_media.filter((x) => typeof x === 'string' && x.trim() !== '');
}

export function buildMissingMediaWarningMessage(missing) {
  const list = Array.isArray(missing) ? missing.filter(Boolean) : [];
  const count = list.length;
  const names = list.slice(0, 8).join(', ');
  const extra = count > 8 ? t('sync.missing_media_more', { count: count - 8 }) : '';
  return t(count === 1 ? 'sync.missing_media_warning_one' : 'sync.missing_media_warning_many', { count, names, extra });
}
