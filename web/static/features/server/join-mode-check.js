import { t } from '../../lib/i18n.js';
export function decideJoinMode(payload, targetHealth) {
    if (!payload?.server_url) {
        return { allow: true, message: null };
    }
    if (!targetHealth) {
        return { allow: true, message: null };
    }
    if (targetHealth.server_mode !== true) {
        return { allow: true, message: null };
    }
    const projectId = Number(payload?.project_id);
    if (projectId > 0) {
        return { allow: true, level: 'info', message: t('server.join_server_mode_continuing') };
    }
    return { allow: false, level: 'warning', message: t('server.join_target_is_server') };
}
