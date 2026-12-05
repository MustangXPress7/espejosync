# Checklist — Testeo entre máquinas por Internet con Cloudflare Tunnel

Fecha: _________  Host (PC A, propietario): _____________  Máquina remota (PC B): _____________
Modo de túnel usado: Quick ( `trycloudflare.com` ) / Named ( `__________` )

> **Cómo usar**: copia `espejosync.exe` al PC del host y pulsa "Exponer servidor" en la pestaña
> **Red**. La máquina remota **no necesita el exe ni nada instalado**: solo un navegador con la
> URL del túnel. El tramo externo es HTTPS (TLS de Cloudflare); dentro de la LAN local sigue
> siendo HTTP.
>
> Este checklist complementa al de LAN (`TEST-LAN-CHECKLIST.md`); aquí nos centramos en lo que
> cambia al salir por Internet: **latencias, grandes archivos sobre el túnel y asincronía**.

---

## Fase 0 — Preparativos

- [ ] `espejosync.exe` listo en el PC host (puerto libre, default `8080`)
- [ ] Decidido el modo de túnel:
  - Quick: sin cuenta, URL aleatoria (suficiente para una prueba corta)
  - Named: requiere cuenta Cloudflare + dominio; URL estable (`ver README, sección Internet`)
- [ ] PC B en internet (cualquier red: otra WiFi, 4G del móvil, otra ciudad)
- [ ] Anota la hora de inicio: __________ (para medir latencias en Fase 2)

**Notas fase 0**:
```
¿Modo de túnel elegido? ___
¿PC B fuera de la red local? ___
Errores: _____________
```

---

## Fase 1 — Arrancar el servidor y el túnel (PC A)

1. Arranca el exe (doble clic o `.\espejosync.exe`).
   - [ ] Consola muestra banner `EspejoSync v2.0.0`
   - [ ] Se abre `http://localhost:8080/`
2. Ve a **Red** → pulsa **Exponer servidor**.
   - [ ] El estado pasa a "Iniciando tunnel..." y luego muestra una URL:
     - Quick: `https://xxx.trycloudflare.com`
     - Named: `https://tunombre.dominio.com` (directa, sin espera)
   - [ ] Con túnel **activo**, el botón se convierte en "Detener tunnel"
3. Anota la URL del túnel aquí: `https://____________________`

**Notas fase 1**:
```
¿Túnel arranca sin error? ___
¿URL aparece en la pestaña Red? ____ (¿y en la consola, si quick?)
Tiempo hasta URL lista: __ seg
Errores: _____________
```

---

## Fase 2 — Conexión desde la máquina remota (PC B)

1. En el navegador de PC B, abre la URL del túnel.
   - [ ] Carga con HTTPS (candado válido, sin "no seguro")
   - [ ] Carga con estilos (fondo oscuro, sidebar)
   - [ ] Primer paint completo en __ seg (apunta la sensación)
   - [ ] Si `ERR_TUNNEL_TIMEOUT` o página en blanco → vuelve a Fase 1 y comprueba que el túnel siga activo
2. Recarga la página 2–3 veces.
   - [ ] Sin erros ni pantallas a medio cargar
3. Navega: Dashboard → Mis Proyectos → pestaña Red.
   - [ ] La navegación se siente fluida (late 0.5-1 s = normal; +2 s constante = anótalo)

**Notas fase 2**:
```
¿HTTPS correcto? ___
¿Tiempo de carga percibido? ____
¿Algún asset roto (iconos/texto sin estilo)? ____
Errores: _____________
```

---

## Fase 3 — Usuario colaborador (PC A + PC B)

1. **PC A** → pestaña **Usuarios** → **Crear Usuario** (ej. `pepelu` / `pepelu`).
2. **PC B** (con la URL del túnel ya abierta y logueada) → recarga si hace falta.
   - [ ] PC B puede entrar como el usuario creado
   - [ ] PC B ve solo lo que le corresponde (no pide la contraseña maestra del host)

> Si la sesión del host está abierta en PC B, usa el botón **Bloquear** para volver al login
> y entrar como el usuario colaborador.

