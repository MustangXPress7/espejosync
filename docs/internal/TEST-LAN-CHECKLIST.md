# Checklist — Testeo en LAN (2 PCs)

Fecha: _________  Propietario (PC A): _____________  Colaborador (PC B): _____________

> **Cómo usar**: copia `espejosync.exe` (11 MB) al PC propietario. El colaborador **no necesita el exe**, solo un navegador. La comunicación es **HTTP plano** en la LAN (sin TLS, sin certificados).

---

## Fase 0 — Preparativos

- [ ] Ambos PCs conectados a la misma red (misma WiFi o cable al mismo router)
- [ ] `espejosync.exe` copiado al PC propietario (USB, descarga, etc.)
- [ ] Para evitar conflictos con puertos ya usados, elegir un puerto libre (default `8080`): __________

---

## Fase 1 — Arrancar propietario (PC A)

1. En el PC propietario, haz **doble clic** sobre `espejosync.exe`, o en una consola:
   ```
   .\espejosync.exe --port 8080
   ```
   (No hace falta `--host 0.0.0.0` porque ya es el default.)

2. Resultado esperado:
   - [ ] La consola muestra el banner `EspejoSync v2.0.0` y `EspejoSync starting on 0.0.0.0:8080`
   - [ ] Se abre el navegador solo en `http://localhost:8080/`
   - [ ] La página carga con estilos (fondo oscuro, logo "◉ EspejoSync")
   - [ ] Si NO hay estilos (se ve fundido blanco/negro, sin sidebar) → **FALLO CSS/JS**. Adjunta captura.

**Notas fase 1**:
```
¿Cargó estilos? ____
¿Banner en consola? ____
Errores: _____________
```

---

## Fase 2 — Setup inicial (PC A)

La primera vez, la UI pide:
- [ ] Contraseña maestra (mín. 4 chars)
- [ ] Tu nombre (ej. "Juanraca")
- [ ] Modo de red: **LAN** (ya viene seleccionado por defecto). Internet es opcional (requiere cloudflared).

Resultado esperado tras pulsar "Configurar y entrar":
- [ ] Aparece el dashboard con el sidebar (Dashboard / Mis Proyectos / Invitaciones / Usuarios / Red / Actividad)
- [ ] Tu nombre sale arriba a la izquierda en el avatar

**Notas fase 2**:
```
¿Setup se completó? ____
¿Dashboard cargó con sidebar? ____
Errores: _____________
```

---

## Fase 3 — Firewall y URL para compartir (PC A)

1. Ve a la pestaña **Red**.
   - [ ] Verás: Modo = **LAN** (por defecto), IP LAN = `192.168.x.x`, **URL para compartir** = `http://192.168.x.x:8080`
2. **Firewall**:
   - Si Windows preguntó al arrancar y marcaste "Red privada" → Permitir, no hace falta hacer nada más.
   - Si no preguntó o ya habías rechazado:
     - [ ] Pulsa el botón **Agregar Regla Firewall**
     - [ ] Si aparece un alert con "Ejecuta espejosync.exe como administrador" → el exe no es admin. Ciérralo, botón derecho > **Ejecutar como administrador**, vuelve a entrar y pulsa el botón otra vez.
     - [ ] Cuando funcione: alert "Regla de firewall agregada en el puerto 8080"
3. [ ] Copia la **URL para compartir** (botón derecho > Copiar, o a mano). Es lo que le darás al PC colaborador.

**Notas fase 3**:
```
URL para compartir: ______________________
¿Firewall Windows preguntó al arrancar? ____
¿Botón Agregar Regla funcionó (con admin)? ____
Errores: _____________
```

---

## Fase 4 — Colaborador conecta al propietario (PC B)

