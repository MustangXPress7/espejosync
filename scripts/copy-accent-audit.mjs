#!/usr/bin/env node
/**
 * copy-accent-audit.mjs — Escaneo sistematico de acentos sobre cadenas visibles.
 *
 * Cierra el gap de la fase 23.1 (D-03, D-01): la Regla 1 de `docs/copy-guide.md`
 * ("toda cadena visible para el usuario en espanol lleva acentos") se verifica
 * aqui de forma SISTEMATICA — recorriendo la UI entera, no una lista de lineas de
 * un audit puntual.
 *
 * Solo usa built-ins de Node (`node:fs`, `node:path`, `node:url`); no anade
 * dependencias (T-23.1-SC: misma superficie de instalacion que antes).
 *
 * Alcance por defecto:
 *   - web/index.html, web/gate.html, web/join.html
 *   - todos los .js/.ts de web/static/ EXCLUYENDO web/static/dist/ (bundles
 *     generados por esbuild desde estas fuentes; se regeneran con `npm run build`),
 *     *.test.js y *.test.ts.
 *   - `e2e/` queda fuera: su selector obsoleto ya esta registrado en deferred-items.md.
 *
 * Extraccion de cadenas visibles:
 *   - HTML: se eliminan los comentarios `<!-- ... -->` (no son visibles) y se
 *     conservan los nodos de texto y los valores de los atributos visibles
 *     (placeholder, title, aria-label, value, alt). El JS embebido en <script>
 *     se extrae como codigo (literales de string), no como texto.
 *   - JS/TS: se eliminan comentarios de bloque y de linea y se conservan los
 *     literales de string (comillas simples, dobles y template). En los template
 *     literals se ignoran las interpolaciones `${...}` (son expresiones de codigo,
 *     no texto visible).
 *
 * Diccionario (derivado de la Regla 1): un par forma-sin-tilde -> forma-correcta.
 *   - familia -cion/-ciones: solo la forma singular lleva tilde; los plurales en
 *     -nes (conexiones, configuraciones, ...) son correctos tal cual y por eso NO
 *     se listan.
 *   - palabras sueltas con tilde.
 *   - formas ambiguas por tilde diacritica (esta/está, el/él, mas/más, ...) NO se
 *     incluyen: sin contexto un marcador de palabra generaria falsos positivos.
 *
 * Excepciones (Regla 1 de la guia):
 *   - nombres propios de terceros (cloudflared, frp, tailcat, tailscale,
 *     cfargotunnel): no estan en el diccionario, no se tildan.
 *   - etiquetas DNS/dominios/ficheros en ASCII: un hito cuyo token contiguo de
 *     palabra (run de chars sin espacios/comillas) contiene un punto o una barra
 *     una vez recortada la puntuacion final (p. ej. `maquina.tailnet.ts.net`,
 *     `conf.json`) se ignora: es un hostname/ruta, no prosa.
 *
 * CLI:
 *   node scripts/copy-accent-audit.mjs [--only <rutas...>]
 *   Imprime cada hito como `ruta:linea: token -> forma correcta`, un resumen con
 *   el numero de ficheros y cadenas escaneadas, y sale con codigo 1 si hay
 *   cualquier hito (0 si no hay).
 *
 * API (importable desde tests):
 *   import { audit } from '../../scripts/copy-accent-audit.mjs'
 *   const { hits, filesScanned, stringsScanned } = audit({ only: [...] })
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

/** Formas sin tilde -> forma correcta (Regla 1 de docs/copy-guide.md). */
export const ACCENT_PAIRS = [
  // familia -cion/-ciones (solo el singular acentuado necesita correccion)
  ['conexion', 'conexión'],
  ['configuracion', 'configuración'],
  ['direccion', 'dirección'],
  ['sesion', 'sesión'],
  ['invitacion', 'invitación'],
  ['administracion', 'administración'],
  ['aplicacion', 'aplicación'],
  ['ubicacion', 'ubicación'],
  ['opcion', 'opción'],
  ['accion', 'acción'],
  ['revision', 'revisión'],
  ['sincronizacion', 'sincronización'],
  ['actualizacion', 'actualización'],
  ['confirmacion', 'confirmación'],
  ['cancelacion', 'cancelación'],
  ['notificacion', 'notificación'],
  ['informacion', 'información'],
  ['instalacion', 'instalación'],
  ['validacion', 'validación'],
  ['autenticacion', 'autenticación'],
  ['exclusion', 'exclusión'],
  ['funcion', 'función'],
  ['descripcion', 'descripción'],
  ['decision', 'decisión'],
  ['proteccion', 'protección'],
  // palabras sueltas con tilde
  ['version', 'versión'],
  ['tambien', 'también'],
  ['tecnico', 'técnico'],
  ['deberia', 'debería'],
  ['proximo', 'próximo'],
  ['tunel', 'túnel'],
  ['automatico', 'automático'],
  ['valido', 'válido'],
  ['invalido', 'inválido'],
  ['membresia', 'membresía'],
  ['ademas', 'además'],
  ['demas', 'demás'],
  ['leidas', 'leídas'],
  ['volvera', 'volverá'],
  ['envia', 'envía'],
  ['dias', 'días'],
  ['automaticamente', 'automáticamente'],
  ['numero', 'número'],
  ['menu', 'menú'],
  ['guia', 'guía'],
  ['tamano', 'tamaño'],
  ['maquina', 'máquina'],
  ['asi', 'así'],
  ['aqui', 'aquí'],
  ['dia', 'día'],
  ['mia', 'mía'],
  ['vacio', 'vacío'],
  // formas verbales de futuro/indicativo presentes en la UI (será/usará/…)
  ['sera', 'será'],
  ['usara', 'usará'],
  ['eliminara', 'eliminará'],
  ['llegara', 'llegará'],
  ['añadiran', 'añadirán'],
];

