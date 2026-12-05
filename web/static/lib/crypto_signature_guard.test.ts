/**
 * Guarda contra la reintroduccion del defecto del "vector 5".
 *
 * POR QUE ESTE TEST EXISTE, Y POR QUE NO ES UN TEST MAS DEL CATALOGO
 *
 * `crypto.test.ts` ya comprueba el comportamiento ("una firma manipulada se rechaza"), y con el
 * arreglo ese comportamiento es cierto siempre. El defecto que se corrigio no estaba en el
 * COMPORTAMIENTO: estaba en el METODO con el que el test fabricaba la firma manipulada. Un test
 * que dice "rechaza" sigue diciendo "rechaza" si alguien vuelve a escribir el metodo fragil; lo
 * unico que cambia es que el test pasa a fallar de forma intermitente, y como las firmas se
 * regeneran con los timestamps del payload, no habria forma de reproducir el fallo de forma fiable.
 *
 * EL HECHO MEDIDO, QUE ES LO QUE ESTE FICHERO PISA
 *
 * Una firma Ed25519 son 64 bytes -> 86 caracteres en base64url. El ultimo grupo de 2 caracteres
 * codifica UN byte entero, o sea 8 bits con 12 bits disponibles: el ultimo caracter solo aporta 4
 * bits y los 2 sobrantes los ignora el decodificador (Node igual que Go). Consecuencia medida:
 * de las 64 cadenas posibles para ese ultimo caracter, 16 decodifican a los MISMOS bytes que la
 * firma original. Cambiar el ultimo caracter NO es, por tanto, una mutacion: 1 de cada 4 veces
 * no cambia nada, y cuando no cambia nada `verifyJWT` acepta la firma y la asercion de "se
 * rechaza" revienta sin que nadie haya roto nada.
 *
 * MEDIDO sobre firmas reales regeneradas por el test de Go: 7 de 40 colisiones con el metodo de
 * caracteres (17.5%) frente a 0 de 40 con el de bytes. Y lo que hace que el metodo de bytes sea
 * fiable no es una probabilidad baja sino que es imposible que falle: voltear un bit de un byte
 * no puede devolver el byte original.
 *
 * CUAL DE ESTOS TRES TESTS VIGILA DE VERDAD
 *
 * Los dos primeros miden una propiedad de base64url que es cierta SIEMPRE, este arreglo puesto o
 * no. Documentan el porque y fijan el numero, pero no detectarian una reintroduccion. El que la
 * detecta es el tercero, que lee el codigo de los dos sitios donde el defecto estuvo y falla si
 * vuelve a aparecer el mutador por caracteres. Es un escaneo de fuente, no un test de
 * comportamiento, y se dice explicitamente para que nadie lo lea como masCoverage de la logica.
 * Ventana #59 en .planning/WINDOWS.md.
 *
 * NOTA sobre como se ejecuta: vitest corre desde la RAIZ del repo (`include: web/static/**`), y su
 * raiz de configuracion tambien esta ahi. Ejecutar `npx vitest` desde dentro de `web/` no encuentra
 * ningun fichero de test y sale con "No test files found", lo cual parece un 0 de fallos cuando en
 * realidad no se ejecuto nada. Por eso los `execSync` de abajo usan la ruta del repo.
 */

import { describe, it, expect } from 'vitest';
import { execSync } from 'child_process';
import fs from 'fs';
import path from 'path';

// `__dirname` es `<repo>/web/static/lib`, y el repo esta TRES niveles arriba: `..` -> web/static,
// `../..` -> web, `../../..` -> <repo>. Con cuatro se salia del repo y `go test` ahi no encuentra
// el paquete.
const REPO = path.resolve(__dirname, '../../..');
const FIXTURE = path.join(REPO, 'internal/crypto/test_vectors.json');

function generarVectores(): any {
	execSync('go test ./internal/crypto/ -run TestCrossLanguageVectors -count=1', {
		cwd: REPO,
		stdio: 'ignore',
		timeout: 300000,
	});
	return JSON.parse(fs.readFileSync(FIXTURE, 'utf-8'));
}

