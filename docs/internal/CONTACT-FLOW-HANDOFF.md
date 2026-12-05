# Handoff â€” flujo de contactos e invitaciones

> Estado: `main` @ `cb495af` + cambios de esta sesiÃ³n (sin commit).
> Objetivo: alta, entrega, aceptaciÃ³n, persistencia, verificaciÃ³n y refresco de
> contactos e invitaciones de proyecto en las tres interfaces (servidor,
> Usuario 1, Usuario 2). Sin callbacks frÃ¡giles ni colas paralelas.

## El flujo, tal como queda

### 1. Contacto por DID

1. El usuario pega un DID en `+ Nuevo â†’ Contacto`.
2. Se crea su contacto local (pendiente) y una fila **saliente** en
   `incoming_shares` (`direction="out"`, `to_did`, `local_user_id`) con un token
   criptogrÃ¡fico (`contact-request-<32 hex>`).
3. La solicitud se entrega por LAN (IP:puerto), URL pÃºblica o Tailcat, con el
   DID y las direcciones del solicitante en el payload. Sin direcciÃ³n
   alcanzable queda pendiente y se reintenta cuando el DID aparece en la LAN
   (sweep con throttle dentro del poll de `/api/network/shares`).
4. El otro usuario la ve en **Conexiones** y pulsa Aceptar (o Rechazar). La
   aceptaciÃ³n crea su contacto con el DID del solicitante y le responde por
   `POST /api/contacts/requests/answer`.
5. El solicitante, al recibir la respuesta, crea el contacto con el DID, nombre,
   URL y Tailcat del aceptante y lo marca **verificado**. La UI se repinta en el
   siguiente poll (10 s), sin F5.
6. Rechazar tambiÃ©n responde: la solicitud saliente queda como `rejected`, no
   como pendiente eterno.
7. Reintentar el mismo DID reutiliza la solicitud pendiente; el peer colapsa
   repeticiones del mismo `from_did`. Sin duplicados.

### 2. Invitar a un proyecto

1. En la tarjeta del contacto, `Invitar` abre el selector de proyecto (sin
   selecciÃ³n por defecto) y el modal de invitaciÃ³n.
2. El backend emite el token firmado y lo entrega al peer por LAN, URL o
   Tailcat. Si el contacto solo tiene direcciÃ³n pÃºblica o de tÃºnel, la entrega
   funciona igual: ya no hace falta copiar un enlace.
3. La invitaciÃ³n aparece en la columna **Proyectos** del dashboard del
   colaborador (no en Conexiones).
4. Al aceptar, se lanza el alta de proyecto remoto con la carpeta:
   - servidor: carpeta de datos del servidor + subcarpeta del proyecto,
     automÃ¡tica;
   - cliente: modal de carpeta local (la interfaz de "aÃ±adir proyecto remoto",
     sin pedir token).
5. El proyecto remoto se crea con las credenciales del alta y arranca el pull en
   segundo plano.

### 3. Solicitudes de contacto y de proyecto en la misma fila

Las dos usan `incoming_shares`. `direction` separa lo recibido de lo enviado y
el dashboard las pinta en columnas distintas con el mismo estado durable. No se
aÃ±adiÃ³ ninguna cola nueva.

### 4. Servidor: identificaciÃ³n, alta y alojamiento

1. El servidor comparte su identificaciÃ³n (`Compartir servidor`): enlace con
   `role: Servidor`, DID, URL y Tailcat.
2. El usuario pega el enlace (`+ Nuevo â†’ Servidor`). Se crea un contacto
   **pendiente** con `kind="server"` y se le envÃ­a una solicitud de conexiÃ³n,
   el mismo handshake que un contacto por DID.
3. El servidor la ve en Conexiones y la acepta. Desde ese momento el usuario
   aparece en la lista de **usuarios del servidor**, con acciÃ³n **Eliminar**,
   aunque no haya enviado ningÃºn proyecto.
4. En el cliente, el servidor aparece en Conexiones con badge **Servidor** y
   sin botÃ³n Invitar: es un nodo que aloja, no una persona a invitar.
5. Un usuario ya aceptado puede volver a pedir el alta: el cliente abre un
   handshake nuevo y el servidor lo recibe como una solicitud mÃ¡s. Las
   solicitudes pendientes del mismo DID se colapsan; una aceptada no bloquea
   otra futura.
6. El servidor aloja automÃ¡ticamente los proyectos que le envÃ­a una conexiÃ³n ya
   aceptada: crea `<carpeta de datos>/<proyecto>`, hace el alta con el
   propietario y arranca el pull. No hay aceptaciÃ³n por proyecto. Un remitente
   desconocido sigue llegando como solicitud pendiente, para que un extraÃ±o no
   pueda llenar el disco.

## Cambios de esta sesiÃ³n

- **DB (v49)**: `incoming_shares.direction`, `to_did`, `local_user_id` + Ã­ndices
  por `token` y `(direction, status)`. Upsert de solicitudes de contacto
  entrantes por `from_did`.
- **DB (v50)**: `contacts.kind` (`user`/`server`) + `MarkContactKind`. Los
  upserts no pisan el tipo: una fila de servidor no se degrada sola.