/** Atributos HTML cuyo valor es visible al usuario. */
const VISIBLE_HTML_ATTRS = new Set(['placeholder', 'title', 'aria-label', 'value', 'alt']);

const HIT_RE = new Map(
  ACCENT_PAIRS.map(([wrong, right]) => [
    wrong,
    new RegExp(`(?<![\\p{L}])${wrong}(?![\\p{L}])`, 'giu'),
  ]),
);

/** Numero de linea (1-based) del indice `index` dentro de `content`. */
function lineAt(content, index) {
  let line = 1;
  for (let i = 0; i < index && i < content.length; i++) if (content[i] === '\n') line++;
  return line;
}

/** Sustituye cada char de `s` por espacio conservando los saltos de linea. */
function blankKeepNewlines(s) {
  return s.replace(/[^\n]/g, ' ');
}

/**
 * Enmascara dentro de un texto las regiones que NO son prosa visible: comentarios
 * HTML (aparecen dentro de los templates `innerHTML` de JS) y valores de atributos
 * de codigo (class, id, data-, aria-, on...). Conserva longitud y saltos de linea
 * para no alterar los numeros de linea reportados.
 */
function maskString(text) {
  let t = text.replace(/<!--[\s\S]*?-->/g, (m) => blankKeepNewlines(m));
  // i18n interpolation placeholders ({{version}}, {{current}}...) are code
  // keys, not visible prose; do not flag their ASCII names as missing accents.
  t = t.replace(/\{\{[^{}]*\}\}/g, (m) => blankKeepNewlines(m));
  t = t.replace(
    /\b(?:class|id|for|name|role|style|type|href|src|data-[a-z0-9-]+|aria-(?!label)[a-z0-9-]+|on[a-z]+)\s*=\s*(?:"[^"]*"|'[^']*'|`[^`]*`)/gi,
    (m) => blankKeepNewlines(m),
  );
  return t;
}

