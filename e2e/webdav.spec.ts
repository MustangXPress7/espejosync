import { test, expect, request as apiRequest, type APIRequestContext } from '@playwright/test';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import * as crypto from 'crypto';
import { unlockGate } from './helpers';

// Suite WebDAV contra la instancia local del `webServer` de playwright.config.
//
// Por qué usa un `APIRequestContext` propio y no `page.request`:
// `page.request` comparte el tarro de cookies del contexto del navegador, asi que
// cada peticion arrastraba la cookie del gate ademas del Basic auth. Un cliente
// WebDAV real nunca manda cookies de sesion, asi que la suite usa un contexto
// limpio: lo que se prueba es el contrato WebDAV, no la sesion del gate.
//
// Nota de tamano: el round trip >1GB ya lo cubre `TestWebDAVOverTLSBigFile` en Go
// (detras de ESPEJOSYNC_WEBDAV_E2E_MB). Aqui basta un payload grande pero en
// memoria. 200MB de `crypto.randomBytes` por test hacia la suite inusable (y
// Playwright reinicia el worker tras cada fallo, con lo que se regeneraba el
// fichero las 4 veces). Se puede subir con WEBDAV_E2E_MB.
const SIZE_MB = Number(process.env.WEBDAV_E2E_MB ?? 32);
const LARGE_FILE_SIZE = SIZE_MB * 1024 * 1024;

// Nombre estable entre reinicios de worker: si el fichero dependiera de Date.now()
// cada fallo lo dejaria huerfano en %TEMP% (afterAll solo conoce el suyo).
const largeFilePath = path.join(os.tmpdir(), 'espejosync-e2e', 'webdav-large.bin');

const PROPFIND_BODY = `<?xml version="1.0" encoding="utf-8" ?>
<d:propfind xmlns:d="DAV:">
  <d:prop>
    <d:displayname/>
    <d:getcontentlength/>
    <d:resourcetype/>
  </d:prop>
</d:propfind>`;

const LOCK_BODY = `<?xml version="1.0" encoding="utf-8" ?>
<d:lockinfo xmlns:d="DAV:">
  <d:lockscope><d:exclusive/></d:lockscope>
  <d:locktype><d:write/></d:locktype>
  <d:owner>Playwright Test</d:owner>
</d:lockinfo>`;

