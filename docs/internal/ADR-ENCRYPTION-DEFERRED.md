# ADR: Cifrado en reposo diferido (D-24.3-07 / C-15)

**Estado:** diferido (documental, sin código en 24.3)  
**Fecha:** 2026-12-05  
**Decisión del owner:** estudiar más adelante; no implementar en esta fase.

## Decisión

En la fase 24.3 **no** se cifra la base de datos ni se añade KDF, AES ni ninguna
dependencia nueva de cifrado. No se escribe código de cifrado en esta fase.

`PRODUCT.md` sigue mandando: la base de datos SQLite local no se cifra en reposo
en la beta (ver `PRODUCT.md`, fuera de alcance / nota de producto).

## Cuándo se retoma

Se abre como trabajo real en fase **30/35** (post-beta, endurecimiento).

## Condiciones antes de adoptar

Antes de implementar cifrado en reposo:

1. Decidir cómo recuperar copias antiguas (migración/recuperación de backups).
2. Cambiar `PRODUCT.md` en el mismo PR que introduzca el cifrado.
3. Elegir mecanismo (KDF + cifrado de campos o cifrado de BD) con ADR de diseño.
4. No romper la regla de SQLite puro Go / binario único sin añadir dependencia
   innecesaria.

## Alternativa futura registrada (D-24.3-06)

Se registra como alternativa futura (no adoptada ahora): certificado limitado a una dirección. La decisión vigente es atar el certificado a la invitación
mediante su huella (claim firmado).

## Consecuencia

La beta 0.1.0 no promete cifrado en reposo. La seguridad se apoya en permisos
del sistema, gate/auth existentes y el endurecimiento de integridad/confianza de
la fase 24.3.