/** true si el literal (en `src`[startIndex]) es argumento de una llamada `console.*`. */
function isConsoleArg(src, startIndex) {
  const before = src.slice(Math.max(0, startIndex - 80), startIndex);
  return /console\.\w+\([^()]*$/.test(before);
}

/**
 * Extrae literales de string de codigo JS/TS (comentarios, regex e interpolaciones
 * fuera). Los regex literales se consumen aparte: contienen comillas y slash que, de
 * no tratarse, abririan un falso string y arrastrarian codigo/comentarios al escaneo.
 */
function extractJsStrings(src) {
  const out = [];
  const n = src.length;
  let i = 0;
  let line = 1;
  let prev = '';

  while (i < n) {
    const c = src[i];
    if (c === '\n') {
      line++;
      i++;
      continue;
    }
    if (/\s/.test(c)) {
      i++;
      continue;
    }
    // comentario de linea
    if (c === '/' && src[i + 1] === '/') {
      i += 2;
      while (i < n && src[i] !== '\n') i++;
      continue;
    }
    // comentario de bloque
    if (c === '/' && src[i + 1] === '*') {
      i += 2;
      while (i < n && !(src[i] === '*' && src[i + 1] === '/')) {
        if (src[i] === '\n') line++;
        i++;
      }
      i += 2;
      continue;
    }
    // regex literal (p. ej. /["']/g): solo si no puede ser una division
    if (c === '/' && !/[A-Za-z0-9_$)\]}]/.test(prev)) {
      i++;
      let inClass = false;
      while (i < n && src[i] !== '\n') {
        if (src[i] === '\\') {
          i += 2;
          continue;
        }
        if (src[i] === '[') inClass = true;
        else if (src[i] === ']') inClass = false;
        else if (src[i] === '/' && !inClass) {
          i++;
          break;
        }
        i++;
      }
      prev = c;
      continue;
    }
    // string con comillas simples o dobles
    if (c === '"' || c === "'") {
      const quote = c;
      const startLine = line;
      const startIndex = i;
      i++;
      let buf = '';
      while (i < n) {
        const ch = src[i];
        if (ch === '\\') {
          buf += src[i + 1] ?? '';
          if (src[i + 1] === '\n') line++;
          i += 2;
          continue;
        }
        if (ch === quote) {
          i++;
          break;
        }
        if (ch === '\n') line++;
        buf += ch;
        i++;
      }
      if (!isConsoleArg(src, startIndex)) out.push({ line: startLine, text: buf, kind: 'js' });
      prev = quote;
      continue;
    }
    // template literal
    if (c === '`') {
      const startLine = line;
      const startIndex = i;
      i++;
      let buf = '';
      while (i < n) {
        const ch = src[i];
        if (ch === '\\') {
          buf += src[i + 1] ?? '';
          if (src[i + 1] === '\n') line++;
          i += 2;
          continue;
        }
        if (ch === '`') {
          i++;
          break;
        }
        if (ch === '$' && src[i + 1] === '{') {
          // saltar la interpolacion `${ ... }` (expresion, no texto visible)
          i += 2;
          let depth = 1;
          while (i < n && depth > 0) {
            if (src[i] === '\n') line++;
            if (src[i] === '{') depth++;
            else if (src[i] === '}') depth--;
            i++;
          }
          buf += ' ';
          continue;
        }
        if (ch === '\n') line++;
        buf += ch;
        i++;
      }
      if (!isConsoleArg(src, startIndex)) out.push({ line: startLine, text: buf, kind: 'js' });
      prev = c;
      continue;
    }
    prev = c;
    i++;
  }
  return out;
}