test.describe('WebDAV E2E', () => {
  let dav: APIRequestContext;
  let webdavUrl: string;
  let authHeader: Record<string, string>;

  test.beforeAll(() => {
    fs.mkdirSync(path.dirname(largeFilePath), { recursive: true });
    fs.writeFileSync(largeFilePath, crypto.randomBytes(LARGE_FILE_SIZE));
  });

  test.afterAll(() => {
    if (fs.existsSync(largeFilePath)) fs.unlinkSync(largeFilePath);
  });

  test.beforeEach(async ({ page, baseURL }) => {
    // El gate se necesita solo para provisionar el usuario via API: la pagina de
    // administracion de usuarios (`#create-user-modal`) desaparecio con el
    // refactor de navegacion a tabs, asi que se usa la misma ruta que usaba la
    // UI — POST /api/users/create, detras de gateMW, responde 201.
    await unlockGate(page);

    const username = `webdav_${Date.now()}`;
    const password = 'webdavpass123';
    const created = await page.request.post('/api/users/create', {
      data: { username, password, quota_gb: 100 },
    });
    expect(created.status(), 'el usuario WebDAV debe crearse via /api/users/create').toBe(201);

    dav = await apiRequest.newContext({ baseURL });
    authHeader = { Authorization: 'Basic ' + Buffer.from(`${username}:${password}`).toString('base64') };
    webdavUrl = `/webdav/${username}/`;
  });

  test.afterEach(async () => {
    await dav?.dispose();
  });

  test('PUT/GET round trip: los bytes vuelven intactos', async () => {
    // OJO: el payload va en `data`, no en `body`. `body` no existe en el
    // RequestInit de Playwright, asi que se ignoraba en silencio y el PUT
    // subia un fichero de 0 bytes (mismo hash SHA-256 que la cadena vacia).
    const put = await dav.put(`${webdavUrl}large.bin`, {
      headers: { ...authHeader, 'Content-Type': 'application/octet-stream' },
      data: fs.readFileSync(largeFilePath),
      timeout: 120_000,
    });
    expect(put.status()).toBe(201);

    const download = await dav.get(`${webdavUrl}large.bin`, {
      headers: authHeader,
      timeout: 120_000,
    });
    expect(download.ok()).toBeTruthy();
    expect(Number(download.headers()['content-length'])).toBe(LARGE_FILE_SIZE);

    const sha = (buf: Buffer) => crypto.createHash('sha256').update(buf).digest('hex');
    expect(sha(await download.body())).toBe(sha(fs.readFileSync(largeFilePath)));
  });

  test('descarga reanudable con Range', async () => {
    const put = await dav.put(`${webdavUrl}large.bin`, {
      headers: { ...authHeader, 'Content-Type': 'application/octet-stream' },
      data: fs.readFileSync(largeFilePath),
      timeout: 120_000,
    });
    expect(put.status()).toBe(201);

    const first = 102_400;
    const partial = await dav.get(`${webdavUrl}large.bin`, {
      headers: { ...authHeader, Range: `bytes=0-${first - 1}` },
      timeout: 30_000,
    });
    expect(partial.status()).toBe(206);
    expect(partial.headers()['content-range']).toContain(`bytes 0-${first - 1}/${LARGE_FILE_SIZE}`);

    const resume = await dav.get(`${webdavUrl}large.bin`, {
      headers: { ...authHeader, Range: `bytes=${first}-` },
      timeout: 120_000,
    });
    expect(resume.status()).toBe(206);
    expect(resume.headers()['content-range']).toContain(`bytes ${first}-`);

    const joined = Buffer.concat([await partial.body(), await resume.body()]);
    expect(joined.length).toBe(LARGE_FILE_SIZE);
    const sha = (buf: Buffer) => crypto.createHash('sha256').update(buf).digest('hex');
    expect(sha(joined)).toBe(sha(fs.readFileSync(largeFilePath)));
  });

  test('PROPFIND lista el directorio; MKCOL crea y DELETE borra', async () => {
    const put = await dav.put(`${webdavUrl}seed.txt`, {
      headers: { ...authHeader, 'Content-Type': 'text/plain' },
      data: 'seed',
    });
    expect(put.status()).toBe(201);

    const list = await dav.fetch(webdavUrl, {
      method: 'PROPFIND',
      headers: { ...authHeader, Depth: '1', 'Content-Type': 'application/xml' },
      data: PROPFIND_BODY,
    });
    // 207 Multi-Status es el unico codigo correcto para PROPFIND.
    expect(list.status()).toBe(207);
    const listXml = await list.text();
    expect(listXml).toContain('seed.txt');

    const mkcol = await dav.fetch(`${webdavUrl}testdir/`, { method: 'MKCOL', headers: authHeader });
    expect(mkcol.status()).toBe(201);

    const afterMkcol = await dav.fetch(webdavUrl, {
      method: 'PROPFIND',
      headers: { ...authHeader, Depth: '1' },
      data: PROPFIND_BODY,
    });
    expect(afterMkcol.status()).toBe(207);
    expect(await afterMkcol.text()).toContain('testdir');

    const del = await dav.fetch(`${webdavUrl}testdir/`, { method: 'DELETE', headers: authHeader });
    expect(del.status()).toBe(204);

    const afterDelete = await dav.fetch(webdavUrl, {
      method: 'PROPFIND',
      headers: { ...authHeader, Depth: '1' },
      data: PROPFIND_BODY,
    });
    expect(await afterDelete.text()).not.toContain('testdir');
  });

  test('LOCK devuelve token y UNLOCK lo acepta', async () => {
    const put = await dav.put(`${webdavUrl}locktest.txt`, {
      headers: { ...authHeader, 'Content-Type': 'text/plain' },
      data: 'lock test content',
    });
    expect(put.status()).toBe(201);

    const lock = await dav.fetch(`${webdavUrl}locktest.txt`, {
      method: 'LOCK',
      headers: { ...authHeader, 'Content-Type': 'application/xml', Timeout: 'Second-300' },
      data: LOCK_BODY,
    });
    expect(lock.status()).toBe(200);
    const lockXml = await lock.text();
    expect(lockXml).toContain('locktoken');

    const token = lockXml.match(/<D:locktoken>(.*?)<\/D:locktoken>/)?.[1];
    expect(token, 'el LOCK debe devolver un Lock-Token usable').toBeTruthy();

    const unlock = await dav.fetch(`${webdavUrl}locktest.txt`, {
      method: 'UNLOCK',
      headers: { ...authHeader, 'Lock-Token': token! },
    });
    expect(unlock.status()).toBe(204);
  });
});
