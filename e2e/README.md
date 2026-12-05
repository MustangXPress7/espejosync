# E2E — Flujo LAN (Playwright)

Esqueleto de pruebas end-to-end del flujo básico LAN contra una instancia
local en el puerto **9091**.

## Qué cubre `lan.spec.ts`

1. **Gate**: setup inicial (primera ejecución, DB vacía) o login con la
   contraseña maestra.
2. **Crear proyecto** con ubicación física (carpeta en `%TMP%`).
3. **Generar token de invitación** desde el detalle del proyecto.
4. **Subir un archivo pequeño** y verificar vía API que queda como cambio
   pendiente de revisión (`.pending/`).

## Cómo ejecutarlo

```powershell
# 1. Compilar el binario (en la raíz del repo)
go build -o espejosync.exe .

# 2. Instalar dependencias y navegador (solo la primera vez)
cd e2e
npm install
npx playwright install chromium

# 3. Lanzar los tests
npx playwright test
```

El propio Playwright arranca `espejosync.exe` con una DB dedicada en
`e2e/data-e2e/` (`reuseExistingServer: true`, así que si ya tienes algo en el
9091 lo reutiliza). El reporte HTML se abre solo con
`npx playwright show-report`.

## Resetear estado

Borra la carpeta de datos del test y relanza:

```powershell
Remove-Item -Recurse -Force e2e\data-e2e
```

## TLS trust E2E (0.9.2) — `tls_trust_e2e.py`

Cubre el "trust E2E web" de 0.9.2 de forma automatizada: HTTPS en el flujo
real del gate (setup/login → dashboard → API autenticada), `tls=true` en
`/api/network`, descarga de la CA autofirmada, `regenerate` 200 con rotación
de certificado y el badge TLS "Activo" en la pestaña Red. El trust del
navegador se simula con `ignoreHTTPSErrors` (equivalente a instalar la CA /
aceptar el cert manualmente).

```powershell
# 1. Compilar el binario (en la raíz del repo)
go build -o espejosync.exe .

# 2. Instalar Playwright de Python (solo la primera vez)
pip install playwright

# 3. Lanzar (arranca espejosync.exe con tls.config.yaml en el puerto 9092 y
#    DB dedicada en data-e2e/; si la quieres fresca, borra data-e2e antes)
python e2e\tls_trust_e2e.py
```

- Necesita Edge/Chrome instalado (usa `channel="msedge"`; no requiere
  `npx playwright install chromium`).
- Contraseña maestra del test: `test1234` (operador `E2E Operador`).
- Exit code 0 si los 7 checks pasan, 1 si falla alguno (CI-friendly).

## Notas

- Contraseña maestra del test: `test1234` (ver constante en `lan.spec.ts`).
- Los archivos subidos por la UI van a `.pending/`; no aparecen en el árbol
  hasta que el propietario los aplica ("Revisar"). Por eso el test valida el
  estado a través de `/api/projects/pending`.
- Este esqueleto no requiere CI; automatiza lo que hoy se hace a mano según
  `TESTING-GUIDE.md`.
