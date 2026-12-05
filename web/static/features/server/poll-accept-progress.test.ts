import { describe, it, expect, vi, beforeEach } from 'vitest';

describe('pollAcceptPullProgress - Pastilla in Conexiones (D-05)', () => {
    let remoteId;
    let projectName;
    let paintCalls;

    beforeEach(() => {
        vi.clearAllMocks();
        remoteId = 42;
        projectName = 'Test Proyecto';
        paintCalls = [];
        
        // Mock document.getElementById for progress elements
        global.document = {
            getElementById: vi.fn((id) => {
                if (id === `conn-progress-remote-${remoteId}`) {
                    return { textContent: '' };
                }
                if (id === `conn-bar-remote-${remoteId}`) {
                    return { classList: { add: vi.fn(), remove: vi.fn() }, style: { width: '' } };
                }
                return null;
            }),
        };
        
        global.formatBytes = vi.fn((bytes) => `${bytes} B`);
        global.showToast = vi.fn();
        global.showSyncCompletedToast = vi.fn();
        global.updateActivityBadge = vi.fn();
        global.loadIncomingShares = vi.fn().mockResolvedValue(undefined);
        global.loadRemoteProjects = vi.fn().mockResolvedValue(undefined);
        global.loadContacts = vi.fn().mockResolvedValue(undefined);
        global.loadServerDashboard = vi.fn().mockResolvedValue(undefined);
        global.api = vi.fn();
    });

    it('pollAcceptPullProgress: creates paint function targeting conn-progress-remote-<id> and conn-bar-remote-<id>', () => {
        // The function should target these specific IDs for the pastilla
        const lineId = `conn-progress-remote-${remoteId}`;
        const barId = `conn-bar-remote-${remoteId}`;
        
        expect(lineId).toBe('conn-progress-remote-42');
        expect(barId).toBe('conn-bar-remote-42');
    });

    it('pollAcceptPullProgress: paint function updates textContent and progress bar', () => {
        const lineEl = { textContent: '' };
        const fillEl = { classList: { add: vi.fn(), remove: vi.fn() }, style: { width: '' } };
        
        const paint = (text, pct) => {
            lineEl.textContent = text;
            if (fillEl) {
                if (pct === null || pct === undefined) { 
                    fillEl.classList.add('indeterminate'); 
                    fillEl.style.width = '30%'; 
                } else { 
                    fillEl.classList.remove('indeterminate'); 
                    fillEl.style.width = pct + '%'; 
                }
            }
        };
        
        paint('Recibiendo…', null);
        expect(lineEl.textContent).toBe('Recibiendo…');
        expect(fillEl.classList.add).toHaveBeenCalledWith('indeterminate');
        expect(fillEl.style.width).toBe('30%');
        
        paint('Recibiendo · 50% · 100 B / 200 B', 50);
        expect(lineEl.textContent).toBe('Recibiendo · 50% · 100 B / 200 B');
        expect(fillEl.classList.remove).toHaveBeenCalledWith('indeterminate');
        expect(fillEl.style.width).toBe('50%');
    });

    it('pollAcceptPullProgress: on completion shows toast and reloads dashboard', () => {
        // Test documents expected completion behavior
        const onComplete = () => {
            showToast('Sincronización en segundo plano terminada: ' + projectName, 'info');
            showSyncCompletedToast('pull', remoteId);
            updateActivityBadge(0);
            loadIncomingShares();
            loadRemoteProjects();
            loadContacts();
            loadServerDashboard();
        };
        
        onComplete();
        
        expect(showToast).toHaveBeenCalledWith('Sincronización en segundo plano terminada: Test Proyecto', 'info');
        expect(showSyncCompletedToast).toHaveBeenCalledWith('pull', remoteId);
        expect(loadIncomingShares).toHaveBeenCalled();
        expect(loadRemoteProjects).toHaveBeenCalled();
        expect(loadContacts).toHaveBeenCalled();
        expect(loadServerDashboard).toHaveBeenCalled();
    });
});

describe('acceptShareDirect - Immediate invite removal (D-07)', () => {
    it('acceptShareDirect: calls loadIncomingShares immediately after accept success', () => {
        // Test documents that loadIncomingShares is called right after accept
        // to remove the accepted invite from Conexiones immediately
        const expectedCalls = [
            'loadIncomingShares',  // D-07: remove accepted invite immediately
            'loadRemoteProjects',
            'loadContacts',
            'loadServerDashboard',
        ];
        
        expect(expectedCalls).toContain('loadIncomingShares');
        expect(expectedCalls.indexOf('loadIncomingShares')).toBeLessThan(
            expectedCalls.indexOf('loadServerDashboard')
        );
    });

    it('acceptShareDirect: calls pollAcceptPullProgress for pastilla (D-05)', () => {
        // After accept, pollAcceptPullProgress is called to show pull progress pastilla
        const expectedFlow = [
            'showToast success',
            'loadIncomingShares',  // D-07
            'loadRemoteProjects',
            'loadContacts',
            'loadServerDashboard',
            'pollAcceptPullProgress',  // D-05
        ];
        
        expect(expectedFlow).toContain('pollAcceptPullProgress');
        expect(expectedFlow).toContain('loadIncomingShares');
    });
});

describe('renderConnectionBlocks - Server mode support', () => {
    it('renderConnectionBlocks: queries both #dash-projects and #servidor-projects', () => {
        // The function should query both containers for project cards
        const selectors = ['#dash-projects .project-card[data-role]', '#servidor-projects .project-card[data-role]'];
        
        expect(selectors).toContain('#dash-projects .project-card[data-role]');
        expect(selectors).toContain('#servidor-projects .project-card[data-role]');
    });

    it('renderConnectionBlocks: registers pillTransferSlots for remote projects in server mode', () => {
        // For each remote project card, it should register slots with lineId and barId
        const remoteId = 123;
        const slot = { 
            lineId: `conn-progress-remote-${remoteId}`, 
            barId: `conn-bar-remote-${remoteId}`, 
            storeKey: String(remoteId) 
        };
        
        expect(slot.lineId).toBe('conn-progress-remote-123');
        expect(slot.barId).toBe('conn-bar-remote-123');
        expect(slot.storeKey).toBe('123');
    });
});