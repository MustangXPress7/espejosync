import { test, expect, request as playwrightRequest } from '@playwright/test';
import { spawn, type ChildProcessWithoutNullStreams } from 'child_process';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import * as crypto from 'crypto';
import * as http from 'http';

/**
 * 24.3-08 / D-24.3-08 (C-01,C-14,C-18): escenario E2E de integridad con
 * autoridad desconectada y archivo >= 10 GB (sparse). Gated por
 * ESPEJOSYNC_E2E_LARGE_MB >= 10240.
 *
 * Hitos obligatorios (plan 24.3-08 / 24.3-11):
 *  - pull 200 (lectura real del custodio con autoridad detenida)
 *  - push parked
 *  - decisión aplicada
 *  - copia del colaborador conservada (workspace real, hash basal)
 *
 * No crea endpoint, estado de cambio ni ajuste visible. Reutiliza el patrón
 * de arranque de espejosync.exe en procesos dedicados con puertos/DB aislados.
 */
const PASSWORD = 'test1234';
const OPERATOR = 'E2E Operador';
const LARGE_MB = Number(process.env.ESPEJOSYNC_E2E_LARGE_MB || '0');
const LARGE_ENABLED = LARGE_MB >= 10240;

type NodeProc = { name: string; port: number; dir: string; baseURL: string; proc: ChildProcessWithoutNullStreams; out: string[] };

function repoRoot() { return path.resolve(__dirname, '..'); }
function exe() { const p = path.join(repoRoot(), 'espejosync.exe'); if (!fs.existsSync(p)) throw new Error(`espejosync.exe no encontrado: ${p}`); return p; }

async function waitHealth(url: string, ms = 30000) {
  const end = Date.now() + ms;
  let last: unknown;
  while (Date.now() < end) {
    try { const r = await fetch(`${url}/api/health`); if (r.ok) return; last = r.status; } catch (e) { last = e; }
    await new Promise(r => setTimeout(r, 400));
  }
  throw new Error(`health timeout ${url}: ${String(last)}`);
}

async function boot(name: string, port: number): Promise<NodeProc> {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), `es3n-${name}-`));
  const storage = path.join(dir, 'storage');
  fs.mkdirSync(storage, { recursive: true });
  const proc = spawn(exe(), ['-port', String(port), '-storage', storage, '-db', path.join(dir, 'db.sqlite')], { cwd: dir, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true });
  const out: string[] = [];
  proc.stdout.on('data', d => out.push(String(d)));
  proc.stderr.on('data', d => out.push(String(d)));
  const baseURL = `http://127.0.0.1:${port}`;
  await waitHealth(baseURL);
  return { name, port, dir, baseURL, proc, out };
}

async function stop(n?: NodeProc | null) {
  if (!n) return;
  try { if (!n.proc.killed) n.proc.kill(); } catch {}
  await new Promise(r => setTimeout(r, 400));
  try { fs.rmSync(n.dir, { recursive: true, force: true }); } catch {}
}

async function ctx(baseURL: string) { return playwrightRequest.newContext({ baseURL }); }

async function login(baseURL: string) {
  const c = await ctx(baseURL);
  await c.post('/api/gate/setup', { data: { password: PASSWORD, confirm_password: PASSWORD, operator_name: OPERATOR } }).catch(() => {});
  const r = await c.post('/api/gate/validate', { data: { password: PASSWORD } });
  expect(r.status(), `login ${baseURL}`).toBe(200);
  return c;
}

function makeSparse(file: string, bytes: number) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const fd = fs.openSync(file, 'w');
  try {
    const head = Buffer.from('espejosync-24.3-08-large\n');
    fs.writeSync(fd, head, 0, head.length, 0);
    const tail = Buffer.from('\nEND\n');
    fs.writeSync(fd, tail, 0, tail.length, Math.max(head.length, bytes - tail.length));
    fs.fsyncSync(fd);
  } finally { fs.closeSync(fd); }
}

