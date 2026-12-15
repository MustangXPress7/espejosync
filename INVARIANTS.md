# INVARIANTS — EspejoSync

> Reglas testeables. Un cambio que rompe un invariante no se mergea, aunque
> tenga tests verdes. Cada invariante incluye una comprobación; si no se puede
> comprobar, no es un invariante, es una intención.
>
> Revisión: 2026-11-03.

## Autoridad y custodia

### INV-01 — Solo la autoridad aprueba

La aprobación de un cambio es un acto de la autoridad del proyecto. Ningún
custodio, operador, admin de servidor ni colaborador puede aprobar en su nombre.

**Por qué:** el servidor es infraestructura, no un árbitro de contenido.

**Comprobación:** un colaborador autenticado recibe 403 al llamar a los
endpoints de decisión; el custodio no tiene handler de aprobación; el test E2E
demuestra que el cambio sigue `parked` hasta que la autoridad decide y, tras
aprobar, pasa por `approved` antes de `applied` (INV-01/04).

### INV-02 — El custodio no aprueba contenido

El custodio solo puede aceptar o rechazar por capacidad, política de retención o
aislamiento. Nunca por el contenido del archivo.

**Por qué:** si el custodio aprueba, el admin del servidor vuelve a estar en el
medio de cada proyecto.

**Comprobación:** los errores del custodio usan códigos de capacidad o política;
no existe un estado `approved_by_custodian`.

Sirve un espejo del estado ya aprobado por la autoridad; hacerlo no es aprobar,
decidir ni replicar un custodio adicional.

**Entrega diferida en el custodio (aclaración de INV-01/02/10):** el custodio
puede parkar y servir decisiones **ya firmadas por la autoridad**
(`project_invite`, `contact_request`, aviso de `delete_hosted_copy` ya ejecutado,
alertas de expiración y la notificación `member_added`) sin convertirse en
aprobador. Guardar y entregar no es
decidir: el custodio no resuelve admisión, capacidad, contenido ni credenciales.
`parked` es almacenamiento en tránsito en la cola `parking` y `applied` sigue
exigiendo la aceptación del destinatario con el token firmado por la autoridad:
**el token es el grant**, verificable por quien lo posee; el custodio no acuña
credencial nueva ni delegación paralela. No hay segunda credencial de
invitación. La credencial paralela exigió tres parches (vinculación del DID del
dueño, alineación del TTL y corroboración) y aun así falló en producción porque
los fixtures sembraban valores que el camino de producción nunca escribía.
Esta aclaración no modifica INV-01, INV-02, INV-05, INV-06, INV-10, INV-12,
INV-13 ni INV-18; el custodio sigue sin handler de aprobación.

### INV-03 — Lectura 24/7

Con la autoridad desconectada, un grant válido puede listar, descargar y
sincronizar el proyecto desde el custodio.

**Por qué:** la disponibilidad es la razón de existir del custodio.

El espejo del custodio se actualiza solo con decisiones aprobadas; los cambios
no decididos permanecen en el parking y los borrados aprobados son restaurables
desde la papelera existente.

**Comprobación:** E2E que apaga el nodo de la autoridad y hace pull desde el
custodio; debe devolver 200 y el árbol vigente.

### INV-04 — Nada entra al árbol canónico sin decisión

Un push aceptado por el custodio no modifica el árbol canónico. Permanece en el
parking hasta que la autoridad aprueba.

**Por qué:** es el invariante que da nombre al producto.

**Comprobación:** tras un push, el manifiesto canónico no cambia; solo cambia
después de `approve`.

## Cambios y parking

### INV-05 — Un solo objeto cambio

Todo cambio —venga de colaborador, owner, bridge o servidor— es la misma
entidad, con dirección, estado, origen y destino. No hay colas paralelas con
ciclos de vida distintos.

**Por qué:** cuatro colas producen cuatro UIs y cuatro bugs.

**Comprobación:** una sola tabla o tipo `change`; ningún writer crea filas en
`pending_inbox`, `incoming_changes` o `bridge_queues` por separado.

### INV-06 — Un solo parking

Todo cambio que no puede entregarse se encola en la misma cola durable, y se
consulta por el mismo estado.

**Por qué:** bridge, inbox y bandeja del servidor son despliegues del mismo
concepto, no features distintas.

**Comprobación:** los tres caminos llaman a la misma función de encolado y
exponen el mismo estado; no hay un tercer endpoint de "estado de bandeja".

### INV-07 — El espacio de trabajo es del colaborador

Un rechazo de la autoridad no borra la copia del colaborador. Su versión sigue
en su espacio, restaurable y reenviable. El motivo del rechazo se registra de
forma honesta y persistida para que el colaborador sepa por qué su cambio no
fue aprobado y pueda volver a plantearlo.

