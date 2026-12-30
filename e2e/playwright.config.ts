import { defineConfig } from '@playwright/test';

// EspejoSync E2E — flujo LAN contra una instancia local en el puerto 9091.
//
// Requisitos:
//   1. Compilar el binario antes:  go build -o espejosync.exe .   (en la raíz del repo)
//   2. Instalar deps aquí:         npm install && npx playwright install chromium
//   3. Lanzar los tests:           npx playwright test
//
// El propio Playwright arranca el servidor (webServer) con una DB dedicada en
// e2e/data-e2e/. Si ya hay algo escuchando en 9091 lo reutiliza. Para resetear
// el estado: borra la carpeta e2e/data-e2e.
const PORT = 9091;

export default defineConfig({
  testDir: './',
  // Una sola instancia y una sola DB SQLite para todos los ficheros: el gate es
  // un setup de un solo tiro y los writes concurrentes a SQLite se pelean por el
  // lock. Por eso los ficheros se ejecutan en serie, no en paralelo.
  workers: 1,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: `http://localhost:${PORT}`,
    trace: 'retain-on-failure',
  },
  // Only run .spec.ts files in the e2e directory
  testMatch: '**/*.spec.ts',
  webServer: {
    // 25.1: -data-root is the flag that wins in ResolveDataRoot (main.go /
    // server.go). The old -storage/-db pair is overwritten from the resolved
    // root at boot (config.Database.Path = <root>/database/espejosync.db), so
    // without -data-root the server fell back to the repo-root dev DB and
    // every gate login failed with "invalid credentials".
    command: `..\\espejosync.exe -port ${PORT} -data-root ./data-e2e`,
    url: `http://localhost:${PORT}/api/health`,
    reuseExistingServer: true,
    timeout: 60_000,
  },
  projects: [{ name: 'chromium', use: { browserName: 'chromium' } }],
});