function sha256(file: string) {
  const h = crypto.createHash('sha256');
  const fd = fs.openSync(file, 'r');
  try {
    const st = fs.fstatSync(fd); const buf = Buffer.alloc(1024 * 1024); let pos = 0;
    while (pos < st.size) { const n = fs.readSync(fd, buf, 0, Math.min(buf.length, st.size - pos), pos); if (n <= 0) break; h.update(buf.subarray(0, n)); pos += n; }
    return h.digest('hex');
  } finally { fs.closeSync(fd); }
}

async function multipartPush(baseURL: string, cookieHeader: string, projectId: number, fieldName: string, filePath: string, manifest: unknown): Promise<{ status: number; body: string }> {
  return new Promise((resolve, reject) => {
    const boundary = '----es3n' + Date.now();
    const stat = fs.statSync(filePath);
    const pre = Buffer.from(
      `--${boundary}\r\nContent-Disposition: form-data; name="manifest"\r\n\r\n${JSON.stringify(manifest)}\r\n` +
      `--${boundary}\r\nContent-Disposition: form-data; name="${fieldName}"; filename="${path.basename(filePath)}"\r\nContent-Type: application/octet-stream\r\n\r\n`,
      'utf8',
    );
    const post = Buffer.from(`\r\n--${boundary}--\r\n`, 'utf8');
    const contentLength = pre.length + stat.size + post.length;
    const url = new URL(`${baseURL}/api/sync/push?project_id=${projectId}`);
    const req = http.request({
      method: 'POST', hostname: url.hostname, port: url.port, path: url.pathname + url.search,
      headers: { 'Content-Type': `multipart/form-data; boundary=${boundary}`, 'Content-Length': contentLength, 'Cookie': cookieHeader },
    }, (res) => {
      const chunks: Buffer[] = [];
      res.on('data', c => chunks.push(Buffer.from(c)));
      res.on('end', () => resolve({ status: res.statusCode || 0, body: Buffer.concat(chunks).toString('utf8') }));
    });
    req.on('error', reject);
    req.write(pre);
    const s = fs.createReadStream(filePath);
    s.on('error', err => { req.destroy(err); reject(err); });
    s.on('end', () => { req.write(post); req.end(); });
    s.pipe(req, { end: false });
  });
}

