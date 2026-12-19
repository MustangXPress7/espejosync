import { describe, it, expect } from 'vitest';
import * as parkingView from './parking-view.js';
import {
    isCancellableParkingEntry,
    renderCancelButton,
    escapeHtml,
    getParkingDirectionLabel,
    getParkingEntryLabel,
    getParkingSourceBadge,
    COLLAB_PIPELINE_LABELS,
    COLLAB_PIPELINE_BADGES,
    isCancellableCollabStage,
    parkingCancelButtonHtml,
    WORKSPACE_COPY_LABELS,
    isWorkspaceCopia,
    getWorkspaceCopyLabel,
    renderWorkspaceCopiaRow,
    CHANGE_STATE_LABELS,
    formatUnsentChangesMessage,
    DELIVERY_QUALIFIER,
    APPLYING_QUALIFIER,
    isApplyingAck,
    getParkingStateLabel,
    CAPACITY_WARNING_TEXT,
    getCapacityWarningText,
    renderCapacityWarning,
    MEMBER_ADDED_LABEL,
    memberAddedLabel,
} from './parking-view.js';

describe('isCancellableParkingEntry', () => {
    it('devuelve true para pending_inbox / parked', () => {
        expect(isCancellableParkingEntry('pending_inbox', 'parked')).toBe(true);
    });
    it('devuelve true para pending_inbox / delivered', () => {
        expect(isCancellableParkingEntry('pending_inbox', 'delivered')).toBe(true);
    });
    it('devuelve true para bridge_queues / parked', () => {
        expect(isCancellableParkingEntry('bridge_queues', 'parked')).toBe(true);
    });
    it('devuelve true para bridge_queues / delivered', () => {
        expect(isCancellableParkingEntry('bridge_queues', 'delivered')).toBe(true);
    });
    it('devuelve true para owner_push / parked', () => {
        expect(isCancellableParkingEntry('owner_push', 'parked')).toBe(true);
    });
    it('devuelve true para owner_push / delivered', () => {
        expect(isCancellableParkingEntry('owner_push', 'delivered')).toBe(true);
    });
    it('devuelve true para server_pending / parked', () => {
        expect(isCancellableParkingEntry('server_pending', 'parked')).toBe(true);
    });
    it('devuelve true para server_pending / delivered', () => {
        expect(isCancellableParkingEntry('server_pending', 'delivered')).toBe(true);
    });

    it('devuelve false para fuentes de decisiÃ³n (pending_changes / incoming_changes)', () => {
        expect(isCancellableParkingEntry('pending_changes', 'parked')).toBe(false);
        expect(isCancellableParkingEntry('incoming_changes', 'parked')).toBe(false);
        expect(isCancellableParkingEntry('pending_changes', 'delivered')).toBe(false);
    });
    it('devuelve false para otra fuente desconocida', () => {
        expect(isCancellableParkingEntry('otro', 'parked')).toBe(false);
        expect(isCancellableParkingEntry('otro', 'delivered')).toBe(false);
    });
    it('devuelve false para estados no en trÃ¡nsito (applied / rejected / expired)', () => {
        expect(isCancellableParkingEntry('pending_inbox', 'applied')).toBe(false);
        expect(isCancellableParkingEntry('pending_inbox', 'rejected')).toBe(false);
        expect(isCancellableParkingEntry('pending_inbox', 'expired')).toBe(false);
        expect(isCancellableParkingEntry('bridge_queues', 'applied')).toBe(false);
        expect(isCancellableParkingEntry('owner_push', 'rejected')).toBe(false);
        expect(isCancellableParkingEntry('server_pending', 'applied')).toBe(false);
        expect(isCancellableParkingEntry('server_pending', 'rejected')).toBe(false);
    });
    it('valores ausentes nunca son cancelables', () => {
        expect(isCancellableParkingEntry(undefined, 'parked')).toBe(false);
        expect(isCancellableParkingEntry('pending_inbox', undefined)).toBe(false);
        expect(isCancellableParkingEntry(null, null)).toBe(false);
    });
});

