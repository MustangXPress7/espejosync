# Modelo de ramas (branch model)

TopologÃ­a adoptada en la fase 24.1 por delegaciÃ³n del owner (D-24.1-09): `main` + `develop` + `feature/*`. Esta decisiÃ³n solo funciona si estÃ¡ escrita donde el equipo la vea, por lo que se documenta aquÃ­ en lugar de quedarse en un plan de fase.

## Ramas

| Rama | PropÃ³sito |
|------|-----------|
| `main` | Rama de beta. Es el origen de los etiquetados `beta*` que alimentan los releases de GitHub. |
| `develop` | Rama de integraciÃ³n creada desde el head local actual, sin reset ni force-push. Los PR se dirigen a ella. |
| `feature/tray-linux` | Trabajo de tray nativo para Linux. |
| `feature/tray-macos` | Trabajo de tray nativo para macOS. |
| `feature/ports-ci` | Trabajo de CI/release y puentes de puertos. |

## Flujo de trabajo

1. Se crea una rama `feature/<tema>` desde `develop`.
2. Los cambios van en commits convencionales (`feat:`, `fix:`, `refactor:`, `docs:`, `test:`, `chore:`).
3. Se abre un pull request con destino `develop`.
4. CI (`.github/workflows/ci.yml`) y E2E (`.github/workflows/e2e.yml`) se ejecutan sobre `develop` y sobre cada pull request: ambos workflows ya declaran `branches: [main, develop]` en `push` y en `pull_request`.
5. Tras la revisiÃ³n y el verde de CI/E2E, se hace merge a `develop`.
6. Los tags de beta `beta*` se crean desde `main`.

## Branch protection

Este repositorio privado no dispone de branch protection: el endpoint de GitHub devuelve HTTP 403 ("Upgrade to GitHub Pro or make this repository public to enable this feature"). Como no se pueden establecer reglas de protecciÃ³n de rama por configuraciÃ³n, el modelo se aplica con:

- Los triggers de `ci.yml` y `e2e.yml` sobre `main` y `develop`. No se crean workflows nuevos ni se cambian triggers; solo se describen los existentes.
- La prÃ¡ctica de PR: todos los cambios a `develop` pasan por pull request y CI/E2E.

No hay ninguna tarea en esta fase que intente habilitar branch protection: es inalcanzable en este plan de repo y queda registrada como una limitaciÃ³n, no como una tarea pendiente.

## Reglas de pull request

- Cada PR nombra lo que borra o fusiona ("Sin superficie nueva sin borrado", `DELETE.md`). Sin borrado, no hay merge.
- Esta obligaciÃ³n no se aplica a acciones del owner amparadas por la autorizaciÃ³n global de `CLAUDE.md`: el owner puede crear cualquier botÃ³n, pantalla, endpoint, estado o feature cuando lo decida, sin declarar excepciones caso por caso. Esa lÃ­nea prevalece sobre `PRODUCT.md`, `INVARIANTS.md` y `DELETE.md`, y los agentes no la invocan para saltarse el requisito de borrado en trabajo no del owner.

## Enlaces

- `.github/workflows/ci.yml` y `.github/workflows/e2e.yml`: `branches: [main, develop]`.
- `.planning/phases/24.1-ports-multiplataforma-tray-nativo-linux-macos-android-diferi/24.1-CONTEXT.md`: decisiÃ³n D-24.1-09 (topologÃ­a adoptada).
- `DELETE.md`: regla de borrado o fusiÃ³n por PR.
- `CLAUDE.md`: autorizaciÃ³n global del owner.

