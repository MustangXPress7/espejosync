# PRODUCT — EspejoSync



> Documento normativo. Manda sobre `README.md`, `CLAUDE.md`, `.planning/` y

> cualquier plan de fase. Si el código no cumple lo que dice aquí, el código es

> el bug. Si una idea no cabe en esta página, no es la app.

>

> Revisión: 2026-11-03.



## La tesis



**EspejoSync es una red de custodia para equipos audiovisuales.**



Un proyecto tiene una **autoridad** (quien decide) y un **custodio** (quien

guarda y sirve los datos 24/7). Por defecto son el mismo nodo; en modo servidor

se separan. Los colaboradores trabajan en su **espacio de trabajo** y envían

**cambios** al custodio, que los **parka** hasta que la autoridad decide.



**Lectura 24/7. Escritura con árbitro.**



## Qué es



- Un **binario portable** de Go con todo embebido: interfaz, SQLite puro y

  transporte. Se instala con doble clic.

- Un **proyecto con dueño**: el dueño del material decide qué entra y quién

  puede. Nada entra al árbol canónico sin su decisión.

- Un **custodio**: el nodo que guarda los bytes, los sirve aunque la autoridad

  esté desconectada y encola los cambios pendientes.

- Un **parking**: una cola durable por destinatario. La misma cola sirve para

  colaborador→proyecto, proyecto→colaborador, bridge y servidor.

- Un **espacio de trabajo** por colaborador: su copia, sus versiones y sus

  cambios rechazados. Un rechazo no destruye su trabajo.

- Una **red de conexiones mutuas**: personas que se conocen, se verifican y

  comparten proyectos. El token anónimo es una entrada, no el modelo. Una

  conexión se propone por DID y solo existe cuando la otra parte la acepta: la

  solicitud pendiente es un estado visible, nunca un contacto verificado.



## Qué no es



- No es un SaaS ni una nube de terceros. Cada instalación es su propio tenant.

- No es un editor ni un transcodificador de vídeo.

- No es un chat ni una red social. Un contacto no tiene feed ni perfil público.

- No es un P2P mesh: el proyecto tiene una cadena de custodia.

- No es una plataforma de hosting con cuotas, modos y listas negras. Eso es

  post-beta, si alguna vez hace falta.

- No es una app móvil nativa.

- No cifra la base de datos en reposo. El perímetro es el nodo y el transporte.



## Los tres roles



| Rol | Qué hace | Quién es |

|---|---|---|

| **Autoridad** | Decide qué entra, quién puede y con qué alcance. Es el árbitro | El dueño o alguien en quien delegue |

| **Custodio** | Guarda, sirve 24/7 y parka. No aprueba contenido | El nodo del dueño o un servidor |

| **Colaborador** | Trabaja en su espacio y propone cambios | Cualquier conexión con un grant |



El **operador** es el administrador de una instalación (contraseña maestra,

usuarios, red). No es un rol de proyecto: no aprueba contenido ajeno.



## Las seis primitivas



| Primitiva | Qué es | Sustituye a |

|---|---|---|

| **Nodo** | Instancia con identidad, almacenamiento y alcance | usuario, servidor, bridge, peer |

| **Conexión** | Vínculo mutuo y verificado entre dos nodos | contacto, solicitud, peer LAN, DID suelto |

| **Grant** | Permiso de la autoridad sobre una conexión (rol, sección, caducidad) | invitación, token, miembro, segunda invitación |

| **Proyecto** | Cadena de custodia: autoridad → custodio → colaboradores | proyecto, remoto, alojado |

| **Cambio** | Unidad de transferencia con dirección, estado y destino | pending, incoming, bridge queue, inbox |

| **Parking** | Cola durable por destinatario en el custodio | bridge, inbox, bandeja del servidor |



El **espacio de trabajo** no es una séptima primitiva: es la proyección local

del proyecto en el nodo del colaborador.



## El ciclo de un cambio



```

draft ──▶ parked ──▶ approved ──▶ applied

             │

             ├──▶ rejected   (la copia del colaborador se conserva)

             └──▶ expired    (política de retención del custodio)

```



- `draft`: vive en el espacio de trabajo; aún no ha salido del nodo.