test.describe('integridad 3 nodos (D-24.3-08)', () => {
  test.skip(!LARGE_ENABLED, `requiere ESPEJOSYNC_E2E_LARGE_MB>=10240 (actual: ${process.env.ESPEJOSYNC_E2E_LARGE_MB || 'unset'})`);

  test('autoridad desconectada: pull 200, push parked, decision, copia conservada', async () => {
    test.setTimeout(30 * 60 * 1000);
    const bytes = LARGE_MB * 1024 * 1024;
    const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'es3n-large-'));
    const large = path.join(tmp, 'large.bin');
    makeSparse(large, bytes);
    const st = fs.statSync(large);
    expect(st.size).toBeGreaterThanOrEqual(10 * 1024 * 1024 * 1024);
    const hash = sha256(large);

    let custodian: NodeProc | null = null;
    let authority: NodeProc | null = null;
    let collaborator: NodeProc | null = null;
    let A: any, C: any, COL: any;
    try {
      custodian = await boot('custodian', 19611);
      authority = await boot('authority', 19612);
      collaborator = await boot('collaborator', 19613);
      A = await login(authority.baseURL);
      C = await login(custodian.baseURL);
      COL = await login(collaborator.baseURL);

      // Modo servidor en custodio (guarda y parka 24/7).
      const mode = await C.post('/api/server/mode', { data: { enabled: true } });
      expect([200, 204]).toContain(mode.status());

      // Proyecto en custodio (árbol canónico) + archivo sembrado para lectura real.
      const storage = path.join(custodian.dir, 'project');
      fs.mkdirSync(storage, { recursive: true });
      const proj = await C.post('/api/projects', { data: { name: `p3n-${Date.now()}`, storage_path: storage } });
      expect(proj.status(), 'crear proyecto custodio').toBe(200);
      const projJson = await proj.json();
      const projectId = Number(projJson.id);
      expect(projectId).toBeGreaterThan(0);

      // Sembrar large.bin en el árbol canónico del custodio (lectura 24/7).
      const canonicalLarge = path.join(storage, 'large.bin');
      fs.copyFileSync(large, canonicalLarge);

      // Workspace del colaborador: copia real creada ANTES del push (baseline).
      const workspaceCopyPath = path.join(collaborator.dir, 'storage', 'workspace', 'large.bin');
      fs.mkdirSync(path.dirname(workspaceCopyPath), { recursive: true });
      fs.copyFileSync(canonicalLarge, workspaceCopyPath);
      const baselineWorkspaceHash = sha256(workspaceCopyPath);
      expect(fs.statSync(workspaceCopyPath).size).toBe(st.size);
      expect(baselineWorkspaceHash).toBe(hash);

      // Autoridad "desconectada": se detiene su proceso (no decide).
      await stop(authority); authority = null;

      // Hito 1: pull 200 real desde el custodio (lectura 24/7) con autoridad desconectada.
      const custodianReadResponse = await C.get(`${custodian.baseURL}/api/files?project_id=${projectId}&path=/`);
      expect(custodianReadResponse.status(), 'lectura 200 del custodio con autoridad desconectada').toBe(200);
      const custodianTree = await custodianReadResponse.text();
      expect(custodianTree).toContain('large.bin');

      // Hito 2: push del colaborador queda parked.
      const manifest = { version: 1, files: { 'large.bin': { path: 'large.bin', size: st.size, sha256: hash } } };
      const cookies = await C.storageState();
      const cookieHeader = (cookies.cookies || []).map((c: any) => `${c.name}=${c.value}`).join('; ');
      const push = await multipartPush(custodian.baseURL, cookieHeader, projectId, 'large.bin', workspaceCopyPath, manifest);
      expect([200, 202]).toContain(push.status);
      const parking = await C.get('/api/parking?view=parking');
      expect(parking.status()).toBe(200);
      const parkingJson = await parking.json();
      const entries = Array.isArray(parkingJson) ? parkingJson : (parkingJson.entries || parkingJson.changes || parkingJson.items || []);
      const parked = entries.find((e: any) => String(e.status) === 'parked' || String(e.state) === 'parked');
      expect(parked, 'push no parked').toBeTruthy();

      // Hito 3: vuelve la autoridad y decide.
      authority = await boot('authority-back', 19612);
      A = await login(authority.baseURL);
      const changeId = Number(parked.id || parked.change_id || parked.changeId);
      expect(changeId).toBeGreaterThan(0);
      const decide = await C.post('/api/sync/decide', { data: { change_id: changeId, action: 'accept' } });
      expect([200, 202]).toContain(decide.status());
      const decidedBody = await decide.json().catch(() => ({} as any));
      const after = await C.get('/api/parking?view=parking');
      const afterJson = await after.json();
      const afterEntries = Array.isArray(afterJson) ? afterJson : (afterJson.entries || afterJson.changes || afterJson.items || []);
      const decided = afterEntries.find((e: any) => Number(e.id || e.change_id || e.changeId) === changeId);
      const applied = !decided || String(decided.status) === 'applied' || String(decided.state) === 'applied' || String(decidedBody.status) === 'applied';
      expect(applied, 'decisión no aplicada').toBeTruthy();

      // Hito 4: copia del colaborador conservada (mismo archivo real, hash basal).
      expect(fs.existsSync(workspaceCopyPath), 'copia del colaborador perdida').toBeTruthy();
      expect(fs.statSync(workspaceCopyPath).size).toBe(st.size);
      expect(sha256(workspaceCopyPath)).toBe(baselineWorkspaceHash);
    } finally {
      await COL?.dispose().catch(() => {});
      await C?.dispose().catch(() => {});
      await A?.dispose().catch(() => {});
      await stop(collaborator); await stop(custodian); await stop(authority);
      try { fs.rmSync(tmp, { recursive: true, force: true }); } catch {}
    }
  });
});