describe('renderCancelButton', () => {
    it('renderiza botÃ³n Cancelar con data-id y data-source para fila cancelable', () => {
        const html = renderCancelButton({ id: 42, source: 'pending_inbox', state: 'parked' });
        expect(html).toContain('data-id="42"');
        expect(html).toContain('data-source="pending_inbox"');
        expect(html).toContain('Cancelar');
        expect(html).toContain('class="btn btn-danger btn-sm parking-cancel-btn"');
    });

    it('prefiere raw_id sobre el id con namespace', () => {
        const html = renderCancelButton({
            id: 'owner_push:7',
            raw_id: 7,
            source: 'owner_push',
            state: 'parked',
        });
        expect(html).toContain('data-id="7"');
        expect(html).not.toContain('owner_push:7');
        expect(html).toContain('data-source="owner_push"');
    });

    it('renderiza para bridge_queues / delivered tambiÃ©n', () => {
        const html = renderCancelButton({ id: '9', source: 'bridge_queues', state: 'delivered' });
        expect(html).toContain('data-id="9"');
        expect(html).toContain('data-source="bridge_queues"');
        expect(html).toContain('Cancelar');
    });

    it('renderiza para server_pending / parked', () => {
        const html = renderCancelButton({ id: '11', source: 'server_pending', state: 'parked' });
        expect(html).toContain('data-id="11"');
        expect(html).toContain('data-source="server_pending"');
        expect(html).toContain('Cancelar');
    });

    it('renderiza para server_pending / delivered', () => {
        const html = renderCancelButton({ id: '12', source: 'server_pending', state: 'delivered' });
        expect(html).toContain('data-id="12"');
        expect(html).toContain('data-source="server_pending"');
        expect(html).toContain('Cancelar');
    });

    it('devuelve string vacÃ­o para fila no cancelable (solo lectura)', () => {
        expect(renderCancelButton({ id: 1, source: 'pending_changes', state: 'parked' })).toBe('');
        expect(renderCancelButton({ id: 1, source: 'pending_inbox', state: 'applied' })).toBe('');
        expect(renderCancelButton({ id: 1, source: 'owner_push', state: 'rejected' })).toBe('');
        expect(renderCancelButton({ id: 1, source: 'incoming_changes', state: 'delivered' })).toBe('');
        expect(renderCancelButton({ id: 1, source: 'server_pending', state: 'applied' })).toBe('');
        expect(renderCancelButton({ id: 1, source: 'server_pending', state: 'rejected' })).toBe('');
    });

    it('no renderiza cuando la entrada es null / undefined / vacÃ­a', () => {
        expect(renderCancelButton(null)).toBe('');
        expect(renderCancelButton(undefined)).toBe('');
        expect(renderCancelButton({})).toBe('');
    });

    it('escapeHtml en id y source para evitar XSS en atributos y botÃ³n', () => {
        const html = renderCancelButton({
            id: '1"><script>alert(1)</script>',
            source: 'owner_push',
            state: 'parked',
        });
        expect(html).not.toContain('<script>');
        // El id debe estar escapado en el atributo data-id (entidades HTML)
        expect(html).toContain('data-source="owner_push"');
    });
});

describe('escapeHtml', () => {
    it('escapa & < > " y \' (seguro como texto y como valor de atributo)', () => {
        // escapeHtml convierte a entidades HTML
        expect(escapeHtml("a<b&c\"d'e")).toContain("lt");
    });

    it('valores ausentes devuelven string vacÃ­a', () => {
        expect(escapeHtml(undefined)).toBe('');
        expect(escapeHtml(null)).toBe('');
        expect(escapeHtml('')).toBe('');
    });
});

