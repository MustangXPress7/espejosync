# Public Beta Launch Plan - EspejoSync

> **HIST�RICO (no vigente).** Este plan qued� como registro de planificaci�n previa. No describe la beta vigente ni compromisos activos.
>
> **Nota:** documento histórico/plan interno. El roadmap público y las ideas planteadas se recogen en [README.md](README.md).
>
> **Estado actual**: Core técnico listo | **Falta**: Distribución, confianza, operaciones
> **Recomendación**: Private Alpha → Private Beta → Public Beta

---

## 🚫 Bloqueadores Críticos (Pre-Public Beta)

### 1. Code Signing Windows (CRÍTICO)
| Tarea | Estado | Esfuerzo | Dependencias |
|-------|--------|----------|--------------|
| Comprar certificado EV Code Signing (DigiCert/Sectigo) | ❌ | 1-2 semanas | $300-500/año, verificación empresa |
| Configurar pipeline signing (GitHub Actions/Azure Pipelines) | ❌ | 1 día | Cert en Azure Key Vault / GitHub Secrets |
| Firmar `espejosync.exe` + instalador MSI | ❌ | 1 día | Pipeline configurado |
| Verificar SmartScreen reputation | ❌ | Continuo | Primeras 1000 descargas |

**Bloquea**: Windows SmartScreen bloqueará el `.exe` sin firma EV.

### 2. Instalador MSI (CRÍTICO)
| Tarea | Estado | Esfuerzo |
|-------|--------|----------|
| Crear `.wxs` (WiX) o `.nsi` (NSIS) | ❌ | 2-3 días |
| Incluir: `espejosync.exe`, `web/`, `config.yaml` default, shortcuts | ❌ | 1 día |
| Registro firewall (opcional, admin) | ❌ | 1 día |
| Uninstall limpio | ❌ | 0.5 día |
| Firmar MSI + `.exe` interno | ❌ | Pipeline |
| Test en VM limpia (Win10/11) | ❌ | 1 día |

### 3. Auto-Update (CRÍTICO)
| Componente | Estado | Esfuerzo |
|------------|--------|----------|
| GitHub Releases API polling | ❌ | 2 días |
| Verificación firma (Ed25519/RSA) | ❌ | 1 día |
| Delta updates (bsdiff) | ❌ | 3 días |
| Rollback automático | ❌ | 2 días |
| UI notificación + progreso | ❌ | 2 días |
| Rollback automático en fallo | ❌ | 1 día |

### 4. Backup/Restore (ALTO)
| Feature | Estado | Esfuerzo |
|---------|--------|----------|
| Export/Import config + DB + data | ❌ | 3 días |
| Auto-backup diario (retención 7/30 días) | ❌ | 1 día |
| Restore desde UI + CLI | ❌ | 2 días |
| Verificación integridad (checksums) | ❌ | 1 día |

---

## 📦 Distribución y Confianza (ALTO)

### 5. Code Signing EV Certificate
- **Proveedor**: DigiCert / Sectigo / GlobalSign
- **Costo**: $300-500/año
- **Tiempo**: 1-2 semanas verificación empresa
- **Uso**: Firmar `.exe`, `.msi`, actualizaciones

### 5. Página Web / Landing
| Página | Estado | Contenido |
|--------|--------|-----------|
| Landing (`espejosync.com`) | ❌ | Hero, features, download, docs link |
| Docs (`docs.espejosync.com`) | ❌ | MkDocs/GitBook + search |
| Changelog público | ✅ | `CHANGELOG.md` |
| Status page | ❌ | UptimeRobot / BetterUptime |

### 6. Documentación Usuario Final
| Doc | Estado | Prioridad |
|-----|--------|-----------|
| Guía inicio rápido (5 min) | ❌ | Alta |
| Guía colaborador (no técnico) | ❌ | Alta |
| Guía propietario | ❌ | Media |
| FAQ / Troubleshooting | ❌ | Alta |
| Video tutorial (2-3 min) | ❌ | Media |

### 6. Canales de Soporte
| Canal | Estado |
|-------|--------|
| GitHub Issues (bugs/features) | ✅ Existe |
| Discord/Slack comunidad | ❌ |
| Email soporte | ❌ |
| FAQ interactivo | ❌ |

---