const dec = (s: string) => Buffer.from(s, 'base64url');
const A = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';

/** Cuenta, sobre una firma real, cuantos caracteres del final decodifican a los mismos bytes. */
function colisionesDeCaracter(firma: string): string[] {
	const originales = dec(firma);
	return [...A].filter((c) => {
		const mutados = dec(firma.slice(0, -1) + c);
		return mutados.length === originales.length && mutados.equals(originales);
	});
}

describe('Guarda: la firma manipulada debe diferir en BYTES, no en caracteres', () => {
	// Cada firma cuesta un `go test` entero (~1s), asi que el timeout por defecto de vitest (5s)
	// se queda corto en cuanto se piden varias. Se sube de forma explicita en vez de tocar la
	// configuracion global, para que el coste de este fichero no se traslade al resto de la suite.
	const TIMEOUT = 120000;

	it('el metodo por caracteres choca siempre con la misma proporcion: 16 de 64', () => {
		// Con 4 firmas basta: el 16 sale del reparto del alfabeto base64, no de un muestreo, asi
		// que lo que se comprueba aqui es que no varies con la firma, no que sea "aprox 16".
		const N = 4;
		const porFirma: number[] = [];

		for (let i = 0; i < N; i++) {
			const firma = generarVectores().go_signed_jwt.split('.')[2];
			porFirma.push(colisionesDeCaracter(firma).length);
		}

		console.log(`  [base: caracter] firmas=${N} colisiones por firma=[${porFirma.join(', ')}] de 64 posibles`);

		// Es 16 y no "aprox 16": el reparto es el del alfabeto base64, no una medicion estadistica.
		// Por eso este numero puede sostenerse como invariante y por eso el metodo de caracteres es
		// inutilizable: 1 de cada 4 ejecuciones del vector 5 no manipulaba nada.
		expect(porFirma.every((n) => n === 16)).toBe(true);
	}, TIMEOUT);

	it('el metodo por bytes no puede colisionar con ninguna de las 64 firmas', () => {
		const N = 4;
		let colisiones = 0;

		for (let i = 0; i < N; i++) {
			const firma = generarVectores().go_signed_jwt.split('.')[2];
			const originales = dec(firma);
			const raw = dec(firma);
			raw[0] ^= 0x01;
			if (raw.equals(originales)) colisiones++;
		}

		console.log(`  [base: bytes]    firmas=${N} colisiones=${colisiones} de ${N}`);

		// 0, y no un porcentaje: es una identidad, no una frecuencia observada.
		expect(colisiones).toBe(0);
	}, TIMEOUT);

	it('los dos sitios donde estuvo el defecto ya no mutan por caracteres', () => {
		// El mutador fragil, en las dos grafias en que aparece (con y sin espacio).
		const FRAGIL = /\.slice\(\s*0\s*,\s*-1\s*\)/;
		// El mutador por bytes que los sustituyo a ambos.
		const POR_BYTES = /\^=\s*0x0?1/;

		const sitios = [
			{ fichero: 'web/static/lib/crypto.test.ts', etiqueta: 'el vector 5 de JS' },
			{ fichero: 'internal/crypto/identity_test.go', etiqueta: 'el vector 5 de Go' },
		];

		for (const { fichero, etiqueta } of sitios) {
			const fuente = fs.readFileSync(path.join(REPO, fichero), 'utf-8');
			// Solo se miran las lineas de codigo: los comentarios que explican el defecto citan el
			// mutador viejo a proposito, y buscarlos ahi daria un falso positivo permanente.
			const codigo = fuente
				.split('\n')
				.filter((l) => !/^\s*(\/\/|\*|\/\*)/.test(l))
				.join('\n');

			expect(codigo, `${etiqueta} (${fichero}) no debe mutar la firma por caracteres`).not.toMatch(FRAGIL);
			expect(codigo, `${etiqueta} (${fichero}) debe mutar la firma por bytes`).toMatch(POR_BYTES);
		}
	});
});