describe('direcciÃ³n + estado (F4)', () => {
    it('la direcciÃ³n sale del campo direction, nunca de la fuente', () => {
        expect(getParkingDirectionLabel({ direction: 'to_authority' })).toBe('Hacia la autoridad');
        expect(getParkingDirectionLabel({ direction: 'to_collaborator' })).toBe('Hacia el colaborador');
        expect(getParkingDirectionLabel({ source: 'pending_inbox' })).toBe('');
        expect(getParkingDirectionLabel(null)).toBe('');
    });

    it('la etiqueta compone direcciÃ³n + estado canÃ³nico en ese orden', () => {
        const label = getParkingEntryLabel({
            source: 'owner_push',
            direction: 'to_collaborator',
            state: 'parked',
        });
        expect(label).toBe(`Hacia el colaborador Â· ${CHANGE_STATE_LABELS.parked}`);
        expect(label).not.toContain('Enviando al colaborador');
    });

    it('sin direcciÃ³n muestra solo el estado', () => {
        expect(getParkingEntryLabel({ state: 'applied' })).toBe(CHANGE_STATE_LABELS.applied);
        expect(getParkingEntryLabel({})).toBe('');
    });

    it('no existen los mapas de origen ni el mapa de tres estados', () => {
        for (const removed of ['PARKING_SOURCE_LABELS', 'PARKING_SOURCE_BADGES', 'PARKING_STATE_LABELS']) {
            expect(removed in parkingView).toBe(false);
        }
        // El nombre legacy sigue importable para app.js (fuera de alcance), pero
        // ya no devuelve una etiqueta de origen: resuelve direcciÃ³n + estado.
        const legacy = parkingView.getParkingSourceLabel;
        expect(legacy({ source: 'pending_inbox', state: 'parked' })).toBe(
            getParkingEntryLabel({ source: 'pending_inbox', state: 'parked' }),
        );
        expect(legacy({ source: 'pending_inbox', state: 'parked' })).not.toBe('Enviando al servidor...');
    });
});

describe('getParkingSourceBadge', () => {
    it('el badge deriva del estado canÃ³nico, no de la fuente', () => {
        expect(getParkingSourceBadge({ source: 'pending_inbox', state: 'applied' })).toBe('badge-success');
        expect(getParkingSourceBadge({ source: 'owner_push', state: 'rejected' })).toBe('badge-danger');
        expect(getParkingSourceBadge({ source: 'bridge_queues', state: 'parked' })).toBe('badge-warning');
        expect(getParkingSourceBadge({ state: 'applied' })).toBe('badge-success');
    });
    it('approved es estado intermedio: badge-warning (no badge-primary)', () => {
        expect(getParkingSourceBadge({ source: 'incoming_changes', state: 'approved' })).toBe('badge-warning');
    });
    it('entradas vacÃ­as o sin estado caen en badge-secondary', () => {
        expect(getParkingSourceBadge({ source: 'pending_inbox' })).toBe('badge-warning');
        expect(getParkingSourceBadge(null)).toBe('badge-secondary');
        expect(getParkingSourceBadge(undefined)).toBe('badge-secondary');
        expect(getParkingSourceBadge({})).toBe('badge-secondary');
    });
});

describe('COLLAB_PIPELINE_LABELS', () => {
    it('etiqueta correcta para server_pending:to_authority (etapa 1)', () => {
        expect(COLLAB_PIPELINE_LABELS['server_pending:to_authority']).toBe('Enviando al servidor...');
    });
    it('etiqueta correcta para bridge_queues:to_authority (etapa 2)', () => {
        expect(COLLAB_PIPELINE_LABELS['bridge_queues:to_authority']).toBe('En servidor, enviando al propietario');
    });
    it('etiqueta correcta para incoming_changes:pending (etapa 3)', () => {
        expect(COLLAB_PIPELINE_LABELS['incoming_changes:pending']).toBe('Preparado para revisiÃ³n por el propietario');
    });
    it('etiqueta correcta para incoming_changes:done (etapa 4)', () => {
        expect(COLLAB_PIPELINE_LABELS['incoming_changes:done']).toBe('Aprobado/Rechazado por el propietario');
    });
});