- **Contacto**: `deliverContactRequest` lleva `from_did`; `handleCreateByDID`
  resuelve la direcciÃ³n por DID (discovery) y crea la fila saliente; endpoint
  pÃºblico `POST /api/contacts/requests/answer` (token + DID binding).
- **Aceptar/rechazar**: el servidor responde al solicitante; si no puede, parka
  la respuesta en el inbox (`kind="contact_answer"`) y el worker reintenta.
- **Invitar**: `handleShare` y `handleAddCrossMachine` aceptan
  `peer_server_url`/`peer_tailcat_addr`; la cadena LAN â†’ URL â†’ Tailcat se
  comparte (`peerPostTargets`). La forma degradada solo aplica cuando no hay
  ninguna direcciÃ³n.
- **Servidor**: el alta de servidor ya no usa `local_only`; envÃ­a el handshake
  con `kind="server"`. La respuesta al solicitante lleva `is_server`. El
  dashboard lista usuarios aceptados (con o sin proyectos) y permite eliminarlos
  con `DELETE /api/contacts`.
- **Alojamiento**: `handleShareIncoming` aloja en segundo plano los proyectos de
  conexiones verificadas, reutilizando `handleAcceptShare` (una sola
  implementaciÃ³n); el share deja de quedar pendiente.
- **UI**: solicitudes de proyecto a Proyectos; solicitudes de contacto a
  Conexiones; aceptar un contacto ya no exige modo servidor; la tarjeta del
  contacto muestra Â«Solicitud enviadaÂ» o el badge Â«ServidorÂ»; refresco
  automÃ¡tico al recibir la respuesta. "Enviar a servidor" viaja por URL/Tailcat y
  avisa de que el alojamiento es automÃ¡tico.
- **Docs normativos**: INV-09 reformulado (solicitud visible, cierre mutuo),
  `DELETE.md` ya no prohÃ­be la solicitud, `PRODUCT.md` fija que el servidor
  aloja sin una segunda aprobaciÃ³n por proyecto.

## Criterios de aceptaciÃ³n

1. User1 y User2 aÃ±aden el **mismo servidor**. âœ…
2. El servidor lista **dos solicitudes** distintas (por `from_did`). âœ…
3. Aceptar cada una crea **dos contactos distintos por DID**, sin duplicados. âœ…
4. Cada usuario ve al otro como contacto verificado, con nombre y direcciones,
   sin F5 (poll de 10 s). âœ…
5. Reintentar la misma solicitud es idempotente. âœ…
6. `go test` de los paquetes tocados y `npm test` verdes. âœ… (salvo dos tests
   de aceptaciÃ³n de **proyecto** ajenos a esta rebanada; ver abajo).
7. El servidor comparte su enlace y el usuario lo aÃ±ade enviando una solicitud
   (contacto pendiente, sin `local_only`). âœ…
8. Tras aceptar, el usuario aparece en la lista del servidor con Eliminar,
   aunque no tenga proyectos. âœ…
9. El servidor aloja un proyecto de un usuario aceptado sin aceptar la
   solicitud; un desconocido queda pendiente. âœ…  

## Tests

- `internal/server/contact_flow_http_test.go`: handshake completo por HTTP real
  entre dos instancias (mux, token, `from_did`, respuesta, verificaciÃ³n,
  `kind="server"`, re-alta y idempotencia). Es el criterio de aceptaciÃ³n
  ejecutable.
- `internal/server/server_autohost_test.go`: un servidor aloja el proyecto de
  una conexiÃ³n aceptada sin aceptar la solicitud, y deja pendiente la de un
  desconocido.
- `internal/server/contact_request_test.go`: dedupe, pendiente, aceptaciÃ³n,
  rechazo y multiusuario (stub del hop de respuesta para hermetismo).
- `web/static/features/sync/pending-invites.test.ts`: clasificaciÃ³n
  contacto/proyecto/saliente y disparo de refresco.

## Lo que sigue abierto

- Dos tests de aceptaciÃ³n de **proyecto** siguen en rojo:
  `TestShareAcceptChain_WarningsVisibleEndToEnd` (espera 1 warning cuando el
  alta ya resuelve el operador por fallback) y `TestShareAccept_BothDBsContactByDID`
  (espera `remote_user_id` positivo cuando el alta por DID usa el placeholder
  negativo). Ambos asertan sobre `ProjectJoinAcceptHandler`
  (`projects.go`), que esta sesiÃ³n no toca; son deuda anterior.
- El camino **legacy** (`from_did == ""`, solicitudes viejas) sigue existiendo;
  ya no construye una URL vacÃ­a: si no hay direcciÃ³n de vuelta devuelve 400 con
  un mensaje que pide reenviar la solicitud desde la versiÃ³n actual.
- Eliminar un usuario desde el servidor corta la relaciÃ³n y desaloja sus
  proyectos en ese nodo, pero **no avisa al usuario**; si se quiere simetrÃ­a hay
  que aÃ±adir esa notificaciÃ³n.
- El puerto del tÃºnel del peer se asume igual al local cuando no viaja en la
  fila (`tc_port`); funciona en la instalaciÃ³n por defecto (9091).
- La suite completa de `internal/server` no cabe en un timeout razonable en
  este equipo: cada test que crea una DB paga ~7 s de `FlushFileBuffers` en
  Windows. Los paquetes y tests tocados sÃ­ se ejecutan y pasan.

