---
id: SEED-001
status: dormant
planted: 2026-12-23
planted_during: "phase 26 (STATE.md) / post-24.21 planning"
trigger_when: when a UI redesign milestone or phase is opened
scope: medium
---

# SEED-001: Rediseño del menú de proyectos del propietario (botonera minimalista tipo Conexiones, opciones en ventanas)

## Why This Matters

El menú en pestaña del propietario se ha valorado como feo e impráctico
(owner, 2026-12-23). La propuesta no es inventar un lenguaje nuevo: copiar
lo que ya funciona en la barra de conexiones — una botonera minimalista de
botones icono (`dash-card-actions` / `dash-icon-btn`) — y llevarla al menú
del proyecto del propietario como una ampliación de ese menú con más
opciones, todo abierto por ventanas (diálogos/modales ya existentes).

Primitiva que toca: **Proyecto** (su vista de propietario). No añade
superficie nueva sin borrado (INV-18, aunque el owner puede crear lo que
decida según la autorización global de `CLAUDE.md`): la cabecera/toolbar
inline y la sidebar actuales de la pestaña del propietario se fusionan en
la botonera estilo Conexiones; las opciones que hoy ocupan espacio inline
pasan a abrirse en sus ventanas.

## When to Surface

**Trigger:** when a UI redesign milestone or phase is opened — es decir,
cuando se abra un milestone/fase cuyo alcance incluya rediseño de UI,
detalle de proyecto o dashboard, o una fase post-beta de rediseño tras el
gate de beta. No debe emerger para el trabajo en curso (24.21 / fase 26)
salvo que el owner la adelante explícitamente.

## Scope Estimate

**Medium** — una fase para la primera rebanada (menú del propietario);
el rediseño completo de la app sería un milestone.

Primera rebanada esbozada (sin planificar):

- Inventario de acciones actuales del propietario en
  `createProjectTabContent` (cabecera, toolbar de opciones y sidebar:
  bloquear, enviar, servidor, borrar, exclusiones, papelera, reglas,
  invitar/miembros, cambios, corona/transferencia).
- Sustituir ese bloque por una botonera minimalista de botones icono con
  el mismo patrón que Conexiones (`dash-card-actions`/`dash-icon-btn`,
  `title`+`aria-label` en español vía i18n), ampliada con las opciones del
  proyecto.
- Cada opción abre su ventana existente (`#exclusions-modal`,
  `#trash-modal`, `project-rules-modal`, modal de Cambios, miembros),
  nunca paneles inline nuevos ni una segunda superficie.
- Respetar: contrato ARIA tabs (23.17-05), INV-11 (permisos desde
  capacidades, sin inferencia en UI), INV-12 (toasts solo tras ack),
  INV-13 (botón visible = botón que funciona), INV-15 (opciones solo en
  Persona/Nodo/Proyecto). Sin endpoint, estado de cambio ni cola nueva.
- Verificar por mux/auth reales, `npm test` + `npm run build`
  (dist regenerado, nunca a mano) y UAT humana de la pestaña.

## Breadcrumbs

- `web/static/features/ui/app-tabs.js` — `createProjectTabContent` (cabecera
  inline ~212-241 y sidebar ~264-275), `createRemoteProjectTabContent`,
  `switchTab`/`openProjectTab`/`addTabToBar` (contrato ARIA de 23.17-05).
- `web/static/features/projects/projects-dashboard.js` — referencia a
  imitar: `dash-card-actions`/`dash-icon-btn` en tarjetas de proyecto
  (~560-563), remotas (~608-614), peers (~697-698) y conexiones
  (`buildConnectionsCards`, ~864-868).
- `web/static/views/dashboard.html` — columnas Proyectos/Conexiones del
  dashboard (~4-22) y cabeceras con botón minimalista (~16, ~36).
- `.planning/ROADMAP.md` — historia UI relacionada: 23.16 (compactación),
  23.17/23.17.1/23.17.2 (a11y, consistencia de modelo/layout, dashboard),
  24.10 (extracción de tabs/modales a `app-tabs.js`/`app-modals.js`).
- `PRODUCT.md` / `INVARIANTS.md` (INV-11/12/13/15/18) /
  `docs/internal/DELETE.md` — norma que acota el rediseño.

## Notes

- Semilla plantada por captura del owner (2026-12-23); no es plan ni fase:
  no se ejecuta hasta que surface y el owner la promueva a fase/milestone.
- Decisión de diseño del owner: «copiarme de lo que ya está hecho» —
  botonera minimalista de Conexiones ampliada al menú de proyectos, todo
  abierto por ventanas.
- Enriquecer con `/gsd-capture --seed --enrich SEED-001` si se quiere
  afinar trigger/alcance antes de promoverla.