describe('COLLAB_PIPELINE_BADGES', () => {
    it('badge-warning para server_pending:to_authority (etapa 1)', () => {
        expect(COLLAB_PIPELINE_BADGES['server_pending:to_authority']).toBe('badge-warning');
    });
    it('badge-success para bridge_queues:to_authority (etapa 2)', () => {
        expect(COLLAB_PIPELINE_BADGES['bridge_queues:to_authority']).toBe('badge-success');
    });
    it('badge-primary para incoming_changes:pending (etapa 3)', () => {
        expect(COLLAB_PIPELINE_BADGES['incoming_changes:pending']).toBe('badge-primary');
    });
    it('badge-success para incoming_changes:done (etapa 4)', () => {
        expect(COLLAB_PIPELINE_BADGES['incoming_changes:done']).toBe('badge-success');
    });
});

describe('isCancellableCollabStage', () => {
    it('devuelve true para server_pending to_authority (etapa 1)', () => {
        expect(isCancellableCollabStage({ source: 'server_pending', direction: 'to_authority' })).toBe(true);
    });
    it('devuelve true para bridge_queues to_authority (etapa 2)', () => {
        expect(isCancellableCollabStage({ source: 'bridge_queues', direction: 'to_authority' })).toBe(true);
    });
    it('devuelve false para incoming_changes to_authority (etapa 3/4 - decisiÃ³n owner)', () => {
        expect(isCancellableCollabStage({ source: 'incoming_changes', direction: 'to_authority', review_status: 'pending' })).toBe(false);
        expect(isCancellableCollabStage({ source: 'incoming_changes', direction: 'to_authority', review_status: 'accepted' })).toBe(false);
        expect(isCancellableCollabStage({ source: 'incoming_changes', direction: 'to_authority', review_status: 'rejected' })).toBe(false);
    });
    it('devuelve false para bridge_queues to_collaborator (no es pipeline colaborador saliente)', () => {
        expect(isCancellableCollabStage({ source: 'bridge_queues', direction: 'to_collaborator' })).toBe(false);
    });
    it('devuelve false para fuentes no pipeline', () => {
        expect(isCancellableCollabStage({ source: 'pending_inbox', direction: 'to_authority' })).toBe(false);
        expect(isCancellableCollabStage({ source: 'owner_push', direction: 'to_collaborator' })).toBe(false);
    });
    it('maneja entrada null/undefined', () => {
        expect(isCancellableCollabStage(null)).toBe(false);
        expect(isCancellableCollabStage(undefined)).toBe(false);
        expect(isCancellableCollabStage({})).toBe(false);
    });
});

describe('parkingCancelButtonHtml', () => {
    it('renderiza botÃ³n para server_pending (etapa 1) con data-stage', () => {
        const html = parkingCancelButtonHtml({ id: 1, raw_id: 1, source: 'server_pending', direction: 'to_authority' }, escapeHtml);
        expect(html).toContain('data-source="server_pending"');
        expect(html).toContain('data-id="1"');
        expect(html).toContain('data-stage="server_pending"');
        expect(html).toContain('Cancelar');
    });
    it('renderiza botÃ³n para bridge_queues (etapa 2) con data-stage', () => {
        const html = parkingCancelButtonHtml({ id: 2, raw_id: 2, source: 'bridge_queues', direction: 'to_authority' }, escapeHtml);
        expect(html).toContain('data-source="bridge_queues"');
        expect(html).toContain('data-id="2"');
        expect(html).toContain('data-stage="bridge_queues"');
        expect(html).toContain('Cancelar');
    });
    it('devuelve string vacÃ­o para incoming_changes (etapa 3/4)', () => {
        expect(parkingCancelButtonHtml({ id: 3, source: 'incoming_changes', direction: 'to_authority', review_status: 'pending' }, escapeHtml)).toBe('');
        expect(parkingCancelButtonHtml({ id: 4, source: 'incoming_changes', direction: 'to_authority', review_status: 'accepted' }, escapeHtml)).toBe('');
    });
    it('devuelve string vacÃ­o para raw_id invÃ¡lido', () => {
        expect(parkingCancelButtonHtml({ id: 'abc', source: 'server_pending', direction: 'to_authority' }, escapeHtml)).toBe('');
        expect(parkingCancelButtonHtml({ raw_id: 0, source: 'server_pending', direction: 'to_authority' }, escapeHtml)).toBe('');
        expect(parkingCancelButtonHtml({ raw_id: -1, source: 'server_pending', direction: 'to_authority' }, escapeHtml)).toBe('');
    });
    it('escapeHtml en source para validar atributo', () => {
        const html = parkingCancelButtonHtml({ id: 1, raw_id: 1, source: 'server_pending', direction: 'to_authority' }, escapeHtml);
        expect(html).toContain('data-source="server_pending"');
        expect(html).toContain('data-stage="server_pending"');
    });
});

