# Guia de Testeo — Dos Instancias (Dos Ordenadores)

## Preparacion

### Requisitos
- 2 ordenadores en la misma red LAN (WiFi o cable)
- Copiar el ejecutable espejosync.exe a ambos PCs
- Navegador web en ambos (Chrome, Firefox, Edge)

### Archivos necesarios en CADA ordenador
`
espejosync.exe
`

Eso es todo. No hay scripts .bat. Cada usuario ejecuta el .exe directamente.

---

## Paso 1: Arrancar el PROPIETARIO (PC A)

1. Abre una terminal y ejecuta:
   `
   espejosync.exe
   `
2. Se abre el navegador en http://localhost:8080/
3. **Primera vez**: aparece el formulario de configuracion
   - Escribe una **contrasena maestra** (min. 4 caracteres)
   - Escribe **tu nombre** (ej: "Joan")
   - Selecciona modo de red: **LAN**
   - Pulsa "Configurar y entrar"
4. El firewall de Windows puede pedir permiso — permitir

### Verificar que LAN esta habilitado
- Ve a la pestana **Red**
- Deberia decir: Modo = LAN, IP LAN = 192.168.x.x, TLS = Si
- Si no aparece la IP, pulsa "Habilitar LAN"

> **NOTA**: Si quieres usar un puerto diferente al 8080, ejecuta:
> `
> espejosync.exe --port 9091
> `

---

## Paso 2: Arrancar el COLABORADOR (PC B)

1. Abre una terminal y ejecuta:
   `
   espejosync.exe
   `
2. Se abre el navegador en http://localhost:8080/
3. **Primera vez**: configura tu propia contrasena maestra y nombre
   - Usa un nombre diferente al del propietario (ej: "Carlos")
   - Selecciona modo: **Local** (o LAN si quieres bidireccional)
   - Pulsa "Configurar y entrar"

---

## Paso 3: Crear un proyecto (PC A — Propietario)

1. Ve a **Mis Proyectos**
2. Pulsa **Crear Proyecto**
3. Escribe un nombre (ej: "Proyecto Compartido")
4. Pulsa "Crear"
5. Haz clic en la tarjeta del proyecto para abrirlo

---

## Paso 4: Invitar al colaborador (PC A — Propietario)

1. Dentro del proyecto, pulsa **Invitar Miembro**
2. Selecciona:
   - Carpeta: / (o una subcarpeta especifica)
   - Acceso: Lectura/Escritura o Solo Lectura
3. Pulsa **Crear token**
4. Aparece un modal con el **token**
5. Pulsa **Copiar token**
6. **Comparte este token** con el colaborador por:
   - Mensaje de chat
   - Email
   - USB
   - En persona

> **IMPORTANTE**: El token es una cadena larga tipo eyJhbGci...
> NO es un enlace URL. El colaborador debe pegarlo en su propia instancia.

---

## Paso 5: Unirse al proyecto (PC B — Colaborador)

1. En la instancia del COLABORADOR, ve a **Mis Proyectos**
2. Pulsa **Unirse a Proyecto**
3. Pega el token que recibiste del propietario
4. Pulsa **Unirse**
5. Deberias ver: "Te has unido al proyecto: Proyecto Compartido"
6. El proyecto aparece en la lista de **Proyectos Remotos**

---

## Paso 6: Verificar la conexion

### Desde el propietario (PC A):
1. Abre el proyecto
2. Ve a **Gestionar Miembros**
3. Deberia aparecer un miembro nuevo (usuario collab_X_Y)

### Desde el colaborador (PC B):
1. En **Mis Proyectos**, deberia verse la seccion **Proyectos Remotos**
2. Deberia mostrar el proyecto con el servidor del propietario

---

## Paso 7: Subir archivos (PC A — Propietario)

1. Abre el proyecto
2. Arrastra un archivo a la zona de drop
3. O pulsa **Seleccionar** y elige archivos
4. Los archivos aparecen en la tabla
5. Los archivos van a **Pendientes** (esperando aprobacion del propietario)

---

## Paso 8: Gestionar pendientes (PC A — Propietario)

1. Pulsa **Pendientes (1)**
2. Ves los cambios pendientes del colaborador
3. Pulsa **Aceptar** o **Rechazar** para cada cambio
4. Los archivos aceptados aparecen en el explorador

---

## Casos de prueba adicionales

### Test: Reiniciar el servidor
1. En PC A, cierra la terminal (Ctrl+C)
2. Vuelve a ejecutar espejosync.exe
3. Los tokens anteriores siguen funcionando (se persisten en BD)

### Test: Multiple colaboradores
1. Repite los pasos 4-5 con un tercer PC
2. Cada colaborador tiene sus propias credenciales
3. Los archivos se sincronizan independientemente

### Test: WebDAV (acceso a archivos)
El colaborador puede acceder a archivos via WebDAV:
`
http://IP_PROPIETARIO:8080/webdav/USUARIO_COLABORADOR/
`
Usar credenciales devueltas al aceptar el token.

---

## Puertos

| Puerto | Cuando usarlo |
|--------|---------------|
| 8080 | Default (si no especificas nada) |
| Personalizado | espejosync.exe --port 9091 |

> Si necesitas correr dos instancias en la misma maquina para testing:
> Terminal 1: espejosync.exe --port 9091 --storage ./data-a --db ./db-a.db
> Terminal 2: espejosync.exe --port 9092 --storage ./data-b --db ./db-b.db

---

## Solucion de problemas

### "Token invalido"
- Verificar que el propietario no ha reiniciado el servidor (los tokens se guardan en BD)
- Verificar que copiaste el token completo

### "No se puede conectar al servidor"
- Verificar que ambos PCs estan en la misma red
- Ping entre PCs: ping 192.168.x.x
- Verificar que el firewall permite conexiones en el puerto
- Desde el propietario, pulsa "Agregar Regla Firewall" en la pestana Red

### "Puerto ya en uso"
- Asegurate de no tener otra instancia corriendo
- Usa un puerto diferente: espejosync.exe --port 9092

### Archivos no aparecen
- Verificar que el propietario acepto los pendientes
- Refrescar la pagina (F5)

### El colaborador no ve "Proyectos Remotos"
- Verificar que acepto el token correctamente
- Verificar que el token no expiro (por defecto, 7 dias)
