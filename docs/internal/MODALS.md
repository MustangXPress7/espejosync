# Inventario de ventanas (modales)

> Generado por inspecci?n manual del c?digo (2026-12-30). Mantener al a?adir/cambiar modales.
> Gate de consistencia: `web/static/ui/modals-inventory.gate.test.ts`.

## Regla de consistencia

- Contenedor: `<dialog class="modal" id="...">` (excepci?n: `alerts-panel-modal` usa `class="alerts-panel ..."` por dise?o).
- Cierre: bot?n X (`.modal-close`) y/o acci?n `data-action` que llame a `closeModal(id)` / cierre expl?cito; Escape lo maneja `<dialog>`.
- Accesibilidad: `aria-labelledby` apuntando al t?tulo.
- JS: abrir con `showModal()` (o helper) y cerrar con `close()`/`closeModal()`.
- Referencias: todo `closeModal('id')` / `getElementById('id')` de modal debe existir.

## Ventanas con ID fijo (29)

| ID | T?tulo (ES) | Tipo | D?nde se abre / m?dulo | Cierre principal |
|---|---|---|---|---|
| `mobile-user-menu` | Cuenta | static-html | Header m?vil | `act_55` / X |
| `first-run-wizard` | Primeros pasos | static-html | `app-modals.js` | `btn-close-first-run` / `act_58` |
| `share-modal` | Compartir proyecto | static-html | compartir proyecto | `act_62` / `act_63` |
| `accept-share-modal` | Aceptar proyecto compartido | static-html | flujo aceptar share | `act_72` / `act_73` |
| `create-user-modal` | Crear Usuario | static-html | usuarios | `act_76` / `act_77` |
| `create-project-modal` | Crear Proyecto | static-html | proyectos | `act_78` / `act_79` |
| `join-project-modal` | Unirse a Proyecto | static-html | proyectos | `act_81` / `act_82` |
| `add-contact-did-modal` | Nuevo contacto | static-html | contactos | `act_83` / `act_84` |
| `add-server-modal` | Agregar servidor | static-html | conexiones/servidor | `act_85` / `act_87` |
| `server-share-modal` | Compartir servidor | static-html | servidor | `act_86` |
| `contact-share-modal` | Mi enlace de contacto | static-html | contactos | `contact-share-close` |
| `invite-pick-project-modal` | Invitar a un proyecto | static-html | invitar contacto | `invite-pick-project-close` / `act_91` |
| `invite-project-modal` | Invitar a Proyecto | static-html | proyecto | `act_96` / `act_97` |
| `invite-link-modal` | Invitaci?n Creada | static-html | invitaci?n | `act_98` / `act_99` |
| `revoke-member-modal` | Revocar acceso | static-html | miembros | `act_100` / `act_101` |
| `bulk-edit-modal` | Editar archivos seleccionados | static-html | archivos | `act_103` / `act_104` |
| `persistent-modal` | Archivos protegidos | static-html | proyecto/archivos | `act_105` |
| `exclusions-modal` | Exclusiones | static-html | proyecto | `act_107` / `act_108` |
| `trash-modal` | Papelera | static-html | proyecto | `act_109` |
| `copies-panel-modal` | Copias | static-html | sync/proyecto | `act_120` / `act_121` |
| `relocate-modal` | Cambiar ubicaci?n del proyecto | static-html | proyecto | `act_110` / `act_111` |
| `network-status-modal` | Estado de Red | static-html | red | `act_122` |
| `alerts-panel-modal` | Alertas | static-html (panel) | header alertas | `act_124` / panel |
| `pending-panel-modal` | Pendientes | static-html | sync | `act_127` / `act_128` |
| `conflict-modal` | Conflicto | static-html | sync conflicto | `act_129`/`act_130`/`act_131` |
| `changes-modal` | Cambios | static-html | sync/sentenciador | `act_132` / `closeChangesModal()` |
| `project-rules-modal` | Reglas | js-fixed | `features/ui/app-tabs.js` | bot?n cerrar / `close()` |
| `extension-rules-scan-modal` | Reglas de extensi?n | js-fixed | `features/projects/extension-rules-settings.js` | `ext-scan-close` |
| `send-to-server-modal` | Enviar a servidor | js-fixed | `features/server/server-share.js` | `server-share-cancel` / X |

## Ventanas din?micas (sin ID fijo)

| Ventana | Tipo | M?dulo |
|---|---|---|
| Previsualizaci?n archivo / texto | `openModal()` | `features/files/files.js` |
| Restricciones por colaborador | `openModal()` | `features/projects/detail.js` |
| Detalle de estado de proyecto | `openModal()` | `features/projects/projects-dashboard.js` |
| Logs del servidor | `openModal()` | `features/server/server-actions.js` |
| Previsualizaci?n de cambio / no disponible | `openModal()` | `features/sync/changes.js` |
| Confirmaciones | `confirmModal()` | varios (`ui/confirm.js`) |

## Notas de consistencia a vigilar

- Algunos modales est?ticos no tienen X visible arriba a la derecha (tienen cancelar/acci?n): `server-share-modal`, `invite-project-modal`, `revoke-member-modal`, `pending-panel-modal`. Decidir si estandarizar con `.modal-close`.
- Algunos modales no exponen `aria-labelledby` en el contenedor (tienen t?tulo, pero falta el atributo). Candidato a endurecer en gate.
- Al a?adir una ventana nueva: registrar aqu? o actualizar el gate y nombrar m?dulo/acci?n de apertura.