## 🔧 Operaciones y Observabilidad (MEDIO)

### 7. Telemetría Opt-in
| Métrica | Estado |
|---------|--------|
| Crash reporting (Sentry) | ❌ |
| Usage analytics (opt-in) | ❌ |
| Performance metrics | ❌ |
| Error tracking | ❌ |

### 8. Error Tracking
| Herramienta | Estado |
|-------------|--------|
| Sentry / Honeybadger | ❌ |
| Alertas (PagerDuty/opsgenie) | ❌ |
| Log aggregation (Loki/ELK) | ❌ |

---

## 📋 Cronograma Sugerido (12-16 semanas)

### Fase 1: Fundamentos (Semanas 1-4)
| Semana | Entregable |
|--------|------------|
| 1 | EV Cert comprado + pipeline signing + MSI básico |
| 2 | Auto-update (GitHub Releases + verificación firma) |
| 3 | Backup/Restore UI + CLI |
| 4 | MSI firmado + test VM limpia + auto-update E2E |

### Fase 2: Confianza y Distribución (Semanas 5-8)
| Semana | Entregable |
|--------|------------|
| 5 | Landing page + docs básicas + MSI firmado en GitHub Releases |
| 6 | Auto-update E2E + delta updates + rollback |
| 7 | Landing page + docs usuario + FAQ |
| 8 | Private Alpha (5-10 users) + feedback loop |

### Fase 3: Beta Privada (Semanas 9-12)
| Semana | Entregable |
|--------|------------|
| 9 | Discord/Slack comunidad + Issue templates |
| 10 | Telemetría opt-in + Sentry + métricas básicas |
| 11 | Backup/restore automatizado + tests |
| 12 | **Private Beta Launch** (20-50 users) |

### Fase 4: Public Beta (Semanas 13-16)
| Semana | Entregable |
|--------|------------|
| 13 | Landing page + SEO + Analytics |
| 14 | Documentación completa usuario final |
| 15 | Stress testing + load testing |
| 16 | **Public Beta Launch** 🚀

---

## 📊 Métricas de Go/No-Go para Public Beta

| Métrica | Target |
|---------|--------|
| Crash-free sessions | > 99.5% |
| Sync success rate | > 99% |
| Avg sync time (1GB) | < 5 min LAN / < 30 min WAN |
| Crash-free users | > 99% |
| Auto-update success | > 98% |
| Support tickets/week | < 10 |

---

## 💰 Presupuesto Estimado (Pre-Beta)

| Item | Costo |
|------|-------|
| EV Code Signing Cert (1 año) | $400 |
| Dominio + SSL (1 año) | $20 |
| Hosting landing + docs | $50-100/año |
| Sentry (equipo pequeño) | $26/mes |
| Uptime monitoring | Gratis (UptimeRobot) |
| **Total primer año** | **~$600-700** |

---

## 📋 Checklist Final Pre-Launch

- [ ] EV Code Signing cert comprado y en pipeline
- [ ] MSI instalador firmado + verificado en VM limpia
- [ ] Auto-update E2E funcionando (incluyendo rollback)
- [ ] Backup/Restore probado (crear + restaurar)
- [ ] Landing page + docs + FAQ publicadas
- [ ] MSI firmado en GitHub Releases + checksums SHA256
- [ ] Auto-update E2E probado (incluyendo rollback)
- [ ] Private Alpha completada (5+ users, 2 semanas)
- [ ] Feedback incorporado + critical bugs fixed
- [ ] Landing page + docs + FAQ publicadas
- [ ] Sentry + métricas básicas configuradas
- [ ] Discord/Slack comunidad creado
- [ ] Private Beta (20-50 users, 2 semanas)
- [ ] Feedback incorporado + critical bugs fixed
- [ ] Landing + SEO + Analytics
- [ ] Documentación completa usuario final
- [ ] Stress/load testing
- [ ] **Public Beta Launch** 🚀

---

## 🎯 Decisión Recomendada

> **NO lanzar Public Beta aún.**
>
> **Próximo paso**: Private Alpha (2-3 semanas) con 5-10 usuarios técnicos de confianza.
> Objetivo: Validar installer, auto-update, backup/restore en condiciones reales.
>
> **Timeline realista a Public Beta: 12-16 semanas** desde hoy.