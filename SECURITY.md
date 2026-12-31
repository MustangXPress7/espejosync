# Pol?tica de seguridad

## Versiones con soporte

| Versi?n | Soporte |
|---|---|
| `beta 0.2.7` | S? (beta activa) |
| Versiones anteriores | No |

## Reportar una vulnerabilidad

No abras un issue p?blico para reportar una vulnerabilidad de seguridad.

Usa uno de estos canales:

1. **GitHub Security Advisories / Private vulnerability reporting** (preferido), si est? habilitado en este repositorio.
2. Si no est? habilitado, contacta al mantenedor por un canal privado y comparte solo los detalles necesarios para reproducir el problema.

Incluye, cuando sea posible:

- descripci?n del impacto;
- pasos para reproducirlo;
- versi?n/commit afectado;
- configuraci?n relevante (LAN/Tailcat/TLS/WebDAV, etc.);
- una prueba de concepto m?nima.

## Qu? esperar

- Acuse de recibo inicial: objetivo 7 d?as.
- Evaluaci?n y plan de mitigaci?n: seg?n severidad e impacto.
- Coordinaremos la divulgaci?n despu?s de tener una correcci?n o mitigaci?n disponible.

## Alcance y notas

EspejoSync es una aplicaci?n self-hosted. Antes de exponerla fuera de LAN:

- usa una contrase?a maestra fuerte;
- habilita TLS cuando el nodo sea accesible fuera de la red local;
- revisa reglas de firewall y accesos de t?nel;
- ten en cuenta que la base de datos local **no se cifra en reposo** (el per?metro es el nodo y el transporte).

Consulta tambi?n [README.md](README.md) y [PRODUCT.md](PRODUCT.md).