- `parked`: el custodio lo guardó y lo puso en la cola de la autoridad.

- `approved`: la autoridad aprobó el cambio. Es un estado real de cambio: el backend lo escribe en `parking.state` dentro de la misma transacción que aplica el cambio, así que nunca queda fijado de forma observable entre `parked` y `applied` (24.7-05, D-24.7-05).

- `applied`: está en el árbol canónico del custodio.

- `rejected`: la autoridad dijo no; el workspace conserva la copia. El motivo del rechazo se registra de forma honesta y persistida para que el colaborador sepa por qué su cambio no fue aprobado y pueda volver a plantearlo; el rechazo no crea un cambio nuevo observable a partir de la copia conservada.

- `expired`: la política de retención lo retiró sin decidir.



`approved` es un **estado real de cambio** en el código, pero **transitorio**:
el backend lo escribe en `parking.state` (24.7-05, D-24.7-05) dentro de la
misma transacción que después aplica el cambio al árbol canónico
(`SetParkingStateApproved` + `ApproveAppliedChange` en un solo `WithTx`). Como
la transacción confirma ambos pasos a la vez, `approved` nunca es observable
fijado entre `parked` y `applied`: ningún lector puede ver un cambio «aprobado
pero aún no aplicado» descansando en la cola. Lo que la UI puede mostrar
honestamente durante la aplicación es el calificador transitorio «en
aplicación» derivado del ack real (D-02), no un estado canónico. No requirió
migración de BD: `state` es TEXT y ya aceptaba cualquier valor.



`applied` ≠ `approved_by_custodian` (INV-02): `approved` es un estado de cambio
escrito transitoriamente en la columna `parking.state` durante la aplicación
(nunca observable fijado), mientras que `approved_by_custodian` no existe.
`applied` no es «aprobado por el colaborador», `parked` no es "enviado". Ningún
cambio persiste sin una decisión real de la autoridad.



Estados honestos: `parked` no es "enviado"; `approved` es "aprobado, pendiente
de aplicar"; `applied` no es "aprobado por el colaborador". La UI y los toasts
usan estos nombres, no sinónimos. Durante la aplicación se puede mostrar el
calificador transitorio «en aplicación» derivado del ack real (D-02); **no es
un estado canónico**. Tampoco `approved` es un estado observable: se escribe y
se aplica en la misma transacción, así que no hay pausa visible entre la
decisión y la aplicación.



## La regla de oro



**Lectura 24/7. Escritura con árbitro.**



El custodio sirve el proyecto a cualquier grant válido aunque la autoridad esté

desconectada. Para escribir, la autoridad tiene que decidir. Un cambio puede

esperar días en el parking; los datos no desaparecen.



## El modo servidor



Un nodo con `role=custodio` para uno o varios proyectos. Guarda, sirve y parka.

No aprueba contenido: solo puede rechazar por capacidad o política, con un

motivo. El admin del servidor no está en el medio de cada invitación.



- La pertenencia al servidor es una **conexión**, no una invitación por

  proyecto.

- El grant de proyecto lo da la autoridad, no el servidor.

- Si el servidor no tiene capacidad, lo dice y la autoridad decide dónde va el

  proyecto.

- Aloja sin una segunda aprobación los proyectos de las conexiones que ya

  aceptó: el operador decide quién entra, no cada proyecto.



## Entrega diferida en el custodio



La autoridad **ya tomó la decisión** al firmar una invitación o un grant. El

custodio puede **parkar y entregar** esa decisión firmada sin convertirse en

aprobador: guarda y sirve el payload cuando el destinatario despierta, sin

decidir admisión, capacidad ni contenido (INV-01/02/10 siguen intactos).



Entran en esta entrega diferida cinco acciones, todas en la misma cola

`parking` y con el mismo renderizador del panel «Pendientes»:



1. **Invitación de proyecto alojado** a un contacto dormido (`project_invite`).

2. **Solicitud de contacto por DID** (`contact_request`).

3. **Aviso de `revoke` / borrado de copia alojada** ya ejecutado por el custodio.

4. **Alerta de expiración** al despertar, en el panel de alertas existente.

5. **Notificación de miembro añadido** (`member_added`): el custodio la genera
   cuando un colaborador se registra por primera vez en un proyecto y la dirige
   al propietario.