**Por qué:** el trabajo local es del que lo hizo; el proyecto decide si entra,
no si existe. Sin motivo registrado, el rechazo es opaco para el colaborador.

**Comprobación:** E2E rechaza un cambio y verifica que el archivo sigue en el
workspace, que se puede reenviar y que el motivo del rechazo está persistido y
legible para el colaborador.

### INV-08 — El rechazo local no es un veto del proyecto

El colaborador **acata** el cambio aprobado por la autoridad, con la razón
documentada. Si la autoridad rechazó su cambio propio, el colaborador puede
conservar esa versión como una **«Copia»** en su espacio de trabajo (INV-07),
visible en la vista «Copias», sin borrarla ni sobrescribirla. Esa copia nunca se
reenvía como tal: el colaborador crea un **cambio nuevo** que ha aprendido de la
copia rechazada y lo encola de nuevo. El rechazo en sí **no crea un cambio nuevo
observable en el proyecto**: solo se registra su motivo para el colaborador. La
UI lo muestra como divergencia local, no como un estado del proyecto, y jamás
rotula una «Copia» como «aplicado» ni como «enviado» (INV-12).

**Por qué:** la autoridad del owner no se negocia con un inbox local; el rechazo
no destruye el trabajo local pero el proyecto conserva la decisión aprobada.

**Comprobación:** tras un rechazo, el manifiesto canónico del custodio no cambia
y no se emite un `rejected` de proyecto; la versión rechazada persiste como
«Copia» en el workspace y se encola exactamente un cambio nuevo, no la copia.

## Conexiones y permisos

### INV-09 — Toda conexión termina siendo mutua

Una conexión se propone por DID y se cierra cuando la otra parte la acepta. La
solicitud pendiente es un estado visible (nunca un contacto verificado), la
aceptación la resuelve en ambos nodos y la respuesta del aceptante deja
verificado al solicitante. No hay conexiones que queden a medias: o la
solicitud se resuelve, o envejece y se puede reintentar.

**Por qué:** el alta por DID es la única forma de conocer a alguien sin un
enlace previo; ocultarla obligaba a inventar una cola paralela o a mentir con
un contacto ya verificado.

**Comprobación:** test HTTP de dos nodos: la fila llega con el DID del
solicitante, la aceptación escribe el contacto en ambos y solo entonces
`verified_at` deja de estar vacío; reintentar no duplica filas.

Un `contact_request` también se dispara cuando el holder de un token de
invitación no es un contacto verificado del propietario del proyecto: hasta que
el propietario apruebe o rechace la solicitud, se aplica fail-closed (sin
push/pull/member para ese usuario). Esto no rompe la mutualidad de INV-09: el
contacto queda verificado solo cuando el propietario acepta la solicitud.

### INV-10 — Un grant, no dos invitaciones

La pertenencia a un servidor es una conexión con ese nodo. El acceso a un
proyecto es un grant de la autoridad a una conexión. No hay una segunda
invitación del servidor por proyecto.

El canje de un token de invitación valida que el holder es el destinatario
previsto (`aud`); si no lo es, se dispara un `contact_request` en lugar de
conceder la membresía directamente. El token sigue siendo el único grant del
servidor para el proyecto (no se crea una segunda invitación).

**Por qué:** el servidor no es un portero; es un custodio.

**Comprobación:** el flujo de alta de proyecto no llama a un endpoint de
invitación del servidor; el servidor solo valida capacidad.

### INV-11 — El permiso se calcula en backend

La UI no infiere permisos. Recibe un objeto de capacidades y renderiza solo lo
que es posible.

**Por qué:** los botones muertos son un bug de modelo, no de CSS.

**Comprobación:** `can_*` (publicado en /api/sync/decision-matrix) es la unica
fuente de verdad para permisos; `allowed_actions` se deriva por fila a partir
de esos permisos y no es un segundo origen de verdad. No hay `onclick` a un
handler que pueda devolver 403 por diseño.

## UI, eventos y transporte

### INV-12 — Ningún toast afirma éxito sin ack

Un toast solo dice "guardado" cuando el custodio confirmó la escritura durable;
solo dice "aplicado" cuando el árbol canónico cambió. Los estados intermedios
(`approved`, entre otros) se muestran como tales.

**Por qué:** en 23.8 un 202 se pintó como éxito y el cambio nunca llegó.

**Comprobación:** no hay texto de éxito antes de un 2xx o ack; los tests cubren
`parked`, `delivered` y `applied` con textos distintos.

**Implementación D-24.7-13 (seed 24.x):** los toasts "Cambio aceptado" y
"Descarga completada" solo se disparan tras ack real del árbol canónico.