/** Extrae cadenas visibles de HTML: nodos de texto + atributos visibles + JS embebido. */
function extractHtmlStrings(html) {
  const out = [];
  // 1. Aislar <script>…</script> y extraer su JS como codigo.
  const scriptRe = /<script\b[^>]*>([\s\S]*?)<\/script>/gi;
  let noScript = '';
  let cursor = 0;
  let sm;
  while ((sm = scriptRe.exec(html))) {
    noScript += html.slice(cursor, sm.index);
    const scriptStartLine = lineAt(html, sm.index);
    for (const s of extractJsStrings(sm[1])) {
      out.push({ line: scriptStartLine + s.line - 1, text: s.text, kind: 'js' });
    }
    noScript += blankKeepNewlines(sm[0]);
    cursor = sm.index + sm[0].length;
  }
  noScript += html.slice(cursor);

  // 2. Eliminar comentarios HTML (no visibles).
  const masked = noScript.replace(/<!--[\s\S]*?-->/g, (m) => blankKeepNewlines(m));

  // 3. Nodos de texto + atributos visibles.
  const tagRe = /<[^>]*>/g;
  let last = 0;
  let tm;
  const addText = (text, index) => {
    if (!text.trim()) return;
    out.push({ line: lineAt(masked, index), text, kind: 'html-text' });
  };
  const attrRe = /([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)')/g;
  while ((tm = tagRe.exec(masked))) {
    addText(masked.slice(last, tm.index), last);
    let am;
    attrRe.lastIndex = 0;
    while ((am = attrRe.exec(tm[0]))) {
      if (!VISIBLE_HTML_ATTRS.has(am[1].toLowerCase())) continue;
      const value = am[2] ?? am[3] ?? '';
      if (value.trim()) out.push({ line: lineAt(masked, tm.index), text: value, kind: 'html-attr' });
    }
    last = tm.index + tm[0].length;
  }
  addText(masked.slice(last), last);
  return out;
}

/** Run contiguo de palabra alrededor de la coincidencia (para detectar hostnames/rutas). */
function contiguousRun(text, index, len) {
  const isRunChar = (ch) => !/[\s<>"'`()]/.test(ch);
  let s = index;
  while (s > 0 && isRunChar(text[s - 1])) s--;
  let e = index + len;
  while (e < text.length && isRunChar(text[e])) e++;
  return text.slice(s, e);
}

/**
 * Token de codigo, no prosa: literal JS o valor de atributo en minusculas sin
 * espacios (p. ej. `'conexion'` como id de pestana, `'mobile-user-menu'` como id
 * DOM). La prosa visible empieza por mayuscula (Regla 2 de la guia) o contiene
 * espacios, asi que estos literales son selectores/ids/claves y no se escanean.
 */
const CODE_TOKEN_RE = /^[a-z0-9][a-z0-9._-]*$/;
function isCodeToken(entry) {
  return (entry.kind === 'js' || entry.kind === 'html-attr') && CODE_TOKEN_RE.test(entry.text.trim());
}

/** Aplica el diccionario sobre un texto; devuelve los hitos reales (sin excepciones). */
export function findHitsInText(text, startLine) {
  const hits = [];
  for (const [wrong, right] of ACCENT_PAIRS) {
    const re = HIT_RE.get(wrong);
    re.lastIndex = 0;
    let m;
    while ((m = re.exec(text))) {
      const token = m[0];
      // excepcion: token de codigo (hostname/dominio/ruta/identificador) — no es prosa
      const run = contiguousRun(text, m.index, token.length).replace(/[.,;:!?)\]]+$/, '');
      if (/[_./$]/.test(run) || /[a-z][A-Z]/.test(run)) continue;
      const cased =
        token === token.toUpperCase() && /[A-Z]/.test(token)
          ? right.toUpperCase()
          : /[A-Z]/.test(token[0])
            ? right[0].toUpperCase() + right.slice(1)
            : right;
      hits.push({
        token,
        correct: cased,
        line: startLine + (text.slice(0, m.index).match(/\n/g) || []).length,
      });
    }
  }
  return hits;
}