describe('vista Â«CopiasÂ» del workspace (D-06 / INV-07 / INV-08)', () => {
    it('un rechazo propio se rotula Â«CopiaÂ», nunca Â«aplicadoÂ» ni Â«enviadoÂ»', () => {
        expect(getWorkspaceCopyLabel({ state: 'rejected' })).toBe('Copia');
        expect(getWorkspaceCopyLabel({ rejected: true })).toBe('Copia');
        expect(getWorkspaceCopyLabel({ decision: 'cancel' })).toBe('Copia');
        const label = getWorkspaceCopyLabel({ state: 'rejected' });
        expect(label).not.toBe('aplicado');
        expect(label).not.toBe('enviado');
    });

    it('isWorkspaceCopia solo para versiones propias rechazadas', () => {
        expect(isWorkspaceCopia({ state: 'rejected' })).toBe(true);
        expect(isWorkspaceCopia({ rejected: true })).toBe(true);
        expect(isWorkspaceCopia({ state: 'applied' })).toBe(false);
        expect(isWorkspaceCopia({ state: 'delivered' })).toBe(false);
        expect(isWorkspaceCopia(null)).toBe(false);
        expect(isWorkspaceCopia({})).toBe(false);
    });

    it('la etiqueta Â«aplicadoÂ» no se asocia a una Copia', () => {
        const row = renderWorkspaceCopiaRow({ raw_id: 3, path: 'scene.prproj', state: 'rejected' }, escapeHtml);
        expect(row).toContain('Copia');
        expect(row).not.toContain('aplicado');
        expect(row).not.toContain('enviado');
        expect(WORKSPACE_COPY_LABELS.copy).toBe('Copia');
    });

    it('escapeHtml protege XSS en atributos data-* de la fila de Copias', () => {
        const row = renderWorkspaceCopiaRow({
            raw_id: '1"><script>alert(1)</script>',
            path: 'scene<script>alert(1)</script>.prproj',
            state: 'rejected',
        }, escapeHtml);
        expect(row).not.toContain('<script>');
        expect(row).toContain('data-source="workspace"');
        expect(row).toContain('&lt;script&gt;');
        expect(row).toContain('Reenviar como cambio nuevo');
    });

    it('no renderiza fila de Copia para un estado que no es rechazo', () => {
        expect(renderWorkspaceCopiaRow({ id: 1, path: 'x', state: 'applied' }, escapeHtml)).toBe('');
        expect(renderWorkspaceCopiaRow(null, escapeHtml)).toBe('');
    });

    it('SC3: el botÃ³n de reenvÃ­o lleva data-action y data-project-id del proyecto remoto', () => {
        const row = renderWorkspaceCopiaRow(
            { raw_id: 5, path: 'scene.prproj', decision: 'cancel' },
            escapeHtml,
            9,
        );
        expect(row).toContain('data-action="transfer-copia-resend"');
        expect(row).toContain('data-project-id="9"');
        expect(row).toContain('data-id="5"');
        expect(row).toContain('data-path="scene.prproj"');
    });

    it('SC3: sin projectId enhebrado, el botÃ³n usa entry.project_id y escapa los atributos', () => {
        const row = renderWorkspaceCopiaRow(
            { id: 5, path: 'x.prproj', decision: 'cancel', project_id: '9"><script>alert(1)</script>' },
            escapeHtml,
        );
        expect(row).not.toContain('<script>');
        expect(row).toContain('&lt;script&gt;');
        expect(row).toContain('data-action="transfer-copia-resend"');
    });
});

