import { defineConfig } from 'vitest/config';
import { resolve } from 'path';
import { dirname } from 'path';
import { fileURLToPath } from 'url';

// Vite avisa de que `__dirname` no sobrevive al cargador nativo (el que sera por defecto en la
// proxima major). Se resuelve la ruta del propio fichero con `import.meta.url`, que si funciona
// con cualquiera de los dos cargadores. El aviso se puede silenciar con una variable de entorno,
// peroprefiere no hacerlo: si se silencia, el aviso deja de aparecer el dia que se rompa de
// verdad, que es cuando haria falta.
const aqui = dirname(fileURLToPath(import.meta.url));

export default defineConfig({
	test: {
		environment: 'node',
		globals: true,
		include: ['web/static/**/*.test.ts'],
		exclude: [
			// `contacts.node.test.ts` esta escrito para el runner NATIVO de Node: importa
			// `describe, it, before, after, mock` de `node:test` y `assert` de `node:assert/strict`.
			// vitest lo recoge por el `include` de arriba, no encuentra ninguna suite y lo reporta
			// como `No test suite found in file`, que es un fallo de la suite entera.
			//
			// No se ejecuta de verdad con NINGUN runner del repo: `node --test` no puede leerlo
			// porque es TypeScript y este repo va en Node v20 (el stripping de tipos llega en
			// 22.6). Se excluye de forma explicita para que el motivo este en la configuracion y
			// no en un fallo que aparece cada vez que se toca el runner.
			//
			// Sus 250 lineas cubren el mismo modulo que `contacts.test.ts` (mismos mocks, mismas
			// aserciones), asi que la cobertura no se pierde: lo que falta es decidir si se
			// convierte a vitest o se retira. Registrado en `.planning/WINDOWS.md`.
			'**/contacts.node.test.ts',
		],
		alias: {
			'../../core/api.js': resolve(aqui, 'web/static/dist/core/api.js'),
			'../../core/events.js': resolve(aqui, 'web/static/dist/core/events.js'),
			'../../core/store.js': resolve(aqui, 'web/static/dist/core/store.js'),
			'../../lib/crypto.js': resolve(aqui, 'web/static/dist/lib/crypto.js'),
			'../lib/crypto.js': resolve(aqui, 'web/static/dist/lib/crypto.js'),
			'../../dist/app.js': resolve(aqui, 'web/static/dist/app.js'),
		},
	},
});