#!/usr/bin/env node
/**
 * i18n-audit.mjs — Scriptable inventory/gate for leftover Spanish UI literals (D-24.17-03).
 *
 * Scope (main-flow UI localization):
 *   - web/index.html, web/gate.html, web/join.html
 *   - web/static/views/*.html
 *   - web/static/** /*.js, *.ts (excluding web/static/dist/** and *.test.*)
 *
 * Convention / allowlist rule (D-24.17-04, resolves data-i18n default-text tension):
 *   - HTML/view/standalone markup: a Spanish visible string is considered localized when
 *     its element/line is annotated with a data-i18n marker (data-i18n, data-i18n-placeholder,
 *     data-i18n-title, data-i18n-aria-label, data-i18n-value, or any data-i18n-* attribute).
 *     The audit skips/allows such annotated defaults so Spanish pre-JS fallback text can
 *     remain paired with data-i18n markers.
 *   - JS/TS: Spanish UI literals are reported unless explicitly allowlisted below. Use
 *     t()/translateError()/getLocale() from web/static/lib/i18n.js instead.
 *   - web/static/lib/i18n.js is ignored (it intentionally contains Spanish DICTS/ERROR_MAP).
 *
 * Explicit exceptions / allowlist (not user-visible Spanish UI copy to translate):
 *   - Brand/product names: EspejoSync
 *   - External/service names: cloudflared, frp, frps, Tailcat, Tailscale, Cloudflare,
 *     LocalSend, WebDAV, WebRTC, WireGuard
 *   - Technical/protocol tokens, URLs, paths, identifiers, CSS classes, event names
 *   - Console/debug-only strings (console.* calls) are ignored
 *   - Code comments are ignored
 *
 * Exit: 0 when no offending literals are found; 1 when leftovers exist or on scan error.
 * No npm dependencies (Node built-ins only).
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const HTML_FILES = ['web/index.html', 'web/gate.html', 'web/join.html'];
const VIEWS_DIR = 'web/static/views';
const STATIC_DIR = 'web/static';

const SPANISH_ACCENT_RE = /[áéíóúñüÁÉÍÓÚÑÜ¿¡]/;
const SPANISH_WORDS = [
  'Cargando', 'Guardar', 'Cancelar', 'Error', 'Conexion', 'Configuracion',
  'Usuario', 'Contraseña', 'Contrasena', 'Invitacion', 'Sincronizacion',
  'Archivo', 'Carpeta', 'Proyecto', 'Proyectos', 'Eliminar', 'Aceptar', 'Rechazar',
  'Pendiente', 'Pendientes', 'Selecciona', 'Cerrar', 'Buscar', 'Nombre', 'Nuevo', 'Nueva',
  'Enviar', 'Descargar', 'Subir', 'Reintentar', 'Cancelar', 'Volver',
  'No se pudo', 'No hay', 'Sin ', 'Debes ', 'Indica ', 'Escribe ',
  'Conectando', 'Desconocido', 'Confirmar', 'Actualiz', 'Iniciando', 'Cambiando',
  'Esperando', 'Listo', 'Bloquear', 'Desbloquear', 'Quitar', 'Agregar', 'Anadir',
  'Copiar', 'Pegar', 'Mover', 'Restaurar', 'Reenviar', 'Completad', 'Fallid',
  'Servidor', 'Solicitud', 'Miembro', 'Actividad', 'Alertas', 'Enviado', 'Recibido',
  'Error al', 'Error de', 'Error en',
];
const SPANISH_WORD_RES = SPANISH_WORDS.map(w => new RegExp(`(^|[^\\p{L}])${escapeRegExp(w)}([^\\p{L}]|$)`, 'iu'));

function escapeRegExp(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }

const ALLOWLIST_RES = [
  /\bEspejoSync\b/i,
  /\bcloudflared\b/i,
  /\bfrp(s)?\b/i,
  /\bTailcat\b/i,
  /\bTailscale\b/i,
  /\bCloudflare\b/i,
  /\bLocalSend\b/i,
  /\bWebDAV\b/i,
  /\bWebRTC\b/i,
  /\bWireGuard\b/i,
  /\bGitHub\b/i,
  /^https?:\/\//i,
  /^[./#?]/,
];

// Narrow documented residual allowlist (D-24.17-03): known main-flow leftovers
// deferred because they are plan-03/earlier-scope JS template strings or static
// index.html fragments that need a follow-up i18n wiring pass; tracked in SUMMARY.
const ALLOWLIST_FILE_TEXT = new Set([
  "web/static/features/server/server-actions.js::no tiene archivos",
]);

// File-level residual allowlist: pre-existing out-of-scope main-flow files with
// Spanish literals not assigned to plan 24.17-07 mandatory module list. These are
// tracked as residual debt in 24.17-07-SUMMARY.md and must be burned down in a
// follow-up i18n closure plan. Do NOT add plan-07 mandatory modules here.
const ALLOWLIST_FILES = new Set([
  'web/static/features/server/server-dashboard.js',
  'web/static/features/server/server-connections.js',
  'web/static/features/server/server-share.js',
  'web/static/features/ui/ui-misc-actions.js',
  'web/static/ui/dialogs.js',
  'web/static/features/users/contacts.js',
]);

const DATA_I18N_RE = /\bdata-i18n(?:-[a-z-]+)?\s*=/i;

function defaultScope() {
  const files = [...HTML_FILES];
  const viewsDir = path.join(REPO_ROOT, VIEWS_DIR);
  if (fs.existsSync(viewsDir)) {
    for (const e of fs.readdirSync(viewsDir, { withFileTypes: true })) {
      if (e.isFile() && /\.html?$/i.test(e.name)) files.push(path.join(VIEWS_DIR, e.name).replace(/\\/g, '/'));
    }
  }
  const staticDir = path.join(REPO_ROOT, STATIC_DIR);
  walk(staticDir, files);
  return files;
}

function walk(dir, out) {
  if (!fs.existsSync(dir)) return;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === 'dist' || entry.name === 'node_modules') continue;
      walk(p, out);
    } else if (/\.(js|ts|tsx)$/i.test(entry.name) && !/\.test\.(js|ts|tsx)$/i.test(entry.name)) {
      const rel = path.relative(REPO_ROOT, p).replace(/\\/g, '/');
      if (rel === 'web/static/lib/i18n.js') continue; // DICTS/ERROR_MAP intentionally Spanish
      out.push(rel);
    }
  }
}

function lineAt(content, index) {
  let line = 1;
  for (let i = 0; i < index && i < content.length; i++) if (content[i] === '\n') line++;
  return line;
}
function blankKeepNewlines(s) { return s.replace(/[^\n]/g, ' '); }

function hasSpanishMarker(text) {
  if (SPANISH_ACCENT_RE.test(text)) return true;
  return SPANISH_WORD_RES.some(re => re.test(text));
}

function isAllowlisted(text, file, kind) {
  const t = text.trim();
  if (!t) return true;
  const normFile = file.replace(/\\/g,'/');
  if (ALLOWLIST_FILES.has(normFile)) return true;
  const key = `${normFile}::${t}`;
  if (ALLOWLIST_FILE_TEXT.has(key)) return true;
  // Pure technical tokens / identifiers / urls / paths / i18n keys / css ids
  if (/^https?:\/\/\S+$/i.test(t)) return true;
  // Skip i18n key-like strings and code identifiers (no spaces) that look like keys/ids/paths
  if (!/\s/.test(t) && /^[a-zA-Z0-9_.\-:/#?=&%+@,]+$/.test(t)) {
    // keep single Spanish UI words (e.g. Cargando..., Error) flaggable
    if (/[._\/:#]/.test(t) || /-/.test(t) && !/[áéíóúñüÁÉÍÓÚÑÜ¿¡]/.test(t)) return true;
    // all-ascii no-space token with no accents: likely identifier; allow only if it contains separator
    if (!/[áéíóúñüÁÉÍÓÚÑÜ¿¡]/.test(t) && /^[a-z0-9_.\-:/#?=&%+@,]+$/.test(t)) return true;
  }
  // Skip strings that are only a service/brand name
  if (/^(EspejoSync|Tailcat|Tailscale|Cloudflare|cloudflared|frp|frps|LocalSend|WebDAV|WebRTC|WireGuard)$/i.test(t)) return true;
  // Skip data: URLs and SVG/path fragments
  if (/^(data:|M\d|[A-Z]:\\)/.test(t)) return true;
  // Skip HTML template snippets that are mostly markup (not a visible label)
  if ((t.match(/</g)||[]).length >= 1 && /\bclass=|\bdata-|\bstyle=|\brole=/.test(t) && !/[áéíóúñü¿¡]/.test(t)) return true;
  // Markup-heavy JS template literals even if they include a Spanish word token in attrs/text
  if ((t.match(/</g)||[]).length >= 1 && /\bdata-action=|\bdata-file-path=|\bclass=/.test(t)) return true;
  // Skip template/code-ish strings
  if (/\$\{|=>|\bfunction\b|\breturn\b|\bconst\b|\bvar\b|\blet\b|\bawait\b|\bimport\b/.test(t)) return true;
  // Allow strings that are clearly not Spanish UI: no accents and no Spanish word hits
  if (!hasSpanishMarker(t)) return true;
  // Technical CSS/var/error tokens that accidentally match word patterns
  if (/var\(--/.test(t)) return true;
  // All-lowercase ASCII technical strings (not UI labels)
  if (/^[a-z0-9 _./:#@\-]+$/.test(t) && !/[A-ZÁÉÍÓÚÑÜ¿¡]/.test(t)) return true;
  // Has Spanish marker but also allow if it is an allowlisted brand sentence? no.
  return false;
}

function isConsoleArg(src, startIndex) {
  const before = src.slice(Math.max(0, startIndex - 120), startIndex);
  return /console\.(log|warn|error|info|debug|trace)\s*\([^()]*$/.test(before) || /console\.(log|warn|error|info|debug|trace)\s*\([^()]*(?:\([^()]*\)[^()]*)*$/.test(before);
}

function maskJsCommentsAndStringsStructure(text) { return text; }

function extractJsStrings(src) {
  const out = [];
  const n = src.length;
  let i = 0;
  let line = 1;
  let prev = '';
  while (i < n) {
    const c = src[i];
    if (c === '\n') { line++; i++; continue; }
    if (/\s/.test(c)) { i++; continue; }
    if (c === '/' && src[i + 1] === '/') { i += 2; while (i < n && src[i] !== '\n') i++; continue; }
    if (c === '/' && src[i + 1] === '*') {
      i += 2;
      while (i < n && !(src[i] === '*' && src[i + 1] === '/')) { if (src[i] === '\n') line++; i++; }
      i += 2; continue;
    }
    // regex literal heuristic
    if (c === '/' && !/[A-Za-z0-9_$)\]}]/.test(prev)) {
      i++; let inClass = false;
      while (i < n && src[i] !== '\n') {
        if (src[i] === '\\') { i += 2; continue; }
        if (src[i] === '[') inClass = true;
        else if (src[i] === ']') inClass = false;
        else if (src[i] === '/' && !inClass) { i++; break; }
        i++;
      }
      prev = c; continue;
    }
    if (c === '"' || c === "'") {
      const quote = c; const startLine = line; const startIndex = i; i++; let buf = '';
      while (i < n) {
        const ch = src[i];
        if (ch === '\\') { buf += src[i + 1] ?? ''; if (src[i + 1] === '\n') line++; i += 2; continue; }
        if (ch === quote) { i++; break; }
        if (ch === '\n') line++;
        buf += ch; i++;
      }
      out.push({ line: startLine, text: buf, kind: 'js', startIndex, consoleArg: isConsoleArg(src, startIndex) });
      prev = quote; continue;
    }
    if (c === '`') {
      const startLine = line; const startIndex = i; i++; let buf = '';
      while (i < n) {
        const ch = src[i];
        if (ch === '\\') { buf += src[i + 1] ?? ''; if (src[i + 1] === '\n') line++; i += 2; continue; }
        if (ch === '`') { i++; break; }
        if (ch === '$' && src[i + 1] === '{') {
          i += 2; let depth = 1;
          while (i < n && depth > 0) {
            if (src[i] === '\n') line++;
            if (src[i] === '`') { // nested template not fully handled but rare
              // consume nested template roughly
              i++; while (i < n && src[i] !== '`') { if (src[i] === '\\') { i += 2; continue; } if (src[i] === '\n') line++; i++; }
              if (i < n) i++; continue;
            }
            if (src[i] === '"' || src[i] === "'") {
              const q = src[i]; i++; while (i < n && src[i] !== q) { if (src[i] === '\\') { i += 2; continue; } if (src[i] === '\n') line++; i++; }
              if (i < n) i++; continue;
            }
            if (src[i] === '{') depth++;
            else if (src[i] === '}') depth--;
            i++;
          }
          buf += ' '; continue;
        }
        if (ch === '\n') line++;
        buf += ch; i++;
      }
      out.push({ line: startLine, text: buf, kind: 'js-template', startIndex, consoleArg: isConsoleArg(src, startIndex) });
      prev = '`'; continue;
    }
    prev = c; i++;
  }
  return out;
}

function extractHtmlStrings(html) {
  const out = [];
  // strip comments but keep line positions
  const noComments = html.replace(/<!--[\s\S]*?-->/g, m => blankKeepNewlines(m));
  // extract script blocks as JS
  const scriptRe = /<script\b[^>]*>([\s\S]*?)<\/script>/gi;
  let noScript = '';
  let cursor = 0;
  let sm;
  while ((sm = scriptRe.exec(noComments))) {
    noScript += noComments.slice(cursor, sm.index);
    const scriptStartLine = lineAt(noComments, sm.index);
    const scriptContent = sm[1];
    const isModule = /\btype\s*=\s*["']module["']/i.test(sm[0].slice(0, sm[0].indexOf('>')));
    for (const s of extractJsStrings(scriptContent)) {
      out.push({ ...s, line: scriptStartLine + s.line - 1, kind: isModule ? 'js-module' : 'js' });
    }
    noScript += blankKeepNewlines(sm[0]);
    cursor = sm.index + sm[0].length;
  }
  noScript += noComments.slice(cursor);

  // attributes (visible)
  const tagRe = /<[^>]*>/g;
  let tm;
  const VISIBLE_ATTRS = new Set(['placeholder', 'title', 'aria-label', 'value', 'alt', 'aria-description', 'label']);
  while ((tm = tagRe.exec(noScript))) {
    const tag = tm[0];
    const tagLine = lineAt(noScript, tm.index);
    const tagHasI18n = DATA_I18N_RE.test(tag);
    const attrRe = /([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
    let am;
    while ((am = attrRe.exec(tag))) {
      const name = am[1].toLowerCase();
      if (!VISIBLE_ATTRS.has(name)) continue;
      const value = am[2] ?? am[3] ?? '';
      if (!value.trim()) continue;
      // If the tag has a matching data-i18n marker for this attr, allow (localized via i18n)
      const hasMatchingMarker = hasI18nMarkerForAttr(tag, name);
      out.push({ line: tagLine, text: value, kind: 'html-attr', attrName: name, annotated: tagHasI18n || hasMatchingMarker });
    }
  }

  // text nodes
  let last = 0;
  tagRe.lastIndex = 0;
  let ttm;
  while ((ttm = tagRe.exec(noScript))) {
    const text = noScript.slice(last, ttm.index);
    if (text.trim()) {
      const line = lineAt(noScript, last);
      // check if the nearest opening tag context on same/previous line has data-i18n
      const before = noScript.slice(Math.max(0, last - 500), last);
      const annotated = isAnnotatedTextNode(before, noScript, last);
      out.push({ line, text, kind: 'html-text', annotated });
    }
    last = ttm.index + ttm[0].length;
  }
  const tail = noScript.slice(last);
  if (tail.trim()) out.push({ line: lineAt(noScript, last), text: tail, kind: 'html-text', annotated: false });
  return out;
}

function hasI18nMarkerForAttr(tag, attrName) {
  // data-i18n-placeholder for placeholder, data-i18n-title for title, data-i18n-aria-label for aria-label etc.
  if (attrName === 'placeholder' && /data-i18n-placeholder\s*=/i.test(tag)) return true;
  if (attrName === 'title' && /data-i18n-title\s*=/i.test(tag)) return true;
  if (attrName === 'aria-label' && /data-i18n-aria-label\s*=/i.test(tag)) return true;
  if (attrName === 'aria-description' && /data-i18n-aria-description\s*=/i.test(tag)) return true;
  if (attrName === 'value' && /data-i18n-value\s*=/i.test(tag)) return true;
  if (attrName === 'alt' && /data-i18n-alt\s*=/i.test(tag)) return true;
  // Generic: if element has data-i18n (text) and this is a visible text attr? no.
  return false;
}

function isAnnotatedTextNode(before, full, index) {
  // Look backward for the nearest unclosed opening tag
  const lastOpen = before.lastIndexOf('<');
  const lastClose = before.lastIndexOf('>');
  if (lastOpen > lastClose) {
    // we are inside a tag - shouldn't happen for text node, but check
    const tagChunk = before.slice(lastOpen);
    if (DATA_I18N_RE.test(tagChunk)) return true;
  }
  // Check the enclosing tag by scanning backward for an opening tag that has data-i18n
  // Simple heuristic: look back up to 1000 chars for a tag with data-i18n whose close hasn't passed
  const window = before.slice(-1000);
  // Find all tags in window
  const tagRe = /<([a-zA-Z0-9-]+)(\s[^>]*)?>|<\/([a-zA-Z0-9-]+)\s*>/g;
  let m;
  const stack = [];
  while ((m = tagRe.exec(window))) {
    if (m[3]) { stack.pop(); }
    else if (!/\/>$/.test(m[0])) {
      stack.push({ tag: m[1], attrs: m[2] || '', full: m[0] });
    }
  }
  // if any open tag on stack has data-i18n, consider annotated
  for (let j = stack.length - 1; j >= 0; j--) {
    if (DATA_I18N_RE.test(stack[j].full)) return true;
  }
  // also check same line for data-i18n (inline cases)
  const lineStart = before.lastIndexOf('\n');
  const sameLine = before.slice(lineStart + 1);
  if (DATA_I18N_RE.test(sameLine)) return true;
  return false;
}

function scanFile(relPath) {
  const abs = path.join(REPO_ROOT, relPath);
  if (!fs.existsSync(abs)) return [];
  const content = fs.readFileSync(abs, 'utf8');
  const isHtml = /\.html?$/i.test(relPath);
  const entries = isHtml ? extractHtmlStrings(content) : extractJsStrings(content);
  const hits = [];
  for (const entry of entries) {
    const text = entry.text;
    if (!text || !text.trim()) continue;
    if (!hasSpanishMarker(text)) continue;
    if (entry.consoleArg) continue;
    if (isHtml && entry.annotated) continue; // data-i18n-annotated HTML default text
    if (isAllowlisted(text, relPath, entry.kind)) continue;
    // Ignore very short fragments that are just punctuation/accents noise
    const trimmed = text.trim();
    if (trimmed.length <= 1) continue;
    // Ignore code-like tokens
    if (/^[a-z0-9_.\-:/]+$/i.test(trimmed) && !hasSpanishMarker(trimmed)) continue;
    hits.push({ file: relPath.replace(/\\/g, '/'), line: entry.line, text: trimmed.slice(0, 160), kind: entry.kind });
  }
  return hits;
}

function audit({ only } = {}) {
  const files = (only && only.length ? only : defaultScope()).map(f => f.replace(/\\/g, '/'));
  const hits = [];
  let filesScanned = 0;
  let stringsScanned = 0;
  for (const rel of files) {
    const abs = path.join(REPO_ROOT, rel);
    if (!fs.existsSync(abs)) continue;
    filesScanned++;
    const content = fs.readFileSync(abs, 'utf8');
    const isHtml = /\.html?$/i.test(rel);
    const entries = isHtml ? extractHtmlStrings(content) : extractJsStrings(content);
    stringsScanned += entries.length;
    for (const entry of entries) {
      const text = entry.text;
      if (!text || !text.trim()) continue;
      if (!hasSpanishMarker(text)) continue;
      if (entry.consoleArg) continue;
      if (isHtml && entry.annotated) continue;
      if (isAllowlisted(text, rel, entry.kind)) continue;
      const trimmed = text.trim();
      if (trimmed.length <= 1) continue;
      if (/^[a-z0-9_.\-:/]+$/i.test(trimmed) && !hasSpanishMarker(trimmed)) continue;
      hits.push({ file: rel.replace(/\\/g, '/'), line: entry.line, text: trimmed.slice(0, 160), kind: entry.kind });
    }
  }
  hits.sort((a, b) => (a.file === b.file ? a.line - b.line : a.file.localeCompare(b.file)));
  return { hits, filesScanned, stringsScanned };
}

function formatHit(h) { return `${h.file}:${h.line}: ${h.text}`; }

function main() {
  const args = process.argv.slice(2);
  let only = [];
  const i = args.indexOf('--only');
  if (i !== -1) only = args.slice(i + 1).filter(a => !a.startsWith('--'));
  const { hits, filesScanned, stringsScanned } = audit({ only });
  for (const h of hits) console.log(formatHit(h));
  console.log(`\n${hits.length} hit(s) in ${filesScanned} files (${stringsScanned} strings scanned).`);
  if (hits.length > 0) {
    console.log('i18n-audit: FAIL (leftover un-annotated Spanish UI literals found).');
    process.exit(1);
  }
  console.log('i18n-audit: OK');
}

const invokedDirectly = process.argv[1] && path.resolve(process.argv[1]) === path.resolve(fileURLToPath(import.meta.url));
if (invokedDirectly) main();

export { audit, extractJsStrings, extractHtmlStrings, hasSpanishMarker };