`parked` es almacenamiento en tránsito en la cola, no una entrega confirmada.

`applied` sigue exigiendo la **aceptación del destinatario** con el token ya

firmado por la autoridad: el custodio no emite credencial nueva ni aprueba nada

en nombre de la autoridad. No hay segundo flujo de invitación ni botón de

aprobación en el custodio.



La invitación parqueada es el propio token firmado por la autoridad con

Ed25519: el token está ligado al DID del destinatario (`aud`), así que solo

quien es el destinatario puede canjearlo; si otro lo intenta, el canje falla.

Quien lo posee puede verificarlo por sí mismo y lee en él el DID del

destinatario, el proyecto, el alcance y la dirección del custodio. El custodio

solo lo parka y lo sirve; no emite credencial nueva ni aprueba nada en nombre

de la autoridad. Desde la decisión del owner de 2026-12-02 (B+C), **ese token

es el grant completo del proyecto invitado**: permite listar, descargar **y

enviar cambios**, siempre dentro del único proyecto nombrado en el token. Un

cambio enviado con token sigue `parked` hasta que la autoridad decide

(INV-01/04): escribir no es aprobar. Si el invitado canjeó el token mientras

la autoridad estaba apagada, su primer envío con token lo registra como persona

y miembro del proyecto con el alcance firmado, usando las mismas primitivas de

siempre; no hace falta una segunda invitación. Se retira el atajo

`HasActiveRemoteProject` que dejaba pasar a quien sólo tenía una fila de ruta:

una fila `remote_projects` nunca fue un grant. No hay credencial paralela ni

delegación Ed25519 segunda. La credencial paralela exigió tres parches

(vinculación del DID del dueño, alineación del TTL y corroboración) y aun así

falló en producción porque los fixtures sembraban valores que el camino de

producción nunca escribía.



## El custodio como espejo y órdenes en diferido

El servidor no aprueba contenido (INV-01/02), pero sí sirve un **espejo del estado que la autoridad ya aprobó**. Un cambio enviado por un colaborador entra en el parking y no altera ese espejo hasta que la autoridad decide. Si la autoridad aprueba un borrado, el archivo se mueve a la papelera del proyecto (`.espejosync/trash`), que el manifiesto excluye y de la que puede restaurarse con los endpoints ya existentes. No se añade retención ni versiones nuevas en el custodio: la papelera existente es la recuperación.

Las decisiones que la autoridad firma mientras está desconectada —invitaciones, grants, revocaciones y órdenes ya tomadas— se entregan en diferido por la misma cola `parking`. El custodio guarda la orden firmada y la sirve cuando el destinatario despierta; no la interpreta, no la completa y no emite credencial nueva. Así la autoridad puede actuar en cualquier momento sin que el servidor se convierta en árbitro.

## El espacio de trabajo



Cada colaborador tiene, en su nodo:



- La copia local del proyecto.

- Sus versiones: cada push crea una.

- Sus cambios rechazados, con su motivo.

- Sus copias de conflicto.



La vista "Copias" es la vista de ese espacio, no un sistema aparte. El

colaborador puede restaurar, descargar o reenviar cualquier versión. Un rechazo

del proyecto no borra su trabajo; solo indica que no entró.



## La beta



Entra: custodio (nodo del dueño o servidor), parking durable, autoridad y

grants, espacio de trabajo, conexión por QR/enlace, Tailcat primero, eventos

honestos.



No entra: pass-through, cuotas, modos, múltiples custodios, túneles extra,

plugins, el sentenciador como modelo de permisos (la matriz de decisión como
autoridad de acciones; no el panel de Cambios vigente, que sí existe en la
beta), settings por feature. Ver `docs/internal/DELETE.md`.



Criterio de éxito: tres nodos, autoridad desconectada, un cambio enviado y

parkado, la autoridad vuelve y aprueba, el colaborador conserva su copia. Sin

ningún admin de servidor en el medio.



## Precedencia



1. `PRODUCT.md` (este documento).

2. `INVARIANTS.md`.

3. `docs/internal/DELETE.md`.

4. El resto de documentación es histórica o explicativa. Si contradice a los

   tres anteriores, no manda.