**Notas fase 3**:
```
¿Crear usuario OK? ___
¿Login por Internet funciona? ___
¿Confusión con pantallas de setup/login? ____ (apunta el texto/momento)
Errores: _____________
```

---

## Fase 4 — Proyecto + invitación + unión (por Internet)

1. **PC A** → crear proyecto "Test Internet" → **+ Invitar Miembro** → token.
   - [ ] Token generado y copiado
2. **PC B** → Mis Proyectos → **Unirse a Proyecto** → pegar token.
   - [ ] "Te has unido" y aparece en Proyectos Remotos
3. **Prueba asíncrona (opcional, el caso de uso del túnel):** en vez de los dos a la vez,
   sube desde PC B y deja la aprobación para más tarde (24 h de margen por defecto).
   - [ ] ¿La UI deja claro que el cambio queda "pendiente"? (si no, anótalo como mejora de UX)

**Notas fase 4**:
```
¿Token válido por Internet? ___
¿Join OK? ___
¿Algún paso del flujo confuso para el colaborador? ____
Errores: _____________
```

---

## Fase 5 — Push pequeño + aprobación (mide el túnel)

1. **PC B** sube un archivo pequeño (ej. 1-2 MB) al proyecto.
   - [ ] Barra de progreso aparece (toast) y llega al 100 %
   - [ ] Tras terminar, PC A ve badge "Pendientes (1)"
2. **PC A** aprueba el cambo.
   - [ ] Archivo aparece en el árbol del proyecto
3. **PC B** hace **pull** / abre el proyecto → lo ve.

**Métricas (apunta los números):**
```
Subida de __ MB: __ seg (≈ __ MB/s)
Tiempo desde "subido" a "visible en A": __ seg
¿Progreso visible y fluido? ___
```

**Notas fase 5**:
```
¿Push por túnel OK? ___
¿Progreso usable o saltos raros? ____
¿Aprobación OK? ___
Errores: _____________
```

---

## Fase 5b — Prueba de cuota por proyecto

> Opcional pero recomendada: valida que el servidor rechaza envíos que superan la cuota
> asignada al proyecto. Usa un límite pequeño (KB) para no tener que transferir archivos
> grandes durante la prueba.

1. **PC A** → entra al proyecto → **Mas → Cuota y Modo** → pon una cuota pequeña (ej. **0.05 GB ≈ 50 MB**) y modo **Alojado** → Guardar.
2. Verifica en la zona de cuota del proyecto: **Uso: 0 B / 50 MB (0%)**.
3. **PC B** sube un archivo grande que sobrepase la cuota (ej. 60 MB).
   - [ ] **Esperado: error de cuota** (el servidor devuelve 403 con "cuota del proyecto superada…")
4. **PC A** → **Cuota y Modo** → sube la cuota (ej. **1 GB**) o pon 0 (sin límite) → Guardar.
5. **PC B** vuelve a subir el mismo archivo.
   - [ ] Esta vez la subida es aceptada
6. Aprobar el cambio en PC A → confirmar que aparece en el árbol.

**Notas fase 5b**:
```
¿La UI permite asignar/modificar cuota y modo fácil? ___
¿El error de cuota aparece en el colaborador? ____
¿Tras subir la cuota el push se acepta? ___
¿La información de uso en la UI se actualiza sin recargar? ____
Errores: _____________
```

---

## Fase 6 — Archivo grande (>64 MB) por el túnel

> Los archivos >64 MB viajan por el protocolo chunked reanudable (o WebRTC si ambos están en
> la misma LAN con modo `auto`); por Internet irán por el túnel.

1. **PC B** sube un archivo de al menos 50-100 MB.
   - [ ] Se ve la barra de progreso con % y bytes
   - [ ] La consola del host no muestra errores de memoria ni cortes
2. **Interrupción (opcional, prueba la reanudación):** corta la subida a mitad (apaga WiFi
   de PC B un momento) y reanuda.
   - [ ] Continúa desde donde iba (no desde cero) — esta es la mejora clave a validar
