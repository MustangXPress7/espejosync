import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const source = () => readFileSync(resolve(process.cwd(), 'web/static/app.js'), 'utf8');
// 24.14-04: renderSharedProjects/renderContactHub moved to
// users-contacts.js; their slices now read the owning module (identical
// assertions below).
const usersModule = () => readFileSync(resolve(process.cwd(), 'web/static/features/users/users-contacts.js'), 'utf8');
// D-24.11-01: loadServerDashboard moved to server-dashboard.js; its body
// assertions now read that module (same pinned strings at the deps seam).
const dashboardModule = () => readFileSync(resolve(process.cwd(), 'web/static/features/server/server-dashboard.js'), 'utf8');
const bundle = () => readFileSync(resolve(process.cwd(), 'web/static/dist/app.js'), 'utf8');
// 24.14-03: buildConnectionsCards moved to projects-dashboard.js; its slice
// now reads the owning module (identical assertions below).
const projectsModule = () => readFileSync(resolve(process.cwd(), 'web/static/features/projects/projects-dashboard.js'), 'utf8');

describe('23.19-05 — D-10: explicit "Sin proyectos" in the contact hub', () => {
    it('renderSharedProjects states the absence instead of omitting the section', () => {
        const app = usersModule();
        const start = app.indexOf('function renderSharedProjects');
        const end = app.indexOf('function renderContactHub');
        expect(start).toBeGreaterThan(-1);
        expect(end).toBeGreaterThan(start);
        const render = app.slice(start, end);
        expect(render).toContain('theirs.length === 0 && mine.length === 0');
        expect(render).toContain('<em>Sin proyectos</em>');
        expect(render).not.toContain('No compartís proyectos con este contacto todavía.');
        expect(render).not.toContain('No hay proyectos alojados en este servidor todavía.');
    });

    it('renderContactHub keeps using the single shared-projects renderer', () => {
        const app = usersModule();
        const hub = app.slice(app.indexOf('function renderContactHub'));
        expect(hub).toContain('renderSharedProjects(shared, contact)');
        expect(bundle()).toContain('<em>Sin proyectos</em>');
    });
});

describe('23.19-05 — D-11: pending contacts never become owners', () => {
    it('loadServerDashboard gates collaborators with isAcceptedContact', () => {
        const app = source();
        const dashMod = dashboardModule();
        expect(app).toContain("contactDetailStateLabel, isAcceptedContact } from './features/server/contact-state.js'");
        expect(dashMod).toContain('buildCollaboratorModel(serverContacts, activeRemoteProjects');
        expect(dashMod).toContain('const collaborators = modeledCollaborators.filter');
        expect(dashMod).toContain('return !contact || deps.isAcceptedContact(contact);');
        expect(bundle()).toContain('isAcceptedContact');
    });
});

describe('23.19-09 — el desplegable existente sirve también a colaboradores', () => {
    it('buildConnectionsCards fetches shared-projects for every contact and renders the hub in the existing dropdown', () => {
        const app = projectsModule();
        const start = app.indexOf('async function buildConnectionsCards');
        const end = app.indexOf('export function bindConnectionsCards(container) {');
        expect(start).toBeGreaterThan(-1);
        expect(end).toBeGreaterThan(start);
        const builder = app.slice(start, end);
        // Owner-agnostic: the fetch happens for every contact in the column,
        // not behind a server/propietario gate.
        expect(builder).toContain("apiRaw('/api/contacts/' + c.id + '/shared-projects')");
        expect(builder).toContain('sharedByContactId.set(c.id, shared)');
        expect(builder).toContain('sharedByContactId,');
        expect(builder).toContain('renderContactHub(c, shared)');
        // Reuses contact-extra-<id>; no new tab/modal/endpoint surface.
        expect(builder).toContain('id="contact-extra-${c.id}"');
        expect(builder).not.toContain('contact-shared-modal');
        expect(bundle()).toContain('sharedByContactId');
    });
});