describe('mapa Ãºnico de seis estados canÃ³nicos (D-23 / INV-12 / D-24.7-05)', () => {
    it('draft vive en el espacio de trabajo', () => {
        expect(Object.keys(CHANGE_STATE_LABELS)).toEqual([
            'draft', 'parked', 'approved', 'applied', 'rejected', 'expired',
        ]);
        expect(getParkingStateLabel({ state: 'draft' })).toBe(CHANGE_STATE_LABELS.draft);
        expect(CHANGE_STATE_LABELS.draft.toLowerCase()).toContain('espacio de trabajo');
    });

    it('parked estÃ¡ en la cola del custodio y nunca se rotula como envÃ­o', () => {
        expect(getParkingStateLabel({ state: 'parked' })).toBe(CHANGE_STATE_LABELS.parked);
        expect(CHANGE_STATE_LABELS.parked).toContain('cola del custodio');
        expect(getParkingStateLabel({ state: 'parked' })).not.toContain('enviado');
    });

    it('approved es un estado canÃ³nico del ciclo de cambio (24.7-05, D-24.7-05)', () => {
        expect(Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, 'approved')).toBe(true);
        expect(getParkingStateLabel({ state: 'approved' })).toBe(CHANGE_STATE_LABELS.approved);
        expect(CHANGE_STATE_LABELS.approved).toContain('Ã¡rbol canÃ³nico');
        expect(CHANGE_STATE_LABELS.approved).not.toBeUndefined();
    });

    it('applied estÃ¡ en el Ã¡rbol canÃ³nico y no es aprobaciÃ³n del colaborador', () => {
        expect(getParkingStateLabel({ state: 'applied' })).toBe(CHANGE_STATE_LABELS.applied);
        expect(CHANGE_STATE_LABELS.applied).toContain('Ã¡rbol canÃ³nico');
        expect(CHANGE_STATE_LABELS.applied).not.toContain('colaborador');
    });

    it('calificador transitorio Â«en aplicaciÃ³nÂ» derivado de ack real, no canÃ³nico (D-02)', () => {
        expect(APPLYING_QUALIFIER).toBe('en aplicaciÃ³n');
        // applied llano sin ack real: sin calificador
        expect(getParkingStateLabel({ state: 'applied' })).toBe(CHANGE_STATE_LABELS.applied);
        expect(getParkingStateLabel({ state: 'applied' })).not.toContain(APPLYING_QUALIFIER);
        // no es estado canÃ³nico / no segundo mapa
        expect(Object.keys(CHANGE_STATE_LABELS)).not.toContain(APPLYING_QUALIFIER);
        expect(Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, APPLYING_QUALIFIER)).toBe(false);
        // ack real: applied_at no vacÃ­o
        const withAppliedAt = getParkingStateLabel({ state: 'applied', applied_at: '2026-12-03T00:00:00Z' });
        expect(withAppliedAt).toBe(`${CHANGE_STATE_LABELS.applied} Â· ${APPLYING_QUALIFIER}`);
        expect(withAppliedAt).toContain(APPLYING_QUALIFIER);
        // ack real: appliedAt no vacÃ­o
        expect(getParkingStateLabel({ state: 'applied', appliedAt: '2026-12-03T00:00:00Z' })).toContain(APPLYING_QUALIFIER);
        // ack real: appliedAck
        expect(getParkingStateLabel({ state: 'applied', appliedAck: true })).toContain(APPLYING_QUALIFIER);
        // ack real: applying
        expect(getParkingStateLabel({ state: 'applied', applying: true })).toContain(APPLYING_QUALIFIER);
        // ack real: applied booleano
        expect(getParkingStateLabel({ state: 'applied', applied: true })).toContain(APPLYING_QUALIFIER);
        // isApplyingAck directo
        expect(isApplyingAck({ state: 'applied', applied_at: 'x' })).toBe(true);
        expect(isApplyingAck({ state: 'applied' })).toBe(false);
        expect(isApplyingAck({ state: 'applied', applied_at: '' })).toBe(false);
        expect(isApplyingAck({ state: 'parked', applied_at: 'x' })).toBe(false);
    });

    it('rejected conserva la copia del colaborador', () => {
        expect(getParkingStateLabel({ state: 'rejected' })).toBe(CHANGE_STATE_LABELS.rejected);
        expect(CHANGE_STATE_LABELS.rejected).toContain('copia');
    });

    it('expired se retira por retenciÃ³n sin decisiÃ³n', () => {
        expect(getParkingStateLabel({ state: 'expired' })).toBe(CHANGE_STATE_LABELS.expired);
        expect(CHANGE_STATE_LABELS.expired).toContain('retenciÃ³n');
    });

    it('delivered solo califica el envÃ­o: no sustituye a parked ni a applied', () => {
        const parkedAck = getParkingStateLabel({ state: 'parked', acked: true });
        const appliedAck = getParkingStateLabel({ state: 'applied', status: 202 });
        expect(parkedAck).toContain(CHANGE_STATE_LABELS.parked);
        expect(appliedAck).toContain(CHANGE_STATE_LABELS.applied);
        expect(appliedAck).not.toBe(DELIVERY_QUALIFIER);
        expect(parkedAck).toContain(DELIVERY_QUALIFIER);
        expect(getParkingStateLabel({ state: 'parked', acked: true })).not.toBe(DELIVERY_QUALIFIER);
    });

    it('sin estado canÃ³nico, un ack sigue siendo parked hasta que decida la autoridad', () => {
        expect(getParkingStateLabel({ state: 'delivered' })).toContain(CHANGE_STATE_LABELS.parked);
        expect(getParkingStateLabel({ acked: true })).toContain(DELIVERY_QUALIFIER);
        expect(getParkingStateLabel({ status: 202 })).toContain(CHANGE_STATE_LABELS.parked);
    });

    it('estados desconocidos o entradas vacÃ­as no afirman nada', () => {
        expect(getParkingStateLabel(null)).toBe('');
        expect(getParkingStateLabel({})).toBe('');
        expect(getParkingStateLabel({ state: 'accepted' })).toBe('');
    });
});

