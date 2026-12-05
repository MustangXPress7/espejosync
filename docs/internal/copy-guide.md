# GuÃ­a de copy â€” EspejoSync

GuÃ­a Ãºnica de redacciÃ³n para TODA la interfaz: pestaÃ±as, modales, toasts, empty states,
avisos de la pÃ¡gina de HTTP (`gate.html`) y cadenas visibles de los mÃ³dulos de
`web/static/features/`. Aplicada por completo en la fase 23.1 (D-03, D-01).

Regla general: **toda cadena visible para el usuario en espaÃ±ol lleva acentos y se
escribe en el mismo tono** â€” tuteo, frases cortas, sin jerga tÃ©cnica innecesaria.

---

## 1. Acentos obligatorios

Todo texto en espaÃ±ol lleva sus tildes, incluidos mensajes de error, hints, badges y
confirmaciones. Ejemplos corregidos en la UI: *ConexiÃ³n*, *ConfiguraciÃ³n*,
*ConexiÃ³n*, *tambiÃ©n*, *mÃ¡quina*, *AutomÃ¡tico*.

ExcepciÃ³n: nombres propios de terceros (proveedores, binarios como `cloudflared`,
`frp`) y rutas/archivos no se traducen ni se tildean.

## 2. CapitalizaciÃ³n de etiquetas

- Etiquetas, tÃ­tulos y botones: **primera letra en mayÃºscula, resto en minÃºsculas**
  â€” `ConexiÃ³n`, `ConfiguraciÃ³n avanzada`, `Reintentar`.
- Siglas y acrÃ³nimos se mantienen en mayÃºsculas: `HTTPS`, `DNS`, `LAN`, `CA`.
- Los badges siguen la misma regla (primera letra mayÃºscula): `Alcanzable`,
  `Sin seÃ±al`, `Nunca` â€” nunca `alcanzable` en minÃºscula.
- Los textos de los toasts y errores empiezan por mayÃºscula y terminan en punto
  salvo que sean una sola frase sin puntuaciÃ³n interna.

## 3. CTAs (call to action)

- Botones en **imperativo claro**: `Reintentar`, `Crear proyecto`, `Guardar`,
  `Revelar configuraciÃ³n`, `Volver a modo cliente`.
- Un botÃ³n = una acciÃ³n; el label describe exactamente lo que pasa al pulsarlo.
- Evitar labels vagos (`Aceptar`, `Continuar`) cuando exista un verbo concreto.

## 4. Empty states

Se renderizan con `renderEmptyState()` (nunca markup inline duplicado). Formato:

- **Mensaje principal** (obligatorio): quÃ© estÃ¡ vacÃ­o, en positivo.
- **Hint opcional**: cÃ³mo poblarlo o quÃ© hacer a continuaciÃ³n.
- **AcciÃ³n** (cuando aplica): botÃ³n CTA que ejecuta la acciÃ³n que resuelve el vacÃ­o
  â€” p. ej. `Crear proyecto` en el dashboard sin proyectos.

Ejemplo:

```
renderEmptyState('AÃºn no hay proyectos', 'Crea uno o Ãºnete a un proyecto compartido para empezar.', { action: { label: 'Crear proyecto', onclick: 'showCreateProjectModal()' } })
```

## 5. Errores con mensaje + acciÃ³n de reintento

Todo error visible sigue la fÃ³rmula:

- **QuÃ© fallÃ³** (mensaje concreto, sin stack traces ni cÃ³digos internos).
- **AcciÃ³n de reintento**: instrucciÃ³n clara â€” `IntÃ©ntalo de nuevo`,
  `Comprueba la conexiÃ³n y vuelve a intentarlo`, o botÃ³n `Reintentar` en la propia
  superficie cuando existe.

Ejemplos:

- `Error de conexiÃ³n: comprueba la conexiÃ³n y vuelve a intentarlo.`
- `No se pudo activar el modo servidor. Comprueba la conexiÃ³n y vuelve a intentarlo.`

Los errores de red se muestran como toast (`showToast(..., 'error')`) o como bloque
de error con botÃ³n `Reintentar` en el panel correspondiente â€” nunca solo en
`console.error`, que el usuario no ve.

## 6. Badges y estados de estado

- Badges capitalizados (regla 2) y textos cortos.
- Estados de presencia: `Alcanzable` / `Sin seÃ±al` / `Nunca`.
- Estados de sincronizaciÃ³n en minÃºscula cuando van acompaÃ±ados de datos
  (`Sincronizado`, `Pendiente` â€” capitalizados como etiquetas).

---

## Superficies cubiertas

| Superficie | Fichero |
| ---------- | ------- |
| Secciones de pestaÃ±as y modales | `web/index.html` |
| Toasts, confirmaciones, mensajes dinÃ¡micos | `web/static/app.js` |
| Aviso HTTP pre-login | `web/gate.html` |
| Aviso de HTTP plano (`WARN_PLAIN_HTTP`) | `web/static/features/network/status.js` |
| Aviso DNS del relay | `web/static/features/network/relay.js` |
| Empty states | `renderEmptyState()` en `web/static/app.js` |

## ConvenciÃ³n de mantenimiento

Al aÃ±adir texto nuevo: pasar por esta guÃ­a antes de commitear. Si un texto no cumple
una regla, se corrige en el mismo cambio â€” la guÃ­a no se pospone a una fase de
limpieza.

La Regla 1 (acentos obligatorios) se verifica automÃ¡ticamente con
`node scripts/copy-accent-audit.mjs` (y de forma permanente a travÃ©s de
`npm test`, vÃ­a `web/static/copy-accent.test.ts`). Cualquier forma sin tilde
reintroducida en las cadenas visibles de `web/` hace fallar la puerta.

---
*Fase 23.1 â€” consolidaciÃ³n de interfaz (D-03, D-01)*