/** Lista por defecto de ficheros en alcance (rutas relativas al repo). */
export function defaultScope() {
  const files = ['web/index.html', 'web/gate.html', 'web/join.html'];
  const staticDir = path.join(REPO_ROOT, 'web/static');
  const walk = (dir) => {
    if (!fs.existsSync(dir)) return;
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name === 'dist') continue;
        walk(p);
      } else if (/\.(js|ts)$/.test(entry.name) && !/\.test\.(js|ts)$/.test(entry.name)) {
        files.push(path.relative(REPO_ROOT, p).split(path.sep).join('/'));
      }
    }
  };
  walk(staticDir);
  return files;
}

/** Extrae todas las cadenas visibles del alcance dado (API reutilizable). */
export function extractVisibleStrings(files) {
  const strings = [];
  const filesScanned = [];
  for (const rel of files) {
    const abs = path.isAbsolute(rel) ? rel : path.join(REPO_ROOT, rel);
    if (!fs.existsSync(abs)) continue;
    let content = fs.readFileSync(abs, 'utf8');
    const relPath = path.relative(REPO_ROOT, abs).split(path.sep).join('/');
    filesScanned.push(relPath);
    // i18n.js contains intentional EN dict + ERROR_MAP matching keys (including
    // unaccented variants to match backend errors). Skip both (D-24.17-04).
    if (relPath.endsWith('web/static/lib/i18n.js')) {
      const enStart = content.indexOf('const EN = {');
      const dictsStart = content.indexOf('export const DICTS', enStart);
      if (enStart !== -1 && dictsStart !== -1) {
        content = content.slice(0, enStart) + content.slice(dictsStart);
      }
      const errStart = content.indexOf('const ERROR_MAP = {');
      const errEnd = content.indexOf('};', errStart);
      if (errStart !== -1 && errEnd !== -1) {
        content = content.slice(0, errStart) + content.slice(errEnd + 2);
      }
    }
    const isHtml = /\.html?$/i.test(abs);
    const extracted = isHtml ? extractHtmlStrings(content) : extractJsStrings(content);
    for (const item of extracted) {
      if (!/[\p{L}]/u.test(item.text)) continue;
      const text = item.kind === 'js' ? maskString(item.text) : item.text;
      const entry = { file: relPath, line: item.line, text, kind: item.kind };
      if (isCodeToken(entry)) continue;
      strings.push(entry);
    }
  }
  return { strings, filesScanned };
}

/** Ejecuta el escaneo. `only` restringe a las rutas indicadas. */
export function audit({ only } = {}) {
  const files = only && only.length ? only : defaultScope();
  const hits = [];
  const { strings, filesScanned } = extractVisibleStrings(files);

  for (const s of strings) {
    for (const h of findHitsInText(s.text, s.line)) {
      hits.push({ file: s.file, ...h });
    }
  }

  hits.sort((a, b) => (a.file === b.file ? a.line - b.line : a.file.localeCompare(b.file)));
  return { hits, filesScanned, stringsScanned: strings.length };
}

/** Formatea los hitos para stdout. */
export function formatHit(h) {
  return `${h.file}:${h.line}: ${h.token} -> ${h.correct}`;
}

function main() {
  const args = process.argv.slice(2);
  let only = [];
  const i = args.indexOf('--only');
  if (i !== -1) only = args.slice(i + 1).filter((a) => !a.startsWith('--'));
  const { hits, filesScanned, stringsScanned } = audit({ only });
  for (const h of hits) console.log(formatHit(h));
  console.log(
    `\n${hits.length} hitos en ${filesScanned.length} ficheros (${stringsScanned} cadenas visibles escaneadas).`,
  );
  process.exit(hits.length > 0 ? 1 : 0);
}

const invokedDirectly =
  process.argv[1] && path.resolve(process.argv[1]) === path.resolve(fileURLToPath(import.meta.url));
if (invokedDirectly) main();