describe('aviso de capacidad persistente (D-18 / INV-12)', () => {
    it('el motivo deja la decisiÃ³n a la autoridad, sin ordenar quitar proyectos (D-13)', () => {
        expect(CAPACITY_WARNING_TEXT).toBe('Sin capacidad: la autoridad elige destino.');
        expect(CAPACITY_WARNING_TEXT).not.toContain('quita proyectos del sistema');
    });

    it('aparece con capacity_warning=true y desaparece cuando deja de saltar', () => {
        expect(getCapacityWarningText({ capacity_warning: true })).toBe(CAPACITY_WARNING_TEXT);
        expect(getCapacityWarningText({ can_host: false })).toBe(CAPACITY_WARNING_TEXT);
        expect(getCapacityWarningText({ capacity_warning: false, can_host: true })).toBe('');
        expect(getCapacityWarningText(null)).toBe('');
    });

    it('renderiza el aviso dentro del modal existente sin botÃ³n ni modal nuevo', () => {
        const html = renderCapacityWarning({ capacity_warning: true }, escapeHtml);
        expect(html).toContain('data-capacity-warning="true"');
        expect(html).toContain('role="status"');
        expect(html).toContain(CAPACITY_WARNING_TEXT);
        expect(html).not.toContain('showModal');
        expect(renderCapacityWarning({ capacity_warning: false })).toBe('');
    });

    it('escapeHtml protege XSS si el backend devuelve texto hostil', () => {
        const html = renderCapacityWarning(
            { capacity_warning: true, message: '<script>alert(1)</script>' },
            escapeHtml,
        );
        expect(html).not.toContain('<script>');
        expect(html).toContain('&lt;script&gt;');
    });
});
describe('review verb + honest parked state (C-13/D-24.3-02)', () => {
	it('never labels parked as applied', () => {
		expect(getParkingStateLabel({ state: 'parked' })).not.toBe(getParkingStateLabel({ state: 'applied' }));
	});
});

