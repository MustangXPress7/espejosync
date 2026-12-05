# Política de seguridad

## Versiones con soporte

| Versión | Soporte |
|---|---|
| `beta 0.1.0` | Sí (beta activa) |
| Versiones anteriores | No |

## Reportar una vulnerabilidad

No abras un issue público para reportar una vulnerabilidad de seguridad.

Usa uno de estos canales:

1. **GitHub Security Advisories / Private vulnerability reporting** (preferido), si está habilitado en este repositorio.
2. Si no está habilitado, contacta al mantenedor por un canal privado y comparte solo los detalles necesarios para reproducir el problema.

Incluye, cuando sea posible:

- descripción del impacto;
- pasos para reproducirlo;
- versión/commit afectado;
- configuración relevante (LAN/Tailcat/TLS/WebDAV, etc.);
- una prueba de concepto mínima.

## Qué esperar

- Acuse de recibo inicial: objetivo 7 días.
- Evaluación y plan de mitigación: según severidad e impacto.
- Coordinaremos la divulgación después de tener una corrección o mitigación disponible.

## Alcance y notas

EspejoSync es una aplicación self-hosted. Antes de exponerla fuera de LAN:

- usa una contraseña maestra fuerte;
- habilita TLS cuando el nodo sea accesible fuera de la red local;
- revisa reglas de firewall y accesos de túnel;
- ten en cuenta que la base de datos local **no se cifra en reposo** (el perímetro es el nodo y el transporte).

Consulta también [README.md](README.md) y [PRODUCT.md](PRODUCT.md).