1. En el navegador del **PC colaborador**, abre la **URL para compartir** que te pasó el propietario (ej. `http://192.168.1.138:8080/`).

   Resultados posibles:
   - [ ] **Carga la página con estilos** (logo, fondo oscuro) → OK, sigue a la siguiente fase.
   - [ ] `ERR_CONNECTION_TIMED_OUT` → firewall bloquea el puerto. Vuelve a la Fase 3.
   - [ ] `ERR_CONNECTION_REFUSED` → el exe no está corriendo, o el puerto es otro. Verifica la URL.
   - [ ] Carga pero **sin estilos** → la URL es HTTPS no HTTP (debe ser http:// sin 's').

**Notas fase 4**:
```
¿Carga la URL remota? ___
¿Carga con estilos? ___
Errores: _____________
```

---

## Fase 5 — Acceso del colaborador (PC B / PC A)

El colaborador está viendo **la misma instancia del propietario**. Hay dos caminos:

### Opción A (simple, mismo operador)
- El colaborador no entra en setup; en la URL simplemente pulsa "Configurar y entrar" → incorrecto, eso reconfiguraría el operador.
- En su lugar, el colaborador **le pide la contraseña maestra al propietario** y entra como operador. Solo para test muy rápido.

### Opción B (recomendada: usuario separado)
1. **PC A (propietario)** → pestaña **Usuarios** → **Crear Usuario**:
   - Usuario: `pepelu`
   - Contraseña: `pepelu`
   - Cuota: 100 GB
2. **PC B (colaborador)** → recarga la página (la URL del propietario).
   - Si te aparece la pantalla de setup o de "Introduce la contraseña maestra": ahí no hay login de usuario normal; usa el botón de "Bloquear" del sidebar superior (o cierra sesión) para que aparezca el login. Si no aparece login de usuario, usa el botón de lock del propietario primero desde el PC A, y luego entra desde el PC B con `pepelu`/`pepelu`.
3. **PC B** → entra como `pepelu`/`pepelu` si hay login; si no, basta con que el propietario le deje usar el operador del PC A pero en el navegador del B.

**Notas fase 5**:
```
Opción usada: A / B
¿Usuario pepelu creado? ____
¿Colaborador puede navegar el dashboard? ____
Errores: _____________
```

---

## Fase 6 — Crear proyecto e invitar (PC A)

1. Propietario → **Mis Proyectos** → **+ Crear Proyecto**
   - [ ] Nombre: "Test LAN" → Crear
   - [ ] Aparece la tarjeta del proyecto
2. Click en la tarjeta del proyecto
3. Pulsa **+ Invitar Miembro**
   - [ ] Carpeta: `/` (default)
   - [ ] Acceso: Lectura/Escritura
   - [ ] Pulsa **Crear token** → aparece un modal con un token largo (`ey...`)
4. Pulsa **Copiar token** y envíalo al colaborador por chat/email.

**Notas fase 6**:
```
¿Crear proyecto OK? ____
¿Generar token OK? ____
Token (primeros 20 chars): _____________
Errores: _____________
```

---

## Fase 7 — Colaborador se une (PC B)

1. PC B → **Mis Proyectos → Unirse a Proyecto** (en el navegador que ve la instancia del propietario)
2. Pega el token que recibió → **Unirse**
   - [ ] Alert: "Te has unido al proyecto: Test LAN"
   - [ ] Aparece en la lista de **Proyectos Remotos**

> Alternativa: el propietario puede pasarle el link completo `http://<IP>:8080/join?join_token=<TOKEN>`; el colaborador abre el link y la página le dice que copie el token y lo pegue en "Unirse a Proyecto".

**Notas fase 7**:
```
¿Token se acepta? ___
¿Proyecto aparece en Proyectos Remotos? ___
Errores: _____________
```

---

## Fase 8 — Subir archivos (PC B)

1. Colaborador entra al proyecto (click en la tarjeta)
2. Arrastra un archivo pequeño a la zona de drop, o **Seleccionar** y elige uno
   - [ ] Tras subir, la lista del colaborador aparece vacía (porque va a `.pending/`)
   - [ ] El propietario ve en PC A un badge "Pendientes (1)"

**Notas fase 8**:
```
¿Upload OK? ___
¿Badge pendientes aparece en PC A? ___
Errores: _____________
```

---

## Fase 9 — Aprobar / rechazar (PC A)

1. Propietario → entra al proyecto → **Pendientes (1)**
2. Pulsa **Aceptar** o **Rechazar** sobre el cambio
   - [ ] Si aceptas: el archivo aparece en el explorador de archivos del proyecto
   - [ ] Si rechazas: el archivo se elimina

**Notas fase 9**:
```
¿Aceptar/Rechazar funcionó? ___
¿Archivo aparece/elimina según caso? ___
Errores: _____________
```

---

## Fase 10 — Persistencia (PC A + PC B)

1. PC A → dentro del proyecto, botón **Marcar Persistente** (marca la carpeta actual `/`)
   - [ ] Aparece en el modal "Archivos persistentes"
2. PC B → intenta borrar un archivo/carpeta de la sección persistente
   - [ ] **Esperado: error 403 "no se puede borrar recurso persistente"**
3. PC A → quita la persistencia → PC B ya puede borrar
   - [ ] Confirmar que ahora sí deja borrar

**Notas fase 10**:
```
¿Marcar persistente OK? ___
¿Colaborador bloqueado (403)? ___
¿Desmarcar libera el borrado? ___
Errores: _____________
```

---

## Fase 11 — Actividad (ambos PCs)

1. PC A → **Actividad** → log de acciones del operador/propietario
2. PC B → **Actividad** → log filtrado por los suyos
   - [ ] Cada uno ve solo lo que le toca
   - [ ] Timestamp correcto

**Notas fase 11**:
```
¿Log carga en propietario? ___
¿Log carga en colaborador? ___
¿Filtrado por usuario correcto? ___
Errores: _____________
```

---

## Fase 12 — Lock / reentrada (PC A)

1. PC A → botón **Bloquear** del sidebar (avatar del operador)
   - [ ] Vuelve a la pantalla de "Acceso al sistema"
2. Introduce la contraseña maestra
   - [ ] Vuelve al dashboard sin perder datos
3. Para el servidor (cierra la ventana o Ctrl+C en la consola del propietario)
4. Vuelve a arrancar
   - [ ] Setup ya NO aparece (configurado)
   - [ ] ¿Token de invitación anterior sigue válido? (debería, está en BD)

**Notas fase 12**:
```
¿Lock funciona? ___
¿Reentrada OK? ___
¿Estado persistido entre restart? ___
Errores: _____________
```

---

## Resumen final

| Fase | Resultado |
|------|-----------|
| 0 Preparativos | OK / FALLO |
| 1 Arrancar server | OK / FALLO |
| 2 Setup inicial | OK / FALLO |
| 3 Firewall + URL | OK / FALLO |
| 4 Colaborador conecta | OK / FALLO |
| 5 Acceso del colaborador | OK / FALLO |
| 6 Crear proyecto + invitar | OK / FALLO |
| 7 Colaborador se une | OK / FALLO |
| 8 Subir archivos | OK / FALLO |
| 9 Aprobar / rechazar | OK / FALLO |
| 10 Persistencia | OK / FALLO |
| 11 Actividad | OK / FALLO |
| 12 Lock / reentrada | OK / FALLO |

**Fallos más relevantes** (con capturas si procede):
```
1. ______________
2. ______________
3. ______________
```

**Decisiones tras este testeo**:
- [ ] Subir a GitHub (rama option-c-rclone o nueva main)
- [ ] Hacer otro round de fixes antes de subir
- [ ] Añadir tests automatizados