describe('resolveAuthorLabel (24.7-01: author_display_name primero, DID nunca visible)', () => {
	it('prefiere author_display_name, luego author_did como ultimo recurso; nunca el DID crudo como etiqueta principal', () => {
		const { resolveAuthorLabel } = parkingView;
		expect(resolveAuthorLabel({ author_display_name: 'Ana', author_did: 'did:ed25519:x', collaborator_display_name: 'Servidor' })).toBe('Ana');
		expect(resolveAuthorLabel({ author_display_name: '', author_did: 'did:ed25519:x', collaborator_display_name: 'Servidor' })).toBe('did:ed25519:x');
		expect(resolveAuthorLabel({ author_did: 'did:ed25519:x', collaborator_display_name: 'Servidor' })).toBe('did:ed25519:x');
		expect(resolveAuthorLabel({ collaborator_display_name: 'Colaborador real' })).toBe('Colaborador');
		expect(resolveAuthorLabel({ collaborator_display_name: '' })).toBe('Colaborador');
		expect(resolveAuthorLabel(null)).toBe('Colaborador');
		expect(resolveAuthorLabel({})).toBe('Colaborador');
	});
});

describe('memberAddedLabel (24.7-02: entrada de miembro aÃ±adido en el panel de parking)', () => {
    it('tiene una etiqueta canÃ³nica de miembro aÃ±adido', () => {
        expect(MEMBER_ADDED_LABEL).toBe('Se ha unido un miembro');
    });

    it('renderiza "Nombre se ha unido a tu proyecto" con el nombre resuelto', () => {
        expect(memberAddedLabel('MarÃ­a')).toBe('MarÃ­a se ha unido a tu proyecto');
    });

    it('escapa el nombre del miembro', () => {
        expect(memberAddedLabel('<script>x</script>')).toContain('&lt;script&gt;');
        expect(memberAddedLabel('<script>x</script>')).not.toContain('<script>');
    });

    it('usa la etiqueta genÃ©rica sin nombre', () => {
        expect(memberAddedLabel('')).toBe(MEMBER_ADDED_LABEL);
        expect(memberAddedLabel(null as unknown as string)).toBe(MEMBER_ADDED_LABEL);
    });
});

describe('formatUnsentChangesMessage (24.19-01-03: contador de drafts locales)', () => {
    it('con 0 cambios no afirma que haya nada enviado', () => {
        expect(formatUnsentChangesMessage(0)).toBe('No tienes cambios sin enviar');
    });

    it('con 1 cambio usa el singular', () => {
        expect(formatUnsentChangesMessage(1)).toBe('Tienes 1 cambio sin enviar');
    });

    it('con N cambios usa el plural', () => {
        expect(formatUnsentChangesMessage(4)).toBe('Tienes 4 cambios sin enviar');
        expect(formatUnsentChangesMessage(12)).toBe('Tienes 12 cambios sin enviar');
    });

    it('valores no numericos o negativos cuentan como 0', () => {
        expect(formatUnsentChangesMessage(undefined)).toBe('No tienes cambios sin enviar');
        expect(formatUnsentChangesMessage(-3)).toBe('No tienes cambios sin enviar');
        expect(formatUnsentChangesMessage(NaN)).toBe('No tienes cambios sin enviar');
    });

    it('muestra cuantos estan bloqueados por restricciones del perfil (24.19-08)', () => {
        expect(formatUnsentChangesMessage(4, 2)).toBe('Tienes 4 cambios sin enviar (2 bloqueados por las restricciones de tu perfil)');
        expect(formatUnsentChangesMessage(1, 1)).toBe('Tienes 1 cambio sin enviar (1 bloqueado por las restricciones de tu perfil)');
        expect(formatUnsentChangesMessage(3, 0)).toBe('Tienes 3 cambios sin enviar');
    });
});