3. **PC A** aprueba y **PC B** baja el archivo.
   - [ ] Descarga con progreso y validación de hash

**Métricas (clave para decidir si el túnel sirve para vídeo):**
```
Subida de __ MB: __ seg (≈ __ MB/s)
Bajada de __ MB: __ seg (≈ __ MB/s)
¿Resume tras corte? SÍ / NO (si NO: BUG crítico, prioridad 1)
¿Límite de 512 MB saltado correctamente (usa el camino chunked)? SÍ / NO
```

---

## Fase 7 — Persistencia, actividad y seguridad (rápido)

1. Marca una carpeta **persistente**: PC B intenta borrar → esperado **403**.
   - [ ] Colaborador bloqueado, host puede borrar
2. **Actividad**: cada uno ve su log filtrado.
   - [ ] Timestamps coherentes (ojo al desfase horario: ¿se ven en hora local de cada quien?)
3. **Seguridad observada en PC B:**
   - [ ] Candado HTTPS correcto
   - [ ] Ningún aviso raro del navegador
   - [ ] URL del túnel: ¿se puede compartir sin exponer nada más?

**Notas fase 7**:
```
¿Persistencia OK? ___
¿Timestamps correctos en cada zona horaria? ____ (si NO: mejora)
¿Algún warning de seguridad en PC B? ____
Errores: _____________
```

---

## Fase 8 — Registro de mejoras (el "apuntar" que buscabas)

Tras cada prueba, vierte en este registro TODO lo que observes. La plantilla por hallazgo:

```
#──── Hallazgo ─────────────────────────────────────────────
Ámbito:  [BUG] [UX] [Rendimiento] [Seguridad] [Producto/Negocio]
Severidad: 1 (bloquea) · 2 (importante) · 3 (cómodo)
Qué querías hacer: _______________________________________
Qué pasó (con pasos exactos + captura si acaso): _________
Consola del host (pega líneas si hubo error): ___________
Idea de mejora propuesta: _______________________________
#──────────────────────────────────────────────────────────
```

Guías por ámbito de lo que conviene ir anotando:

- **BUGs**: reproducibles, capturas, consola del servidor (arranca con `LOG_LEVEL=debug` para
  ver las operaciones sinc). Si el bug es de túnel, distingue "pasa también en LAN" vs "solo por internet".
- **UX**: dudas del colaborador, pasos que no encuentran, textos confusos, cosas que les gustaría que estuviera a un click. Ej. qué tan claro es que un cambio va a "Pendientes".
- **Rendimiento**: latencia percibida, MB/s por el túnel, cortes de red. Esto decide si el túnel aguanta vídeo o solo documentos.
- **Seguridad**: avisos del navegador, si la URL expone algo, sensación de "¿a quién le doy esta URL?".
- **Producto/Negocio**: señales de tu viabilidad nº3 (cuotas, pasarela, alojar datos): ¿qué límites echarías de menos si esto fuera un servicio de hosting?

**Resumen del testeo**:

| Fase | Resultado |
|------|-----------|
| 1 Túnel | OK / FALLO |
| 2 Conexión remota | OK / FALLO |
| 3 Usuario colaborador | OK / FALLO |
| 4 Invitación/unión | OK / FALLO |
| 5 Push + aprobación | OK / FALLO |
| 5b Cuota por proyecto | OK / FALLO |
| 6 Grande + reanudación | OK / FALLO |
| 7 Seguridad/persistencia | OK / FALLO |

**Veredicto del túnel para vídeo (pregunta clave del dominio)**:
```
MB/s de subida: ______   MB/s de bajada: ______
¿Sirve para intercamBIO de workflow (previews, proxies)?
¿Necesitaría WebRTC/P2P o descarga directa para masters?
```

**Decisiones tras este testeo** (marca las que procedan):
- [ ] Crear/actualizar issues en el repo
- [ ] Corregir bugs antes del siguiente round (¿cuáles?)
- [ ] Más pruebas de rendimiento con archivos mayores
- [ ] Documentar manual para usuarios no técnicos con este checklist