- `decideIncoming` (web/static/app.js): el toast "Cambio aceptado" solo aparece
  cuando el cambio se aplicó al árbol canónico (`data.count > 0`). Si el
  cambio sigue `parked` (sin aplicar), se muestra un toast informativo de
  pendiente en vez de afirmar éxito.
- `downloadIncoming` (web/static/app.js): el toast "Descarga completada" solo
  aparece tras la confirmación real del endpoint
  `/api/remote-projects/incoming/download` (`data.downloaded === true`). Sin
  esa confirmación, se muestra un toast honesto de pendiente.
- Sin ack real del árbol canónico, ningún toast afirma éxito (cumple INV-12,
  cierra U-04). Un 2xx por sí solo no basta.

### INV-13 — Un botón o funciona o no existe

Si una acción no es posible, el botón no se renderiza. Si se renderiza, funciona
o está deshabilitado con un motivo visible.

**Por qué:** un botón muerto rompe la confianza más que una acción ausente.

**Comprobación:** revisión de la UI contra la matriz de capacidades; test de
humo que pulsa cada botón visible y no recibe 403 ni 404.

### INV-14 — Un solo dialer

Todo el transporte pasa por un único `Dial(node)` que decide la ruta
(Tailcat primero, LAN como proveedor). No hay un selector de modos
`auto|lan|tailcat` visible al usuario ni WebRTC como modo expuesto: hay una
sola forma de conectar y un motivo claro cuando no hay ruta.

**Por qué:** LAN no es un modo; es una ruta. La matriz multiplica los casos.

**Comprobación:** un solo `Dial(node)` en `internal/server/client.go`; los tests
de LAN y Tailcat usan el mismo camino; la UI muestra "conectado por X", no un
selector de transporte.

### INV-15 — Tres superficies de opciones

Las opciones viven en Persona, Nodo o Proyecto. No hay settings por feature ni
flags de rollout visibles al usuario.

**Por qué:** el menú refleja el modelo; si hay treinta opciones, hay treinta
subsistemas.

**Comprobación:** el router de settings solo admite esas tres superficies; no
hay flags de rollout ni surface de feature flags visible al usuario; un flag
nuevo sin superficie es un error de revisión.

### INV-16 — Aislamiento por proyecto

Un custodio sirve únicamente los proyectos para los que existe un grant válido.
Ninguna ruta puede leer o escribir fuera de la raíz del proyecto. El token de
invitación firmado es ese grant: con él se pueden listar, descargar **y enviar cambios**, sólo en el proyecto único nombrado en el
token. El grant es de **proyecto completo**: `folder_path` no restringe el
acceso de lectura (solo se registra al invitar al invitado en el primer
push); el propietario puede organizar el proyecto en carpetas internamente,
pero el token da acceso al proyecto entero. `access` sigue comprobándose en
push. El
token está ligado al DID del destinatario (`aud`): solo el destinatario puede
canjearlo; si otro lo intenta, el canje falla. Un envío con token queda
`parked` hasta la decisión de la autoridad (INV-01/04):
escribir no es aprobar. Las rutas de decisión siguen tras la cookie de la
autoridad: un token nunca aprueba. pathguard y el aislamiento por proyecto
siguen aplicando. No hay segunda credencial de invitación; una fila
`remote_projects` no sustituye al grant (se retira el atajo
`HasActiveRemoteProject`).

**Por qué:** el servidor aloja datos de otros; el radio de daño debe ser un
proyecto, no el disco. La credencial paralela exigió tres parches (vinculación
del DID del dueño, alineación del TTL y corroboración) y aun así falló en
producción porque los fixtures sembraban valores que el camino de producción
nunca escribía.

**Comprobación:** matriz de pathguard por entry point; test de IDOR con dos
proyectos y dos usuarios.

### INV-17 — Pass-through es retención, no un modo

La diferencia entre guardar para siempre y reenviar y borrar es una política de
retención del custodio, no un modo de proyecto.

**Por qué:** un modo más multiplica estados y pruebas.

**Comprobación:** no existe `mode=pass-through`; solo `retention=durable` o
`retention=forward-only`.

### INV-18 — Sin superficie nueva sin borrado

Cada cambio que añade una pantalla, un endpoint o un estado debe borrar o
fusionar otra superficie. Un PR que solo añade no se acepta.

**Por qué:** la deuda de este proyecto no es código, es superficie.

**Comprobación:** la plantilla de PR exige "qué borra o fusiona"; el revisor lo
bloquea si está vacío.

## Cómo se usa

1. Antes de tocar código: lee `PRODUCT.md` y localiza la primitiva.
2. Durante el cambio: comprueba los invariantes que toca.
3. En el PR: nombra la primitiva, el borrado y el invariante.
4. Si un invariante tiene que cambiar: se cambia este documento en el mismo PR,
   con una razón. No se ignora en silencio.
