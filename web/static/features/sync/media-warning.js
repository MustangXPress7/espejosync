export function getMissingMediaFromLocalChanges(payload) {
  if (!payload || !Array.isArray(payload.missing_media)) return [];
  return payload.missing_media.filter((x) => typeof x === 'string' && x.trim() !== '');
}

export function buildMissingMediaWarningMessage(missing) {
  const list = Array.isArray(missing) ? missing.filter(Boolean) : [];
  const count = list.length;
  const names = list.slice(0, 8).join(', ');
  const extra = count > 8 ? ` y ${count - 8} más` : '';
  return `Este montaje usa ${count} clip${count === 1 ? '' : 's'} que no ${count === 1 ? 'está' : 'están'} en la carpeta: ${names}${extra}.`;
}
