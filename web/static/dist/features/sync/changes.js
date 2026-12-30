// web/static/lib/i18n.js
var STORAGE_KEY = "espejosync.lang";
var listeners = /* @__PURE__ */ new Set();
var currentLang = "es";
var ES = {
  "app.loading": "Cargando...",
  "app.skip_to_content": "Saltar al contenido principal",
  "nav.main": "Vistas",
  "nav.dashboard": "Dashboard",
  "nav.projects": "Proyectos",
  "nav.connection": "Conexi\xF3n",
  "nav.activity": "Actividad",
  "nav.view_dashboard": "Ver dashboard",
  "nav.view_projects": "Ver proyectos",
  "nav.view_connection": "Ver conexi\xF3n",
  "nav.view_activity": "Ver actividad",
  "gate.loading": "Cargando...",
  "gate.first_setup": "Configuraci\xF3n inicial",
  "gate.first_setup_intro": "Esta es la primera vez que arrancas EspejoSync. Configura los datos b\xE1sicos:",
  "gate.setup_once": "Solo se pide una vez",
  "gate.master_password": "Contrase\xF1a maestra",
  "gate.master_password_hint": "M\xEDnimo 4 caracteres. No se puede recuperar.",
  "gate.repeat_password": "Repite la contrase\xF1a",
  "gate.repeat_password_confirm": "Repite la contrase\xF1a maestra exactamente igual que en el campo anterior.",
  "gate.display_name": "Nombre visible (display name)",
  "gate.display_name_placeholder": "Ej: Joan, Carlos...",
  "gate.display_name_hint": "Aparecer\xE1 como propietario de los proyectos que compartas. El nombre de usuario para login se genera autom\xE1ticamente.",
  "gate.https_plain_warning": "Est\xE1s en HTTP plano: cualquiera en tu red local puede leer el tr\xE1fico. Activa HTTPS en Configuraci\xF3n.",
  "gate.bcrypt_warning": "Tu clave maestra se guarda en disco protegida solo con bcrypt, sin cifrado. Quien acceda a este equipo puede leerla.",
  "gate.enable_https": "Activar HTTPS (recomendado)",
  "gate.setup_and_enter": "Configurar y entrar",
  "gate.system_access": "Acceso al sistema",
  "gate.enter_master_password": "Introduce la contrase\xF1a maestra",
  "gate.unlock": "Desbloquear",
  "gate.passwords_mismatch": "Las contrase\xF1as no coinciden",
  "gate.password_min": "M\xEDnimo 4 caracteres",
  "gate.config_error": "Error al configurar",
  "gate.connection_error": "Error de conexi\xF3n",
  "gate.wrong_password": "Contrase\xF1a incorrecta",
  "gate.cannot_contact": "No se puede contactar con el servidor",
  "gate.footer_admin": "Administraci\xF3n del sistema",
  "gate.title": "EspejoSync \u2014 Espejos que se miran | Acceso",
  "settings.language": "Idioma",
  "settings.language_hint": "Elige el idioma de la interfaz. Se guarda en este equipo.",
  "settings.language_es": "Espa\xF1ol",
  "settings.language_en": "English",
  "settings.theme": "Apariencia",
  "settings.theme_hint": "Elige el tema visual. Se guarda en este equipo.",
  "settings.theme_system": "Sistema",
  "settings.theme_light": "Claro",
  "settings.theme_dark": "Oscuro",
  "settings.language_saved": "Idioma guardado",
  "settings.language_save_error": "No se pudo guardar el idioma",
  "wizard.title": "Primeros pasos",
  "wizard.step1_intro": "Elige c\xF3mo vas a usar este equipo.",
  "wizard.server_node_message": "Este nodo guarda los proyectos de otros.",
  "wizard.role_owner": "Tengo un proyecto",
  "wizard.role_owner_hint": "Creas y compartes tus archivos.",
  "wizard.role_collaborator": "Me han invitado",
  "wizard.role_collaborator_hint": "Te unes al proyecto de otra persona.",
  "wizard.continue": "Continuar",
  "wizard.step2_owner_intro": "Crea tu primer proyecto o hazlo m\xE1s tarde.",
  "wizard.create_project": "Crear proyecto",
  "wizard.do_later": "Lo hago despu\xE9s",
  "wizard.step2_collaborator_intro": "Usa tu enlace o token de invitaci\xF3n y elige la carpeta de trabajo en este equipo.",
  "wizard.join_project": "Unirme a un proyecto",
  "wizard.step3_intro": "Tu nodo, listo. Revisa lo b\xE1sico antes de empezar.",
  "wizard.ready_label": "Estado",
  "wizard.tls_label": "HTTPS activo",
  "wizard.invite_label": "Enlace para compartir",
  "wizard.copy_contact_link": "Copiar mi enlace de contacto",
  "wizard.finish": "Empezar",
  "wizard.ready_yes": "Listo",
  "wizard.ready_no": "A\xFAn falta configuraci\xF3n",
  "wizard.tls_yes": "S\xED",
  "wizard.tls_no": "No",
  "wizard.invite_missing": "A\xFAn no disponible",
  "wizard.readiness_unknown": "No disponible ahora",
  "toast.success": "\xC9xito",
  "toast.error": "Error",
  "toast.warning": "Advertencia",
  "toast.info": "Informaci\xF3n",
  "toast.close": "Cerrar",
  "api.redirect_rejected": "Solicitud rechazada: redirecci\xF3n no seguida.",
  "api.session_expired": "Sesi\xF3n expirada.",
  "error.generic": "Ha ocurrido un error",
  "error.invalid_request": "Solicitud no v\xE1lida",
  "error.method_not_allowed": "M\xE9todo no permitido",
  "error.operator_only": "Solo el operador puede hacer esto",
  "error.forbidden": "No tienes permisos",
  "error.not_found": "No encontrado",
  "error.failed_to_save": "No se pudo guardar",
  // transfer panel / shell labels used in index.html
  "transfer.title": "Mostrar detalle de transferencias",
  "transfer.show_transfer_details": "Mostrar detalle de transferencias",
  "transfer.hide_transfer_details": "Ocultar detalle de transferencias",
  "transfer.dismiss_warning": "Ocultar aviso",
  "transfer.dismiss_warning_for": "Ocultar aviso de {{name}}",
  "transfer.dismiss_warning_hint": "Ocultar este aviso; no borra datos.",
  "transfer.no_workspace_copies": "Sin copias en el espacio de trabajo.",
  "transfer.close": "Cerrar panel de alertas",
  "transfer.pending_title": "Pendientes",
  "transfer.pending_close": "Cerrar panel de pendientes",
  "transfer.transfers": "Transferencias",
  "transfer.in_progress": "Transferencia en curso",
  "transfer.refresh": "Actualizar",
  "transfer.pending_hint": "Env\xEDos que esperan entrega o confirmaci\xF3n. Se actualizan solos.",
  "transfer.clean_delivered": "Limpiar entregadas",
  "transfer.clean_delivered_title": "Quitar del panel las filas ya entregadas",
  "app.brand_aria": "EspejoSync",
  "common.copy": "Copiar",
  "common.copy_link": "Copiar enlace",
  "common.view": "Ver",
  "app.loading_starting": "Iniciando EspejoSync...",
  "nav.account_menu": "Men\xFA de cuenta",
  "nav.settings": "Configuraci\xF3n",
  "nav.alerts": "Alertas",
  "nav.pending": "Pendientes",
  "nav.new": "Nuevo",
  "network.status_connecting": "Conectando...",
  "network.status_details": "Estado de red \u2014 ver detalles",
  "transfer.show_details": "Mostrar detalle de transferencias",
  "alerts.close_panel": "Cerrar panel de alertas",
  "alerts.filter_by_type": "Filtrar por tipo:",
  "alerts.type_all": "Todos",
  "alerts.type_invitation": "Invitaciones",
  "alerts.type_sync": "Cambios de sync",
  "alerts.type_conflict": "Conflictos",
  "alerts.type_other": "Otros",
  "pending.close_panel": "Cerrar panel de pendientes",
  "pending.refresh": "Actualizar",
  "app.js_error": "Error JS: {{message}}",
  "common.retry": "Reintentar",
  "common.save": "Guardar",
  "common.cancel": "Cancelar",
  "common.close": "Cerrar",
  "common.more_actions": "M\xE1s acciones",
  "common.accept": "Aceptar",
  "common.reject": "Rechazar",
  "common.apply": "Aplicar",
  "common.keep_both": "Conservar ambos",
  "common.overwrite": "Sobrescribir",
  "common.restore": "Restaurar",
  "common.forced": "Forzado",
  "dashboard.welcome": "Bienvenido",
  "dashboard.projects": "Proyectos",
  "dashboard.connections": "Conexiones",
  "dashboard.connect": "Conectar",
  "dashboard.share_server": "Compartir servidor",
  "dashboard.your_projects": "Tus proyectos",
  "dashboard.your_connections_peers": "Tus conexiones y PCs en la red",
  "dashboard.server_projects": "Proyectos del servidor",
  "dashboard.server_connections": "Conexiones del servidor",
  "dashboard.loading_server_status": "Cargando estado del servidor...",
  "dashboard.server_status_error": "No se pudo cargar el estado del servidor.",
  "dashboard.status": "Estado",
  "dashboard.integrity": "Integridad",
  "dashboard.pending_requests": "Peticiones pendientes",
  "dashboard.effective_rules": "Reglas efectivas",
  "dashboard.data_folder": "Carpeta de datos",
  "dashboard.select_folder": "Seleccionar carpeta",
  "dashboard.usage_placeholder": "Uso: \u2014 de \u2014",
  "dashboard.save_data_folder": "Guardar carpeta de datos",
  "dashboard.no_accepted_connections": "A\xFAn no hay conexiones aceptadas",
  "dashboard.silence_sync_toasts": "Silenciar toasts de sync",
  "activity.title": "Actividad",
  "activity.alerts_hint": "Las alertas y novedades recientes est\xE1n en el panel \xABAlertas\xBB de la barra superior.",
  "connection.title": "Conexi\xF3n",
  "connection.general": "General",
  "connection.my_identity": "Mi identidad",
  "connection.display_name_label": "Nombre visible:",
  "connection.change_name": "Cambiar nombre",
  "connection.identity_token_label": "Token de identidad:",
  "profile.title": "Mi Perfil",
  "profile.identity_token_label": "Token de identidad",
  "profile.identity_token_did_label": "Token de identidad (DID)",
  "profile.identity_token_desc_before": "Este token identifica tu dispositivo (did:ed25519:...).",
  "profile.identity_token_desc_after": "ni rompe ninguna conexi\xF3n.",
  "connection.identity_token_label_aria": "Token de identidad",
  "connection.copy_contact_link": "Copiar mi enlace de contacto",
  "connection.connect": "Conectar",
  "connection.contact_link_title": "Mi enlace de contacto",
  "connection.contact_link_optin": "Quiero generar y compartir mi enlace de contacto personal.",
  "connection.contact_link_label": "Enlace de contacto",
  "connection.contact_link_generate": "Generar enlace",
  "connection.display_name_hint": "El nombre visible es lo que ven los dem\xE1s usuarios de tus proyectos. Puedes cambiarlo cuando quieras.",
  "connection.identity_token_hint": "El token de identidad identifica este dispositivo. Cambiar el nombre NO cambia el token ni rompe las conexiones ya establecidas.",
  "connection.storage_path": "Almacenamiento / Ruta",
  "connection.storage_path_hint": 'La ruta de cada proyecto se gestiona desde su propia vista (men\xFA "Cambiar ubicaci\xF3n" del proyecto). Ese cambio solo apunta el proyecto a otra ruta; no mueve ning\xFAn fichero.',
  "connection.alerts_notifications": "Alertas / Notificaciones",
  "connection.alerts_filter_label": "Filtro por tipo en el panel de alertas",
  "connection.alerts_filter_all": "Todos",
  "connection.alerts_filter_invitation": "Invitaciones",
  "connection.alerts_filter_sync": "Cambios de sync",
  "connection.alerts_filter_conflict": "Conflictos",
  "connection.alerts_filter_connection": "Conexi\xF3n",
  "connection.alerts_filter_other": "Otros",
  "connection.view_alerts_panel": "Ver panel de alertas",
  "connection.alerts_filter_hint": "El filtro solo cambia lo que se ve en el panel de alertas. El contador global de no le\xEDdas de la barra superior no cambia.",
  "connection.network_firewall": "Red / Firewall",
  "connection.ready_to_collaborate": "Listo para colaborar",
  "connection.tls_active": "TLS activo",
  "connection.ca_installed": "Certificado CA instalado",
  "connection.firewall_rules": "Reglas de firewall",
  "connection.invite_link": "Enlace de invitaci\xF3n",
  "connection.lan_ip_visible": "IP local visible",
  "connection.server_active": "Servidor activo",
  "connection.ip": "IP",
  "connection.url": "URL",
  "connection.invite_host_optional": "Host de invitaci\xF3n (opcional, Tailscale)",
  "connection.invite_host_placeholder": "maquina.tailnet.ts.net  o  100.64.x.x",
  "connection.security": "Seguridad",
  "connection.tls": "TLS:",
  "connection.firewall": "Firewall:",
  "connection.profile": "Perfil:",
  "connection.system_firewall_rules": "Reglas de firewall del sistema",
  "connection.add_firewall_rule": "Agregar Regla Firewall",
  "connection.firewall_rules_hint": "Si marcaste Red privada al arrancar, ya no hace falta nada. Si no, agrega la regla aqu\xED.",
  "connection.autostart": "Arrancar con el sistema",
  "connection.autostart_hint": "Act\xEDvalo para que EspejoSync se inicie al entrar en el sistema, minimizado en la bandeja.",
  "connection.autosync_interval": "Intervalo de auto-sync del servidor",
  "connection.autosync_interval_hint": "Cada N segundos el servidor comprueba cambios pendientes para colaborador y propietario.",
  "connection.autosync_interval_detail": "Valor menor = sincronizaci\xF3n m\xE1s r\xE1pida, mayor uso de CPU. Valor mayor = menor uso de CPU, pero cambios tardan m\xE1s en llegar.",
  "connection.autosync_interval_measurement": "\xDAltimo barrido hace {{ago}}s \xB7 pr\xF3ximo en {{next}}s",
  "connection.updates": "Actualizaciones",
  "connection.check_updates": "Buscar actualizaciones",
  "connection.update_checking": "Buscando actualizaciones...",
  "connection.update_none": "No hay actualizaciones disponibles (versi\xF3n actual: {{current}}).",
  "connection.update_available": "Actualizaci\xF3n disponible: {{version}} (instalada: {{current}}). Inst\xE1lalo desde la bandeja o el instalador.",
  "connection.update_available_packaged": "Actualizaci\xF3n disponible: {{version}}. {{guidance}}",
  "connection.update_packaged_guidance": "{{guidance}}",
  "connection.update_check_error": "No se pudo comprobar: {{error}}",
  "connection.update_check_error_toast": "No se pudo comprobar actualizaciones",
  "connection.tailcat_tunnel": "T\xFAnel por Tailcat (embebido)",
  "connection.inactive": "Inactivo",
  "connection.tailcat_address_placeholder": "Direcci\xF3n tailcat",
  "connection.start": "Iniciar",
  "connection.my_contacts": "Mis contactos",
  "connection.refresh_list": "Actualizar lista",
  "connection.contacts_hint": "Los contactos se crean autom\xE1ticamente al aceptar invitaciones o unirse a proyectos. Para invitar, ver proyectos, cambiar el nombre o ver su actividad, usa la tarjeta del contacto en la columna Conexiones del Dashboard.",
  "connection.role": "Rol",
  "connection.enable_server_mode": "Activar modo servidor",
  "connection.server_mode_hint": "Este nodo guarda, sirve y parka; decide la autoridad. Requiere reinicio.",
  "connection.reset_instance": "Resetear instancia",
  "connection.reset_instance_hint": "Se borrar\xE1n las copias custodiadas; se conservan las conexiones. Requiere reinicio.",
  "connection.security_gate": "Seguridad / Gate",
  "connection.tls_https": "TLS / HTTPS",
  "connection.https_hint": "HTTPS con certificado autofirmado para conexiones seguras.",
  "settings.category.adjustment": "Ajuste",
  "settings.category.measurement": "Medici\xF3n",
  "settings.category.info": "Informaci\xF3n",
  "connection.advanced": "Conexi\xF3n avanzada",
  "connection.regenerate_cert": "Regenerar cert",
  "connection.download_ca": "Descargar CA",
  "connection.enable_https": "Activar HTTPS",
  "connection.disable_https": "Desactivar HTTPS",
  "connection.restart_pending": "Reinicio pendiente",
  "connection.cert_pem": "Certificado (PEM)",
  "connection.key_pem": "Clave privada (PEM)",
  "connection.save_custom_certs": "Guardar certificados personalizados",
  "connection.gate_hint": "El gate (contrase\xF1a maestra) se gestiona desde la pantalla de bloqueo /gate.",
  "connection.about": "Acerca de",
  "connection.version": "Versi\xF3n:",
  "connection.build": "Build:",
  "connection.commit": "Commit:",
  "connection.about_docs_hint": "Los enlaces de documentaci\xF3n y actualizaci\xF3n se a\xF1adir\xE1n junto al motor de actualizaci\xF3n (fase futura).",
  "error.project_not_found": "Proyecto no encontrado",
  "error.user_not_found": "Usuario no encontrado",
  "error.invalid_credentials": "Contrase\xF1a incorrecta",
  "error.name_required": "Nombre requerido",
  "error.forbidden_action": "No tienes permisos",
  "error.only_operator": "Solo el operador puede hacer esto",
  "settings.autosync_interval_saved": "Intervalo de auto-sync: {{seconds}}s",
  "settings.autosync_interval_save_error": "No se pudo guardar el intervalo de auto-sync",
  "settings.autostart_enabled": "Arranque con el sistema activado",
  "settings.autostart_disabled": "Arranque con el sistema desactivado",
  "settings.autostart_save_error": "No se pudo cambiar el arranque autom\xE1tico",
  "settings.autostart_unavailable": "El arranque autom\xE1tico no est\xE1 disponible en este equipo.",
  "settings.autostart_enabled_hint": "EspejoSync se iniciar\xE1 al entrar en el sistema, minimizado en la bandeja.",
  "settings.autostart_disabled_hint": "Act\xEDvalo para que EspejoSync se inicie al entrar en el sistema, minimizado en la bandeja.",
  "settings.autostart_query_error": "No se pudo consultar el arranque autom\xE1tico.",
  "settings.sync_toast_pref_error": "No se pudo guardar la preferencia",
  "settings.profile_identity_token_copied": "Token de identidad copiado",
  "settings.profile_identity_token_copy_error": "No se pudo copiar el token",
  "settings.profile_identity_token_unavailable": "Token de identidad no disponible",
  "settings.reset_instance_confirm": "Resetear instancia: escribe RESET para confirmar. Se borrar\xE1n las copias custodiadas; se conservan las conexiones. Se crear\xE1 un backup en .espejosync/backup/pre-reset-<ts>.db.",
  "settings.reset_instance_title": "Resetear instancia",
  "settings.reset_instance_action": "Resetear instancia",
  "settings.reset_instance_done": "Instancia reseteada. Reinicia la app para aplicar.",
  "settings.reset_instance_error": "No se pudo resetear la instancia. Comprueba la conexi\xF3n y vuelve a intentarlo.",
  "settings.extension_rules_saved": "Reglas por extensi\xF3n guardadas.",
  "settings.extension_rules_invalid": "Extensi\xF3n no v\xE1lida. Usa un punto y hasta 15 caracteres.",
  "settings.extension_rules_load_error": "No se pudieron cargar las reglas por extensi\xF3n.",
  "settings.extension_rules_save_error": "No se pudieron guardar las reglas por extensi\xF3n.",
  "settings.extension_rules_title": "Reglas por extensi\xF3n (aplicaci\xF3n)",
  "settings.extension_rule_remove": "Quitar",
  "settings.extension_rule_none": "Sin reglas globales",
  "settings.extension_rule_scan_title": "Reglas de archivos",
  "settings.extension_rule_scan": "Reglas de archivos",
  "settings.extension_rule_scan_hint": "Escanea todos los proyectos del nodo y agrupa las extensiones de archivo encontradas, con el n\xFAmero de proyectos en las que aparecen cada una.",
  "settings.extension_rule_scan_loading": "Analizando archivos\u2026",
  "settings.extension_rule_scan_rescan": "Actualizar listado",
  "settings.extension_rule_scan_apply": "Aplicar regla a todos",
  "settings.extension_rule_scan_none": "No se encontraron extensiones en ning\xFAn proyecto.",
  "settings.extension_rule_none_project_files": "No hay archivos protegidos en este proyecto.",
  "settings.extension_rule_scan_error": "No se pudo completar el escaneo.",
  "alerts.mark_read_error": "No se pudieron marcar las alertas como le\xEDdas",
  "alerts.marked_read": "Alertas marcadas como le\xEDdas",
  "alerts.mark_read": "Marcar como le\xEDdo",
  "alerts.mark_read_title": "Marca como le\xEDdas las alertas visibles solo en este navegador",
  "alerts.mark_read_aria": "Marcar alertas como le\xEDdas en este navegador",
  "alerts.title": "Alertas",
  "alerts.activity_of": "Actividad de {{name}}",
  "alerts.load_error": "No se pudieron cargar las alertas",
  "alerts.load_error_hint": "Comprueba la conexi\xF3n y vuelve a intentarlo.",
  "alerts.locally_read": "{{count}} marcada(s) aqu\xED",
  "alerts.expired_in_custody": "{{count}} expirada(s) en la cola del custodio",
  "server.change_saved_restart": "Cambio guardado: reinicia para aplicar",
  "server.mode_enable_error": "No se pudo activar el modo servidor. Comprueba la conexi\xF3n y vuelve a intentarlo.",
  "server.link_invalid": "Pega un enlace de servidor v\xE1lido.",
  "server.url_invalid": "La URL del servidor no es v\xE1lida: usa http:// o https://.",
  "server.unreachable": "No se pudo alcanzar el servidor indicado. Comprueba la URL, el puerto y que el servidor est\xE9 en marcha y accesible desde esta red.",
  "server.not_server_mode": "El destino no es un servidor EspejoSync en modo servidor.",
  "server.link_missing_identity": "El enlace no incluye el token de identidad del servidor. Pide un enlace nuevo.",
  "server.add_confirm": '\xBFA\xF1adir el servidor "{{name}}" ({{ip}}) a tus contactos?\n\nDID: {{did}}',
  "server.add_confirm_title": "Confirmar a\xF1adir servidor",
  "server.add_confirm_action": "A\xF1adir",
  "server.already_added": "Servidor ya a\xF1adido: solicitud reenviada al servidor",
  "server.added_deferred": "Servidor guardado. No hay una direcci\xF3n alcanzable ahora: la solicitud se enviar\xE1 cuando el servidor est\xE9 accesible.",
  "server.request_sent": "Solicitud enviada al servidor: aparecer\xE1 como servidor cuando la acepte.",
  "server.connection_error": "Error de conexi\xF3n: {{message}}",
  "server.send_error": "Error al cargar contactos",
  "server.no_custodian_connections": "No hay conexiones de custodio aceptadas. Acepta la conexi\xF3n antes de alojar un proyecto.",
  "server.send_title": "Enviar proyecto a servidor",
  "server.send_pick": "Selecciona el servidor destino:",
  "server.send_select_placeholder": "-- Seleccionar servidor --",
  "server.send_action": "Enviar",
  "server.select_server_warning": "Selecciona un servidor",
  "server.custodian_only": "Solo se puede alojar en una conexi\xF3n de custodio aceptada.",
  "server.send_confirm": '\xBFEnviar proyecto a "{{name}}"?',
  "server.send_confirm_title": "Confirmar env\xEDo a servidor",
  "server.sending": "Enviando proyecto al servidor...",
  "server.send_failed": "Error al enviar: {{status}}",
  "server.sent_waiting": "Proyecto enviado; la autoridad decidir\xE1 si se aloja",
  "server.removed": "Proyecto quitado del servidor",
  "server.remove_error": "No se pudo quitar el proyecto del servidor",
  "server.remove_confirm": "\xBFQuitar este proyecto del servidor? Se eliminar\xE1n los datos del servidor.",
  "server.remove_confirm_title": "Quitar del servidor",
  "server.remove_confirm_action": "Quitar",
  "server.link_copied": "Enlace copiado",
  "server.link_copy_error": "No se pudo copiar el enlace",
  "server.identity_read_error": "No se pudo leer la identidad del servidor",
  "share.invite_created": "Invitaci\xF3n Creada",
  "share.invite_created_msg": "Tu contacto no est\xE1 despierto, pero podr\xE1 acceder a tu proyecto cuando se despierte con este enlace.",
  "share.invite_qr_alt": "C\xF3digo QR del enlace de invitaci\xF3n",
  // projects / transfer / sync (24.17-03)
  "transfer.push_confirm": "\xBFEnviar tus cambios locales al propietario para revisi\xF3n?",
  "transfer.push_note_label": "Nota (opcional)",
  "transfer.push_note_placeholder": "ej. nuevo etalonaje, escena 3",
  "transfer.push_parked": "{{count}} cambios: {{state}}",
  "transfer.send_error": "Error al enviar: {{message}}",
  "transfer.update_error": "Error al actualizar: {{message}}",
  "transfer.could_not_complete": "No se pudo completar la transferencia.",
  "transfer.project_updated": "Proyecto actualizado",
  "transfer.pending_collab_changes": "Tienes {{count}} cambio(s) pendiente(s) del colaborador para revisar",
  "transfer.restore_backup_confirm": "\xBFRestaurar esta copia sobre el archivo actual?",
  "transfer.backup_restored": "Copia restaurada",
  "transfer.restore_error": "Error al restaurar: {{message}}",
  "transfer.resend_copy_confirm": "\xBFReenviar esta copia como cambio nuevo? Se restaurar\xE1 \xAB{{path}}\xBB en tu espacio de trabajo. Tu versi\xF3n conservada no se borra.",
  "transfer.download_error": "Error al descargar: {{message}}",
  "transfer.cancel_send_error": "No se pudo cancelar el env\xEDo",
  "transfer.send_cancelled": "Env\xEDo cancelado",
  "transfer.cancel_connection_error": "Error de conexi\xF3n al cancelar",
  "transfer.delete_backup_confirm": "\xBFBorrar esta copia de seguridad?",
  "transfer.backup_deleted": "Copia borrada",
  "transfer.delete_error": "Error al borrar: {{message}}",
  "transfer.not_found": "No se encontr\xF3 la transferencia",
  "transfer.interrupted": "Transferencia interrumpida",
  "transfer.interrupt_failed": "No se pudo interrumpir la transferencia; el servidor sigue ejecut\xE1ndola.",
  "transfer.sync_failed": "La sincronizaci\xF3n no se pudo completar: {{cause}}",
  "transfer.direction_upload": "Subida",
  "transfer.direction_download": "Bajada",
  "transfer.direction_progress": "Progreso",
  "transfer.no_direction": "sin direcci\xF3n",
  "transfer.status.subiendo": "subiendo",
  "transfer.status.bajando": "bajando",
  "transfer.status.reintentando": "reintentando",
  "transfer.status.iniciando": "Iniciando",
  "transfer.status.completado": "completado",
  "transfer.status.fallido": "fallido",
  "transfer.status.neutral": "Sin estado",
  "transfer.status.parked": "En espera",
  "transfer.status.applied": "Aplicado",
  "transfer.status.rejected": "Rechazado",
  "transfer.status.expired": "Caducado",
  "transfer.status.dismissed": "Descartado",
  "transfer.status.idle": "Inactivo",
  "transfer.row_title": "Transferencia {{id}} \xB7 sesi\xF3n {{session}}",
  "transfer.progress_aria": "{{direction}} de {{name}}",
  "transfer.retry": "Reintentar",
  "transfer.retry_aria": "Reintentar transferencia de {{name}}",
  "transfer.retry_unknown_direction": "No se puede reintentar porque no se conoce la direcci\xF3n.",
  "transfer.retry_title": "Reintentar esta transferencia",
  "transfer.interrupt": "Interrumpir",
  "transfer.interrupt_aria": "Interrumpir transferencia de {{name}}",
  "transfer.interrupt_title": "Interrumpir esta transferencia",
  "transfer.interrupt_unavailable": "No se puede interrumpir esta transferencia desde aqu\xED.",
  "transfer.clear": "Eliminar",
  "transfer.clear_aria": "Eliminar transferencia completada de {{name}}",
  "transfer.clear_title": "Quitar la fila y limpiar su estado; no borra archivos.",
  "transfer.retry_blocked_uploading": "No se puede reintentar mientras la transferencia est\xE1 subiendo.",
  "transfer.retry_blocked_downloading": "No se puede reintentar mientras la transferencia est\xE1 bajando.",
  "transfer.retry_blocked_retrying": "La transferencia ya se est\xE1 reintentando; espera a que termine.",
  "transfer.empty": "Sin transferencias en curso ni pendientes.",
  "transfer.empty_hint": "Aqu\xED aparecer\xE1n las subidas y bajadas cuando sincronices un proyecto.",
  "error.connection": "Error de conexi\xF3n",
  "error.connection_detail": "Error de conexi\xF3n: {{message}}",
  "projects.sync.checking": "Comprobando\u2026",
  "projects.sync.up_to_date": "Al d\xEDa",
  "projects.sync.syncing": "Sincronizando",
  "projects.sync.pending": "Pendiente",
  "projects.sync.error": "Error",
  "projects.sync.offline": "Sin conexi\xF3n",
  "projects.sync.state_aria": "Estado de sincronizaci\xF3n: {{state}}",
  "projects.status_detail_title": "Estado del proyecto",
  "projects.status_state": "Estado",
  "projects.status_explanation": "Detalle",
  "projects.status_last_sync": "\xDAltima sincronizaci\xF3n",
  "projects.status_pending": "Pendientes",
  "projects.status_connection_custodian": "Conexi\xF3n / custodio",
  "projects.status_not_available": "No disponible",
  "projects.load_error": "Error al cargar proyecto",
  "projects.remote_not_found": "Proyecto remoto no encontrado",
  "projects.remote_load_error": "Error al cargar proyecto remoto",
  "projects.open_review_error": "Error al abrir la revisi\xF3n",
  "projects.owner_only_transfer": "Solo el propietario puede transferir la corona",
  "projects.protected_by": "Protegido por {{user}} desde {{date}}",
  "projects.already_contact": "Ya es contacto: {{name}}",
  "projects.connection_error": "Error de conexi\xF3n",
  "projects.open_folder_error": "No se pudo abrir la carpeta",
  "projects.folder_opened": "Carpeta abierta en el explorador de archivos",
  "projects.path_copied": "Ruta copiada al portapapeles: {{path}}",
  "projects.path_ready": "Ruta lista para copiar",
  "projects.project_folder_opened": "Carpeta del proyecto abierta",
  "projects.verifying_slow": "Est\xE1 tardando; verificando\u2026",
  "projects.created_slow": "Proyecto creado; ha tardado m\xE1s de lo esperado",
  "projects.confirm_create_failed": "No se pudo confirmar; revisa si se cre\xF3",
  "projects.name_required": "Nombre del proyecto requerido",
  "projects.location_required": "La ubicaci\xF3n f\xEDsica es obligatoria. Indica la carpeta local donde vivir\xE1n los archivos del proyecto.",
  "projects.create_error": "Error al crear proyecto: {{message}}",
  "projects.unlocked": "Proyecto desbloqueado",
  "projects.locked": "Proyecto bloqueado hasta sincronizar",
  "projects.unlock_error": "Error al desbloquear",
  "projects.lock_error": "Error al bloquear",
  "projects.force_sync_started": "Env\xEDo iniciado: el colaborador recibir\xE1 los cambios en su pr\xF3xima sincronizaci\xF3n",
  "projects.send_error": "Error al enviar",
  "projects.server_delete_failed_local_kept": "No se pudo quitar el proyecto del servidor; el proyecto local se conserva",
  "projects.deleted_hosted": "Proyecto eliminado; borrado en servidor solicitado",
  "projects.deleted": "Proyecto eliminado",
  "projects.delete_error": "Error al eliminar proyecto",
  "projects.leave_error": "Error al abandonar el proyecto",
  "projects.leave_error_generic": "Error al abandonar proyecto",
  "projects.schedule_send_error": "Error al enviar",
  "projects.schedule_send_ok": "Env\xEDo programado: los cambios no persistentes llegar\xE1n a {{name}} para revisi\xF3n",
  "projects.schedule_send_partial": "Env\xEDo parcial: {{ok}} programada(s), {{failed}} fallida(s) ({{reasons}})",
  "projects.schedule_send_failed": "No se pudo programar: {{reasons}}",
  "projects.invite_delete_error": "No se pudo borrar la invitaci\xF3n",
  "projects.invite_deleted": "Invitaci\xF3n borrada",
  "projects.invite_link_copied": "Enlace de invitaci\xF3n copiado",
  "projects.invite_link_copy_error": "No se pudo copiar el enlace",
  "projects.members_load_error": "Error al cargar miembros",
  "projects.member_revoke_error": "Error al revocar miembro",
  "projects.member_revoked": "Acceso revocado a {{name}}",
  "projects.exclusions_load_error": "Error al cargar exclusiones",
  "projects.exclusion_revert_error": "Error al revertir la exclusi\xF3n",
  "projects.exclusion_reincluded": "Contenido re-incluido",
  "projects.trash_load_error": "Error al cargar la papelera",
  "projects.trash_restore_error": "Error al restaurar el archivo",
  "projects.trash_restored": "Restaurado en {{path}}",
  "projects.trash_delete_error": "Error al eliminar el archivo",
  "projects.trash_deleted": "Archivo eliminado definitivamente",
  "projects.snapshots_load_error": "Error al cargar las instant\xE1neas",
  "projects.snapshot_create_error": "Error al crear la instant\xE1nea",
  "projects.snapshot_created": "Instant\xE1nea creada",
  "projects.snapshot_created_named": "Instant\xE1nea creada: {{name}}",
  "projects.snapshot_restore_error": "Error al restaurar la instant\xE1nea",
  "projects.snapshot_restored": "Instant\xE1nea restaurada",
  "projects.snapshot_restored_named": "Instant\xE1nea restaurada (copia de seguridad: {{name}})",
  "projects.snapshot_delete_error": "Error al eliminar la instant\xE1nea",
  "projects.snapshot_deleted": "Instant\xE1nea eliminada",
  "projects.contact_not_found": "Contacto no encontrado",
  "projects.pick_project_to_invite": "Elige un proyecto para invitar a esta persona",
  "projects.server_contact_info": "Este contacto ya es un colaborador alojado en el servidor",
  "projects.select_project_to_invite": "Selecciona un proyecto para invitar",
  "projects.no_network_address": "No hay direcci\xF3n de red para este contacto; no se puede enviar la invitaci\xF3n.",
  "projects.invite_prepared": "Invitaci\xF3n preparada: tu contacto la ver\xE1 al despertar.",
  "projects.invite_delivered": "Invitaci\xF3n entregada al colaborador; aparecer\xE1 en sus Pendientes al despertar.",
  "projects.invite_create_error": "Error al invitar: {{message}}",
  "projects.syncing_owner": "Sincronizando con el propietario.",
  "projects.role_own_badge": "Propio",
  "projects.role_remote_badge": "Remoto",
  "projects.no_activity": "Sin actividad",
  "projects.force_send": "Forzar env\xEDo",
  "projects.review_changes_n": "Revisar {{count}} cambio{{plural}}",
  "projects.no_pending_changes_short": "Sin cambios pendientes",
  "projects.pending_changes_count": "Cambios pendientes: {{count}}",
  "projects.sync_now": "Sincronizar ahora",
  "projects.revoked_label": "Revocado",
  "projects.no_name_label": "sin nombre",
  "projects.receive_changes": "Recibir cambios",
  "projects.backups": "Copias de seguridad",
  "projects.remove_remote_project": "Quitar proyecto remoto",
  "projects.review_incoming_n": "Revisar {{count}} cambio{{plural}} entrante{{plural}}",
  "projects.no_incoming_changes": "Sin cambios entrantes",
  "projects.incoming_changes_count": "Cambios entrantes: {{count}}",
  "projects.in_network": "En la red",
  "projects.in_contacts": "En contactos",
  "projects.people_group": "Personas",
  "projects.request_sent_waiting": "Solicitud:",
  "projects.request_sent_waiting_detail": "enviada \xB7 esperando que el contacto la acepte",
  "projects.view_contact_activity": "Ver actividad de este contacto",
  "projects.edit_name": "Editar nombre",
  "projects.more_info": "M\xE1s informaci\xF3n",
  "projects.only_owner_transfer_crown": "Solo el propietario puede transferir la corona",
  "projects.already_contact_name": "Ya es contacto: {{name}}",
  "projects.project_blocked_owner_banner": "Proyecto bloqueado por el propietario",
  "projects.must_sync_to_continue": "debes sincronizar para continuar.",
  "projects.locked_collab_tooltip": "Los colaboradores no pueden enviar cambios hasta que sincronices",
  "projects.locked_badge_text": "Bloqueado",
  "projects.contact_fallback": "contacto",
  "projects.open_folder": "Abrir carpeta",
  "projects.no_location_assigned": "Sin ubicaci\xF3n asignada",
  "projects.sync_error": "Error al sincronizar: {{message}}",
  "projects.persistent_load_error": "Error al cargar los recursos persistentes",
  "projects.persistent_mark_error": "Error al marcar como persistente",
  "projects.persistent_unmark_error": "Error al quitar la protecci\xF3n",
  "projects.persistent_unmark_error_toast": "Error al quitar protecci\xF3n",
  "projects.not_yet_exists": "Todav\xEDa no existe: la crear\xE1s al mover la carpeta a mano.",
  "projects.empty_title": "Sin proyectos todav\xEDa",
  "projects.empty_hint": "Crea un proyecto local o \xFAnete a uno remoto con un token de invitaci\xF3n.",
  "projects.unlock_title": "Desbloquear proyecto",
  "projects.lock_title": "Bloquear proyecto",
  "projects.no_peers": "No hay otros PCs detectados en la red.",
  "projects.no_peers_hint": "Aseg\xFArate de que los otros equipos est\xE9n encendidos y en la misma red local.",
  "projects.locked_badge": "Bloqueado",
  "projects.lock_badge": "Bloquear",
  "projects.on_server": "En servidor",
  "projects.on_server_title": "Proyecto en servidor: clic para pasarlo a local",
  "projects.server_available_title": "Servidor disponible: clic para alojar este proyecto",
  "projects.force_send_title": "Forzar env\xEDo (disponible aunque el proyecto est\xE9 bloqueado)",
  "projects.force_sync_confirm": "\xBFEnviar los cambios al colaborador? Los recibir\xE1 en su pr\xF3xima sincronizaci\xF3n.",
  "projects.delete_confirm": '\xBFEliminar el proyecto "{{name}}"? Esta acci\xF3n no se puede deshacer.',
  "projects.no_members": "No hay miembros",
  "projects.leave_confirm": "\xBFAbandonar este proyecto? Perder\xE1s el acceso a sus archivos.",
  "projects.send_changes_confirm": "\xBFEnviar los cambios no persistentes de este proyecto a {{name}} para revisi\xF3n?",
  "projects.send_changes_title": "Enviar cambios",
  "projects.invite_delete_confirm": "Esta acci\xF3n retirar\xE1 la invitaci\xF3n de la lista. Si alguien ya la ten\xEDa, el enlace dejar\xE1 de funcionar.",
  "projects.are_you_sure": "\xBFEst\xE1s seguro?",
  "projects.delete_invite_action": "Borrar invitaci\xF3n",
  "projects.no_exclusions": "No hay exclusiones activas.",
  "projects.reinclude_confirm": "\xBFRe-incluir este contenido? Volver\xE1 a pasar por revisi\xF3n en el pr\xF3ximo push.",
  "projects.trash_empty": "La papelera est\xE1 vac\xEDa.",
  "projects.trash_purge_confirm": "\xBFEliminar este archivo definitivamente? No se puede deshacer.",
  "projects.snapshots_empty": "No hay instant\xE1neas todav\xEDa.",
  "projects.snapshot_create_confirm": "Crear una instant\xE1nea copia todo el \xE1rbol del proyecto y puede tardar un rato en proyectos grandes. \xBFContinuar?",
  "projects.snapshot_restore_confirm": "Restaurar esta instant\xE1nea reemplaza el \xE1rbol actual; antes se guarda una copia de seguridad autom\xE1tica. \xBFContinuar?",
  "projects.snapshot_delete_confirm": "\xBFEliminar esta instant\xE1nea? No se puede deshacer.",
  "projects.invite_project_title": "Invitar a Proyecto",
  "projects.pick_project_placeholder": "Elige un proyecto\u2026",
  "projects.project_fallback": "Proyecto {{id}}",
  "projects.ping_one": "Cambios nuevos del propietario \u2014 1 archivo pendiente",
  "projects.ping_many": "Cambios nuevos del propietario \u2014 {{count}} archivos pendientes",
  "projects.no_protected_resources": 'No hay recursos protegidos. Selecciona una carpeta y usa el bot\xF3n "Reglas" para marcarla.',
  "projects.project_file_kind": "Archivo de proyecto",
  "projects.persistent_load_hint": "Puede ser un problema temporal de conexi\xF3n.",
  "projects.mark_persistent_confirm": "\xBFMarcar {{path}} como {{kind}}? El contenido llegar\xE1 autom\xE1ticamente al colaborador, sin revisi\xF3n archivo a archivo.",
  "projects.unmark_persistent_confirm": "\xBFQuitar protecci\xF3n de {{path}}?",
  "projects.send_server_blocked_aria": "Env\xEDo a servidor bloqueado",
  "projects.send_to_server_aria": "Enviar a servidor",
  "sync.conflict_title": "Conflicto detectado",
  "sync.conflict_resolve": "Resolver",
  "sync.conflict_diff": "Diff",
  "sync.conflict_keep_both": "Mantener ambos",
  "sync.conflict_overwrite": "Sobrescribir",
  "sync.conflict_resolution_aria": "Resoluci\xF3n de conflicto",
  "sync.conflict_resolved": "Conflicto resuelto",
  "sync.bulk_action_done": "Acci\xF3n completada",
  "sync.missing_media_more": " y {{count}} m\xE1s",
  "sync.missing_media_warning_one": "Este montaje usa {{count}} clip que no est\xE1 en la carpeta: {{names}}{{extra}}.",
  "sync.missing_media_warning_many": "Este montaje usa {{count}} clips que no est\xE1n en la carpeta: {{names}}{{extra}}.",
  "sync.missing_clips_title": "Faltan clips en la carpeta",
  "sync.send_anyway": "Enviar de todos modos",
  "sync.cancel_add_clips_first": "Cancelar (a\xF1adir clips primero)",
  "sync.cancel_send": "Cancelar env\xEDo",
  "sync.cancel_download": "Cancelar descarga",
  "sync.cancel_transfer": "Cancelar transferencia",
  "sync.send_now": "Enviar ahora",
  "sync.connecting": "Conectando...",
  "sync.transfer_in_progress_keep_open": "Transferencia en curso. Deja esta pantalla abierta hasta que termine.",
  "sync.review_changes_panel_if_different": "Revisa el panel de Cambios. Si el servidor tiene archivos distintos,",
  "sync.keep_your_changes_note": "dejar\xE1 una propuesta para que decidas si conservar tus cambios",
  "sync.review_before_continue": "Revisa antes de continuar.",
  "sync.force_sync_started": "Sincronizaci\xF3n forzada iniciada",
  "sync.server_unavailable_will_send_on_connect": "Servidor no disponible. Se enviar\xE1 al conectar.",
  "sync.could_not_start_send_retry": "No se pudo iniciar el env\xEDo. Int\xE9ntalo de nuevo.",
  "sync.cancel_transfer_in_progress": "Cancelar transferencia en curso",
  "sync.no_transfer_in_progress": "No hay ninguna transferencia en curso.",
  "sync.cancel_send_confirm": "Cancelar\xE1s el env\xEDo en curso.",
  "sync.cancel_download_confirm": "Cancelar\xE1s la descarga en curso.",
  "sync.transfer_canceled": "Transferencia cancelada",
  "sync.retry_download": "Reintentar descarga",
  "share.link_label": "Enlace para compartir",
  "share.create_token": "Crear token",
  "projects.invite_pick_prompt_before": "Vas a invitar a",
  "projects.invite_pick_prompt_after": ". Elige ahora el proyecto: la invitaci\xF3n apunta al proyecto que elijas, nunca a uno no compartido.",
  "projects.revoke_access_to": "Revocar acceso a",
  "projects.workspace_copies_aria": "Copias del espacio de trabajo",
  "projects.remove_remote_project_title": 'Quitar "{{name}}"',
  "projects.remote_project_fallback": "Proyecto remoto #{{id}}",
  "projects.remove_remote_project_body": "Se eliminar\xE1 todo el estado interno del proyecto",
  "projects.remove_remote_project_body2": "Tambi\xE9n se borrar\xE1n las carpetas internas .espejosync y .pending.",
  "projects.local_folder_label": "Carpeta local",
  "projects.remove_keep_files": "Quitar y conservar mis archivos",
  "projects.remove_and_park_folder": "Quitar y apartar tambi\xE9n la carpeta",
  "projects.remove_folder_park_hint": "La carpeta no se borra: se renombra junto a s\xED misma para que puedas recuperarla si te has equivocado.",
  "projects.project_number": "Proyecto #{{id}}",
  "roles.owner": "Propietario",
  "roles.collaborator": "Colaborador",
  "projects.change_location": "Cambiar ubicaci\xF3n",
  "projects.path_not_on_device_pick_suggestion": "Esa ruta no existe en este equipo. Elige una sugerencia de la lista.",
  "projects.server_blocked_unlock_to_send": "Proyecto bloqueado: desbloqu\xE9alo para enviarlo al servidor",
  "projects.server_send_blocked": "Env\xEDo a servidor bloqueado",
  "projects.server_available_click_to_host": "Servidor disponible: clic para alojar este proyecto",
  "projects.send_to_server": "Enviar a servidor",
  "projects.upload_to_custodian": "Subir a custodio",
  "projects.no_pending_changes": "Sin cambios pendientes",
  "projects.review_changes_count": "Revisar {{count}} cambios",
  "projects.review_change_one": "Revisar 1 cambio",
  "projects.pending_change_one": "Cambio pendiente: 1",
  "projects.review_incoming_changes_count": "Revisar {{count}} cambios entrantes",
  "projects.review_incoming_change_one": "Revisar 1 cambio entrante",
  "projects.incoming_change_one": "Cambio entrante: 1",
  "projects.add_pc_to_contacts": "Agregar este PC a tus contactos",
  "projects.add_contact": "A\xF1adir contacto",
  "projects.new_menu_contact": "Contacto",
  "projects.share_project_with_pc": "Compartir proyecto con este PC",
  "projects.share_project": "Compartir proyecto",
  "projects.contact_added_named": "Contacto agregado: {{name}}",
  "projects.new_contact": "nuevo contacto",
  "projects.path_copied_to_clipboard": "Ruta copiada al portapapeles: {{path}}",
  "projects.copy_path_manually": "Copia esta ruta manualmente:",
  "projects.locked_until_sync": "Los colaboradores no pueden enviar cambios hasta que sincronices",
  "projects.from_invitation": "De invitaci\xF3n",
  "projects.invitation_used_at": "usada {{when}}",
  "projects.send_non_persistent_for_review": "Enviar los cambios no persistentes de este proyecto a {{name}} para su revisi\xF3n",
  "projects.leave_project": "Abandonar proyecto",
  "projects.copy_invite_link": "Copiar enlace de invitaci\xF3n",
  "projects.copy_link": "Copiar enlace",
  "projects.delete_pending_invitation": "Borrar esta invitaci\xF3n pendiente",
  "projects.user_generic": "usuario",
  "projects.pending_inclusion": "Pendientes de inclusi\xF3n",
  "projects.include_member": "Incluir este miembro",
  "projects.include": "Incluir",
  "projects.exclude_member_reason": "No incluir; rechaza este cambio con motivo",
  "projects.exclude": "No incluir",
  "projects.user_from_your_projects": "Usuario de tus proyectos",
  "projects.reinclude": "Re-incluir",
  "projects.invite_to_name": "Invitar a {{name}}",
  "projects.syncing_with_owner": "Sincronizando con el propietario...",
  "projects.auto_sync_enabled": "Auto-sincronizaci\xF3n activada",
  "projects.copy_path": "Copiar ruta",
  "projects.could_not_open_folder_path": "No se pudo abrir la carpeta. La ruta es:",
  "projects.open_from_finder": 'Abre el archivo "EspejoSync" desde Finder.',
  "join.submit": "Unirse",
  "network.status_title": "Estado de Red",
  "network.mode_label": "Modo:",
  "network.state_label": "Estado:",
  "placeholders.project_path": "C:\\Proyectos\\MiProyecto",
  "placeholders.project_path_local": "C:\\Proyectos\\MiProyectoLocal",
  "placeholders.project_path_drive": "D:\\Proyectos\\MiProyecto",
  "sync.conflict_loading_diff": "Cargando diff...",
  "sync.conflict_diff_error": "Error cargando diff",
  "sync.conflict_diff_no_content": "El servidor no devolvi\xF3 contenido para comparar.",
  "sync.conflict_diff_unknown": "Formato de comparaci\xF3n no reconocido.",
  "sync.conflict_diff_unexpected": "Error inesperado.",
  "sync.conflict_diff_load_failed": "No se pudo cargar el diff",
  "sync.conflict_error_prefix": "Error: {{message}}",
  "sync.owner_conflict_title": "Conflicto con un cambio entrante",
  "sync.owner_merge_manual": "Merge manual",
  "sync.owner_merge_label": "Resultado de la fusi\xF3n (p\xE9galo y ed\xEDtalo aqu\xED):",
  "sync.owner_merge_hint": "Se guardar\xE1 una copia de seguridad de tu versi\xF3n actual antes de escribir.",
  "sync.owner_keep_mine": "Mantener la m\xEDa",
  "sync.owner_accept_theirs": "Aceptar la del colaborador",
  "sync.owner_save_merge": "Guardar merge manual",
  "sync.processing": "Procesando...",
  "sync.accept_all": "Aceptar",
  "sync.reject_all": "Rechazar",
  "sync.accept_all_note_accept": " Los cambios en conflicto conservar\xE1n tu versi\xF3n local (copia de seguridad).",
  "sync.accept_all_note_reject": " Los archivos entrantes en conflicto no se descargar\xE1n.",
  "sync.change_accepted": "Cambio aceptado",
  "sync.change_accepted_pending": "Cambio aceptado (pendiente en el \xE1rbol)",
  "sync.change_rejected": "Cambio rechazado",
  "sync.download_done": "Descarga completada",
  "sync.download_pending": "Descarga recibida (pendiente de confirmaci\xF3n)",
  "sync.relocate_paste_path": "Pega la nueva ruta donde mover\xE1s la carpeta",
  "sync.relocate_saved_closing": "Ubicaci\xF3n guardada. Cerrando la app para que muevas la carpeta\u2026",
  "sync.remote_removed_quarantined": "Proyecto quitado. La carpeta se ha apartado a: {{path}}",
  "sync.remote_removed": "Proyecto quitado y estado interno eliminado",
  "sync.remote_remove_error": "Error al quitar el proyecto remoto",
  "sync.accepting_invite_server": "Aceptando invitaci\xF3n en carpeta de datos del servidor...",
  "sync.accepting_contact": "Aceptando solicitud de contacto...",
  "sync.project_added": "Proyecto a\xF1adido",
  "sync.contact_accepted": "Solicitud aceptada",
  "sync.contact_rejected": "Solicitud rechazada",
  "sync.server_only_action": "Error: esta funci\xF3n solo est\xE1 disponible en modo servidor",
  "sync.accept_shared_title": "Aceptar proyecto compartido",
  "sync.accept_shared_msg": '"{project}" fue compartido por {from}. Elige la carpeta local donde guardarlo.',
  "sync.other_instance": "otra instancia",
  "sync.reject_invite_confirm": "\xBFRechazar esta invitaci\xF3n?",
  "sync.local_folder_required": "Debes indicar una carpeta local",
  "sync.request_sent_label": "Solicitud enviada",
  "sync.new_invite_label": "Nueva invitaci\xF3n",
  "sync.contact_request_accepted": "Tu contacto acept\xF3 la solicitud: ya est\xE1 verificado",
  "sync.contact_request_rejected": "Tu contacto rechaz\xF3 la solicitud",
  "sync.resolve_membership_error": "Error al resolver la membres\xEDa",
  "sync.resolve_membership_failed": "No se pudo resolver la membres\xEDa",
  "sync.member_included": "Miembro incluido; el cambio sigue pendiente",
  "sync.member_excluded": "Miembro no incluido; cambio rechazado",
  "changes.preview_open_error": "No se pudo abrir el archivo",
  "changes.preview_load_error": "No se pudo cargar la vista previa",
  "changes.unconfirmed_state": "Pendiente de decisi\xF3n de la autoridad",
  "changes.save_copy_all": "Guardar copia de todo",
  "changes.save_copy": "Guardar copia",
  "changes.open": "Abrir",
  "changes.open_external_title": "Abrir con la aplicaci\xF3n del sistema",
  "changes.invalid_open": "Cambio no v\xE1lido para abrir",
  "changes.opened_external": "Archivo abierto con la aplicaci\xF3n del sistema",
  "changes.preview_unavailable": "Vista previa no disponible",
  "changes.preview_unavailable_body": "Este archivo no se puede previsualizar dentro de la aplicaci\xF3n. Puedes abrirlo con la aplicaci\xF3n del sistema.",
  "changes.invalid_preview": "Cambio no v\xE1lido para previsualizar",
  "changes.preview_title": "Vista previa del archivo",
  "changes.preview_aria": "Vista previa del archivo {{name}}",
  "changes.preview_change_title": "Vista previa del cambio",
  "changes.panel_unavailable": "Error: Panel de Cambios no disponible",
  "changes.transfer_crown_title": "Transferir la corona",
  "changes.transfer_crown_confirm": "\xBFTransferir la corona a {{name}}?",
  "changes.transfer_crown_body": "PERDER\xC1S CONTROL TOTAL del proyecto. \xBFConfirmar?",
  "changes.transfer_crown_yes": "S\xED, transferir",
  "changes.row_not_in_matrix": "Fila {{n}} ya no est\xE1 en la matriz; recarga los cambios",
  "changes.kind_deletion": "Eliminaci\xF3n",
  "changes.kind_modification": "Modificaci\xF3n",
  "changes.desc_default": "El cambio se aplica al proyecto; el otro lado lo recibe en su pr\xF3xima sincronizaci\xF3n.",
  "changes.desc_modification": "La versi\xF3n existente se reemplaza por la entrante.",
  "changes.desc_revert": "Se vuelve a la versi\xF3n anterior a este cambio.",
  "changes.desc_force_accept": "El cambio se aplica sin esperar a la pr\xF3xima sincronizaci\xF3n.",
  "changes.owner_context_collaborator": "Como colaborador, el propietario decidir\xE1 sobre este cambio; tu acci\xF3n queda registrada y la decisi\xF3n final es suya.",
  "changes.owner_context_owner": "Como propietario decides sobre la cola de revisi\xF3n: la acci\xF3n se aplica y el colaborador la recibe al sincronizar.",
  "changes.no_active_project": "Sin proyecto activo",
  "changes.no_change_row_pending": "Sin cambios: la fila sigue pendiente",
  "changes.unsupported_action": "Acci\xF3n no soportada: {{action}}",
  "changes.queue_empty": "Cola vac\xEDa: sin cambios pendientes",
  "changes.invalid_transfer_target": "Colaborador no v\xE1lido para transferir la corona",
  "changes.preview_load_http_error": "No se pudo cargar la vista previa (HTTP {{status}})",
  "changes.preview_read_error": "No se pudo leer la vista previa",
  "changes.load_matrix_error": "Error al cargar la matriz de decisiones",
  "changes.run_action_error": "Error al ejecutar acci\xF3n",
  "changes.transfer_crown_error": "Error al transferir la corona",
  "changes.filter_all": "Todos",
  "changes.filter_conflicts": "Conflictos",
  "changes.filter_pending": "Pendientes",
  "changes.filter_history": "Historial",
  "changes.filter_crown": "Corona",
  "changes.no_pending": "Sin cambios pendientes",
  "changes.no_filter_match": "No hay cambios para este filtro.",
  "changes.rejection_reason_label": "Motivo de rechazo",
  "changes.send_note_label": "Nota de env\xEDo",
  "changes.conflict": "Conflicto",
  "changes.ownership_transfer": "Transferencia de propiedad",
  "changes.keep_both_versions_note": "Se conservan las dos versiones sin sobrescribir ninguna.",
  "changes.no_actions_available": "Este cambio no tiene acciones disponibles desde tu lado.",
  "changes.close_detail": "Cerrar detalle",
  "changes.reject_consequence": "El cambio se descarta: no se aplica y sale de la cola.",
  "changes.kind_upload": "Subida",
  "changes.no_changes": "Sin cambios",
  "changes.no_pending_project": "No hay cambios pendientes en este proyecto",
  "changes.empty_hint_owner": "Cuando haya cambios de tus colaboradores aparecer\xE1n aqu\xED.",
  "changes.only_read_hint": "Vista de solo lectura: los cambios que enviaste aparecer\xE1n aqu\xED para que veas su estado.",
  "changes.select_all": "Seleccionar todo",
  "changes.selected_count": "{{count}} seleccionados",
  "changes.bulk_hint_owner": "Para aplicar: decide por fila, o marca varias y usa los botones de abajo.",
  "changes.clear_selection": "Limpiar",
  "changes.role_owner": "Propietario",
  "changes.role_collaborator": "Colaborador",
  "changes.role_you_owner": "T\xFA (Propietario actual)",
  "changes.choose_collaborator": "Elegir colaborador...",
  "changes.select_new_owner": "Seleccionar nuevo propietario",
  "changes.transfer_ownership_row_title": "Transferir propiedad del proyecto",
  "changes.offered": "Ofrecida",
  "changes.transfer_btn": "Transferir",
  "changes.col_file": "Archivo",
  "changes.col_you": "T\xFA",
  "changes.col_state": "Estado",
  "changes.col_actions": "Acciones",
  "changes.decision_registered": "Cambio registrado: {{state}}",
  "changes.decision_registered_custodian": "Cambio registrado por el custodio",
  "changes.crown_transferred": "Corona transferida a {{name}}",
  "common.saving": "Guardando\u2026",
  "projects.rule_remove": "Quitar regla",
  "projects.collaborator_rules_title": "Restricciones por colaborador",
  "projects.collaborator_rules_hint": "Define qu\xE9 puede sincronizar cada colaborador. Las reglas se eval\xFAan en el servidor antes de aceptar cambios.",
  "projects.collaborator_rules_select": "Colaborador",
  "projects.collaborator_rules_kind": "Tipo de restricci\xF3n",
  "projects.collaborator_rules_value": "Valor",
  "projects.collaborator_rules_add": "A\xF1adir restricci\xF3n",
  "projects.collaborator_rules_none": "Sin restricciones para este colaborador.",
  "projects.collaborator_rules_empty": "No hay colaboradores en este proyecto.",
  "projects.collaborator_rule_deny_ext": "Extensi\xF3n prohibida",
  "projects.collaborator_rule_max_size": "Tama\xF1o m\xE1ximo (MB)",
  "projects.collaborator_rule_deny_folder": "Carpeta prohibida",
  "projects.collaborator_rule_value_ext_placeholder": ".prproj",
  "projects.collaborator_rule_value_size_placeholder": "1024",
  "projects.collaborator_rule_value_folder_placeholder": "footage/raw",
  "projects.collaborator_rule_saved_error": "No se pudo guardar la restricci\xF3n.",
  "projects.collaborator_rule_delete_error": "No se pudo eliminar la restricci\xF3n.",
  "projects.collaborator_rule_max_size_hint": "MB",
  "transfer.project_fallback": "Proyecto {{id}}",
  "transfer.source_server": "servidor",
  "transfer.source_bridge": "bridge",
  "transfer.source_sync": "sync",
  "transfer.source_inbox": "bandeja",
  "transfer.source_upload": "carga",
  "transfer.source_download": "descarga",
  // join (24.17-04)
  "join.title": "EspejoSync \u2014 Espejos que se miran | Unirse a Proyecto",
  "join.subtitle": "Unirse a Proyecto",
  "join.token_detected_info": "Se ha detectado un token de invitaci\xF3n en la URL.",
  "join.token_detected_label": "Token detectado",
  "join.how_to_title": "Para unirte al proyecto:",
  "join.step_open": "Abre tu propia instancia de EspejoSync",
  "join.step_go": "Ve a Mis Proyectos > Unirse a Proyecto",
  "join.step_paste": "Pega este token",
  "join.copy_token": "Copiar token",
  "join.copy_feedback_copied": 'Token copiado. Abre tu instancia de EspejoSync y p\xE9galo en "Unirse a Proyecto".',
  "join.copy_feedback_manual": "No se pudo copiar autom\xE1ticamente. Selecciona el token y c\xF3pialo manualmente.",
  "join.no_token_intro": "No se detect\xF3 ning\xFAn token de invitaci\xF3n en la URL.",
  "join.no_token_help": "Para unirte a un proyecto, pide al propietario el token de invitaci\xF3n y p\xE9galo en tu instancia de EspejoSync en",
  "join.no_token_target": "Mis Proyectos > Unirse a Proyecto",
  // network (24.17-04)
  "network.status_lan_ok": "Conectado (LAN)",
  "network.status_lan_no_ip": "Solo LAN (sin IP)",
  "network.status_tailcat_ok": "Conectado (Tailcat)",
  "network.status_tailcat_reconnecting": "Tailcat: Reconectando...",
  "network.status_relay_ok": "Conectado (Relay)",
  "network.status_relay_no_connection": "Relay: Sin conexi\xF3n",
  "network.status_unknown": "Desconocido",
  "network.reason_checked_locally": "comprobado localmente",
  "network.reason_local_route_available": "ruta local disponible",
  "network.warn_plain_http": "Est\xE1s en HTTP plano: cualquiera en tu red local puede leer el tr\xE1fico. Activa HTTPS en Configuraci\xF3n.",
  "network.warn_tunnel_cleartext": "T\xFAnel activo sin HTTPS: tus credenciales viajan en claro hasta el relay. Activa HTTPS.",
  "network.warn_derp_limited": "Conexi\xF3n Tailcat limitada (DERP con l\xEDmite): la velocidad puede ser baja. \xDAsalo para colaborar, no para video pesado.",
  "network.share_state_pending": "Pendiente",
  "network.share_state_accepted": "Aceptado",
  "network.share_state_rejected": "Rechazado",
  "network.share_state_sent": "Solicitud enviada",
  "network.share_unknown_origin": "origen desconocido",
  "network.contact_request": "Solicitud de contacto",
  "network.accept_request": "Aceptar solicitud",
  "network.reject_request": "Rechazar solicitud",
  "network.share_from": "De:",
  "network.project_fallback": "Proyecto",
  "network.accept_invite": "Aceptar invitaci\xF3n",
  "network.reject_invite": "Rechazar invitaci\xF3n",
  "network.server_active": "Servidor activo",
  "network.invite_host_manual": 'Puesto a mano: los colaboradores usan "{{host}}".',
  "network.invite_host_auto": 'Autom\xE1tico: ahora mismo "{{host}}". Si usas Tailscale y necesitas una URL fija, escribe aqu\xED el hostname del tailnet (p.ej. maquina.tailnet.ts.net).',
  "network.invite_host_lan_only": "Solo aplica en modo LAN (sin t\xFAnel de internet activo).",
  "network.active": "Activo",
  "network.tailcat_stopped_same_address": "Detenido (misma direcci\xF3n)",
  "network.inactive": "Inactivo",
  "network.stop": "Detener",
  "network.start": "Iniciar",
  "network.error_prefix": "Error: {{message}}",
  "network.tailcat_active_hint": "Tailcat activo: la ruta se elige autom\xE1ticamente desde la invitaci\xF3n firmada.",
  "network.tailcat_create_hint": "Crea un t\xFAnel Tailcat embebido (sin cuenta, sin instalaci\xF3n) para permitir la colaboraci\xF3n desde Internet.",
  "network.error": "Error de red",
  "network.healthy": "Saludable",
  "network.unhealthy": "Con problemas",
  "network.status_updated": "Estado actualizado",
  "network.tunnel_disconnected_lan_fallback": "T\xFAnel desconectado: ahora se usa la ruta LAN. Para volver a Internet, inicia el t\xFAnel desde Conexi\xF3n.",
  "network.tunnel_disconnect_error": "Error al desconectar el t\xFAnel",
  "network.regenerate_tls_confirm": "\xBFRegenerar certificado TLS? Esto invalida invitaciones firmadas con cert_fp y las CAs instaladas; tendr\xE1s que volver a compartir el enlace/instalar la CA.",
  "network.regenerating": "Regenerando...",
  "network.tls_regenerated": "Certificado TLS regenerado",
  "network.unknown_error": "desconocido",
  "network.ca_unavailable_tls_disabled": "CA no disponible (TLS deshabilitado)",
  "network.ca_download_failed": "No se pudo descargar CA",
  "network.ca_downloaded": "CA descargado como ca.pem",
  "network.ca_download_error": "Error descargando CA: {{message}}",
  "network.cert_key_required": "Certificado y clave son requeridos",
  "network.cert_pem_format_error": "El certificado debe comenzar con -----BEGIN CERTIFICATE-----",
  "network.key_pem_format_error": "La clave privada debe comenzar con -----BEGIN PRIVATE KEY----- o -----BEGIN RSA PRIVATE KEY-----",
  "network.saving": "Guardando...",
  "network.custom_certs_saved_restart": "Certificados personalizados guardados. Reinicia el servidor para aplicar.",
  "network.could_not_save": "No se pudo guardar",
  "network.rules_ok": "Reglas OK",
  "network.rules_missing": "Sin reglas",
  "network.profile_private_ok": "Privada (OK)",
  "network.profile_public_warning": "P\xFAblica (puede bloquear)",
  "network.profile_domain": "Dominio",
  "network.unknown": "Desconocido",
  "network.admin_ok": "Admin (OK)",
  "network.not_admin": "No admin",
  "network.discovery_active": "Activo (multicast + broadcast + HTTP)",
  "network.firewall_hint_add_rule": 'Pulsa "Agregar Regla Firewall" para permitir conexiones entrantes.',
  "network.firewall_hint_no_admin_intro": "No tienes permisos de admin. Opciones:",
  "network.firewall_hint_no_admin_option1": '1. Cierra el programa, haz clic derecho > "Ejecutar como administrador" y pulsa el bot\xF3n.',
  "network.firewall_hint_no_admin_option2": "2. O manualmente en cmd como admin: ",
  "network.firewall_hint_configured": 'Firewall configurado correctamente. Si el colaborador no conecta, revisa que ambos est\xE9n en la misma red y que la red sea "Privada".',
  "network.readiness.tls_active": "TLS activo",
  "network.readiness.ca_installed": "Certificado CA instalado",
  "network.readiness.firewall_rules_exist": "Reglas de firewall",
  "network.readiness.invite_url_ok": "Enlace de invitaci\xF3n",
  "network.readiness.lan_ip": "IP local visible",
  "network.readiness.domain_configured": "Dominio propio configurado",
  "network.readiness.domain_expiring": "Dominio por renovar (< 120 d\xEDas)",
  "network.readiness.domain_expired": "Dominio expirado",
  "network.readiness.frp_port_ok": "Puerto 7000 accesible",
  "network.readiness.frp_port_fail": "Puerto 7000 no accesible",
  "network.readiness.cf_credentials_ok": "Credenciales v\xE1lidas",
  "network.readiness.cf_credentials_missing": "Falta credentials.json",
  "network.ca_status.installed": "instalado",
  "network.ca_status.skipped": "no aplica",
  "network.ca_status.failed": "fall\xF3 \u2014 reintentar",
  "network.ca_status.installing": "instalando\u2026",
  "network.readiness_check_failed": "No se pudo comprobar el estado",
  "network.readiness_ready_title": "Listo para colaborar",
  "network.readiness_missing_title": "Faltan pasos",
  "network.readiness_ready_summary": "El nodo puede recibir colaboraciones.",
  "network.readiness_missing_prefix": "Falta: ",
  "network.readiness_restart_https": "Reinicia EspejoSync para aplicar el cambio de HTTPS.",
  "network.readiness_admin_hint": 'Las reglas de firewall no se aplicaron autom\xE1ticamente: ejecuta la app como administrador o usa "Agregar Regla Firewall".',
  "network.firewall_setup_ok": "Firewall configurado autom\xE1ticamente.",
  "network.firewall_setup_needs_admin": "El setup autom\xE1tico de firewall requiere permisos de administrador.",
  "network.firewall_setup_error": "El intento autom\xE1tico de configurar el firewall fall\xF3. Agrega la regla manualmente.",
  "network.https_enable_restart": "HTTPS se activar\xE1 al reiniciar EspejoSync.",
  "network.https_disable_restart": "HTTPS se desactivar\xE1 al reiniciar EspejoSync.",
  "network.https_config_updated": "Configuraci\xF3n HTTPS actualizada.",
  "network.lan_mode_share_url": "Modo LAN (por defecto). Tu URL para compartir:\n{{url}}",
  "network.firewall_needs_admin_hint": "Ejecuta como administrador y vuelve a intentarlo.",
  "network.firewall_rules_add_failed": "No se pudieron agregar las reglas de firewall:\n\n{{hint}}",
  "network.firewall_rule_added": "Regla de firewall agregada en el puerto {{port}}.\nEl colaborador ya deber\xEDa poder conectarse.",
  "network.tunnel_stopped_lan": "T\xFAnel detenido. Has vuelto a modo LAN.",
  "network.tunnel_started_waiting_url": "T\xFAnel iniciado. Esperando la URL (puede tardar unos segundos)... vuelve a la pesta\xF1a Red en unos instantes.",
  "network.named_tunnel_started": "T\xFAnel nombrado iniciado: {{url}}",
  "network.frp_tunnel_waiting_url": "T\xFAnel FRP iniciado. Esperando la URL del servidor...",
  "network.named_tunnel_saved": "T\xFAnel nombrado guardado. Ya puedes pulsar Exponer servidor.",
  "network.named_tunnel_cleared": "Volviste al t\xFAnel quick (URL aleatoria trycloudflare.com)",
  "network.relay_started": "Relay iniciado. Comparte token y dominio base con tus colaboradores.",
  "network.relay_stopped": "Relay detenido.",
  "network.invite_host_updated": "Host de invitaci\xF3n actualizado.",
  "network.tailcat_started": "T\xFAnel Tailcat iniciado. La direcci\xF3n se incluye en las nuevas invitaciones.",
  "network.tailcat_stopped": "T\xFAnel Tailcat detenido (la direcci\xF3n sigue siendo la misma para los colaboradores).",
  "network.no_tailcat_address": "Sin direcci\xF3n tailcat",
  "network.tailcat_address_copied": "Direcci\xF3n tailcat copiada",
  "network.tailcat_address_copy_error": "No se pudo copiar la direcci\xF3n tailcat",
  "network.relay_disabled": "desactivado",
  "network.relay_dns_warning_title": "Aviso DNS",
  "network.relay_dns_warning_line1": "El dominio",
  "network.relay_dns_warning_line1b": "Verifica que apunte al servidor de esta m\xE1quina (registro A/AAAA), si no los colaboradores no podr\xE1n llegar al relay.",
  "network.relay_dns_warning_line2": "Comprueba que el wildcard (*.<dominio>) apunte tambi\xE9n a esta m\xE1quina y que los puertos 7000 y 80 est\xE9n abiertos en router/firewall: sin ellos los colaboradores no llegar\xE1n al relay.",
  "network.relay_active": "Relay activo",
  "network.relay_base_domain": "Dominio base",
  "network.relay_configured_pending": "Relay configurado y pendiente de iniciar.",
  "network.relay_additional_ports": "adicionales",
  "network.relay_expose_warning": "Este relay expone estos puertos a Internet. Solo contin\xFAa si sabes lo que haces.",
  "network.relay_ports_label": "Puertos",
  // files (24.17-05)
  "files.empty_folder": "Carpeta vac\xEDa",
  "files.empty_folder_hint": "Crea una carpeta para empezar.",
  "files.new_folder": "Nueva carpeta",
  "files.view_mode_grid": "Vista de cuadr\xEDcula",
  "files.view_mode_list": "Vista de lista",
  "files.sort_by": "Ordenar por",
  "files.sort_name_asc": "Nombre (A-Z)",
  "files.sort_name_desc": "Nombre (Z-A)",
  "files.sort_size_asc": "Tama\xF1o (menor)",
  "files.sort_size_desc": "Tama\xF1o (mayor)",
  "files.sort_date_asc": "Fecha (antigua)",
  "files.sort_date_desc": "Fecha (reciente)",
  "files.rename": "Renombrar",
  "files.rename_prompt": "Nuevo nombre para {{name}}",
  "files.rename_error": "No se pudo renombrar",
  "files.rename_invalid": "El nombre no es v\xE1lido: no puede contener separadores de ruta ni caracteres prohibidos.",
  "files.rename_exists": "Ya existe un archivo o carpeta con ese nombre",
  "files.rename_success": "Renombrado",
  "files.select_row": "Seleccionar {{name}}",
  "files.filter_placeholder": "Filtrar por nombre\u2026",
  "files.filter_aria": "Filtrar archivos por nombre",
  "files.download": "Bajar",
  "files.copy_path": "Copiar ruta",
  "files.path_copied": "Ruta copiada",
  "files.path_copy_error": "No se pudo copiar la ruta",
  "files.open": "Abrir",
  "files.preview_title": "Vista previa",
  "files.preview_error": "No se pudo abrir la vista previa",
  "files.preview_unavailable": "Este tipo de archivo no se puede previsualizar aqu\xED.",
  "files.preview_meta_name": "Nombre",
  "files.preview_meta_size": "Tama\xF1o",
  "files.preview_meta_type": "Tipo",
  "files.preview_video_note": "La reproducci\xF3n de v\xEDdeo no est\xE1 disponible dentro de la aplicaci\xF3n.",
  "files.preview_video_unsupported": "Tu navegador no puede reproducir este v?deo aqu?. Usa Descargar.",
  "files.delete_short": "X",
  "files.load_error": "Error al cargar: {{message}}",
  "files.root": "Ra\xEDz",
  "files.up": "Subir",
  "files.up_parent_title": "Subir a carpeta padre",
  "files.type_folder": "Carpeta",
  "files.type_app": "Tipo",
  "files.overwritten": "Sobreescrito",
  "files.type_document": "Documento",
  "files.type_pdf": "PDF",
  "files.type_spreadsheet": "Hoja de c\xE1lculo",
  "files.type_image": "Imagen",
  "files.type_video": "V\xEDdeo",
  "files.type_audio": "Audio",
  "files.type_code": "C\xF3digo",
  "files.type_archive": "Archivo",
  "files.type_design": "Dise\xF1o",
  "files.type_project": "Proyecto",
  "files.type_executable": "Ejecutable",
  "files.type_database": "Base de datos",
  "files.type_log": "Log",
  "files.type_font": "Fuente",
  "files.type_file": "Archivo",
  "files.selected_count": "{{count}} seleccionado(s)",
  "files.selected_none": "0 seleccionados",
  "files.search_match_count": "{{matched}} de {{total}} archivo(s) coincide(n)",
  "files.none_selected": "No hay archivos seleccionados",
  "files.action_delete": "Eliminar",
  "files.action_mark_persistent": "Marcar como persistente",
  "files.action_mark_project_file": "Marcar como archivo de proyecto",
  "files.bulk_confirm_message": "\xBF{{action}} {{count}} elemento(s)?",
  "files.bulk_more": "\u2022 ... y {{count}} m\xE1s",
  "files.bulk_delete_title": "Confirmar eliminaci\xF3n en lote",
  "files.bulk_delete_placeholder": "Escribe ELIMINAR para confirmar",
  "files.persistent_files_title": "Archivos persistentes",
  "files.mark_persistent_title": "Marcar como persistente",
  "files.mark_action": "Marcar",
  "files.trash_title": "Papelera",
  "files.bulk_actions_aria": "Acciones en lote",
  "files.bulk_action_title": "Confirmar {{action}} en lote",
  "files.bulk_action_error": "Error en acci\xF3n en lote",
  "files.bulk_delete_success": "{{count}} elemento(s) eliminado(s) correctamente",
  "files.bulk_update_success": "{{count}} elemento(s) actualizado(s) correctamente",
  "files.bulk_failed": "{{count}} fallaron: {{reasons}}",
  "files.kind_persistent": "persistente",
  "files.kind_make_persistent": "Convertir a persistente",
  "files.kind_persistent_hint": "Un archivo persistente no se borra por error y se sincroniza siempre con el resto del proyecto.",
  "files.kind_project_file": "archivo de proyecto",
  "files.kind_make_project_file": "Marcar como archivo de proyecto",
  "files.kind_project_file_hint": "El archivo queda etiquetado como material del proyecto, visible para el resto de miembros.",
  "files.reason_not_found": "no encontrado",
  "files.reason_access_denied": "sin permiso",
  "files.reason_failed_mark": "no se pudo marcar",
  "files.reason_failed_delete": "no se pudo eliminar",
  "files.reason_internal_error": "error interno",
  "files.reason_unknown": "error desconocido",
  "files.none_match_search": "Ning\xFAn archivo seleccionado coincide con la b\xFAsqueda",
  "files.edit_summary_search": "{{candidates}} de {{selected}} archivo(s) seleccionado(s) coincide(n) con la b\xFAsqueda",
  "files.edit_summary": "{{count}} archivo(s) seleccionado(s)",
  "files.select_one": "Selecciona al menos un archivo",
  "files.bulk_edit_error": "Error al editar los archivos",
  "files.bulk_marked_success": "{{count}} archivo(s) marcado(s) como {{kind}}",
  "files.bulk_edit_failed_item": "{{path}}: {{reason}} \u2014 omitido",
  "files.bulk_edit_more": "; y {{count}} m\xE1s",
  "files.bulk_edit_failed": "{{count}} sin editar: {{details}}",
  "files.uploading": "Subiendo archivo(s)...",
  "files.transfer_title": "Transferencia",
  "files.upload_success": "Archivo(s) subido(s)",
  "files.upload_error": "Error al subir",
  "files.upload_connection_error": "Error de conexi\xF3n al subir",
  "files.mkdir_prompt": "Nombre de la nueva carpeta:",
  "files.mkdir_placeholder": "Nueva carpeta",
  "files.mkdir_error": "Error al crear carpeta",
  "files.delete_confirm": '\xBFEliminar "{{name}}"?',
  "files.delete_error": "Error al eliminar",
  // users (24.17-05)
  "users.identity_read_error": "No se pudo leer la identidad",
  "users.tailcat_required_for_contact_link": "Activa Tailcat antes de generar el enlace de contacto",
  "users.contact_link_copied": "Enlace de contacto copiado",
  "users.no_connected_users": "A\xFAn no tienes usuarios conectados",
  "users.direct_contact": "Contacto directo",
  "users.no_registered_users": "No hay usuarios registrados",
  "users.status_active": "Activo",
  "users.status_pending": "Pendiente",
  "users.delete": "Eliminar",
  "users.name_password_required": "Nombre y contrase\xF1a requeridos",
  "users.create_error": "Error al crear usuario",
  "users.delete_confirm": "\xBFEliminar este usuario?",
  "users.delete_error": "Error al eliminar",
  "users.no_projects": "Sin proyectos",
  "users.none": "Ninguno",
  "users.leave_project_title": "Desvincularse de este proyecto (el contacto se conserva)",
  "users.leave_project": "Desvincularse",
  "users.projects_they_own": "Proyectos de los que es propietario",
  "users.projects_they_access": "Proyectos a los que tiene acceso",
  "users.role_owner": "propietario",
  "users.role_collaborator": "colaborador",
  "users.owner_of_collab": "Propietario de (colaboro en ellos)",
  "users.collaborator_in": "Colaborador en (sus proyectos)",
  "users.this_project": "este proyecto",
  "users.revoke_hosted_confirm": "\xBFQuitar \xAB{{name}}\xBB del servidor?",
  "users.leave_shared_confirm": "\xBFDesvincularse de \xAB{{name}}\xBB? Dejar\xE1s de colaborar en este proyecto. El contacto se conserva.",
  "users.no_contact_address": "Sin direcci\xF3n de contacto: nada se ha tocado",
  "users.remote_project_not_found_local": "No se encontr\xF3 el proyecto remoto en esta instancia; nada se ha tocado",
  "users.multiple_remote_matches": "Varios proyectos coinciden; por seguridad, qu\xEDtalo desde Proyectos remotos",
  "users.verified": "verificado",
  "users.not_verified": "sin verificar",
  "users.identity_label": "Identidad:",
  "users.server_label": "Servidor:",
  "users.tailcat_label": "Tailcat:",
  "users.tailcat_configured": "Configurado",
  "users.tailcat_reveal": "Revelar",
  "users.tailcat_hide": "Ocultar",
  "users.tailcat_copied": "Direcci\xF3n Tailcat copiada",
  "users.tailcat_copy_failed": "No se pudo copiar la direcci\xF3n Tailcat",
  "users.collaborates_in": "Colabora en:",
  "users.invitable_to": "Invitable a:",
  "users.last_activity": "\xDAltima actividad:",
  "users.hosted_projects": "Proyectos alojados",
  "users.shared_projects": "Proyectos en com\xFAn",
  "users.network_and_address": "Red y direcci\xF3n",
  "users.contacts_count": "{{count}} contacto(s)",
  "users.no_contacts_yet": "No hay contactos todav\xEDa",
  "users.no_contacts_hint": "Se crean autom\xE1ticamente al aceptar invitaciones o unirse a proyectos.",
  "users.delete_mutual_contact": "Eliminar contacto mutuo",
  "users.load_contacts_error": "Error al cargar contactos",
  "users.load_contacts_hint": "Puede ser un problema temporal de conexi\xF3n.",
  "users.name_empty_warning": "El nombre no puede estar vac\xEDo",
  "users.name_updated": "Nombre actualizado",
  "users.save_error": "Error al guardar",
  "users.contact_saved_deferred": "Contacto guardado. A\xFAn no hay una direcci\xF3n alcanzable: la solicitud se enviar\xE1 cuando el contacto aparezca en tu red; para otra red, a\xF1\xE1delo con su enlace de servidor (incluye URL y t\xFAnel).",
  "users.this_server": "este servidor",
  "users.this_contact": "este contacto",
  "users.delete_mutual_confirm": "\xBFEliminar contacto en AMBOS lados? Se borrar\xE1n los proyectos sincronizados.{{suffix}}",
  "users.delete_mutual_title": "Eliminar contacto mutuo",
  "users.contact_deleted_synced": "Contacto y proyectos sincronizados eliminados",
  "users.affected_projects": "Proyectos afectados: {{names}}.",
  "users.delete_contact_title": "Eliminar contacto",
  "users.delete_contact_message": "\xBFQuieres eliminar este contacto de tu lista?",
  "users.delete_contact_confirm_title": "Confirmar eliminaci\xF3n",
  "users.delete_contact_confirm_message": "Eliminar este contacto cortar\xE1 la conexi\xF3n con TODOS los proyectos remotos compartidos con \xE9l.{{affected}}",
  "users.delete_confirm_action": "S\xED, eliminar",
  "users.contact_deleted": "Contacto eliminado",
  "users.profile_load_error": "Error al cargar el perfil",
  "users.default_name": "Usuario",
  "users.profile_updated": "Perfil actualizado",
  "users.profile_update_error": "Error al actualizar perfil",
  "users.sync_contacts_error": "Error al sincronizar contactos",
  "users.invalid_user_id": "ID de usuario inv\xE1lido",
  "users.contact_already_exists": "El contacto ya existe",
  "users.user_fallback": "Usuario {{suffix}}",
  "users.contact_saved_local_pending": "Contacto guardado localmente; la solicitud DID confirmar\xE1 el alta",
  "users.custodian_delete_not_confirmed": "El custodio no confirm\xF3 la eliminaci\xF3n del contacto",
  "users.delete_contact_error": "No se pudo eliminar el contacto",
  "users.custodian_rename_not_confirmed": "El custodio no confirm\xF3 el cambio de nombre",
  "users.rename_error": "No se pudo actualizar el nombre",
  "users.never": "Nunca",
  "users.active_now": "activo ahora",
  "users.minutes_ago": "hace {{count}} min",
  "users.hours_ago": "hace {{count}} h",
  "users.days_ago": "hace {{count}} d",
  "users.user_fallback_id": "Usuario {{id}}",
  "users.contact_rename_confirmed": "Nombre actualizado en el custodio",
  "users.contact_rename_local": "Nombre guardado localmente",
  "users.invalid_did_message": "Token de identidad inv\xE1lido. Pega el DID tal como aparece en el perfil, por ejemplo: {{example}}",
  "users.duplicate_did_named": "El contacto ya existe (\xAB{{name}}\xBB): se conserva en tu lista sin duplicados.",
  "users.duplicate_did": "El contacto ya existe: se conserva en tu lista sin duplicados.",
  "users.contact_request_sent_pending": "Solicitud de contacto enviada: el contacto aparecer\xE1 verificado cuando la acepte.",
  "users.contact_added": "Contacto agregado",
  "users.invite_delivery_failed": "no se pudo entregar la invitaci\xF3n",
  "users.contact_not_notified_manual": "El contacto no fue notificado; usa el enlace para invitar manualmente",
  "users.invite_error": "Error al invitar: {{message}}",
  "users.invite_sent_to_contact": "Invitaci\xF3n enviada al contacto",
  "users.member_added_to_project": "Miembro a\xF1adido al proyecto",
  "users.invite_general_lan_title": "Invitar o compartir un proyecto con este contacto en la red local",
  "users.invite_general_title": "Invitar a esta persona a un proyecto (elegir\xE1s el proyecto despu\xE9s)",
  "users.invite_created": "Invitaci\xF3n creada",
  "users.invite_create_error": "Error al crear invitaci\xF3n",
  "users.invite_link_copied": "Enlace copiado al portapapeles",
  "users.invite_link_copy_error": "No se pudo copiar el enlace al portapapeles",
  "users.invalid_token": "Token inv\xE1lido",
  "users.invite_accepted": "Invitaci\xF3n aceptada",
  "users.invite_accept_error": "Error al aceptar invitaci\xF3n",
  "users.reject_invite_title": "Rechazar invitaci\xF3n",
  "users.reject_invite_confirm": "\xBFEst\xE1s seguro de que quieres rechazar esta invitaci\xF3n?",
  "users.reject": "Rechazar",
  "users.invite_rejected": "Invitaci\xF3n rechazada",
  "users.invite_reject_error": "Error al rechazar invitaci\xF3n",
  "users.join_project_title": "Unirse a proyecto",
  "users.join_project_confirm": "\xBFQuieres unirte a este proyecto?",
  "users.join": "Unirse",
  "users.server_fallback": "Servidor",
  "users.from_server_suffix": "del servidor",
  // auth/shell/ui-helper (24.17-06)
  "auth.operator_default": "Operador",
  "common.hide": "Ocultar",
  "common.show": "Ver",
  "common.no_data": "No hay datos",
  "common.continue": "Continuar",
  "common.create": "Crear",
  "common.delete": "Eliminar",
  "common.remove": "Quitar",
  "common.server": "Servidor",
  "common.you": "T\xFA",
  "common.all_masc": "todos",
  "common.all_neutral": "todo",
  "common.status": "Estado",
  "common.internal_error": "Error interno",
  "common.revoke": "Revocar",
  "common.refresh": "Actualizar",
  "common.note_optional": "Nota (opcional)",
  "common.confirm": "Confirmar",
  "common.ok": "OK",
  "common.select": "Seleccionar",
  "backend.starting": "Iniciando EspejoSync...",
  "backend.starting_connecting": "Iniciando EspejoSync... (conectando)",
  "backend.subsystem_db": "base de datos",
  "backend.subsystem_storage": "almacenamiento",
  "backend.subsystem_network": "red",
  "backend.subsystem_gate": "puerta de acceso",
  "backend.subsystem_http": "servidor HTTP",
  "backend.ready": "Listo",
  "backend.failed": "Fall\xF3",
  "backend.checking": "Comprobando...",
  "backend.database": "Base de datos",
  "backend.storage": "Almacenamiento",
  "backend.subsystems_status": "Estado de subsistemas",
  "time.seconds_ago": "hace {{count}} s",
  "confirm.dangerous_step2_title": "\xBFEst\xE1s completamente seguro?",
  "confirm.dangerous_yes_confirm": "S\xED, confirmar",
  "file_browser.select_folder": "Seleccionar carpeta",
  "file_browser.no_subfolders": "Sin subcarpetas",
  "file_browser.no_subfolders_hint": "Puedes seleccionar esta carpeta aunque no tenga subcarpetas.",
  "file_browser.load_error": "Error al cargar la carpeta",
  "users.contact_no_name": "Contacto sin nombre",
  "sync.completed": "Sincronizaci\xF3n completada",
  "sync.close_guard_message": "Hay transferencias en curso. Si cierras, se intentar\xE1 interrumpirlas. \xBFCerrar?",
  "sync.close_guard_message_counts": "Hay {{up}} subida(s) y {{down}} bajada(s) en curso. Si cierras, se intentar\xE1 interrumpirlas. \xBFCerrar?",
  "sync.close_guard_title": "Cerrar con transferencias en curso",
  "sync.close_guard_confirm": "Cerrar e interrumpir",
  "sync.conflict_message": "Conflicto: {{name}}",
  "sync.conflict_hash_detail": "Hash local: {{local}}\u2026 \u2260 Hash entrante: {{remote}}\u2026",
  "sync.conflict_diff_detail": "El archivo tiene diferencias entre la versi\xF3n local y la entrante.",
  "settings.extension_rule_remove_title": "Quitar regla de {{ext}}",
  "server.data_folder_save_error": "No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.",
  "server.data_folder_required": "Indica una carpeta de datos",
  "server.move_data_confirm_message": "Se mover\xE1n los datos a la nueva carpeta. La carpeta destino debe estar vac\xEDa o confirmar sobrescritura.",
  "server.move_data_confirm_title": "Mover datos",
  "server.move_data_confirm_action": "Mover datos",
  "server.restart_to_apply": "Reinicia la app para aplicar",
  "server.joining": "Uni\xE9ndose",
  "server.join_action": "Unirse",
  "server.join_token_required": "Introduce el token de invitaci\xF3n",
  "server.join_localhost_warning": "El token apunta a una URL local (localhost). El token se gener\xF3 antes de configurar el acceso y no funcionar\xE1. Pide al propietario que genere un token nuevo con el t\xFAnel activo.",
  "server.join_local_folder_required": "Debes indicar una carpeta local donde guardar la copia del proyecto.",
  "server.join_project_error": "No se pudo unir al proyecto: {{message}}",
  "server.project_added_workspace": "Proyecto a\xF1adido a tu espacio de trabajo",
  "server.via_tailcat_suffix": " (v\xEDa Tailcat)",
  "server.syncing_project_background": "Sincronizando proyecto en segundo plano...",
  "server.remote_project_register_error": "No se pudo registrar el proyecto remoto: {{message}}",
  "server.remote_project_register_no_connection": "No se pudo registrar el proyecto remoto: sin conexi\xF3n al servidor",
  "server.invalid_token_error": "Token inv\xE1lido: {{message}}",
  "server.authority_no_signal": "autoridad sin se\xF1al \u2014 cambios en parking",
  "server.join_error": "Error al unirse: {{message}}",
  "server.dejar_alojar_confirm_message": "\xBFDejar de alojar este proyecto? Se revocar\xE1 el acceso y se borrar\xE1 la copia local del servidor.",
  "server.dejar_alojar_confirm_title": "Dejar de alojar",
  "server.dejar_alojar_confirm_action": "Dejar de alojar",
  "server.project_unhosted": "Proyecto dejado de alojar",
  "server.no_project_unhosted": "No se dej\xF3 de alojar ning\xFAn proyecto",
  "server.unhost_error": "Error al dejar de alojar: {{message}}",
  "server.syncing": "Sincronizando\u2026",
  "server.sync_started": "Sincronizaci\xF3n iniciada",
  "server.sync_error": "Error al sincronizar: {{message}}",
  "server.activity_load_error": "No se pudo cargar la actividad",
  "common.date": "Fecha",
  "common.action": "Acci\xF3n",
  "common.project": "Proyecto",
  "server.no_activity_idle": "Sin actividad",
  "server.hosted_projects_authority": "Autoridad del proyecto alojado",
  "server.path_not_writable": "La ruta no es escribible",
  "server.low_free_space": "Queda poco espacio libre en disco",
  "server.transfer_receiving": "Recibiendo",
  "server.transfer_sending": "Enviando",
  "server.server_role": "Servidor",
  "server.request_send_failed": "No se pudo enviar la solicitud ({{status}})",
  "server.status_load_error": "No se pudo cargar el estado del servidor.",
  "server.status_load_error_detail": "No se pudo cargar el estado del servidor{{detail}}.",
  "server.unc_warning": "Parece una ruta de red (UNC). Contin\xFAa bajo tu responsabilidad.",
  "server.local_label": "Local",
  "server.local_project_title": "Proyecto local en este equipo: siempre disponible, no necesita conexi\xF3n.",
  "server.local_project_aria": "Proyecto local",
  "server.receiving": "Recibiendo",
  "server.starting": "iniciando...",
  "server.rule_persistent": "Persistente",
  "server.rule_project": "De proyecto",
  "server.rule_include": "Incluir",
  "server.rule_exclude": "Excluir",
  "server.collaborator_unnamed": "Colaborador sin nombre",
  "server.reachable": "\u25CF Alcanzable",
  "server.no_signal": "\u25CB Sin se\xF1al",
  "server.never": "\u2014 Nunca",
  "server.remove_from_server": "Quitar proyecto del servidor",
  "server.in_server": "En servidor",
  "server.blocked_unlock_to_send": "Bloqueado: desbloquea para enviar",
  "server.add_server_first": "A\xF1ade primero un servidor en Conexiones",
  "server.send_project_confirm": '\xBFEnviar proyecto a "{{name}}"?',
  "server.presence_never_title": "Sin intercambios de sincronizaci\xF3n todav\xEDa. La presencia se deriva del tr\xE1fico de sincronizaci\xF3n real, no de latidos.",
  "server.never_contacted": "Nunca contactado",
  "server.presence_reachable_title": "Alcanzable: el \xFAltimo intercambio real fue {{rel}}. La presencia se deriva del tr\xE1fico de sincronizaci\xF3n, no de latidos.",
  "server.reachable_last_exchange": "Alcanzable, \xFAltimo intercambio {{rel}}",
  "server.presence_no_signal_title": "Sin se\xF1al: el \xFAltimo intercambio real fue {{rel}}. La presencia se deriva del tr\xE1fico de sincronizaci\xF3n, no de latidos.",
  "server.no_signal_last_exchange": "Sin se\xF1al, \xFAltimo intercambio {{rel}}",
  "server.unknown_date": "en fecha desconocida",
  "server.unknown": "desconocido",
  "activity.sync_push_started": "empez\xF3 a enviar cambios en",
  "activity.sync_push_received": "recibi\xF3 cambios en",
  "activity.sync_pull_started": "empez\xF3 a actualizar",
  "activity.sync_pull_received": "sirvi\xF3 cambios de",
  "activity.sync_push_skipped": "omiti\xF3 un cambio excluido en",
  "activity.auto_sync_applied": "aplic\xF3 autom\xE1ticamente (auto-sync) en",
  "activity.upload": "subi\xF3 archivos en",
  "activity.delete": "elimin\xF3",
  "activity.mkdir": "cre\xF3 carpeta en",
  "activity.move": "movi\xF3",
  "activity.download": "descarg\xF3 de",
  "activity.sync_push_failed": "no pudo enviar cambios en",
  "activity.sync_pull_failed": "no pudo actualizar",
  "activity.changes_published": "public\xF3 nuevos cambios en",
  "activity.sync_completed": "complet\xF3 la sincronizaci\xF3n de",
  "activity.exclusion_created": "rechaz\xF3 definitivamente en",
  "activity.exclusion_reverted": "reincluy\xF3 en",
  "activity.permanent_refusal": "rechaz\xF3 definitivamente en revisi\xF3n",
  "activity.accepted_change": "acept\xF3 un cambio en",
  "activity.rejected_change": "rechaz\xF3 un cambio en",
  "alerts.marked_here": "{{count}} marcada(s) aqu\xED",
  "common.details": "Detalles",
  "server.no_activity": "Sin actividad registrada",
  "server.logs_title": "Logs \u2014 {{name}}",
  "server.create_project_first": "Primero crea un proyecto para poder compartirlo.",
  "server.share_project_title": "Compartir proyecto",
  "server.share_invite_to": "Enviar invitaci\xF3n a: {{host}} ({{ip}}:{{port}})",
  "server.peer_data_unavailable": "Error: datos del peer no disponibles",
  "server.select_project_warning": "Selecciona un proyecto",
  "server.invalid_project_folder": "Carpeta inv\xE1lida: usa una ruta dentro del proyecto como / o /footage",
  "server.invite_sent_ok": "Invitaci\xF3n enviada correctamente",
  "server.share_error": "Error al compartir: {{message}}{{detail}}",
  "sync.no_pending_requests": "Sin peticiones pendientes",
  "common.type": "Tipo",
  "common.state": "Estado",
  "common.pending": "Pendiente",
  "common.attempts": "Intentos",
  "common.created": "Creado",
  "sync.pending_requests_load_error": "No se pudieron cargar las peticiones pendientes.",
  "sync.kind_project_invite": "Invitaci\xF3n de proyecto",
  "sync.kind_contact_request": "Solicitud de contacto",
  "sync.kind_hosted_copy_revoked": "Copia alojada revocada",
  "sync.kind_member_added": "Se ha unido un miembro",
  "sync.for_recipient": "Para: {{name}}",
  "sync.pending_shipments_summary": "{{count}} cambio(s) pendiente(s) en {{projects}} proyecto(s)",
  "sync.no_pending_shipments": "No hay env\xEDos pendientes.",
  "sync.pending_shipments_load_error": "No se pudieron cargar los env\xEDos pendientes.",
  "sync.cleaned_delivered_entries": "Entradas entregadas limpiadas: {{count}}.",
  "sync.clean_delivered_entries_error": "No se pudieron limpiar las entradas entregadas.",
  "sync.project_invitations": "Invitaciones de proyecto",
  "sync.pipeline_sending_server": "Enviando al servidor...",
  "sync.pipeline_on_server_to_owner": "En servidor, enviando al propietario",
  "sync.pipeline_ready_owner_review": "Preparado para revisi\xF3n por el propietario",
  "sync.pipeline_owner_decided": "Aprobado/Rechazado por el propietario",
  "sync.member_added_label": "Se ha unido un miembro",
  "sync.cancel_send_stage_aria": "Cancelar env\xEDo en etapa {{stage}}",
  "sync.direction_to_authority": "Hacia la autoridad",
  "sync.direction_to_collaborator": "Hacia el colaborador",
  "sync.state_draft": "Borrador en el espacio de trabajo",
  "sync.unsent_changes_none": "No tienes cambios sin enviar",
  "sync.unsent_changes_one": "Tienes 1 cambio sin enviar",
  "sync.unsent_changes_many": "Tienes {{count}} cambios sin enviar",
  "sync.unsent_changes_blocked_one": "(1 bloqueado por las restricciones de tu perfil)",
  "sync.unsent_changes_blocked_many": "({{count}} bloqueados por las restricciones de tu perfil)",
  "sync.state_parked": "En la cola del custodio, pendiente de decisi\xF3n",
  "sync.state_approved": "Aprobado por la autoridad; esperando aplicaci\xF3n al \xE1rbol can\xF3nico",
  "sync.state_applied": "En el \xE1rbol can\xF3nico del custodio",
  "sync.state_rejected": "Rechazado por la autoridad; el workspace conserva la copia",
  "sync.state_expired": "Retirado por la pol\xEDtica de retenci\xF3n sin decisi\xF3n",
  "sync.qualifier_sent": "enviado",
  "sync.qualifier_applying": "en aplicaci\xF3n",
  "sync.collaborator_fallback": "Colaborador",
  "sync.pending_changes_one": "1 cambio pendiente",
  "sync.pending_changes_many": "{{count}} cambios pendientes",
  "sync.pending_membership_for": "Ver membres\xEDa pendiente para {{did}}",
  "sync.pending_membership": "Ver membres\xEDa pendiente",
  "sync.capacity_warning": "Sin capacidad: la autoridad elige destino.",
  "sync.cancel_send_title": "Cancelar este env\xEDo",
  "sync.workspace_copy": "Copia",
  "sync.workspace_pending_decision": "Pendiente de decisi\xF3n de la autoridad",
  "sync.workspace_sent": "enviado",
  "sync.workspace_applied": "aplicado",
  "sync.resend_as_new_change": "Reenviar como cambio nuevo",
  "sync.member_added_named": "{{name}} se ha unido a tu proyecto",
  "sync.activity_fallback": "actividad",
  "sync.unknown_activity": "Notificaci\xF3n: {{type}}",
  "sync.someone": "alguien",
  "sync.for_contact_name": "para {{name}}",
  "sync.for_unknown_contact": "para Contacto desconocido",
  "sync.member_added_named_plain": "{{name}} se ha unido a tu proyecto",
  "sync.alerts_recent_count": "{{count}} alerta(s) reciente(s)",
  "sync.alerts_recent_of": "{{visible}} de {{total}} alerta(s) reciente(s)",
  "sync.large_video_note": "V\xEDdeo grande: sin vista previa en la app. Si lo aceptas, el cambio se incluir\xE1 en el proyecto; \xE1brelo con la aplicaci\xF3n del sistema para decidir.",
  "sync.no_contact_activity": "Sin actividad de este contacto",
  "sync.contact_activity_hint": "La actividad aparecer\xE1 aqu\xED cuando comparta o sincronice cambios.",
  "sync.no_more_alerts": "No hay m\xE1s alertas",
  "sync.no_alerts": "No hay alertas",
  "sync.alerts_hint": "Cuando haya actividad en tus proyectos, aparecer\xE1n aqu\xED.",
  "sync.action_upload": "subi\xF3 archivos en",
  "sync.action_delete": "elimin\xF3",
  "sync.action_mkdir": "cre\xF3 carpeta en",
  "sync.action_move": "movi\xF3",
  "sync.action_download": "descarg\xF3 de",
  "sync.action_sync_push_started": "empez\xF3 a enviar cambios en",
  "sync.action_sync_push_received": "recibi\xF3 cambios en",
  "sync.action_sync_push_failed": "no pudo enviar cambios en",
  "sync.action_sync_pull_started": "empez\xF3 a actualizar",
  "sync.action_sync_pull_received": "sirvi\xF3 cambios de",
  "sync.action_sync_pull_failed": "no pudo actualizar",
  "sync.action_sync_push_skipped": "omiti\xF3 un cambio excluido en",
  "sync.action_auto_sync_applied": "aplic\xF3 autom\xE1ticamente (auto-sync) en",
  "sync.action_changes_published": "public\xF3 nuevos cambios en",
  "sync.action_sync_completed": "complet\xF3 la sincronizaci\xF3n de",
  "sync.action_exclusion_created": "rechaz\xF3 definitivamente en",
  "sync.action_exclusion_reverted": "reintegr\xF3 en",
  "sync.action_permanent_refusal": "rechaz\xF3 definitivamente en revisi\xF3n",
  "sync.action_accepted": "acept\xF3 un cambio en",
  "sync.action_rejected": "rechaz\xF3 un cambio en",
  "sync.action_membership_included": "incluy\xF3 a un miembro en",
  "sync.action_membership_excluded": "no incluy\xF3 a un miembro en",
  "projects.lock_until_sync": "Bloquear hasta sincronizar",
  "projects.lock": "Bloquear",
  "projects.unlocked_state": "Bloqueado",
  "projects.locked_send_blocked": "Proyecto bloqueado: desbloqu\xE9alo para enviarlo al servidor",
  "projects.send_server_blocked": "Env\xEDo a servidor bloqueado",
  "projects.server_available_send": "Servidor disponible: clic para alojar este proyecto",
  "projects.send_to_server_title": "Enviar proyecto a un servidor",
  "projects.send_changes": "Enviar cambios",
  "common.send": "Enviar",
  "projects.send_remove_server_title": "Enviar/Quitar del servidor",
  "files.title": "Archivos",
  "common.options": "Opciones",
  "projects.exclusions": "Exclusiones",
  "projects.trash": "Papelera",
  "projects.rules": "Reglas",
  "projects.rules_window_title": "Reglas del proyecto",
  "projects.rules_window_hint": "Restricciones y sobrescrituras de este proyecto.",
  "projects.rules_per_file_title": "Sobrescritura por archivo",
  "projects.rules_per_file_hint": "Archivos o carpetas con regla propia dentro de este proyecto (prioridad sobre la regla global).",
  "projects.rules_manage_protected_files": "Gestionar archivos protegidos",
  "projects.rules_global_title": "Reglas globales por extensi\xF3n",
  "projects.rules_global_hint": "Define la regla por defecto por extensi\xF3n para todos los proyectos.",
  "projects.rules_extension_general": "Reglas de extensi\xF3n general",
  "projects.rules_extension_selective": "Reglas de extensi\xF3n selectiva",
  "files.search_selection_placeholder": "Buscar en la selecci\xF3n",
  "files.search_selection_aria": "Buscar entre los archivos seleccionados",
  "common.edit": "Editar",
  "files.drop_files_here": "Suelta los archivos",
  "files.select_all": "Seleccionar todos",
  "common.name": "Nombre",
  "common.size": "Tama\xF1o",
  "common.actions": "Acciones",
  "projects.members": "Miembros",
  "projects.invite_member": "Invitar miembro",
  "projects.project_members_aria": "Miembros del proyecto",
  "projects.changes": "Cambios",
  "projects.transfer_ownership_title": "Transferir la propiedad a un colaborador",
  "projects.crown": "Corona",
  "projects.remote_connection_status_hint": "Estado de conexi\xF3n: ver bloques de conexi\xF3n del dashboard.",
  "projects.update_receive": "Actualizar / Recibir",
  "projects.review_with_owner_title": "Revisar cambios con el propietario en el sentenciador",
  "projects.review": "Revisar",
  "projects.copies": "Copias",
  "projects.remove_connection": "Quitar conexi\xF3n",
  "projects.revoked": "Revocado",
  "projects.local_folder_value": "Carpeta local: {{path}}",
  "nav.logout": "Cerrar sesi\xF3n",
  "nav.account": "Cuenta",
  "nav.profile": "Perfil",
  "nav.change_name": "Cambiar nombre",
  "nav.view_my_profile": "Ver mi perfil",
  "nav.open_my_profile": "Abrir mi perfil",
  "app.title": "EspejoSync - Espejos que se miran",
  "common.new": "Nuevo",
  "network.status_current": "Estado de conexi\xF3n actual",
  "projects.create_local_action": "Crear proyecto",
  "projects.create_local_action_title": "Crear un proyecto local en este equipo",
  "projects.new_menu_help": "Crea un proyecto local o \xFAnete a uno remoto con un token.",
  "projects.welcome": "Bienvenido",
  "projects.welcome_name": "Bienvenido, {{name}}",
  "projects.join_remote_action": "Unirse a proyecto remoto",
  "projects.join_remote_action_title": "Unirse a un proyecto remoto con un token de invitaci\xF3n",
  "server.register_with_link_action": "Servidor",
  "server.register_with_link_action_title": "Registrar un servidor EspejoSync con un enlace compartido",
  "projects.new_dropdown_hint": "+ Nuevo: crea un proyecto local en este equipo; proyecto remoto te une con un token de invitaci\xF3n.",
  "server.project_to_share": "Proyecto a compartir",
  "server.folder_in_project": "Carpeta dentro del proyecto",
  "server.folder_in_project_hint": "Ruta dentro del proyecto (p. ej. / o /footage). Elige una sugerencia o escr\xEDbela: debe existir en el proyecto.",
  "server.send_invitation": "Enviar invitaci\xF3n",
  "sync.accept_shared_project_title": "Aceptar proyecto compartido",
  "server.local_folder_required_label": "Carpeta local (obligatorio)",
  "server.local_folder_required_hint": "Donde se guardar\xE1 la copia local del proyecto. La carpeta debe existir en este equipo.",
  "server.accept_and_sync": "Aceptar y sincronizar",
  "users.your_display_name": "Tu nombre visible",
  "users.display_name": "Nombre visible",
  "users.name_change_note_1": "Cambiar el nombre no lo cambia",
  "users.name_change_note_2": "ni rompe ninguna conexi\xF3n.",
  "users.create_user": "Crear usuario",
  "users.user": "Usuario",
  "users.password_label": "Contrase\xF1a",
  "projects.create_project": "Crear proyecto",
  "common.description": "Descripci\xF3n",
  "projects.physical_location_required": "Ubicaci\xF3n f\xEDsica (obligatorio)",
  "projects.folder_must_exist_hint": "La carpeta debe existir en este equipo. Escr\xEDbela o elige una sugerencia de la lista.",
  "projects.join_project": "Unirse a proyecto",
  "projects.invitation_token": "Token de invitaci\xF3n",
  "projects.how_others_see_you": "C\xF3mo quieres que te vean los dem\xE1s miembros",
  "projects.display_name_optional": "Nombre visible (opcional)",
  "projects.display_name_optional_hint": "Este nombre ser\xE1 visible para los dem\xE1s miembros del proyecto. Si lo dejas vac\xEDo, se usar\xE1 tu nombre de usuario t\xE9cnico.",
  "projects.join_local_folder_hint": "Donde se guardar\xE1 la copia local. La carpeta debe existir en este equipo. Solo se usa al unirte a un proyecto de otro servidor.",
  "users.new_contact": "Nuevo contacto",
  "users.new_contact_hint": "Pega el token tal como aparece en el perfil del otro dispositivo. Se valida al instante y se le env\xEDa una solicitud de contacto; el contacto queda verificado cuando la acepte.",
  "common.add": "Agregar",
  "server.add_server": "Agregar servidor",
  "server.add_server_hint": "Pega el enlace que te comparti\xF3 el operador del servidor. Se comprobar\xE1 que el destino es un servidor EspejoSync y se a\xF1adir\xE1 a tus Conexiones.",
  "server.server_link": "Enlace del servidor",
  "server.share_server": "Compartir servidor",
  "server.share_server_danger": "Compartir tu servidor con desconocidos es peligroso.",
  "server.share_server_link_hint": "El enlace incluye la URL de este servidor y su token de identidad. Quien lo reciba podr\xE1 a\xF1adir este servidor a sus Conexiones.",
  "server.share_server_role_hint": "Rol en el enlace: Servidor.",
  "server.share_server_risk_ack": "Entiendo los riesgos y quiero compartir mi servidor.",
  "users.share_contact_hint": "El enlace lleva tu DID, nombre visible, URL y direcci\xF3n tailcat. Quien lo reciba podr\xE1 a\xF1adirte como contacto desde \xAB+ Nuevo contacto\xBB sin servidor com\xFAn.",
  "projects.invite_to_project": "Invitar a un proyecto",
  "projects.invite_to_project_title": "Invitar a proyecto",
  "projects.invite_token_hint": "Se generar\xE1 un token que el colaborador deber\xE1 pegar en su propia instancia de EspejoSync.",
  "projects.existing_user_member_hint": "Este usuario ya existe en esta instancia: se a\xF1adir\xE1 como miembro directamente, sin token.",
  "common.folder": "Carpeta",
  "projects.invitation_created": "Invitaci\xF3n creada",
  "projects.invitation_link": "Enlace de invitaci\xF3n",
  "projects.scan_qr_hint": "Escanea este c\xF3digo para abrir el enlace en otro dispositivo",
  "projects.revoke_intro": "Esta acci\xF3n eliminar\xE1 la membres\xEDa del proyecto. Selecciona que datos adicionales limpiar:",
  "projects.revoke_clean_outgoing": "Limpiar cambios en parking enviados por el miembro (pendientes de revisi\xF3n)",
  "projects.revoke_clean_incoming": "Limpiar cambios recibidos del miembro en parking (pendientes de decisi\xF3n)",
  "projects.revoke_revoke_exclusions": "Revocar exclusiones creadas por este miembro (re-incluir contenido excluido)",
  "projects.revoke_send_non_persistent": "Enviar archivos no persistentes antes de revocar (para revisi\xF3n del miembro)",
  "projects.revoke_default_hint": "Por defecto solo se revoca la membres\xEDa (todas las opciones desmarcadas). La cuenta del usuario y el historial de actividad se conservan.",
  "projects.mark_as_project_file": "Marcar como archivo de proyecto",
  "projects.persistent_hint": "Un archivo persistente no se borra por error y se sincroniza siempre con el resto del proyecto.",
  "projects.persistent_rule_label": "Persistente (protecci\xF3n contra borrado + auto-sincronizaci\xF3n)",
  "projects.project_file_label": "Archivo de proyecto",
  "projects.auto_sync_always_persistent": "Auto-sincronizaci\xF3n: siempre activada para recursos persistentes",
  "projects.exclusions_hint": "Contenido que el propietario ha rechazado de forma permanente. Las exclusiones aplican a rechazos desde hoy en adelante: ning\xFAn rechazo anterior se convirti\xF3 en exclusi\xF3n autom\xE1ticamente.",
  "projects.project_exclusions": "Exclusiones del proyecto",
  "projects.trash_hint": "Archivos que el propietario borr\xF3 de tu carpeta. Se conservan 7 d\xEDas y luego se eliminan definitivamente.",
  "projects.project_trash": "Papelera del proyecto",
  "projects.snapshots": "Instant\xE1neas",
  "projects.snapshots_hint": "Puntos de restauraci\xF3n manuales del \xE1rbol completo; restaurar reemplaza el \xE1rbol actual y antes se guarda una copia de seguridad autom\xE1tica.",
  "projects.create_snapshot": "Crear instant\xE1nea",
  "projects.project_snapshots": "Instant\xE1neas del proyecto",
  "projects.backups_hint": "Copias conservadas en tu espacio de trabajo y copias de seguridad del proyecto. Restaurar devuelve el archivo a tu carpeta.",
  "projects.change_location_title": "Cambiar ubicaci\xF3n del proyecto",
  "projects.current_location": "Ubicaci\xF3n actual:",
  "projects.new_path_label": "Nueva ruta (p\xE9gala)",
  "projects.new_path_hint": "Pega la ruta donde mover\xE1s la carpeta. No tiene que existir todav\xEDa: la crear\xE1s t\xFA a mano con la app cerrada.",
  "auth.label": "Autenticaci\xF3n",
  "network.label": "Red",
  "files.bulk_delete_confirm_word": "ELIMINAR",
  "projects.no_projects_yet": "Sin proyectos todav\xEDa",
  "projects.no_projects_yet_hint": "Crea un proyecto local o \xFAnete a uno remoto con un token de invitaci\xF3n.",
  "projects.new_project": "Nuevo proyecto",
  "projects.unlock_project": "Desbloquear proyecto",
  "projects.lock_project": "Bloquear proyecto",
  "projects.unlock": "Desbloquear",
  "projects.no_other_pcs": "No hay otros PCs detectados en la red.",
  "projects.no_other_pcs_hint": "Aseg\xFArate de que los otros equipos est\xE9n encendidos y en la misma red local.",
  "projects.path_not_exists_yet": "Todav\xEDa no existe: la crear\xE1s al mover la carpeta a mano.",
  "projects.create_token": "Crear token",
  "files.edit_selected_files": "Editar archivos seleccionados",
  "projects.incoming_changes": "Cambios entrantes",
  "server.last_check": "\xDAltima comprobaci\xF3n:",
  "server.auto_failures": "Fallos autom\xE1ticos:",
  "network.disconnect_tunnel_lan": "Desconectar t\xFAnel (volver a LAN)",
  "alerts.filtered": "Alertas filtradas",
  "projects.your_role_in_project": "Tu rol en este proyecto",
  "projects.incoming_needs_decision_hint": "Lo que te proponen y necesitan tu decisi\xF3n.",
  "projects.changes_need_decision": "Cambios que necesitan tu decisi\xF3n",
  "projects.invite_to_project_hint_suffix": ". Elige ahora el proyecto: la invitaci\xF3n apunta al proyecto que elijas, nunca a uno no compartido.",
  "common.user": "Usuario",
  "projects.no_files_yet": "todav\xEDa no tiene archivos",
  "server.join_server_mode_continuing": "Destino en modo servidor. Continuando con la uni\xF3n al proyecto...",
  "server.join_target_is_server": "Ese destino es un servidor. Usa + Nuevo > Servidor para registrar el servidor en lugar de unirte a un proyecto.",
  "users.name_updated_custodian": "Nombre actualizado en el custodio",
  "users.name_saved_locally": "Nombre guardado localmente",
  "sync.pending_to_send_count": "cambio(s) pendiente(s) de enviar",
  "projects.incoming_changes_count_suffix": "cambio(s) entrante(s)",
  "projects.backup_copies_count_suffix": "copia(s) de seguridad",
  "projects.trash_items_count_suffix": "elemento(s) en la papelera",
  "users.accepted_chip": "\u2713 Aceptado",
  "users.pending_chip": "\u25CB Pendiente",
  "users.accepted_user_type": "Usuario aceptado",
  "users.pending_request_type": "Solicitud pendiente",
  "users.verified_accepted": "Verificado/Aceptado",
  "common.error": "Error",
  "dialog.confirm_title": "Confirmar",
  "dialog.input_required": "Valor requerido",
  "dialog.render_error": "No se pudo mostrar el di\xE1logo",
  "dialog.timeout_cancelled": "La confirmaci\xF3n ha caducado",
  "projects.project": "Proyecto",
  "projects.unmark_persistent_error": "No se pudo quitar la protecci\xF3n",
  "server.delete_user": "Eliminar usuario",
  "server.delete_user_from_server": "Eliminar usuario del servidor",
  "server.force_sync": "Forzar sincronizaci\xF3n",
  "server.identity_label": "Identidad",
  "server.last_activity_label": "\xDAltima actividad",
  "server.last_signal_label": "\xDAltima se\xF1al",
  "server.members_label": "Miembros",
  "server.no_custodian_copy_owner_must_deliver": "El custodio no tiene copia: el propietario debe entregar los archivos",
  "server.no_recent_signal": "Sin se\xF1al reciente",
  "server.project_id_label": "ID del proyecto",
  "server.remove_collaborator": "Quitar colaborador",
  "server.server_url_label": "URL del servidor",
  "server.stop_hosting": "Dejar de alojar",
  "server.unverified": "Sin verificar",
  "server.verified": "Verificado",
  "settings.extension_rule_save_error": "No se pudieron guardar las reglas por extensi\xF3n",
  "sync.decide_all_confirm": "\xBF{{verb}} todos los cambios entrantes?{{note}}",
  "sync.no_location_assigned": "Sin ubicaci\xF3n asignada",
  "users.server_prefix": "Servidor",
  "sync.action_project_locked": "bloque\xF3 el proyecto",
  "sync.action_project_unlocked": "desbloque\xF3 el proyecto",
  "sync.action_project_force_sync": "forz\xF3 la sincronizaci\xF3n de",
  "sync.action_force_push": "forz\xF3 el env\xEDo de"
};
var EN = {
  "app.loading": "Loading...",
  "app.skip_to_content": "Skip to main content",
  "nav.main": "Views",
  "nav.dashboard": "Dashboard",
  "nav.projects": "Projects",
  "nav.connection": "Connection",
  "nav.activity": "Activity",
  "nav.view_dashboard": "View dashboard",
  "nav.view_projects": "View projects",
  "nav.view_connection": "View connection",
  "nav.view_activity": "View activity",
  "gate.loading": "Loading...",
  "gate.first_setup": "Initial setup",
  "gate.first_setup_intro": "This is the first time you are running EspejoSync. Set up the basics:",
  "gate.setup_once": "This is only asked once",
  "gate.master_password": "Master password",
  "gate.master_password_hint": "Minimum 4 characters. It cannot be recovered.",
  "gate.repeat_password": "Repeat password",
  "gate.repeat_password_confirm": "Repeat the master password exactly as in the previous field.",
  "gate.display_name": "Display name",
  "gate.display_name_placeholder": "e.g. Joan, Carlos...",
  "gate.display_name_hint": "This will appear as the owner of the projects you share. The login username is generated automatically.",
  "gate.https_plain_warning": "You are on plain HTTP: anyone on your local network can read the traffic. Enable HTTPS in Settings.",
  "gate.bcrypt_warning": "Your master password is stored on disk protected only with bcrypt, without encryption. Anyone with access to this machine can read it.",
  "gate.enable_https": "Enable HTTPS (recommended)",
  "gate.setup_and_enter": "Set up and enter",
  "gate.system_access": "System access",
  "gate.enter_master_password": "Enter the master password",
  "gate.unlock": "Unlock",
  "gate.passwords_mismatch": "Passwords do not match",
  "gate.password_min": "Minimum 4 characters",
  "gate.config_error": "Configuration error",
  "gate.connection_error": "Connection error",
  "gate.wrong_password": "Incorrect password",
  "gate.cannot_contact": "Cannot contact the server",
  "gate.footer_admin": "System administration",
  "gate.title": "EspejoSync \u2014 Mirrors that look at each other | Access",
  "settings.language": "Language",
  "settings.language_hint": "Choose the interface language. It is saved on this device.",
  "settings.language_es": "Espa\xF1ol",
  "settings.language_en": "English",
  "settings.theme": "Appearance",
  "settings.theme_hint": "Choose the visual theme. Saved on this device.",
  "settings.theme_system": "System",
  "settings.theme_light": "Light",
  "settings.theme_dark": "Dark",
  "settings.language_saved": "Language saved",
  "settings.language_save_error": "Could not save language",
  "wizard.title": "Getting started",
  "wizard.step1_intro": "Choose how you will use this device.",
  "wizard.server_node_message": "This node stores projects for others.",
  "wizard.role_owner": "I have a project",
  "wizard.role_owner_hint": "You create and share your files.",
  "wizard.role_collaborator": "I was invited",
  "wizard.role_collaborator_hint": "You join someone else's project.",
  "wizard.continue": "Continue",
  "wizard.step2_owner_intro": "Create your first project, or do it later.",
  "wizard.create_project": "Create project",
  "wizard.do_later": "I'll do it later",
  "wizard.step2_collaborator_intro": "Use your invite link or token and choose a local workspace folder on this device.",
  "wizard.join_project": "Join a project",
  "wizard.step3_intro": "Your node is ready. Check the basics before you start.",
  "wizard.ready_label": "Status",
  "wizard.tls_label": "HTTPS active",
  "wizard.invite_label": "Share link",
  "wizard.copy_contact_link": "Copy my contact link",
  "wizard.finish": "Start",
  "wizard.ready_yes": "Ready",
  "wizard.ready_no": "Setup still needed",
  "wizard.tls_yes": "Yes",
  "wizard.tls_no": "No",
  "wizard.invite_missing": "Not available yet",
  "wizard.readiness_unknown": "Not available now",
  "toast.success": "Success",
  "toast.error": "Error",
  "toast.warning": "Warning",
  "toast.info": "Info",
  "toast.close": "Close",
  "api.redirect_rejected": "Request rejected: redirect not followed.",
  "api.session_expired": "Session expired.",
  "error.generic": "Something went wrong",
  "error.invalid_request": "Invalid request",
  "error.method_not_allowed": "Method not allowed",
  "error.operator_only": "Only the operator can do this",
  "error.forbidden": "You do not have permission",
  "error.not_found": "Not found",
  "error.failed_to_save": "Could not save",
  "transfer.title": "Show transfer details",
  "transfer.show_transfer_details": "Show transfer details",
  "transfer.hide_transfer_details": "Hide transfer details",
  "transfer.dismiss_warning": "Dismiss warning",
  "transfer.dismiss_warning_for": "Dismiss warning for {{name}}",
  "transfer.dismiss_warning_hint": "Dismiss this warning; it does not delete data.",
  "transfer.no_workspace_copies": "No copies in the workspace.",
  "transfer.close": "Close alerts panel",
  "transfer.pending_title": "Pending",
  "transfer.pending_close": "Close pending panel",
  "transfer.transfers": "Transfers",
  "transfer.in_progress": "Transfer in progress",
  "transfer.refresh": "Refresh",
  "transfer.pending_hint": "Shipments waiting for delivery or confirmation. They update automatically.",
  "transfer.clean_delivered": "Clear delivered",
  "transfer.clean_delivered_title": "Remove delivered rows from the panel",
  "app.brand_aria": "EspejoSync",
  "common.copy": "Copy",
  "common.copy_link": "Copy link",
  "common.view": "View",
  "app.loading_starting": "Starting EspejoSync...",
  "nav.account_menu": "Account menu",
  "nav.settings": "Settings",
  "nav.alerts": "Alerts",
  "nav.pending": "Pending",
  "nav.new": "New",
  "network.status_connecting": "Connecting...",
  "network.status_details": "Network status \u2014 view details",
  "transfer.show_details": "Show transfer details",
  "alerts.close_panel": "Close alerts panel",
  "alerts.filter_by_type": "Filter by type:",
  "alerts.type_all": "All",
  "alerts.type_invitation": "Invitations",
  "alerts.type_sync": "Sync changes",
  "alerts.type_conflict": "Conflicts",
  "alerts.type_other": "Other",
  "pending.close_panel": "Close pending panel",
  "pending.refresh": "Refresh",
  "error.project_not_found": "Project not found",
  "error.user_not_found": "User not found",
  "error.invalid_credentials": "Incorrect password",
  "error.name_required": "Name required",
  "error.forbidden_action": "You do not have permission",
  "error.only_operator": "Only the operator can do this",
  "settings.autosync_interval_saved": "Auto-sync interval: {{seconds}}s",
  "settings.autosync_interval_save_error": "Could not save the auto-sync interval",
  "settings.autostart_enabled": "Start with system enabled",
  "settings.autostart_disabled": "Start with system disabled",
  "settings.autostart_save_error": "Could not change start with system",
  "settings.autostart_unavailable": "Automatic startup is not available on this device.",
  "settings.autostart_enabled_hint": "EspejoSync will start when you sign in, minimized to the tray.",
  "settings.autostart_disabled_hint": "Enable this so EspejoSync starts when you sign in, minimized to the tray.",
  "settings.autostart_query_error": "Could not check automatic startup.",
  "settings.sync_toast_pref_error": "Could not save the preference",
  "settings.profile_identity_token_copied": "Identity token copied",
  "settings.profile_identity_token_copy_error": "Could not copy the token",
  "settings.profile_identity_token_unavailable": "Identity token not available",
  "settings.reset_instance_confirm": "Reset instance: type RESET to confirm. Custodied copies will be deleted; connections are kept. A backup will be created at .espejosync/backup/pre-reset-<ts>.db.",
  "settings.reset_instance_title": "Reset instance",
  "settings.reset_instance_action": "Reset instance",
  "settings.reset_instance_done": "Instance reset. Restart the app to apply.",
  "settings.reset_instance_error": "Could not reset the instance. Check the connection and try again.",
  "settings.extension_rules_saved": "Extension rules saved.",
  "settings.extension_rules_invalid": "Invalid extension. Use a dot and up to 15 characters.",
  "settings.extension_rules_load_error": "Could not load extension rules.",
  "settings.extension_rules_save_error": "Could not save extension rules.",
  "settings.extension_rules_title": "Extension rules (application)",
  "settings.extension_rule_remove": "Remove",
  "settings.extension_rule_none": "No global rules",
  "settings.extension_rule_scan_title": "File rules",
  "settings.extension_rule_scan": "File rules",
  "settings.extension_rule_scan_hint": "Scans all projects on the node and groups the file extensions found, with the number of projects where each appears.",
  "settings.extension_rule_scan_loading": "Analyzing files\u2026",
  "settings.extension_rule_scan_rescan": "Refresh list",
  "settings.extension_rule_scan_apply": "Apply rule to all",
  "settings.extension_rule_scan_none": "No extensions found in any project.",
  "settings.extension_rule_none_project_files": "No protected files in this project.",
  "settings.extension_rule_scan_error": "Could not complete the scan.",
  "alerts.mark_read_error": "Could not mark alerts as read",
  "alerts.marked_read": "Alerts marked as read",
  "alerts.mark_read": "Mark as read",
  "alerts.mark_read_title": "Marks visible alerts as read in this browser only",
  "alerts.mark_read_aria": "Mark alerts as read in this browser",
  "alerts.title": "Alerts",
  "alerts.activity_of": "Activity for {{name}}",
  "alerts.load_error": "Could not load alerts",
  "alerts.load_error_hint": "Check the connection and try again.",
  "alerts.locally_read": "{{count}} marked here",
  "alerts.expired_in_custody": "{{count}} expired in custodian queue",
  "server.change_saved_restart": "Change saved: restart to apply",
  "server.mode_enable_error": "Could not enable server mode. Check the connection and try again.",
  "server.link_invalid": "Paste a valid server link.",
  "server.url_invalid": "The server URL is not valid: use http:// or https://.",
  "server.unreachable": "Could not reach the indicated server. Check the URL, port, and that the server is running and reachable from this network.",
  "server.not_server_mode": "The destination is not an EspejoSync server in server mode.",
  "server.link_missing_identity": "The link does not include the server identity token. Ask for a new link.",
  "server.add_confirm": 'Add server "{{name}}" ({{ip}}) to your contacts?\n\nDID: {{did}}',
  "server.add_confirm_title": "Confirm add server",
  "server.add_confirm_action": "Add",
  "server.already_added": "Server already added: request resent to the server",
  "server.added_deferred": "Server saved. No reachable address right now: the request will be sent when the server is accessible.",
  "server.request_sent": "Request sent to the server: it will appear as a server when accepted.",
  "server.connection_error": "Connection error: {{message}}",
  "server.send_error": "Error loading contacts",
  "server.no_custodian_connections": "No accepted custodian connections. Accept the connection before hosting a project.",
  "server.send_title": "Send project to server",
  "server.send_pick": "Select the destination server:",
  "server.send_select_placeholder": "-- Select server --",
  "server.send_action": "Send",
  "server.select_server_warning": "Select a server",
  "server.custodian_only": "You can only host on an accepted custodian connection.",
  "server.send_confirm": 'Send project to "{{name}}"?',
  "server.send_confirm_title": "Confirm send to server",
  "server.sending": "Sending project to server...",
  "server.send_failed": "Error sending: {{status}}",
  "server.sent_waiting": "Project sent; the authority will decide whether to host it",
  "server.removed": "Project removed from server",
  "server.remove_error": "Could not remove the project from the server",
  "server.remove_confirm": "Remove this project from the server? The server's data will be deleted.",
  "server.remove_confirm_title": "Remove from server",
  "server.remove_confirm_action": "Remove",
  "server.link_copied": "Link copied",
  "server.link_copy_error": "Could not copy the link",
  "server.identity_read_error": "Could not read the server identity",
  "share.invite_created": "Invitation created",
  "share.invite_created_msg": "Your contact is not awake, but they will be able to access your project when they wake up using this link.",
  "share.invite_qr_alt": "QR code for the invitation link",
  "app.js_error": "JS error: {{message}}",
  "common.retry": "Retry",
  "common.save": "Save",
  "common.cancel": "Cancel",
  "common.close": "Close",
  "common.more_actions": "More actions",
  "common.accept": "Accept",
  "common.reject": "Reject",
  "common.apply": "Apply",
  "common.keep_both": "Keep both",
  "common.overwrite": "Overwrite",
  "common.restore": "Restore",
  "common.forced": "Forced",
  "dashboard.welcome": "Welcome",
  "dashboard.projects": "Projects",
  "dashboard.connections": "Connections",
  "dashboard.connect": "Connect",
  "dashboard.share_server": "Share server",
  "dashboard.your_projects": "Your projects",
  "dashboard.your_connections_peers": "Your connections and PCs on the network",
  "dashboard.server_projects": "Server projects",
  "dashboard.server_connections": "Server connections",
  "dashboard.loading_server_status": "Loading server status...",
  "dashboard.server_status_error": "Could not load server status.",
  "dashboard.status": "Status",
  "dashboard.integrity": "Integrity",
  "dashboard.pending_requests": "Pending requests",
  "dashboard.effective_rules": "Effective rules",
  "dashboard.data_folder": "Data folder",
  "dashboard.select_folder": "Select folder",
  "dashboard.usage_placeholder": "Usage: \u2014 of \u2014",
  "dashboard.save_data_folder": "Save data folder",
  "dashboard.no_accepted_connections": "No accepted connections yet",
  "dashboard.silence_sync_toasts": "Silence sync toasts",
  "activity.title": "Activity",
  "activity.alerts_hint": 'Recent alerts and updates are in the "Alerts" panel in the top bar.',
  "connection.title": "Connection",
  "connection.general": "General",
  "connection.my_identity": "My identity",
  "connection.display_name_label": "Display name:",
  "connection.change_name": "Change name",
  "connection.identity_token_label": "Identity token:",
  "profile.title": "My Profile",
  "profile.identity_token_label": "Identity token",
  "profile.identity_token_did_label": "Identity token (DID)",
  "profile.identity_token_desc_before": "This token identifies your device (did:ed25519:...).",
  "profile.identity_token_desc_after": "and does not break any existing connection.",
  "connection.identity_token_label_aria": "Identity token",
  "connection.copy_contact_link": "Copy my contact link",
  "connection.connect": "Connect",
  "connection.contact_link_title": "My contact link",
  "connection.contact_link_optin": "I want to generate and share my personal contact link.",
  "connection.contact_link_label": "Contact link",
  "connection.contact_link_generate": "Generate link",
  "connection.display_name_hint": "The display name is what other users of your projects see. You can change it anytime.",
  "connection.identity_token_hint": "The identity token identifies this device. Changing the name does NOT change the token or break existing connections.",
  "connection.storage_path": "Storage / Path",
  "connection.storage_path_hint": `Each project's path is managed from its own view (project "Change location" menu). That change only points the project to another path; it does not move any files.`,
  "connection.alerts_notifications": "Alerts / Notifications",
  "connection.alerts_filter_label": "Filter by type in the alerts panel",
  "connection.alerts_filter_all": "All",
  "connection.alerts_filter_invitation": "Invitations",
  "connection.alerts_filter_sync": "Sync changes",
  "connection.alerts_filter_conflict": "Conflicts",
  "connection.alerts_filter_connection": "Connection",
  "connection.alerts_filter_other": "Other",
  "connection.view_alerts_panel": "View alerts panel",
  "connection.alerts_filter_hint": "The filter only changes what is shown in the alerts panel. The global unread counter in the top bar does not change.",
  "connection.network_firewall": "Network / Firewall",
  "connection.ready_to_collaborate": "Ready to collaborate",
  "connection.tls_active": "TLS active",
  "connection.ca_installed": "CA certificate installed",
  "connection.firewall_rules": "Firewall rules",
  "connection.invite_link": "Invitation link",
  "connection.lan_ip_visible": "Local IP visible",
  "connection.server_active": "Server active",
  "connection.ip": "IP",
  "connection.url": "URL",
  "connection.invite_host_optional": "Invitation host (optional, Tailscale)",
  "connection.invite_host_placeholder": "machine.tailnet.ts.net  or  100.64.x.x",
  "connection.security": "Security",
  "connection.tls": "TLS:",
  "connection.firewall": "Firewall:",
  "connection.profile": "Profile:",
  "connection.system_firewall_rules": "System firewall rules",
  "connection.add_firewall_rule": "Add Firewall Rule",
  "connection.firewall_rules_hint": "If you selected Private network on startup, nothing else is needed. Otherwise, add the rule here.",
  "connection.autostart": "Start with system",
  "connection.autostart_hint": "Enable this so EspejoSync starts when you sign in, minimized to the tray.",
  "connection.autosync_interval": "Server auto-sync interval",
  "connection.autosync_interval_hint": "Every N seconds the server checks for pending changes for collaborator and owner.",
  "connection.autosync_interval_detail": "Lower value = faster sync, higher CPU use. Higher value = lower CPU use, but changes take longer to arrive.",
  "connection.autosync_interval_measurement": "Last sweep {{ago}}s ago \xB7 next in {{next}}s",
  "connection.updates": "Updates",
  "connection.check_updates": "Check for updates",
  "connection.update_checking": "Checking for updates...",
  "connection.update_none": "No updates available (current version: {{current}}).",
  "connection.update_available": "Update available: {{version}} (installed: {{current}}). Install it from the tray or installer.",
  "connection.update_available_packaged": "Update available: {{version}}. {{guidance}}",
  "connection.update_packaged_guidance": "{{guidance}}",
  "connection.update_check_error": "Could not check: {{error}}",
  "connection.update_check_error_toast": "Could not check for updates",
  "connection.tailcat_tunnel": "Tailcat tunnel (embedded)",
  "connection.inactive": "Inactive",
  "connection.tailcat_address_placeholder": "Tailcat address",
  "connection.start": "Start",
  "connection.my_contacts": "My contacts",
  "connection.refresh_list": "Refresh list",
  "connection.contacts_hint": "Contacts are created automatically when accepting invitations or joining projects. To invite, view projects, change the name, or view their activity, use the contact card in the Connections column on the Dashboard.",
  "connection.role": "Role",
  "connection.enable_server_mode": "Enable server mode",
  "connection.server_mode_hint": "This node stores, serves, and parks; the authority decides. Requires restart.",
  "connection.reset_instance": "Reset instance",
  "connection.reset_instance_hint": "Custodied copies will be deleted; connections are kept. Requires restart.",
  "connection.security_gate": "Security / Gate",
  "connection.tls_https": "TLS / HTTPS",
  "connection.https_hint": "HTTPS with a self-signed certificate for secure connections.",
  "settings.category.adjustment": "Adjustment",
  "settings.category.measurement": "Measurement",
  "settings.category.info": "Information",
  "connection.advanced": "Advanced connection",
  "connection.regenerate_cert": "Regenerate cert",
  "connection.download_ca": "Download CA",
  "connection.enable_https": "Enable HTTPS",
  "connection.disable_https": "Disable HTTPS",
  "connection.restart_pending": "Restart pending",
  "connection.cert_pem": "Certificate (PEM)",
  "connection.key_pem": "Private key (PEM)",
  "connection.save_custom_certs": "Save custom certificates",
  "connection.gate_hint": "The gate (master password) is managed from the lock screen at /gate.",
  "connection.about": "About",
  "connection.version": "Version:",
  "connection.build": "Build:",
  "connection.commit": "Commit:",
  "connection.about_docs_hint": "Documentation and update links will be added together with the update engine (future phase).",
  // projects / transfer / sync (24.17-03)
  "transfer.push_confirm": "Send your local changes to the owner for review?",
  "transfer.push_note_label": "Note (optional)",
  "transfer.push_note_placeholder": "e.g. new color grade, scene 3",
  "transfer.push_parked": "{{count}} changes: {{state}}",
  "transfer.send_error": "Error sending: {{message}}",
  "transfer.update_error": "Error updating: {{message}}",
  "transfer.could_not_complete": "The transfer could not be completed.",
  "transfer.project_updated": "Project updated",
  "transfer.pending_collab_changes": "You have {{count}} pending collaborator change(s) to review",
  "transfer.restore_backup_confirm": "Restore this copy over the current file?",
  "transfer.backup_restored": "Copy restored",
  "transfer.restore_error": "Error restoring: {{message}}",
  "transfer.resend_copy_confirm": 'Resend this copy as a new change? "{{path}}" will be restored in your workspace. Your preserved version is not deleted.',
  "transfer.download_error": "Error downloading: {{message}}",
  "transfer.cancel_send_error": "Could not cancel the send",
  "transfer.send_cancelled": "Send cancelled",
  "transfer.cancel_connection_error": "Connection error while cancelling",
  "transfer.delete_backup_confirm": "Delete this backup copy?",
  "transfer.backup_deleted": "Copy deleted",
  "transfer.delete_error": "Error deleting: {{message}}",
  "transfer.not_found": "Transfer not found",
  "transfer.interrupted": "Transfer interrupted",
  "transfer.interrupt_failed": "Could not interrupt the transfer; the server is still running it.",
  "transfer.sync_failed": "The sync could not be completed: {{cause}}",
  "transfer.direction_upload": "Upload",
  "transfer.direction_download": "Download",
  "transfer.direction_progress": "Progress",
  "transfer.no_direction": "no direction",
  "transfer.status.subiendo": "uploading",
  "transfer.status.bajando": "downloading",
  "transfer.status.reintentando": "retrying",
  "transfer.status.iniciando": "Starting",
  "transfer.status.completado": "completed",
  "transfer.status.fallido": "failed",
  "transfer.status.neutral": "No status",
  "transfer.status.parked": "Waiting",
  "transfer.status.applied": "Applied",
  "transfer.status.rejected": "Rejected",
  "transfer.status.expired": "Expired",
  "transfer.status.dismissed": "Dismissed",
  "transfer.status.idle": "Idle",
  "transfer.row_title": "Transfer {{id}} \xB7 session {{session}}",
  "transfer.progress_aria": "{{direction}} of {{name}}",
  "transfer.retry": "Retry",
  "transfer.retry_aria": "Retry transfer of {{name}}",
  "transfer.retry_unknown_direction": "Cannot retry because the direction is unknown.",
  "transfer.retry_title": "Retry this transfer",
  "transfer.interrupt": "Interrupt",
  "transfer.interrupt_aria": "Interrupt transfer of {{name}}",
  "transfer.interrupt_title": "Interrupt this transfer",
  "transfer.interrupt_unavailable": "This transfer cannot be interrupted from here.",
  "transfer.clear": "Remove",
  "transfer.clear_aria": "Remove completed transfer of {{name}}",
  "transfer.clear_title": "Remove the row and clear its state; does not delete files.",
  "transfer.retry_blocked_uploading": "Cannot retry while the transfer is uploading.",
  "transfer.retry_blocked_downloading": "Cannot retry while the transfer is downloading.",
  "transfer.retry_blocked_retrying": "The transfer is already retrying; wait for it to finish.",
  "transfer.empty": "No transfers in progress or pending.",
  "transfer.empty_hint": "Uploads and downloads will appear here when you sync a project.",
  "error.connection": "Connection error",
  "error.connection_detail": "Connection error: {{message}}",
  "projects.sync.checking": "Checking...",
  "projects.sync.up_to_date": "Up to date",
  "projects.sync.syncing": "Syncing",
  "projects.sync.pending": "Pending",
  "projects.sync.error": "Error",
  "projects.sync.offline": "Offline",
  "projects.sync.state_aria": "Sync status: {{state}}",
  "projects.status_detail_title": "Project status",
  "projects.status_state": "Status",
  "projects.status_explanation": "Details",
  "projects.status_last_sync": "Last sync",
  "projects.status_pending": "Pending",
  "projects.status_connection_custodian": "Connection / custodian",
  "projects.status_not_available": "Not available",
  "projects.load_error": "Error loading project",
  "projects.remote_not_found": "Remote project not found",
  "projects.remote_load_error": "Error loading remote project",
  "projects.open_review_error": "Error opening review",
  "projects.owner_only_transfer": "Only the owner can transfer the crown",
  "projects.protected_by": "Protected by {{user}} since {{date}}",
  "projects.already_contact": "Already a contact: {{name}}",
  "projects.connection_error": "Connection error",
  "projects.open_folder_error": "Could not open the folder",
  "projects.folder_opened": "Folder opened in file explorer",
  "projects.path_copied": "Path copied to clipboard: {{path}}",
  "projects.path_ready": "Path ready to copy",
  "projects.project_folder_opened": "Project folder opened",
  "projects.verifying_slow": "Taking a while; checking.",
  "projects.created_slow": "Project created; it took longer than expected",
  "projects.confirm_create_failed": "Could not confirm; check whether it was created",
  "projects.name_required": "Project name is required",
  "projects.location_required": "The physical location is required. Specify the local folder where the project files will live.",
  "projects.create_error": "Error creating project: {{message}}",
  "projects.unlocked": "Project unlocked",
  "projects.locked": "Project locked until sync",
  "projects.unlock_error": "Error unlocking",
  "projects.lock_error": "Error locking",
  "projects.force_sync_started": "Send started: the collaborator will receive the changes on their next sync",
  "projects.send_error": "Error sending",
  "projects.server_delete_failed_local_kept": "Could not remove the project from the server; the local project is kept",
  "projects.deleted_hosted": "Project deleted; server deletion requested",
  "projects.deleted": "Project deleted",
  "projects.delete_error": "Error deleting project",
  "projects.leave_error": "Error leaving the project",
  "projects.leave_error_generic": "Error leaving project",
  "projects.schedule_send_error": "Error sending",
  "projects.schedule_send_ok": "Send scheduled: non-persistent changes will reach {{name}} for review",
  "projects.schedule_send_partial": "Partial send: {{ok}} scheduled, {{failed}} failed ({{reasons}})",
  "projects.schedule_send_failed": "Could not schedule: {{reasons}}",
  "projects.invite_delete_error": "Could not delete the invitation",
  "projects.invite_deleted": "Invitation deleted",
  "projects.invite_link_copied": "Invitation link copied",
  "projects.invite_link_copy_error": "Could not copy the link",
  "projects.members_load_error": "Error loading members",
  "projects.member_revoke_error": "Error revoking member",
  "projects.member_revoked": "Access revoked for {{name}}",
  "projects.exclusions_load_error": "Error loading exclusions",
  "projects.exclusion_revert_error": "Error reverting the exclusion",
  "projects.exclusion_reincluded": "Content re-included",
  "projects.trash_load_error": "Error loading trash",
  "projects.trash_restore_error": "Error restoring the file",
  "projects.trash_restored": "Restored to {{path}}",
  "projects.trash_delete_error": "Error deleting the file",
  "projects.trash_deleted": "File permanently deleted",
  "projects.snapshots_load_error": "Error loading snapshots",
  "projects.snapshot_create_error": "Error creating snapshot",
  "projects.snapshot_created": "Snapshot created",
  "projects.snapshot_created_named": "Snapshot created: {{name}}",
  "projects.snapshot_restore_error": "Error restoring snapshot",
  "projects.snapshot_restored": "Snapshot restored",
  "projects.snapshot_restored_named": "Snapshot restored (backup: {{name}})",
  "projects.snapshot_delete_error": "Error deleting snapshot",
  "projects.snapshot_deleted": "Snapshot deleted",
  "projects.contact_not_found": "Contact not found",
  "projects.pick_project_to_invite": "Choose a project to invite this person",
  "projects.server_contact_info": "This contact is already a collaborator hosted on the server",
  "projects.select_project_to_invite": "Select a project to invite",
  "projects.no_network_address": "There is no network address for this contact; the invitation cannot be sent.",
  "projects.invite_prepared": "Invitation prepared: your contact will see it when they wake up.",
  "projects.invite_delivered": "Invitation delivered to the collaborator; they will see it in Pending when they wake up.",
  "projects.invite_create_error": "Error inviting: {{message}}",
  "projects.syncing_owner": "Syncing with the owner.",
  "projects.role_own_badge": "own",
  "projects.role_remote_badge": "remote",
  "projects.no_activity": "No activity",
  "projects.force_send": "Force send",
  "projects.review_changes_n": "Review {{count}} change{{plural}}",
  "projects.no_pending_changes_short": "No pending changes",
  "projects.pending_changes_count": "Pending changes: {{count}}",
  "projects.sync_now": "Sync now",
  "projects.revoked_label": "Revoked",
  "projects.no_name_label": "no name",
  "projects.receive_changes": "Receive changes",
  "projects.backups": "Backups",
  "projects.remove_remote_project": "Remove remote project",
  "projects.review_incoming_n": "Review {{count}} incoming change{{plural}}",
  "projects.no_incoming_changes": "No incoming changes",
  "projects.incoming_changes_count": "Incoming changes: {{count}}",
  "projects.in_network": "On network",
  "projects.in_contacts": "In contacts",
  "projects.people_group": "People",
  "projects.request_sent_waiting": "Request:",
  "projects.request_sent_waiting_detail": "sent \xB7 waiting for the contact to accept it",
  "projects.view_contact_activity": "View this contact activity",
  "projects.edit_name": "Edit name",
  "projects.more_info": "More info",
  "projects.only_owner_transfer_crown": "Only the owner can transfer the crown",
  "projects.already_contact_name": "Already a contact: {{name}}",
  "projects.project_blocked_owner_banner": "Project locked by the owner",
  "projects.must_sync_to_continue": "you must sync to continue.",
  "projects.locked_collab_tooltip": "Collaborators cannot send changes until you sync",
  "projects.locked_badge_text": "Locked",
  "projects.contact_fallback": "contact",
  "projects.open_folder": "Open folder",
  "projects.no_location_assigned": "No location assigned",
  "projects.sync_error": "Error syncing: {{message}}",
  "projects.persistent_load_error": "Error loading protected resources",
  "projects.persistent_mark_error": "Error marking as protected",
  "projects.persistent_unmark_error": "Error removing protection",
  "projects.persistent_unmark_error_toast": "Error removing protection",
  "projects.not_yet_exists": "It doesn't exist yet: it will be created when you move the folder manually.",
  "projects.empty_title": "No projects yet",
  "projects.empty_hint": "Create a local project or join a remote one with an invitation token.",
  "projects.unlock_title": "Unlock project",
  "projects.lock_title": "Lock project",
  "projects.no_peers": "No other PCs detected on the network.",
  "projects.no_peers_hint": "Make sure the other devices are on and on the same local network.",
  "projects.locked_badge": "Locked",
  "projects.lock_badge": "Lock",
  "projects.on_server": "On server",
  "projects.on_server_title": "Project on server: click to move to local",
  "projects.server_available_title": "Server available: click to host this project",
  "projects.force_send_title": "Force send (available even when the project is locked)",
  "projects.force_sync_confirm": "Send changes to the collaborator? They will receive them on their next sync.",
  "projects.delete_confirm": 'Delete project "{{name}}"? This action cannot be undone.',
  "projects.no_members": "No members",
  "projects.leave_confirm": "Leave this project? You will lose access to its files.",
  "projects.send_changes_confirm": "Send this project's non-persistent changes to {{name}} for review?",
  "projects.send_changes_title": "Send changes",
  "projects.invite_delete_confirm": "This action will remove the invitation from the list. If someone already had it, the link will stop working.",
  "projects.are_you_sure": "Are you sure?",
  "projects.delete_invite_action": "Delete invitation",
  "projects.no_exclusions": "No active exclusions.",
  "projects.reinclude_confirm": "Re-include this content? It will go through review again on the next push.",
  "projects.trash_empty": "Trash is empty.",
  "projects.trash_purge_confirm": "Delete this file permanently? This cannot be undone.",
  "projects.snapshots_empty": "No snapshots yet.",
  "projects.snapshot_create_confirm": "Creating a snapshot copies the whole project tree and may take a while for large projects. Continue?",
  "projects.snapshot_restore_confirm": "Restoring this snapshot replaces the current tree; an automatic backup is saved first. Continue?",
  "projects.snapshot_delete_confirm": "Delete this snapshot? This cannot be undone.",
  "projects.invite_project_title": "Invite to Project",
  "projects.pick_project_placeholder": "Choose a project\u2026",
  "projects.project_fallback": "Project {{id}}",
  "projects.ping_one": "New changes from owner \u2014 1 pending file",
  "projects.ping_many": "New changes from owner \u2014 {{count}} pending files",
  "projects.no_protected_resources": 'No protected resources. Select a folder and use the "Rules" button to mark it.',
  "projects.project_file_kind": "Project file",
  "projects.persistent_load_hint": "It may be a temporary connection problem.",
  "projects.mark_persistent_confirm": "Mark {{path}} as {{kind}}? The content will reach the collaborator automatically, without per-file review.",
  "projects.unmark_persistent_confirm": "Remove protection from {{path}}?",
  "projects.send_server_blocked_aria": "Send to server blocked",
  "projects.send_to_server_aria": "Send to server",
  "sync.conflict_title": "Conflict detected",
  "sync.conflict_resolve": "Resolve",
  "sync.conflict_diff": "Diff",
  "sync.conflict_keep_both": "Keep both",
  "sync.conflict_overwrite": "Overwrite",
  "sync.conflict_resolution_aria": "Conflict resolution",
  "sync.conflict_resolved": "Conflict resolved",
  "sync.bulk_action_done": "Action completed",
  "sync.missing_media_more": " and {{count}} more",
  "sync.missing_media_warning_one": "This edit uses {{count}} clip that is not in the folder: {{names}}{{extra}}.",
  "sync.missing_media_warning_many": "This edit uses {{count}} clips that are not in the folder: {{names}}{{extra}}.",
  "sync.missing_clips_title": "Missing clips in the folder",
  "sync.send_anyway": "Send anyway",
  "sync.cancel_add_clips_first": "Cancel (add clips first)",
  "sync.cancel_send": "Cancel send",
  "sync.cancel_download": "Cancel download",
  "sync.cancel_transfer": "Cancel transfer",
  "sync.send_now": "Send now",
  "sync.connecting": "Connecting...",
  "sync.transfer_in_progress_keep_open": "Transfer in progress. Keep this screen open until it finishes.",
  "sync.review_changes_panel_if_different": "Check the Changes panel. If the server has different files,",
  "sync.keep_your_changes_note": "it will leave a proposal so you can decide whether to keep your changes",
  "sync.review_before_continue": "Review before continuing.",
  "sync.force_sync_started": "Forced sync started",
  "sync.server_unavailable_will_send_on_connect": "Server unavailable. It will be sent when connected.",
  "sync.could_not_start_send_retry": "Could not start the send. Try again.",
  "sync.cancel_transfer_in_progress": "Cancel transfer in progress",
  "sync.no_transfer_in_progress": "There is no transfer in progress.",
  "sync.cancel_send_confirm": "You will cancel the send in progress.",
  "sync.cancel_download_confirm": "You will cancel the download in progress.",
  "sync.transfer_canceled": "Transfer canceled",
  "sync.retry_download": "Retry download",
  "share.link_label": "Link to share",
  "share.create_token": "Create token",
  "projects.invite_pick_prompt_before": "You are about to invite",
  "projects.invite_pick_prompt_after": ". Choose the project now: the invitation targets the project you choose, never an unshared one.",
  "projects.revoke_access_to": "Revoke access for",
  "projects.workspace_copies_aria": "Workspace copies",
  "projects.remove_remote_project_title": 'Remove "{{name}}"',
  "projects.remote_project_fallback": "Remote project #{{id}}",
  "projects.remove_remote_project_body": "All internal project state will be removed",
  "projects.remove_remote_project_body2": "The internal .espejosync and .pending folders will also be deleted.",
  "projects.local_folder_label": "Local folder",
  "projects.remove_keep_files": "Remove and keep my files",
  "projects.remove_and_park_folder": "Remove and also set the folder aside",
  "projects.remove_folder_park_hint": "The folder is not deleted: it is renamed next to itself so you can recover it if you made a mistake.",
  "projects.project_number": "Project #{{id}}",
  "roles.owner": "Owner",
  "roles.collaborator": "Collaborator",
  "projects.change_location": "Change location",
  "projects.path_not_on_device_pick_suggestion": "That path does not exist on this device. Pick a suggestion from the list.",
  "projects.server_blocked_unlock_to_send": "Project locked: unlock it to send it to the server",
  "projects.server_send_blocked": "Server send blocked",
  "projects.server_available_click_to_host": "Server available: click to host this project",
  "projects.send_to_server": "Send to server",
  "projects.upload_to_custodian": "Upload to custodian",
  "projects.no_pending_changes": "No pending changes",
  "projects.review_changes_count": "Review {{count}} changes",
  "projects.review_change_one": "Review 1 change",
  "projects.pending_change_one": "Pending changes: 1",
  "projects.review_incoming_changes_count": "Review {{count}} incoming changes",
  "projects.review_incoming_change_one": "Review 1 incoming change",
  "projects.incoming_change_one": "Incoming changes: 1",
  "projects.add_pc_to_contacts": "Add this PC to your contacts",
  "projects.add_contact": "Add contact",
  "projects.new_menu_contact": "Contact",
  "projects.share_project_with_pc": "Share project with this PC",
  "projects.share_project": "Share project",
  "projects.contact_added_named": "Contact added: {{name}}",
  "projects.new_contact": "new contact",
  "projects.path_copied_to_clipboard": "Path copied to clipboard: {{path}}",
  "projects.copy_path_manually": "Copy this path manually:",
  "projects.locked_until_sync": "Collaborators cannot send changes until you sync",
  "projects.from_invitation": "From invitation",
  "projects.invitation_used_at": "used {{when}}",
  "projects.send_non_persistent_for_review": "Send this project's non-persistent changes to {{name}} for review",
  "projects.leave_project": "Leave project",
  "projects.copy_invite_link": "Copy invitation link",
  "projects.copy_link": "Copy link",
  "projects.delete_pending_invitation": "Delete this pending invitation",
  "projects.user_generic": "user",
  "projects.pending_inclusion": "Pending inclusion",
  "projects.include_member": "Include this member",
  "projects.include": "Include",
  "projects.exclude_member_reason": "Do not include; reject this change with a reason",
  "projects.exclude": "Exclude",
  "projects.user_from_your_projects": "User from your projects",
  "projects.reinclude": "Re-include",
  "projects.invite_to_name": "Invite {{name}}",
  "projects.syncing_with_owner": "Syncing with the owner...",
  "projects.auto_sync_enabled": "Auto-sync enabled",
  "projects.copy_path": "Copy path",
  "projects.could_not_open_folder_path": "Could not open the folder. The path is:",
  "projects.open_from_finder": 'Open the "EspejoSync" file from Finder.',
  "join.submit": "Join",
  "network.status_title": "Network Status",
  "network.mode_label": "Mode:",
  "network.state_label": "Status:",
  "placeholders.project_path": "C:\\Projects\\MyProject",
  "placeholders.project_path_local": "C:\\Projects\\MyLocalProject",
  "placeholders.project_path_drive": "D:\\Projects\\MyProject",
  "sync.conflict_loading_diff": "Loading diff...",
  "sync.conflict_diff_error": "Error loading diff",
  "sync.conflict_diff_no_content": "The server returned no content to compare.",
  "sync.conflict_diff_unknown": "Unrecognized comparison format.",
  "sync.conflict_diff_unexpected": "Unexpected error.",
  "sync.conflict_diff_load_failed": "Could not load the diff",
  "sync.conflict_error_prefix": "Error: {{message}}",
  "sync.owner_conflict_title": "Conflict with an incoming change",
  "sync.owner_merge_manual": "Manual merge",
  "sync.owner_merge_label": "Merge result (paste and edit it here):",
  "sync.owner_merge_hint": "A backup of your current version will be saved before writing.",
  "sync.owner_keep_mine": "Keep mine",
  "sync.owner_accept_theirs": "Accept collaborator's version",
  "sync.owner_save_merge": "Save manual merge",
  "sync.processing": "Processing...",
  "sync.accept_all": "Accept",
  "sync.reject_all": "Reject",
  "sync.accept_all_note_accept": " Conflicting changes will keep your local version (backup copy).",
  "sync.accept_all_note_reject": " Incoming conflicting files will not be downloaded.",
  "sync.change_accepted": "Change accepted",
  "sync.change_accepted_pending": "Change accepted (pending in tree)",
  "sync.change_rejected": "Change rejected",
  "sync.download_done": "Download completed",
  "sync.download_pending": "Download received (pending confirmation)",
  "sync.relocate_paste_path": "Paste the new path where you will move the folder",
  "sync.relocate_saved_closing": "Location saved. Closing the app so you can move the folder\u2026",
  "sync.remote_removed_quarantined": "Project removed. The folder was moved aside to: {{path}}",
  "sync.remote_removed": "Project removed and internal state deleted",
  "sync.remote_remove_error": "Error removing remote project",
  "sync.accepting_invite_server": "Accepting invitation in the server data folder...",
  "sync.accepting_contact": "Accepting contact request...",
  "sync.project_added": "Project added",
  "sync.contact_accepted": "Request accepted",
  "sync.contact_rejected": "Request rejected",
  "sync.server_only_action": "Error: this action is only available in server mode",
  "sync.accept_shared_title": "Accept shared project",
  "sync.accept_shared_msg": '"{project}" was shared by {from}. Choose the local folder where to store it.',
  "sync.other_instance": "another instance",
  "sync.reject_invite_confirm": "Reject this invitation?",
  "sync.local_folder_required": "You must specify a local folder",
  "sync.request_sent_label": "Request sent",
  "sync.new_invite_label": "New invitation",
  "sync.contact_request_accepted": "Your contact accepted the request: they are now verified",
  "sync.contact_request_rejected": "Your contact rejected the request",
  "sync.resolve_membership_error": "Error resolving membership",
  "sync.resolve_membership_failed": "Could not resolve membership",
  "sync.member_included": "Member included; the change is still pending",
  "sync.member_excluded": "Member not included; change rejected",
  "changes.preview_open_error": "Could not open the file",
  "changes.preview_load_error": "Could not load the preview",
  "changes.unconfirmed_state": "Pending authority decision",
  "changes.save_copy_all": "Save copy of all",
  "changes.save_copy": "Save copy",
  "changes.open": "Open",
  "changes.open_external_title": "Open with system application",
  "changes.invalid_open": "Invalid change to open",
  "changes.opened_external": "File opened with system application",
  "changes.preview_unavailable": "Preview not available",
  "changes.preview_unavailable_body": "This file cannot be previewed inside the application. You can open it with the system application.",
  "changes.invalid_preview": "Invalid change to preview",
  "changes.preview_title": "File preview",
  "changes.preview_aria": "File preview {{name}}",
  "changes.preview_change_title": "Change preview",
  "changes.panel_unavailable": "Error: Changes panel not available",
  "changes.transfer_crown_title": "Transfer crown",
  "changes.transfer_crown_confirm": "Transfer the crown to {{name}}?",
  "changes.transfer_crown_body": "YOU WILL LOSE TOTAL CONTROL of the project. Confirm?",
  "changes.transfer_crown_yes": "Yes, transfer",
  "changes.row_not_in_matrix": "Row {{n}} is no longer in the matrix; reload changes",
  "changes.kind_deletion": "Deletion",
  "changes.kind_modification": "Modification",
  "changes.desc_default": "The change is applied to the project; the other side receives it on their next sync.",
  "changes.desc_modification": "The existing version is replaced by the incoming one.",
  "changes.desc_revert": "Returns to the version before this change.",
  "changes.desc_force_accept": "The change is applied without waiting for the next sync.",
  "changes.owner_context_collaborator": "As a collaborator, the owner will decide on this change; your action is recorded and their decision is final.",
  "changes.owner_context_owner": "As owner you decide on the review queue: the action is applied and the collaborator receives it on sync.",
  "changes.no_active_project": "No active project",
  "changes.no_change_row_pending": "No changes: the row is still pending",
  "changes.unsupported_action": "Unsupported action: {{action}}",
  "changes.queue_empty": "Empty queue: no pending changes",
  "changes.invalid_transfer_target": "Invalid collaborator for crown transfer",
  "changes.preview_load_http_error": "Could not load the preview (HTTP {{status}})",
  "changes.preview_read_error": "Could not read the preview",
  "changes.load_matrix_error": "Error loading decision matrix",
  "changes.run_action_error": "Error running action",
  "changes.transfer_crown_error": "Error transferring crown",
  "changes.filter_all": "All",
  "changes.filter_conflicts": "Conflicts",
  "changes.filter_pending": "Pending",
  "changes.filter_history": "History",
  "changes.filter_crown": "Crown",
  "changes.no_pending": "No pending changes",
  "changes.no_filter_match": "No changes for this filter.",
  "changes.rejection_reason_label": "Rejection reason",
  "changes.send_note_label": "Send note",
  "changes.conflict": "Conflict",
  "changes.ownership_transfer": "Ownership transfer",
  "changes.keep_both_versions_note": "Both versions are kept without overwriting either.",
  "changes.no_actions_available": "This change has no actions available on your side.",
  "changes.close_detail": "Close detail",
  "changes.reject_consequence": "The change is discarded: it is not applied and leaves the queue.",
  "changes.kind_upload": "Upload",
  "changes.no_changes": "No changes",
  "changes.no_pending_project": "No pending changes in this project",
  "changes.empty_hint_owner": "When there are changes from your collaborators, they will appear here.",
  "changes.only_read_hint": "Read-only view: changes you sent will appear here so you can see their status.",
  "changes.select_all": "Select all",
  "changes.selected_count": "{{count}} selected",
  "changes.bulk_hint_owner": "To apply: decide per row, or select several and use the buttons below.",
  "changes.clear_selection": "Clear",
  "changes.role_owner": "Owner",
  "changes.role_collaborator": "Collaborator",
  "changes.role_you_owner": "You (Current owner)",
  "changes.choose_collaborator": "Choose collaborator...",
  "changes.select_new_owner": "Select new owner",
  "changes.transfer_ownership_row_title": "Transfer project ownership",
  "changes.offered": "Offered",
  "changes.transfer_btn": "Transfer",
  "changes.col_file": "File",
  "changes.col_you": "You",
  "changes.col_state": "State",
  "changes.col_actions": "Actions",
  "changes.decision_registered": "Change recorded: {{state}}",
  "changes.decision_registered_custodian": "Change recorded by custodian",
  "changes.crown_transferred": "Crown transferred to {{name}}",
  "common.saving": "Saving\u2026",
  "projects.collaborator_rules_title": "Per-collaborator sync restrictions",
  "projects.collaborator_rules_hint": "Define what each collaborator can sync. Rules are evaluated on the server before accepting changes.",
  "projects.collaborator_rules_select": "Collaborator",
  "projects.collaborator_rules_kind": "Restriction type",
  "projects.collaborator_rules_value": "Value",
  "projects.collaborator_rules_add": "Add restriction",
  "projects.collaborator_rules_none": "No restrictions for this collaborator.",
  "projects.collaborator_rules_empty": "No collaborators in this project.",
  "projects.collaborator_rule_deny_ext": "Forbidden extension",
  "projects.collaborator_rule_max_size": "Max size (MB)",
  "projects.collaborator_rule_deny_folder": "Forbidden folder",
  "projects.collaborator_rule_value_ext_placeholder": ".prproj",
  "projects.collaborator_rule_value_size_placeholder": "1024",
  "projects.collaborator_rule_value_folder_placeholder": "footage/raw",
  "projects.collaborator_rule_saved_error": "Could not save the restriction.",
  "projects.collaborator_rule_delete_error": "Could not delete the restriction.",
  "projects.collaborator_rule_max_size_hint": "MB",
  "projects.rule_remove": "Remove rule",
  "transfer.project_fallback": "Project {{id}}",
  "transfer.source_bridge": "bridge",
  "transfer.source_download": "download",
  "transfer.source_inbox": "inbox",
  "transfer.source_server": "server",
  "transfer.source_sync": "sync",
  "transfer.source_upload": "upload",
  // join (24.17-04)
  "join.title": "EspejoSync \u2014 Mirrors that look at each other | Join Project",
  "join.subtitle": "Join Project",
  "join.token_detected_info": "An invitation token was detected in the URL.",
  "join.token_detected_label": "Detected token",
  "join.how_to_title": "To join the project:",
  "join.step_open": "Open your own EspejoSync instance",
  "join.step_go": "Go to My Projects > Join Project",
  "join.step_paste": "Paste this token",
  "join.copy_token": "Copy token",
  "join.copy_feedback_copied": 'Token copied. Open your EspejoSync instance and paste it in "Join Project".',
  "join.copy_feedback_manual": "Could not copy automatically. Select the token and copy it manually.",
  "join.no_token_intro": "No invitation token was detected in the URL.",
  "join.no_token_help": "To join a project, ask the owner for the invitation token and paste it in your EspejoSync instance at",
  "join.no_token_target": "My Projects > Join Project",
  // network (24.17-04)
  "network.status_lan_ok": "Connected (LAN)",
  "network.status_lan_no_ip": "LAN only (no IP)",
  "network.status_tailcat_ok": "Connected (Tailcat)",
  "network.status_tailcat_reconnecting": "Tailcat: Reconnecting...",
  "network.status_relay_ok": "Connected (Relay)",
  "network.status_relay_no_connection": "Relay: No connection",
  "network.status_unknown": "Unknown",
  "network.reason_checked_locally": "checked locally",
  "network.reason_local_route_available": "local route available",
  "network.warn_plain_http": "You are on plain HTTP: anyone on your local network can read the traffic. Enable HTTPS in Settings.",
  "network.warn_tunnel_cleartext": "Tunnel active without HTTPS: your credentials travel in cleartext to the relay. Enable HTTPS.",
  "network.warn_derp_limited": "Limited Tailcat connection (rate-limited DERP): speed may be low. Use it to collaborate, not for heavy video.",
  "network.share_state_pending": "Pending",
  "network.share_state_accepted": "Accepted",
  "network.share_state_rejected": "Rejected",
  "network.share_state_sent": "Request sent",
  "network.share_unknown_origin": "unknown origin",
  "network.contact_request": "Contact request",
  "network.accept_request": "Accept request",
  "network.reject_request": "Reject request",
  "network.share_from": "From:",
  "network.project_fallback": "Project",
  "network.accept_invite": "Accept invitation",
  "network.reject_invite": "Reject invitation",
  "network.server_active": "Server active",
  "network.invite_host_manual": 'Set manually: collaborators use "{{host}}".',
  "network.invite_host_auto": 'Automatic: currently "{{host}}". If you use Tailscale and need a fixed URL, enter the tailnet hostname here (e.g. machine.tailnet.ts.net).',
  "network.invite_host_lan_only": "Only applies in LAN mode (no active internet tunnel).",
  "network.active": "Active",
  "network.tailcat_stopped_same_address": "Stopped (same address)",
  "network.inactive": "Inactive",
  "network.stop": "Stop",
  "network.start": "Start",
  "network.error_prefix": "Error: {{message}}",
  "network.tailcat_active_hint": "Tailcat active: the route is chosen automatically from the signed invitation.",
  "network.tailcat_create_hint": "Create an embedded Tailcat tunnel (no account, no installation) to enable collaboration from the Internet.",
  "network.error": "Network error",
  "network.healthy": "Healthy",
  "network.unhealthy": "Issues detected",
  "network.status_updated": "Status updated",
  "network.tunnel_disconnected_lan_fallback": "Tunnel disconnected: LAN route is now used. To go back to Internet, start the tunnel from Connection.",
  "network.tunnel_disconnect_error": "Error disconnecting the tunnel",
  "network.regenerate_tls_confirm": "Regenerate the TLS certificate? This invalidates invitations signed with cert_fp and installed CAs; you will need to share the link/install the CA again.",
  "network.regenerating": "Regenerating...",
  "network.tls_regenerated": "TLS certificate regenerated",
  "network.unknown_error": "unknown",
  "network.ca_unavailable_tls_disabled": "CA not available (TLS disabled)",
  "network.ca_download_failed": "Could not download CA",
  "network.ca_downloaded": "CA downloaded as ca.pem",
  "network.ca_download_error": "Error downloading CA: {{message}}",
  "network.cert_key_required": "Certificate and key are required",
  "network.cert_pem_format_error": "The certificate must start with -----BEGIN CERTIFICATE-----",
  "network.key_pem_format_error": "The private key must start with -----BEGIN PRIVATE KEY----- or -----BEGIN RSA PRIVATE KEY-----",
  "network.saving": "Saving...",
  "network.custom_certs_saved_restart": "Custom certificates saved. Restart the server to apply.",
  "network.could_not_save": "Could not save",
  "network.rules_ok": "Rules OK",
  "network.rules_missing": "No rules",
  "network.profile_private_ok": "Private (OK)",
  "network.profile_public_warning": "Public (may block)",
  "network.profile_domain": "Domain",
  "network.unknown": "Unknown",
  "network.admin_ok": "Admin (OK)",
  "network.not_admin": "Not admin",
  "network.discovery_active": "Active (multicast + broadcast + HTTP)",
  "network.firewall_hint_add_rule": 'Click "Add Firewall Rule" to allow incoming connections.',
  "network.firewall_hint_no_admin_intro": "You do not have admin permissions. Options:",
  "network.firewall_hint_no_admin_option1": '1. Close the program, right-click > "Run as administrator" and press the button.',
  "network.firewall_hint_no_admin_option2": "2. Or manually in cmd as admin: ",
  "network.firewall_hint_configured": 'Firewall configured correctly. If the collaborator cannot connect, check that both are on the same network and that the network is "Private".',
  "network.readiness.tls_active": "TLS active",
  "network.readiness.ca_installed": "CA certificate installed",
  "network.readiness.firewall_rules_exist": "Firewall rules",
  "network.readiness.invite_url_ok": "Invitation link",
  "network.readiness.lan_ip": "Local IP visible",
  "network.readiness.domain_configured": "Own domain configured",
  "network.readiness.domain_expiring": "Domain renewal due (< 120 days)",
  "network.readiness.domain_expired": "Domain expired",
  "network.readiness.frp_port_ok": "Port 7000 reachable",
  "network.readiness.frp_port_fail": "Port 7000 not reachable",
  "network.readiness.cf_credentials_ok": "Credentials valid",
  "network.readiness.cf_credentials_missing": "Missing credentials.json",
  "network.ca_status.installed": "installed",
  "network.ca_status.skipped": "not applicable",
  "network.ca_status.failed": "failed \u2014 retry",
  "network.ca_status.installing": "installing\u2026",
  "network.readiness_check_failed": "Could not check status",
  "network.readiness_ready_title": "Ready to collaborate",
  "network.readiness_missing_title": "Steps missing",
  "network.readiness_ready_summary": "This node can receive collaborations.",
  "network.readiness_missing_prefix": "Missing: ",
  "network.readiness_restart_https": "Restart EspejoSync to apply the HTTPS change.",
  "network.readiness_admin_hint": 'Firewall rules were not applied automatically: run the app as administrator or use "Add Firewall Rule".',
  "network.firewall_setup_ok": "Firewall configured automatically.",
  "network.firewall_setup_needs_admin": "Automatic firewall setup requires administrator permissions.",
  "network.firewall_setup_error": "Automatic firewall setup failed. Add the rule manually.",
  "network.https_enable_restart": "HTTPS will be enabled when EspejoSync restarts.",
  "network.https_disable_restart": "HTTPS will be disabled when EspejoSync restarts.",
  "network.https_config_updated": "HTTPS configuration updated.",
  "network.lan_mode_share_url": "LAN mode (default). Your share URL:\n{{url}}",
  "network.firewall_needs_admin_hint": "Run as administrator and try again.",
  "network.firewall_rules_add_failed": "Could not add firewall rules:\n\n{{hint}}",
  "network.firewall_rule_added": "Firewall rule added on port {{port}}.\nThe collaborator should now be able to connect.",
  "network.tunnel_stopped_lan": "Tunnel stopped. You are back in LAN mode.",
  "network.tunnel_started_waiting_url": "Tunnel started. Waiting for the URL (this may take a few seconds)... go back to the Network tab in a moment.",
  "network.named_tunnel_started": "Named tunnel started: {{url}}",
  "network.frp_tunnel_waiting_url": "FRP tunnel started. Waiting for the server URL...",
  "network.named_tunnel_saved": "Named tunnel saved. You can now press Expose server.",
  "network.named_tunnel_cleared": "Back to quick tunnel (random trycloudflare.com URL)",
  "network.relay_started": "Relay started. Share the token and base domain with your collaborators.",
  "network.relay_stopped": "Relay stopped.",
  "network.invite_host_updated": "Invitation host updated.",
  "network.tailcat_started": "Tailcat tunnel started. The address is included in new invitations.",
  "network.tailcat_stopped": "Tailcat tunnel stopped (the address stays the same for collaborators).",
  "network.no_tailcat_address": "No Tailcat address",
  "network.tailcat_address_copied": "Tailcat address copied",
  "network.tailcat_address_copy_error": "Could not copy the Tailcat address",
  "network.relay_disabled": "disabled",
  "network.relay_dns_warning_title": "DNS warning",
  "network.relay_dns_warning_line1": "The domain",
  "network.relay_dns_warning_line1b": "Make sure it points to this machine's server (A/AAAA record); otherwise collaborators will not reach the relay.",
  "network.relay_dns_warning_line2": "Make sure the wildcard (*.<domain>) also points to this machine and that ports 7000 and 80 are open in the router/firewall: without them collaborators will not reach the relay.",
  "network.relay_active": "Relay active",
  "network.relay_base_domain": "Base domain",
  "network.relay_configured_pending": "Relay configured and pending start.",
  "network.relay_additional_ports": "additional",
  "network.relay_expose_warning": "This relay exposes these ports to the Internet. Only continue if you know what you are doing.",
  "network.relay_ports_label": "Ports",
  // files (24.17-05)
  "files.empty_folder": "Empty folder",
  "files.empty_folder_hint": "Create a folder to get started.",
  "files.new_folder": "New folder",
  "files.view_mode_grid": "Grid view",
  "files.view_mode_list": "List view",
  "files.sort_by": "Sort by",
  "files.sort_name_asc": "Name (A-Z)",
  "files.sort_name_desc": "Name (Z-A)",
  "files.sort_size_asc": "Size (smallest)",
  "files.sort_size_desc": "Size (largest)",
  "files.sort_date_asc": "Date (oldest)",
  "files.sort_date_desc": "Date (newest)",
  "files.rename": "Rename",
  "files.rename_prompt": "New name for {{name}}",
  "files.rename_error": "Could not rename",
  "files.rename_invalid": "Invalid name: it cannot contain path separators or forbidden characters.",
  "files.rename_exists": "A file or folder with that name already exists",
  "files.rename_success": "Renamed",
  "files.select_row": "Select {{name}}",
  "files.filter_placeholder": "Filter by name\u2026",
  "files.filter_aria": "Filter files by name",
  "files.download": "Download",
  "files.path_copy_error": "Could not copy path",
  "files.path_copied": "Path copied",
  "files.copy_path": "Copy path",
  "files.open": "Open",
  "files.preview_title": "Preview",
  "files.preview_error": "Could not open preview",
  "files.preview_unavailable": "This file type cannot be previewed here.",
  "files.preview_meta_name": "Name",
  "files.preview_meta_size": "Size",
  "files.preview_meta_type": "Type",
  "files.preview_video_note": "Video playback is not available inside the app.",
  "files.preview_video_unsupported": "Your browser cannot play this video here. Use Download.",
  "files.delete_short": "X",
  "files.load_error": "Error loading: {{message}}",
  "files.root": "Root",
  "files.up": "Up",
  "files.up_parent_title": "Go up to parent folder",
  "files.type_folder": "Folder",
  "files.type_app": "Type",
  "files.overwritten": "Overwritten",
  "files.type_document": "Document",
  "files.type_pdf": "PDF",
  "files.type_spreadsheet": "Spreadsheet",
  "files.type_image": "Image",
  "files.type_video": "Video",
  "files.type_audio": "Audio",
  "files.type_code": "Code",
  "files.type_archive": "Archive",
  "files.type_design": "Design",
  "files.type_project": "Project",
  "files.type_executable": "Executable",
  "files.type_database": "Database",
  "files.type_log": "Log",
  "files.type_font": "Font",
  "files.type_file": "File",
  "files.selected_count": "{{count}} selected",
  "files.selected_none": "0 selected",
  "files.search_match_count": "{{matched}} of {{total}} file(s) match",
  "files.none_selected": "No files selected",
  "files.action_delete": "Delete",
  "files.action_mark_persistent": "Mark as persistent",
  "files.action_mark_project_file": "Mark as project file",
  "files.bulk_confirm_message": "{{action}} {{count}} item(s)?",
  "files.bulk_more": "\u2022 ... and {{count}} more",
  "files.bulk_delete_title": "Confirm bulk delete",
  "files.bulk_delete_placeholder": "Type DELETE to confirm",
  "files.persistent_files_title": "Persistent files",
  "files.mark_persistent_title": "Mark as persistent",
  "files.mark_action": "Mark",
  "files.trash_title": "Trash",
  "files.bulk_actions_aria": "Bulk actions",
  "files.bulk_action_title": "Confirm bulk {{action}}",
  "files.bulk_action_error": "Bulk action error",
  "files.bulk_delete_success": "{{count}} item(s) deleted successfully",
  "files.bulk_update_success": "{{count}} item(s) updated successfully",
  "files.bulk_failed": "{{count}} failed: {{reasons}}",
  "files.kind_persistent": "persistent",
  "files.kind_make_persistent": "Convert to persistent",
  "files.kind_persistent_hint": "A persistent file is not deleted by mistake and always syncs with the rest of the project.",
  "files.kind_project_file": "project file",
  "files.kind_make_project_file": "Mark as project file",
  "files.kind_project_file_hint": "The file is tagged as project material, visible to other members.",
  "files.reason_not_found": "not found",
  "files.reason_access_denied": "access denied",
  "files.reason_failed_mark": "could not mark",
  "files.reason_failed_delete": "could not delete",
  "files.reason_internal_error": "internal error",
  "files.reason_unknown": "unknown error",
  "files.none_match_search": "No selected files match the search",
  "files.edit_summary_search": "{{candidates}} of {{selected}} selected file(s) match the search",
  "files.edit_summary": "{{count}} selected file(s)",
  "files.select_one": "Select at least one file",
  "files.bulk_edit_error": "Error editing files",
  "files.bulk_marked_success": "{{count}} file(s) marked as {{kind}}",
  "files.bulk_edit_failed_item": "{{path}}: {{reason}} \u2014 skipped",
  "files.bulk_edit_more": "; and {{count}} more",
  "files.bulk_edit_failed": "{{count}} not edited: {{details}}",
  "files.uploading": "Uploading file(s)...",
  "files.transfer_title": "Transfer",
  "files.upload_success": "File(s) uploaded",
  "files.upload_error": "Error uploading",
  "files.upload_connection_error": "Connection error while uploading",
  "files.mkdir_prompt": "Name of the new folder:",
  "files.mkdir_placeholder": "New folder",
  "files.mkdir_error": "Error creating folder",
  "files.delete_confirm": 'Delete "{{name}}"?',
  "files.delete_error": "Error deleting",
  // users (24.17-05)
  "users.identity_read_error": "Could not read identity",
  "users.tailcat_required_for_contact_link": "Enable Tailcat before generating the contact link",
  "users.contact_link_copied": "Contact link copied",
  "users.no_connected_users": "You have no connected users yet",
  "users.direct_contact": "Direct contact",
  "users.no_registered_users": "No registered users",
  "users.status_active": "Active",
  "users.status_pending": "Pending",
  "users.delete": "Delete",
  "users.name_password_required": "Name and password required",
  "users.create_error": "Error creating user",
  "users.delete_confirm": "Delete this user?",
  "users.delete_error": "Error deleting",
  "users.no_projects": "No projects",
  "users.none": "None",
  "users.leave_project_title": "Leave this project (the contact is kept)",
  "users.leave_project": "Leave",
  "users.projects_they_own": "Projects they own",
  "users.projects_they_access": "Projects they have access to",
  "users.role_owner": "owner",
  "users.role_collaborator": "collaborator",
  "users.owner_of_collab": "Owner of (I collaborate)",
  "users.collaborator_in": "Collaborator in (their projects)",
  "users.this_project": "this project",
  "users.revoke_hosted_confirm": "Remove \xAB{{name}}\xBB from the server?",
  "users.leave_shared_confirm": "Leave \xAB{{name}}\xBB? You will stop collaborating on this project. The contact is kept.",
  "users.no_contact_address": "No contact address: nothing was changed",
  "users.remote_project_not_found_local": "Remote project not found on this instance; nothing was changed",
  "users.multiple_remote_matches": "Multiple projects match; for safety, remove it from Remote projects",
  "users.verified": "verified",
  "users.not_verified": "unverified",
  "users.identity_label": "Identity:",
  "users.server_label": "Server:",
  "users.tailcat_label": "Tailcat:",
  "users.tailcat_configured": "Configured",
  "users.tailcat_reveal": "Reveal",
  "users.tailcat_hide": "Hide",
  "users.tailcat_copied": "Tailcat address copied",
  "users.tailcat_copy_failed": "Could not copy Tailcat address",
  "users.collaborates_in": "Collaborates in:",
  "users.invitable_to": "Invitable to:",
  "users.last_activity": "Last activity:",
  "users.hosted_projects": "Hosted projects",
  "users.shared_projects": "Shared projects",
  "users.network_and_address": "Network and address",
  "users.contacts_count": "{{count}} contact(s)",
  "users.no_contacts_yet": "No contacts yet",
  "users.no_contacts_hint": "They are created automatically when accepting invitations or joining projects.",
  "users.delete_mutual_contact": "Delete mutual contact",
  "users.load_contacts_error": "Error loading contacts",
  "users.load_contacts_hint": "It may be a temporary connection issue.",
  "users.name_empty_warning": "Name cannot be empty",
  "users.name_updated": "Name updated",
  "users.save_error": "Error saving",
  "users.contact_saved_deferred": "Contact saved. No reachable address right now: the request will be sent when the contact appears on your network; for another network, add them with their server link (includes URL and tunnel).",
  "users.this_server": "this server",
  "users.this_contact": "this contact",
  "users.delete_mutual_confirm": "Delete contact on BOTH sides? Synced projects will be removed.{{suffix}}",
  "users.delete_mutual_title": "Delete mutual contact",
  "users.contact_deleted_synced": "Contact and synced projects deleted",
  "users.affected_projects": "Affected projects: {{names}}.",
  "users.delete_contact_title": "Delete contact",
  "users.delete_contact_message": "Do you want to remove this contact from your list?",
  "users.delete_contact_confirm_title": "Confirm deletion",
  "users.delete_contact_confirm_message": "Deleting this contact will cut the connection with ALL remote projects shared with them.{{affected}}",
  "users.delete_confirm_action": "Yes, delete",
  "users.contact_deleted": "Contact deleted",
  "users.profile_load_error": "Error loading profile",
  "users.default_name": "User",
  "users.profile_updated": "Profile updated",
  "users.profile_update_error": "Error updating profile",
  "users.sync_contacts_error": "Error syncing contacts",
  "users.invalid_user_id": "Invalid user ID",
  "users.contact_already_exists": "Contact already exists",
  "users.user_fallback": "User {{suffix}}",
  "users.contact_saved_local_pending": "Contact saved locally; the DID request will confirm creation",
  "users.custodian_delete_not_confirmed": "The custodian did not confirm contact deletion",
  "users.delete_contact_error": "Could not delete contact",
  "users.custodian_rename_not_confirmed": "The custodian did not confirm the name change",
  "users.rename_error": "Could not update name",
  "users.never": "Never",
  "users.active_now": "active now",
  "users.minutes_ago": "{{count}} min ago",
  "users.hours_ago": "{{count}} h ago",
  "users.days_ago": "{{count}} d ago",
  "users.user_fallback_id": "User {{id}}",
  "users.contact_rename_confirmed": "Name updated on custodian",
  "users.contact_rename_local": "Name saved locally",
  "users.invalid_did_message": "Invalid identity token. Paste the DID exactly as shown in the profile, for example: {{example}}",
  "users.duplicate_did_named": "Contact already exists (\xAB{{name}}\xBB): kept in your list without duplicates.",
  "users.duplicate_did": "Contact already exists: kept in your list without duplicates.",
  "users.contact_request_sent_pending": "Contact request sent: the contact will appear verified when they accept it.",
  "users.contact_added": "Contact added",
  "users.invite_delivery_failed": "could not deliver invitation",
  "users.contact_not_notified_manual": "The contact was not notified; use the link to invite manually",
  "users.invite_error": "Error inviting: {{message}}",
  "users.invite_sent_to_contact": "Invitation sent to contact",
  "users.member_added_to_project": "Member added to project",
  "users.invite_general_lan_title": "Invite or share a project with this contact on the local network",
  "users.invite_general_title": "Invite this person to a project (you will choose the project next)",
  "users.invite_created": "Invitation created",
  "users.invite_create_error": "Error creating invitation",
  "users.invite_link_copied": "Link copied to clipboard",
  "users.invite_link_copy_error": "Could not copy link to clipboard",
  "users.invalid_token": "Invalid token",
  "users.invite_accepted": "Invitation accepted",
  "users.invite_accept_error": "Error accepting invitation",
  "users.reject_invite_title": "Reject invitation",
  "users.reject_invite_confirm": "Are you sure you want to reject this invitation?",
  "users.reject": "Reject",
  "users.invite_rejected": "Invitation rejected",
  "users.invite_reject_error": "Error rejecting invitation",
  "users.join_project_title": "Join project",
  "users.join_project_confirm": "Do you want to join this project?",
  "users.join": "Join",
  "users.server_fallback": "Server",
  "users.from_server_suffix": "from server",
  // auth/shell/ui-helper (24.17-06)
  "auth.operator_default": "Operator",
  "common.hide": "Hide",
  "common.show": "Show",
  "common.no_data": "No data",
  "common.continue": "Continue",
  "common.create": "Create",
  "common.delete": "Delete",
  "common.remove": "Remove",
  "common.server": "Server",
  "common.you": "You",
  "common.all_masc": "all",
  "common.all_neutral": "all",
  "common.status": "Status",
  "common.internal_error": "Internal error",
  "common.revoke": "Revoke",
  "common.refresh": "Refresh",
  "common.note_optional": "Note (optional)",
  "common.confirm": "Confirm",
  "common.ok": "OK",
  "common.select": "Select",
  "backend.starting": "Starting EspejoSync...",
  "backend.starting_connecting": "Starting EspejoSync... (connecting)",
  "backend.subsystem_db": "database",
  "backend.subsystem_storage": "storage",
  "backend.subsystem_network": "network",
  "backend.subsystem_gate": "access gate",
  "backend.subsystem_http": "HTTP server",
  "backend.ready": "Ready",
  "backend.failed": "Failed",
  "backend.checking": "Checking...",
  "backend.database": "Database",
  "backend.storage": "Storage",
  "backend.subsystems_status": "Subsystem status",
  "time.seconds_ago": "{{count}} s ago",
  "confirm.dangerous_step2_title": "Are you completely sure?",
  "confirm.dangerous_yes_confirm": "Yes, confirm",
  "file_browser.select_folder": "Select folder",
  "file_browser.no_subfolders": "No subfolders",
  "file_browser.no_subfolders_hint": "You can select this folder even if it has no subfolders.",
  "file_browser.load_error": "Error loading folder",
  "files.bulk_delete_confirm_word": "DELETE",
  "alerts.filtered": "Filtered alerts",
  "auth.label": "Authentication",
  "common.action": "Action",
  "common.actions": "Actions",
  "common.add": "Add",
  "common.attempts": "Attempts",
  "common.created": "Created",
  "common.date": "Date",
  "common.description": "Description",
  "common.details": "Details",
  "common.edit": "Edit",
  "common.folder": "Folder",
  "common.name": "Name",
  "common.new": "New",
  "common.options": "Options",
  "common.project": "Project",
  "server.no_activity_idle": "No activity",
  "server.hosted_projects_authority": "Hosted project authority",
  "server.path_not_writable": "The path is not writable",
  "server.low_free_space": "Low free disk space remaining",
  "server.transfer_receiving": "Receiving",
  "server.transfer_sending": "Sending",
  "server.server_role": "Server",
  "server.request_send_failed": "Could not send the request ({{status}})",
  "server.status_load_error": "Could not load server status.",
  "server.status_load_error_detail": "Could not load server status{{detail}}.",
  "server.unc_warning": "Looks like a network (UNC) path. Continue at your own risk.",
  "server.local_label": "Local",
  "server.local_project_title": "Local project on this machine: always available, no connection needed.",
  "server.local_project_aria": "Local project",
  "server.receiving": "Receiving",
  "server.starting": "starting...",
  "server.rule_persistent": "Persistent",
  "server.rule_project": "Project",
  "server.rule_include": "Include",
  "server.rule_exclude": "Exclude",
  "server.collaborator_unnamed": "Unnamed collaborator",
  "server.reachable": "\u25CF Reachable",
  "server.no_signal": "\u25CB No signal",
  "server.never": "\u2014 Never",
  "server.remove_from_server": "Remove project from server",
  "server.in_server": "On server",
  "server.blocked_unlock_to_send": "Locked: unlock to send",
  "server.add_server_first": "Add a server in Connections first",
  "server.send_project_confirm": 'Send project to "{{name}}"?',
  "server.presence_never_title": "No sync exchanges yet. Presence is derived from real sync traffic, not heartbeats.",
  "server.never_contacted": "Never contacted",
  "server.presence_reachable_title": "Reachable: last real exchange was {{rel}}. Presence is derived from sync traffic, not heartbeats.",
  "server.reachable_last_exchange": "Reachable, last exchange {{rel}}",
  "server.presence_no_signal_title": "No signal: last real exchange was {{rel}}. Presence is derived from sync traffic, not heartbeats.",
  "server.no_signal_last_exchange": "No signal, last exchange {{rel}}",
  "server.unknown_date": "on unknown date",
  "server.unknown": "unknown",
  "activity.sync_push_started": "started sending changes in",
  "activity.sync_push_received": "received changes in",
  "activity.sync_pull_started": "started updating",
  "activity.sync_pull_received": "served changes from",
  "activity.sync_push_skipped": "skipped an excluded change in",
  "activity.auto_sync_applied": "auto-applied (auto-sync) in",
  "activity.upload": "uploaded files to",
  "activity.delete": "deleted",
  "activity.mkdir": "created folder in",
  "activity.move": "moved",
  "activity.download": "downloaded from",
  "activity.sync_push_failed": "could not send changes to",
  "activity.sync_pull_failed": "could not update",
  "activity.changes_published": "published new changes in",
  "activity.sync_completed": "completed sync of",
  "activity.exclusion_created": "permanently rejected in",
  "activity.exclusion_reverted": "re-included in",
  "activity.permanent_refusal": "permanently rejected in review",
  "activity.accepted_change": "accepted a change in",
  "activity.rejected_change": "rejected a change in",
  "alerts.marked_here": "{{count}} marked here",
  "common.send": "Send",
  "common.size": "Size",
  "common.state": "Status",
  "common.pending": "Pending",
  "common.type": "Type",
  "common.user": "User",
  "files.drop_files_here": "Drop files here",
  "files.edit_selected_files": "Edit selected files",
  "files.search_selection_aria": "Search among selected files",
  "files.search_selection_placeholder": "Search in selection",
  "files.select_all": "Select all",
  "files.title": "Files",
  "nav.account": "Account",
  "nav.profile": "Profile",
  "nav.change_name": "Change name",
  "nav.logout": "Log out",
  "nav.view_my_profile": "View my profile",
  "nav.open_my_profile": "Open my profile",
  "app.title": "EspejoSync - Mirrors that see each other",
  "network.disconnect_tunnel_lan": "Disconnect tunnel (return to LAN)",
  "network.label": "Network",
  "network.status_current": "Current connection status",
  "projects.auto_sync_always_persistent": "Auto-sync: always enabled for persistent resources",
  "projects.backup_copies_count_suffix": "backup copy/copies",
  "projects.backups_hint": "Copies kept in your workspace and project backups. Restoring returns the file to your folder.",
  "projects.change_location_title": "Change project location",
  "projects.changes": "Changes",
  "projects.changes_need_decision": "Changes that need your decision",
  "projects.copies": "Copies",
  "projects.create_local_action": "Create project",
  "projects.create_local_action_title": "Create a local project on this computer",
  "projects.new_menu_help": "Create a local project or join a remote one with a token.",
  "projects.welcome": "Welcome",
  "projects.welcome_name": "Welcome, {{name}}",
  "projects.create_project": "Create project",
  "projects.create_snapshot": "Create snapshot",
  "projects.create_token": "Create token",
  "projects.crown": "Crown",
  "projects.current_location": "Current location:",
  "projects.display_name_optional": "Display name (optional)",
  "projects.display_name_optional_hint": "This name will be visible to other project members. If you leave it empty, your technical username will be used.",
  "projects.exclusions": "Exclusions",
  "projects.exclusions_hint": "Content permanently rejected by the owner. Exclusions apply to rejections from now on: no previous rejection was converted automatically.",
  "projects.existing_user_member_hint": "This user already exists in this instance: they will be added as a member directly, without a token.",
  "projects.folder_must_exist_hint": "The folder must exist on this computer. Type it or pick a suggestion from the list.",
  "projects.how_others_see_you": "How you want other members to see you",
  "projects.incoming_changes": "Incoming changes",
  "projects.incoming_changes_count_suffix": "incoming change(s)",
  "projects.incoming_needs_decision_hint": "What is proposed to you and needs your decision.",
  "projects.invitation_created": "Invitation created",
  "projects.invitation_link": "Invitation link",
  "projects.invitation_token": "Invitation token",
  "projects.invite_member": "Invite member",
  "projects.invite_to_project": "Invite to a project",
  "projects.invite_to_project_hint_suffix": ". Choose the project now: the invitation points to the project you choose, never to an unshared one.",
  "projects.invite_to_project_title": "Invite to project",
  "projects.invite_token_hint": "A token will be generated that the collaborator must paste into their own EspejoSync instance.",
  "projects.join_local_folder_hint": "Where the local copy will be stored. The folder must exist on this computer. Only used when joining a project from another server.",
  "projects.join_project": "Join project",
  "projects.join_remote_action": "Join remote project",
  "projects.join_remote_action_title": "Join a remote project with an invitation token",
  "projects.local_folder_value": "Local folder: {{path}}",
  "projects.lock": "Lock",
  "projects.unlocked_state": "Locked",
  "projects.locked_send_blocked": "Project locked: unlock it to send to server",
  "projects.send_server_blocked": "Send to server blocked",
  "projects.server_available_send": "Server available: click to host this project",
  "projects.send_to_server_title": "Send project to a server",
  "projects.lock_project": "Lock project",
  "projects.lock_until_sync": "Lock until sync",
  "projects.mark_as_project_file": "Mark as project file",
  "projects.members": "Members",
  "projects.new_dropdown_hint": "+ New: create a local project on this computer; remote project joins you with an invitation token.",
  "projects.new_path_hint": "Paste the path where you will move the folder. It does not need to exist yet: you will create it manually with the app closed.",
  "projects.new_path_label": "New path (paste it)",
  "projects.new_project": "New project",
  "projects.no_files_yet": "has no files yet",
  "projects.no_other_pcs": "No other PCs detected on the network.",
  "projects.no_other_pcs_hint": "Make sure other computers are on and on the same local network.",
  "projects.no_projects_yet": "No projects yet",
  "projects.no_projects_yet_hint": "Create a local project or join a remote one with an invitation token.",
  "projects.path_not_exists_yet": "It does not exist yet: you will create it when moving the folder manually.",
  "projects.persistent_hint": "A persistent file is not deleted by mistake and always syncs with the rest of the project.",
  "projects.persistent_rule_label": "Persistent (deletion protection + auto-sync)",
  "projects.physical_location_required": "Physical location (required)",
  "projects.project_exclusions": "Project exclusions",
  "projects.project_file_label": "Project file",
  "projects.project_members_aria": "Project members",
  "projects.project_snapshots": "Project snapshots",
  "projects.project_trash": "Project trash",
  "projects.remote_connection_status_hint": "Connection status: see connection blocks on dashboard.",
  "projects.remove_connection": "Remove connection",
  "projects.review": "Review",
  "projects.review_with_owner_title": "Review changes with the owner in the arbiter",
  "projects.revoke_clean_incoming": "Clean up parked changes received from the member (pending decision)",
  "projects.revoke_clean_outgoing": "Clean up parked changes sent by the member (pending review)",
  "projects.revoke_default_hint": "By default only membership is revoked (all options unchecked). The user account and activity history are kept.",
  "projects.revoke_intro": "This action will remove project membership. Select which additional data to clean up:",
  "projects.revoke_revoke_exclusions": "Revoke exclusions created by this member (re-include excluded content)",
  "projects.revoke_send_non_persistent": "Send non-persistent files before revoking (for member review)",
  "projects.revoked": "Revoked",
  "projects.rules": "Rules",
  "projects.rules_window_title": "Project rules",
  "projects.rules_window_hint": "Restrictions and overrides for this project.",
  "projects.rules_per_file_title": "Per-file override",
  "projects.rules_per_file_hint": "Files or folders with their own rule in this project (overrides global rule).",
  "projects.rules_manage_protected_files": "Manage protected files",
  "projects.rules_global_title": "Global extension rules",
  "projects.rules_global_hint": "Set the default rule per extension for all projects.",
  "projects.rules_extension_general": "General extension rules",
  "projects.rules_extension_selective": "Selective extension rules",
  "projects.scan_qr_hint": "Scan this code to open the link on another device",
  "projects.send_changes": "Send changes",
  "projects.send_remove_server_title": "Send/Remove from server",
  "projects.snapshots": "Snapshots",
  "projects.snapshots_hint": "Manual restore points of the full tree; restoring replaces the current tree and an automatic backup is saved first.",
  "projects.transfer_ownership_title": "Transfer ownership to a collaborator",
  "projects.trash": "Trash",
  "projects.trash_hint": "Files the owner deleted from your folder. They are kept for 7 days and then permanently deleted.",
  "projects.trash_items_count_suffix": "item(s) in trash",
  "projects.unlock": "Unlock",
  "projects.unlock_project": "Unlock project",
  "projects.update_receive": "Update / Receive",
  "projects.your_role_in_project": "Your role in this project",
  "server.accept_and_sync": "Accept and sync",
  "server.activity_load_error": "Could not load activity",
  "server.add_server": "Add server",
  "server.add_server_hint": "Paste the link shared by the server operator. The destination will be verified as an EspejoSync server and added to your Connections.",
  "server.authority_no_signal": "authority without signal \u2014 changes in parking",
  "server.auto_failures": "Automatic failures:",
  "server.create_project_first": "Create a project first so you can share it.",
  "server.data_folder_required": "Enter a data folder",
  "server.data_folder_save_error": "Could not save the data folder. Check the path and try again.",
  "server.dejar_alojar_confirm_action": "Stop hosting",
  "server.dejar_alojar_confirm_message": "Stop hosting this project? Access will be revoked and the server local copy will be deleted.",
  "server.dejar_alojar_confirm_title": "Stop hosting",
  "server.folder_in_project": "Folder inside project",
  "server.folder_in_project_hint": "Path inside the project (e.g. / or /footage). Pick a suggestion or type it: it must exist in the project.",
  "server.invalid_project_folder": "Invalid folder: use a path inside the project like / or /footage",
  "server.invalid_token_error": "Invalid token: {{message}}",
  "server.invite_sent_ok": "Invitation sent successfully",
  "server.join_action": "Join",
  "server.join_error": "Error joining: {{message}}",
  "server.join_local_folder_required": "You must specify a local folder to store the project copy.",
  "server.join_localhost_warning": "The token points to a local URL (localhost). The token was generated before access was configured and will not work. Ask the owner to generate a new token with the tunnel active.",
  "server.join_project_error": "Could not join project: {{message}}",
  "server.join_server_mode_continuing": "Destination is in server mode. Continuing with project join...",
  "server.join_target_is_server": "That destination is a server. Use + New > Server to register the server instead of joining a project.",
  "server.join_token_required": "Enter the invitation token",
  "server.joining": "Joining",
  "server.last_check": "Last check:",
  "server.local_folder_required_hint": "Where the local project copy will be stored. The folder must exist on this computer.",
  "server.local_folder_required_label": "Local folder (required)",
  "server.logs_title": "Logs \u2014 {{name}}",
  "server.move_data_confirm_action": "Move data",
  "server.move_data_confirm_message": "Data will be moved to the new folder. The destination folder must be empty or confirm overwrite.",
  "server.move_data_confirm_title": "Move data",
  "server.no_activity": "No recorded activity",
  "server.no_project_unhosted": "No project was unhosted",
  "server.peer_data_unavailable": "Error: peer data unavailable",
  "server.project_added_workspace": "Project added to your workspace",
  "server.project_to_share": "Project to share",
  "server.project_unhosted": "Project no longer hosted",
  "server.register_with_link_action": "Server",
  "server.register_with_link_action_title": "Register an EspejoSync server with a shared link",
  "server.remote_project_register_error": "Could not register remote project: {{message}}",
  "server.remote_project_register_no_connection": "Could not register remote project: no connection to server",
  "server.restart_to_apply": "Restart the app to apply",
  "server.select_project_warning": "Select a project",
  "server.send_invitation": "Send invitation",
  "server.server_link": "Server link",
  "server.share_error": "Error sharing: {{message}}{{detail}}",
  "server.share_invite_to": "Send invitation to: {{host}} ({{ip}}:{{port}})",
  "server.share_project_title": "Share project",
  "server.share_server": "Share server",
  "server.share_server_danger": "Sharing your server with strangers is dangerous.",
  "server.share_server_link_hint": "The link includes this server URL and its identity token. Anyone who receives it can add this server to their Connections.",
  "server.share_server_risk_ack": "I understand the risks and want to share my server.",
  "server.share_server_role_hint": "Role in link: Server.",
  "server.sync_error": "Error syncing: {{message}}",
  "server.sync_started": "Sync started",
  "server.syncing": "Syncing\u2026",
  "server.syncing_project_background": "Syncing project in background...",
  "server.unhost_error": "Error stopping hosting: {{message}}",
  "server.via_tailcat_suffix": " (via Tailcat)",
  "settings.extension_rule_remove_title": "Remove rule for {{ext}}",
  "sync.accept_shared_project_title": "Accept shared project",
  "sync.action_accepted": "accepted a change in",
  "sync.action_auto_sync_applied": "auto-applied (auto-sync) in",
  "sync.action_changes_published": "published new changes in",
  "sync.action_delete": "deleted",
  "sync.action_download": "downloaded from",
  "sync.action_exclusion_created": "permanently rejected in",
  "sync.action_exclusion_reverted": "re-included in",
  "sync.action_membership_excluded": "did not include a member in",
  "sync.action_membership_included": "included a member in",
  "sync.action_mkdir": "created folder in",
  "sync.action_move": "moved",
  "sync.action_permanent_refusal": "permanently rejected in review",
  "sync.action_rejected": "rejected a change in",
  "sync.action_sync_completed": "completed sync of",
  "sync.action_sync_pull_failed": "could not update",
  "sync.action_sync_pull_received": "served changes from",
  "sync.action_sync_pull_started": "started updating",
  "sync.action_sync_push_failed": "could not send changes in",
  "sync.action_sync_push_received": "received changes in",
  "sync.action_sync_push_skipped": "skipped an excluded change in",
  "sync.action_sync_push_started": "started sending changes in",
  "sync.action_upload": "uploaded files in",
  "sync.activity_fallback": "activity",
  "sync.unknown_activity": "Notification: {{type}}",
  "sync.alerts_hint": "When there is activity in your projects, it will appear here.",
  "sync.alerts_recent_count": "{{count}} recent alert(s)",
  "sync.alerts_recent_of": "{{visible}} of {{total}} recent alert(s)",
  "sync.cancel_send_stage_aria": "Cancel send at stage {{stage}}",
  "sync.cancel_send_title": "Cancel this send",
  "sync.capacity_warning": "No capacity: the authority chooses destination.",
  "sync.clean_delivered_entries_error": "Could not clear delivered entries.",
  "sync.cleaned_delivered_entries": "Delivered entries cleared: {{count}}.",
  "sync.close_guard_confirm": "Close and interrupt",
  "sync.close_guard_message": "There are active transfers. If you close, they will be interrupted. Close?",
  "sync.close_guard_message_counts": "There are {{up}} upload(s) and {{down}} download(s) in progress. If you close, they will be interrupted. Close?",
  "sync.close_guard_title": "Close with active transfers",
  "sync.collaborator_fallback": "Collaborator",
  "sync.completed": "Sync completed",
  "sync.conflict_diff_detail": "The file differs between the local and incoming versions.",
  "sync.conflict_hash_detail": "Local hash: {{local}}\u2026 \u2260 Incoming hash: {{remote}}\u2026",
  "sync.conflict_message": "Conflict: {{name}}",
  "sync.direction_to_authority": "To authority",
  "sync.direction_to_collaborator": "To collaborator",
  "sync.for_contact_name": "for {{name}}",
  "sync.for_recipient": "To: {{name}}",
  "sync.for_unknown_contact": "for Unknown contact",
  "sync.kind_contact_request": "Contact request",
  "sync.kind_hosted_copy_revoked": "Hosted copy revoked",
  "sync.kind_member_added": "A member joined",
  "sync.kind_project_invite": "Project invitation",
  "sync.large_video_note": "Large video: no in-app preview. If you accept it, the change will be included in the project; open it with your system application to decide.",
  "sync.member_added_label": "A member joined",
  "sync.member_added_named": "{{name}} joined your project",
  "sync.member_added_named_plain": "{{name}} joined your project",
  "sync.no_alerts": "No alerts",
  "sync.no_contact_activity": "No activity for this contact",
  "sync.no_more_alerts": "No more alerts",
  "sync.no_pending_requests": "No pending requests",
  "sync.no_pending_shipments": "No pending shipments.",
  "sync.pending_changes_many": "{{count}} pending changes",
  "sync.pending_changes_one": "1 pending change",
  "sync.pending_membership": "View pending membership",
  "sync.pending_membership_for": "View pending membership for {{did}}",
  "sync.pending_requests_load_error": "Could not load pending requests.",
  "sync.pending_shipments_load_error": "Could not load pending shipments.",
  "sync.pending_shipments_summary": "{{count}} pending change(s) in {{projects}} project(s)",
  "sync.pending_to_send_count": "pending change(s) to send",
  "sync.pipeline_on_server_to_owner": "On server, sending to owner",
  "sync.pipeline_owner_decided": "Approved/Rejected by owner",
  "sync.pipeline_ready_owner_review": "Ready for owner review",
  "sync.pipeline_sending_server": "Sending to server...",
  "sync.project_invitations": "Project invitations",
  "sync.qualifier_applying": "applying",
  "sync.qualifier_sent": "sent",
  "sync.resend_as_new_change": "Resend as new change",
  "sync.someone": "someone",
  "sync.state_applied": "In custodian canonical tree",
  "sync.state_approved": "Approved by authority; waiting to apply to canonical tree",
  "sync.state_draft": "Draft in workspace",
  "sync.unsent_changes_none": "You have no unsent changes",
  "sync.unsent_changes_one": "You have 1 unsent change",
  "sync.unsent_changes_many": "You have {{count}} unsent changes",
  "sync.unsent_changes_blocked_one": "(1 blocked by your profile restrictions)",
  "sync.unsent_changes_blocked_many": "({{count}} blocked by your profile restrictions)",
  "sync.state_expired": "Removed by retention policy without decision",
  "sync.state_parked": "In custodian queue, pending decision",
  "sync.state_rejected": "Rejected by authority; workspace keeps the copy",
  "sync.workspace_applied": "applied",
  "sync.workspace_copy": "Copy",
  "sync.workspace_pending_decision": "Pending authority decision",
  "sync.workspace_sent": "sent",
  "users.accepted_chip": "\u2713 Accepted",
  "users.accepted_user_type": "Accepted user",
  "users.contact_no_name": "Unnamed contact",
  "users.display_name": "Display name",
  "users.name_change_note_1": "Changing the name does not change it",
  "users.name_change_note_2": "and does not break any connection.",
  "users.name_saved_locally": "Name saved locally",
  "users.name_updated_custodian": "Name updated on custodian",
  "users.new_contact": "New contact",
  "users.new_contact_hint": "Paste the token exactly as shown in the other device profile. It is validated instantly and a contact request is sent; the contact is verified when they accept it.",
  "users.password_label": "Password",
  "users.pending_chip": "\u25CB Pending",
  "users.pending_request_type": "Pending request",
  "users.share_contact_hint": 'The link includes your DID, display name, URL, and tailcat address. Anyone who receives it can add you as a contact from "+ New contact" without a common server.',
  "users.user": "User",
  "users.verified_accepted": "Verified/Accepted",
  "users.your_display_name": "Your display name",
  "sync.contact_activity_hint": "Activity will appear here when they share or sync changes.",
  "users.create_user": "Create user",
  "common.error": "Error",
  "dialog.confirm_title": "Confirm",
  "dialog.input_required": "Value required",
  "dialog.render_error": "Could not display the dialog",
  "dialog.timeout_cancelled": "The confirmation has expired",
  "projects.project": "Project",
  "projects.unmark_persistent_error": "Could not remove the protection",
  "server.delete_user": "Delete user",
  "server.delete_user_from_server": "Delete user from server",
  "server.force_sync": "Force sync",
  "server.identity_label": "Identity",
  "server.last_activity_label": "Last activity",
  "server.last_signal_label": "Last signal",
  "server.members_label": "Members",
  "server.no_custodian_copy_owner_must_deliver": "The custodian has no copy: the owner must deliver the files",
  "server.no_recent_signal": "No recent signal",
  "server.project_id_label": "Project ID",
  "server.remove_collaborator": "Remove collaborator",
  "server.server_url_label": "Server URL",
  "server.stop_hosting": "Stop hosting",
  "server.unverified": "Unverified",
  "server.verified": "Verified",
  "settings.extension_rule_save_error": "Could not save the extension rules",
  "sync.decide_all_confirm": "{{verb}} all incoming changes?{{note}}",
  "sync.no_location_assigned": "No location assigned",
  "users.server_prefix": "Server",
  "sync.action_project_locked": "locked the project",
  "sync.action_project_unlocked": "unlocked the project",
  "sync.action_project_force_sync": "forced a sync of",
  "sync.action_force_push": "forced a push of"
};
var DICTS = { es: ES, en: EN };
var ERROR_MAP = {
  "invalid request": "error.invalid_request",
  "method not allowed": "error.method_not_allowed",
  "solo el operador": "error.operator_only",
  "metodo no permitido": "error.method_not_allowed",
  "m\xE9todo no permitido": "error.method_not_allowed",
  "no tienes permisos": "error.forbidden",
  "forbidden": "error.forbidden",
  "not found": "error.not_found",
  "failed to save": "error.failed_to_save",
  "proyecto no encontrado": "error.project_not_found",
  "usuario no encontrado": "error.user_not_found",
  "nombre requerido": "error.name_required",
  "contrase\xF1a incorrecta": "error.invalid_credentials",
  "contrasena incorrecta": "error.invalid_credentials",
  "no se pudo completar la transferencia.": "transfer.could_not_complete",
  "error de conexi\xF3n": "error.connection",
  "sesi\xF3n expirada": "api.session_expired",
  "sesion expirada": "api.session_expired",
  "no tienes permisos para esta acci\xF3n": "error.forbidden_action",
  "credenciales invalidas": "error.invalid_credentials",
  "credenciales inv\xE1lidas": "error.invalid_credentials",
  "usuario no encontrado.": "error.user_not_found"
};
function safeGetStorage(key) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
function safeSetStorage(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
  }
}
function resolveInitialLang({ stored, navigatorLanguage } = {}) {
  const normalizedStored = typeof stored === "string" ? stored.trim().toLowerCase() : "";
  if (normalizedStored === "es" || normalizedStored === "en") return normalizedStored;
  const nav = typeof navigatorLanguage === "string" ? navigatorLanguage.toLowerCase() : "";
  if (nav.startsWith("en")) return "en";
  return "es";
}
function getLang() {
  return currentLang;
}
function getLocale(lang = currentLang) {
  return lang === "en" ? "en-US" : "es-ES";
}
function normalizeLang(lang) {
  return lang === "en" ? "en" : "es";
}
function setLang(lang, { persistLocal = true } = {}) {
  currentLang = normalizeLang(lang);
  if (typeof document !== "undefined" && document.documentElement) {
    document.documentElement.lang = currentLang;
  }
  if (persistLocal) safeSetStorage(STORAGE_KEY, currentLang);
  for (const fn of listeners) {
    try {
      fn(currentLang);
    } catch {
    }
  }
  return currentLang;
}
function onLangChange(fn) {
  if (typeof fn !== "function") return () => {
  };
  listeners.add(fn);
  return () => listeners.delete(fn);
}
function initI18n(opts = {}) {
  const stored = Object.prototype.hasOwnProperty.call(opts, "stored") ? opts.stored : safeGetStorage(STORAGE_KEY);
  const navigatorLanguage = Object.prototype.hasOwnProperty.call(opts, "navigatorLanguage") ? opts.navigatorLanguage : typeof navigator !== "undefined" ? navigator.language : "";
  const lang = resolveInitialLang({ stored, navigatorLanguage });
  setLang(lang, { persistLocal: false });
  const storedNorm = typeof stored === "string" ? stored.trim().toLowerCase() : "";
  if (storedNorm === "es" || storedNorm === "en") {
    safeSetStorage(STORAGE_KEY, lang);
  } else if (opts.persistResolved === true) {
    safeSetStorage(STORAGE_KEY, lang);
  }
  return lang;
}
function t(key, params = {}, lang = getLang()) {
  const dict = DICTS[lang] || DICTS.es;
  let raw = dict[key];
  if (raw === void 0) raw = DICTS.es[key];
  if (raw === void 0) raw = key;
  return String(raw).replace(/\{\{(\w+)\}\}/g, (_, k) => {
    if (params && Object.prototype.hasOwnProperty.call(params, k)) return String(params[k]);
    return "";
  });
}
function applyI18n(root = document) {
  if (!root || !root.querySelectorAll) return;
  root.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key) el.textContent = t(key);
  });
  root.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
    const key = el.getAttribute("data-i18n-placeholder");
    if (key) el.setAttribute("placeholder", t(key));
  });
  root.querySelectorAll("[data-i18n-title]").forEach((el) => {
    const key = el.getAttribute("data-i18n-title");
    if (key) el.setAttribute("title", t(key));
  });
  root.querySelectorAll("[data-i18n-aria-label]").forEach((el) => {
    const key = el.getAttribute("data-i18n-aria-label");
    if (key) el.setAttribute("aria-label", t(key));
  });
  root.querySelectorAll("[data-i18n-value]").forEach((el) => {
    const key = el.getAttribute("data-i18n-value");
    if (key && "value" in el) el.value = t(key);
  });
}
function normalizeErrorMessage(errLike) {
  if (errLike == null) return "";
  if (typeof errLike === "string") return errLike.trim();
  if (typeof errLike === "object") {
    const msg = errLike.message ?? errLike.error ?? errLike.data?.error ?? "";
    return String(msg || "").trim();
  }
  return String(errLike).trim();
}
function extractCode(errLike) {
  if (!errLike || typeof errLike !== "object") return "";
  const code = errLike.code ?? errLike.data?.code ?? "";
  return typeof code === "string" ? code.trim() : "";
}
function translateError(errLike, lang = getLang()) {
  const resolvedLang = normalizeLang(lang);
  const code = extractCode(errLike);
  if (code) {
    const codeKey = `error.code.${code}`;
    const fromCode = DICTS[resolvedLang] && DICTS[resolvedLang][codeKey] || DICTS.es[codeKey];
    if (fromCode) return fromCode;
  }
  const raw = normalizeErrorMessage(errLike);
  const mappedKey = ERROR_MAP[raw] || ERROR_MAP[raw.toLowerCase()];
  if (mappedKey) return t(mappedKey, {}, resolvedLang);
  if (resolvedLang === "en") return t("error.generic", {}, "en");
  return raw || t("error.generic", {}, "es");
}

// web/static/core/api.ts
var API_BASE = "/api";
function isApiError(error2) {
  return error2 && typeof error2.status === "number";
}
async function fetchWithTimeout(url, options, timeout) {
  const controller = new AbortController();
  const hasTimeout = Number.isFinite(timeout) && timeout > 0;
  const id = hasTimeout ? setTimeout(() => controller.abort(), timeout) : null;
  if (options.signal) {
    if (options.signal.aborted) controller.abort();
    else options.signal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  try {
    const response = await fetch(url, {
      ...options,
      signal: controller.signal
    });
    return response;
  } finally {
    if (id !== null) clearTimeout(id);
  }
}
async function apiRaw(url, options = {}) {
  const { signal: externalSignal, timeout, ...rest } = options;
  const timeoutMs = typeof timeout === "number" ? timeout : 3e4;
  const controller = new AbortController();
  let timer = null;
  if (timeoutMs > 0) {
    timer = setTimeout(() => controller.abort(), timeoutMs);
  }
  if (externalSignal) {
    if (externalSignal.aborted) controller.abort();
    else externalSignal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  try {
    const method = (options.method || "GET").toUpperCase();
    const redirectDefault = method === "GET" || method === "HEAD" ? void 0 : "manual";
    const response = await fetch(url, {
      credentials: "same-origin",
      ...redirectDefault ? { redirect: redirectDefault } : {},
      ...rest,
      signal: controller.signal,
      headers: { "Content-Type": "application/json", ...options.headers }
    });
    if (response.type === "opaqueredirect") {
      throw new Error(t("api.redirect_rejected"));
    }
    if (response.status === 401) {
      window.location.href = "/gate";
      throw new Error(t("api.session_expired"));
    }
    return response;
  } finally {
    if (timer !== null) clearTimeout(timer);
  }
}
async function handleResponse(response) {
  const contentType = response.headers.get("content-type");
  const isJson = contentType && contentType.includes("application/json");
  let data = isJson ? await response.json() : await response.text();
  if (!response.ok) {
    if (!isJson && typeof data === "string") {
      const trimmed = data.trim();
      if (trimmed.startsWith("{")) {
        try {
          const parsed = JSON.parse(trimmed);
          if (parsed && typeof parsed === "object") data = parsed;
        } catch {
        }
      }
    }
    const rawMsg = data?.error || (typeof data === "string" && data.trim() ? data.trim() : "") || `HTTP ${response.status}`;
    const error2 = new Error(translateError(rawMsg, getLang()));
    error2.status = response.status;
    error2.response = response;
    error2.data = data;
    throw error2;
  }
  return data;
}
async function apiFetch(path, options = {}) {
  const {
    timeout = 3e4,
    retry = false,
    skipAuth = false,
    headers = {},
    ...fetchOptions
  } = options;
  const url = `${API_BASE}${path}`;
  const defaultHeaders = {
    "Content-Type": "application/json",
    ...headers
  };
  const fetchOpts = {
    ...fetchOptions,
    headers: defaultHeaders,
    credentials: "same-origin"
  };
  let lastError = null;
  const maxRetries = retry === true ? 3 : typeof retry === "number" ? retry : 0;
  for (let attempt = 0; attempt <= maxRetries; attempt++) {
    try {
      const response = await fetchWithTimeout(url, fetchOpts, timeout);
      return await handleResponse(response);
    } catch (error2) {
      lastError = error2;
      if (isApiError(error2) && error2.status && error2.status >= 400 && error2.status < 500 && error2.status !== 429) {
        throw error2;
      }
      if (error2 instanceof DOMException && error2.name === "AbortError") {
        throw error2;
      }
      if (attempt < maxRetries) {
        const delay = Math.min(1e3 * Math.pow(2, attempt), 1e4);
        await new Promise((resolve) => setTimeout(resolve, delay));
      }
    }
  }
  throw lastError;
}
var api = {
  get: (path, options) => apiFetch(path, { ...options, method: "GET" }),
  post: (path, body, options) => apiFetch(path, { ...options, method: "POST", body: JSON.stringify(body) }),
  put: (path, body, options) => apiFetch(path, { ...options, method: "PUT", body: JSON.stringify(body) }),
  patch: (path, body, options) => apiFetch(path, { ...options, method: "PATCH", body: JSON.stringify(body) }),
  delete: (path, options) => apiFetch(path, { ...options, method: "DELETE" }),
  // Form data upload
  postForm: (path, formData, options) => apiFetch(path, {
    ...options,
    method: "POST",
    body: formData,
    headers: {}
    // Let browser set Content-Type with boundary
  })
};
var identityApi = {
  get: () => api.get("/identity"),
  getPublicKey: (userId) => api.get(`/identity/public-key?user_id=${encodeURIComponent(userId)}`)
};
var contactsApi = {
  list: () => api.get("/contacts/"),
  create: (remoteUserId, displayName, tailcatAddr, did, serverUrl, tailcatPort) => api.post("/contacts/", {
    remote_user_id: remoteUserId,
    display_name: displayName,
    tailcat_addr: tailcatAddr,
    ...did ? { did } : {},
    ...serverUrl ? { server_url: serverUrl } : {},
    ...tailcatPort ? { tailcat_port: tailcatPort } : {}
  }),
  update: (contactId, displayName) => api.put(`/contacts/${contactId}/name`, { display_name: displayName }),
  delete: (contactId) => api.delete(`/contacts/?id=${contactId}`),
  getSharedProjects: (contactId) => api.get(`/contacts/${contactId}/shared-projects`)
};
var projectsApi = {
  list: () => api.get("/projects"),
  create: (data) => api.post("/projects", data),
  get: (id) => api.get(`/projects/${id}`),
  update: (id, data) => api.put(`/projects/${id}`, data),
  delete: (id) => api.delete(`/projects/${id}`),
  members: {
    // El servidor registra `/api/projects/members` y lee el proyecto del
    // query string (`project_id`). No se registran rutas con path param
    // (`/api/projects/{id}/members`); usar siempre query string.
    list: (projectId) => api.get(`/projects/members?project_id=${projectId}`)
  },
  invites: {
    list: (projectId) => api.get(`/projects/${projectId}/invites`),
    create: (projectId, data) => api.post(`/projects/${projectId}/invites`, data),
    delete: (projectId, inviteId) => api.delete(`/projects/${projectId}/invites/${inviteId}`)
  },
  pending: (projectId) => api.get(`/projects/${projectId}/pending`),
  persistent: (projectId) => api.get(`/projects/persistent?project_id=${projectId}`),
  transferOwnership: (projectId, newOwnerUserId) => api.post("/projects/transfer-ownership", { project_id: projectId, new_owner_user_id: newOwnerUserId }),
  location: (projectId) => api.get(`/projects/location?project_id=${projectId}`),
  openFolder: (projectId) => api.post("/projects/open-folder", { project_id: projectId }),
  lock: (projectId) => api.post("/projects/lock", { project_id: projectId }),
  forceSync: (projectId) => api.post("/projects/force-sync", { project_id: projectId }),
  quota: (projectId) => api.get(`/projects/quota?project_id=${projectId}`),
  snapshots: {
    create: (projectId, name) => api.post("/projects/snapshot", { project_id: projectId, name }),
    list: (projectId) => api.get(`/projects/snapshots?project_id=${projectId}`),
    restore: (projectId, name) => api.post("/projects/snapshot/restore", { project_id: projectId, name }),
    delete: (projectId, name) => api.post("/projects/snapshot/delete", { project_id: projectId, name })
  }
};
var syncApi = {
  push: (projectId, data) => api.post("/sync/push", { project_id: projectId, ...data }),
  pull: (projectId, data) => api.post("/sync/pull", { project_id: projectId, ...data }),
  file: (projectId, path) => api.get(`/sync/file?project_id=${projectId}&path=${encodeURIComponent(path)}`),
  manifest: (projectId) => api.get(`/sync/manifest?project_id=${projectId}`),
  decide: (projectId, data) => api.post("/sync/decide", { project_id: projectId, ...data }),
  forcePush: (projectId) => api.post("/sync/force-push", { project_id: projectId }),
  pushToServer: (data) => api.post("/sync/push-to-server", data),
  decisionMatrix: (projectId, role, globalProjectId) => api.get(`/sync/decision-matrix?project_id=${projectId}&role=${role}${globalProjectId ? `&global_project_id=${encodeURIComponent(globalProjectId)}` : ""}`),
  upload: {
    init: (data) => api.post("/sync/upload/init", data),
    chunk: (data) => api.post("/sync/upload/chunk", data),
    status: (sessionId) => api.get(`/sync/upload/status?session_id=${sessionId}`),
    complete: (sessionId) => api.post("/sync/upload/complete", { session_id: sessionId })
  }
};
var networkApi = {
  status: () => api.get("/network/status"),
  readiness: () => api.get("/network/readiness"),
  preferredMode: (mode) => mode ? api.post("/network/preferred-mode", { mode }) : api.get("/network/preferred-mode"),
  peers: () => api.get("/network/peers"),
  discovery: () => api.get("/network/discovery"),
  share: (data) => api.post("/network/share", data),
  shares: () => api.get("/network/shares"),
  acceptShare: (data) => api.post("/network/shares/accept", data),
  rejectShare: (data) => api.post("/network/shares/reject", data),
  pair: (data) => api.post("/network/pair", data),
  tls: {
    regenerate: () => api.post("/network/tls/regenerate", {}),
    custom: (cert, key) => api.post("/network/tls/custom", { cert, key }),
    ca: () => api.get("/cert/ca")
  },
  firewall: {
    status: () => api.get("/network/firewall-status"),
    setup: () => api.post("/gate/setup", { action: "firewall" })
  }
};
var remoteProjectsApi = {
  list: () => api.get("/remote-projects"),
  previewJoin: (data) => api.post("/remote-projects/preview-join", data),
  push: (data) => api.post("/remote-projects/push", data),
  pull: (data) => api.post("/remote-projects/pull", data),
  pushStatus: (remoteProjectId) => api.get(`/remote-projects/push/status?remote_project_id=${remoteProjectId}`),
  localChanges: (remoteProjectId) => api.get(`/remote-projects/${remoteProjectId}/local-changes`),
  incoming: (remoteProjectId) => api.get(`/remote-projects/incoming?remote_project_id=${remoteProjectId}`),
  incomingDecide: (data) => api.post("/remote-projects/incoming/decide", data),
  incomingDecideAll: (data) => api.post("/remote-projects/incoming/decide-all", data),
  incomingDiff: (remoteProjectId, changeId) => api.get(`/remote-projects/incoming/diff?remote_project_id=${remoteProjectId}&change_id=${changeId}`),
  registerBridge: (data) => api.post("/remote-projects/bridge-register", data),
  backups: {
    list: (remoteProjectId) => api.get(`/remote-projects/backups?remote_project_id=${remoteProjectId}`),
    restore: (remoteProjectId, backupId) => api.post("/remote-projects/backups/restore", { remote_project_id: remoteProjectId, backup_id: backupId }),
    download: (remoteProjectId, backupId) => api.get(`/remote-projects/backups/download?remote_project_id=${remoteProjectId}&backup_id=${backupId}`),
    delete: (remoteProjectId, backupId) => api.post("/remote-projects/backups/delete", { remote_project_id: remoteProjectId, backup_id: backupId })
  },
  lock: (remoteProjectId) => api.post("/remote-projects/lock", { remote_project_id: remoteProjectId }),
  forceSync: (remoteProjectId) => api.post("/remote-projects/force-sync", { remote_project_id: remoteProjectId })
};
var joinApi = {
  join: (token) => api.post("/project/join", { token }, { skipAuth: true }),
  accept: (token, displayName) => api.post("/project/join/accept", { token, display_name: displayName }, { skipAuth: true })
};
var activityApi = {
  list: (params) => {
    const query = new URLSearchParams();
    if (params?.limit) query.set("limit", params.limit.toString());
    if (params?.offset) query.set("offset", params.offset.toString());
    if (params?.project_id) query.set("project_id", params.project_id.toString());
    return api.get(`/activity?${query.toString()}`);
  },
  markSeen: (activityIds) => api.post("/activity/mark-seen", { activity_ids: activityIds }),
  markAllSeen: () => api.post("/activity/mark-all-seen", {})
};
var userApi = {
  profile: () => api.get("/user/profile"),
  updateProfile: (data) => api.post("/user/profile/update", data)
};
var adminApi = {
  listUsers: () => api.get("/users"),
  createUser: (data) => api.post("/users/create", data),
  updateUser: (data) => api.post("/users/update", data),
  deleteUser: (userId) => api.post("/users/delete", { user_id: userId })
};
var healthApi = {
  check: () => apiFetch("/health", { skipAuth: true }),
  version: () => apiFetch("/version", { skipAuth: true })
};
var trashApi = {
  list: (projectId) => api.get(`/trash?project_id=${projectId}`),
  restore: (id) => api.post("/trash/restore", { id }),
  purge: (id) => api.post("/trash/purge", { id })
};
var exclusionsApi = {
  list: (projectId) => api.get(`/projects/exclusions?project_id=${projectId}`),
  add: (projectId, contentHash, resourcePath, reason) => api.post("/projects/exclusions", { project_id: projectId, content_hash: contentHash, resource_path: resourcePath, reason }),
  delete: (projectId, exclusionId) => api.post("/projects/exclusions/delete", { project_id: projectId, exclusion_id: exclusionId })
};
var knownMembersApi = {
  list: (projectId) => api.get(`/projects/known-members?project_id=${projectId}`)
};
var connectionsApi = {
  list: () => api.get("/projects/connections")
};
var gateApi = {
  status: () => apiFetch("/gate/status", { skipAuth: true }),
  setup: (data) => apiFetch("/gate/setup", { ...data, skipAuth: true }),
  validate: (data) => apiFetch("/gate/validate", { ...data, skipAuth: true }),
  lock: () => api.post("/gate/lock", {})
};

// web/static/core/events.ts
var EventBus = class {
  listeners = /* @__PURE__ */ new Map();
  subscriptionId = 0;
  /**
   * Subscribe to an event
   */
  on(event, callback) {
    if (!this.listeners.has(event)) {
      this.listeners.set(event, /* @__PURE__ */ new Set());
    }
    this.listeners.get(event).add(callback);
    const id = ++this.subscriptionId;
    return {
      id,
      unsubscribe: () => this.off(event, callback)
    };
  }
  /**
   * Unsubscribe from an event
   */
  off(event, callback) {
    const set = this.listeners.get(event);
    if (!set) return false;
    const result = set.delete(callback);
    if (set.size === 0) {
      this.listeners.delete(event);
    }
    return result;
  }
  /**
   * Emit an event to all subscribers
   */
  emit(event, data) {
    const set = this.listeners.get(event);
    if (!set) return 0;
    let count = 0;
    for (const callback of set) {
      try {
        callback(data);
        count++;
      } catch (error2) {
        console.error(`Error in event handler for ${event}:`, error2);
      }
    }
    return count;
  }
  /**
   * Emit an event asynchronously (non-blocking)
   */
  async emitAsync(event, data) {
    const set = this.listeners.get(event);
    if (!set) return 0;
    const promises = Array.from(set).map(async (callback) => {
      try {
        await callback(data);
        return true;
      } catch (error2) {
        console.error(`Error in async event handler for ${event}:`, error2);
        return false;
      }
    });
    const results = await Promise.allSettled(promises);
    return results.filter((r) => r.status === "fulfilled" && r.value).length;
  }
  /**
   * Get listener count for an event
   */
  listenerCount(event) {
    return this.listeners.get(event)?.size || 0;
  }
  /**
   * Clear all listeners for an event
   */
  clear(event) {
    this.listeners.delete(event);
  }
  /**
   * Clear all listeners
   */
  clearAll() {
    this.listeners.clear();
  }
};
var events = new EventBus();
var EventType = {
  // Sync events
  SYNC_START: "sync:start",
  SYNC_PROGRESS: "sync:progress",
  SYNC_COMPLETE: "sync:complete",
  SYNC_ERROR: "sync:error",
  SYNC_INCOMING_CHANGES: "sync:incoming_changes",
  SYNC_OUTGOING_CHANGES: "sync:outgoing_changes",
  SYNC_CONFLICT: "sync:conflict",
  SYNC_DECISION_NEEDED: "sync:decision_needed",
  // Transfer events
  TRANSFER_START: "transfer:start",
  TRANSFER_PROGRESS: "transfer:progress",
  TRANSFER_COMPLETE: "transfer:complete",
  TRANSFER_ERROR: "transfer:error",
  TRANSFER_PAUSE: "transfer:pause",
  TRANSFER_RESUME: "transfer:resume",
  TRANSFER_CANCEL: "transfer:cancel",
  // Network events
  NETWORK_STATUS_CHANGE: "network:status_change",
  NETWORK_PEER_DISCOVERED: "network:peer_discovered",
  NETWORK_PEER_LOST: "network:peer_lost",
  NETWORK_TUNNEL_CONNECTED: "network:tunnel_connected",
  NETWORK_TUNNEL_DISCONNECTED: "network:tunnel_disconnected",
  NETWORK_INVITE_RECEIVED: "network:invite_received",
  NETWORK_SHARE_RECEIVED: "network:share_received",
  // Project events
  PROJECT_CREATED: "project:created",
  PROJECT_UPDATED: "project:updated",
  PROJECT_DELETED: "project:deleted",
  PROJECT_MEMBER_ADDED: "project:member_added",
  PROJECT_MEMBER_REMOVED: "project:member_removed",
  PROJECT_MEMBER_UPDATED: "project:member_updated",
  PROJECT_OWNERSHIP_TRANSFERRED: "project:ownership_transferred",
  // User events
  User_PROFILE_UPDATED: "user:profile_updated",
  User_IDENTITY_CHANGED: "user:identity_changed",
  // UI events
  UI_TAB_CHANGED: "ui:tab_changed",
  UI_MODAL_OPEN: "ui:modal_open",
  UI_MODAL_CLOSE: "ui:modal_close",
  UI_TOAST: "ui:toast",
  UI_CONFIRM: "ui:confirm",
  UI_NOTIFICATION: "ui:notification",
  // Auth events
  AUTH_LOGIN: "auth:login",
  AUTH_LOGOUT: "auth:logout",
  AUTH_LOCKED: "auth:locked",
  AUTH_UNLOCKED: "auth:unlocked",
  // Settings events
  SETTINGS_CHANGED: "settings:changed"
};
var publishToast = (type, message, duration, action) => {
  events.emit(EventType.UI_TOAST, { type, message, duration, action });
  try {
    if (typeof document !== "undefined") {
      document.dispatchEvent(new CustomEvent("espejo:toast", { detail: { type, message, duration, action } }));
    }
  } catch {
  }
};
var emitConfirm = (data) => {
  events.emit(EventType.UI_CONFIRM, data);
};
var emitNotification = (title, body, options) => {
  events.emit(EventType.UI_NOTIFICATION, { title, body, ...options });
};
var emitProjectCreated = (projectId, projectName) => {
  events.emit(EventType.PROJECT_CREATED, { projectId, projectName });
};
var emitProjectUpdated = (projectId, projectName) => {
  events.emit(EventType.PROJECT_UPDATED, { projectId, projectName });
};
var emitMemberAdded = (projectId, userId, username, displayName, access, folderPath) => {
  events.emit(EventType.PROJECT_MEMBER_ADDED, { projectId, userId, username, displayName, access, folderPath });
};
var emitOwnershipTransferred = (projectId, projectName, fromUserId, toUserId) => {
  events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, { projectId, projectName, fromUserId, toUserId });
};
var emitSyncStart = (projectId, direction, remoteProjectId) => {
  events.emit(EventType.SYNC_START, { projectId, direction, remoteProjectId });
};
var emitSyncComplete = (projectId, direction, remoteProjectId) => {
  events.emit(EventType.SYNC_COMPLETE, { projectId, direction, remoteProjectId });
};
var emitIncomingChanges = (projectId, changes) => {
  events.emit(EventType.SYNC_INCOMING_CHANGES, { projectId, changes });
};
var emitTransferProgress = (remoteProjectId, phase, sent, total, transport) => {
  events.emit(EventType.TRANSFER_PROGRESS, { remoteProjectId, phase, sent, total, transport });
};
var emitNetworkStatusChange = (mode, healthy, details) => {
  events.emit(EventType.NETWORK_STATUS_CHANGE, { mode, healthy, details });
};
var emitSettingsChanged = (key, value) => {
  events.emit(EventType.SETTINGS_CHANGED, { key, value });
};
var debugEnabled = false;
var originalEmit = events.emit.bind(events);
events.emit = function(event, data) {
  if (debugEnabled) {
    console.log(`[Event] ${event}`, data);
  }
  return originalEmit(event, data);
};
events.debug = (enabled) => {
  debugEnabled = enabled;
  console.log(`Event debugging ${enabled ? "enabled" : "disabled"}`);
};

// web/static/core/store.ts
var activeComputation = null;
function signal(initialValue) {
  let value = initialValue;
  const subscribers = /* @__PURE__ */ new Set();
  const getter = () => {
    if (activeComputation) {
      activeComputation._deps.add(s);
    }
    return value;
  };
  const s = getter;
  s.set = (newValue) => {
    const nextValue = typeof newValue === "function" ? newValue(value) : newValue;
    if (Object.is(value, nextValue)) return;
    value = nextValue;
    for (const callback of subscribers) {
      try {
        callback(value);
      } catch (error2) {
        console.error("Signal subscriber error:", error2);
      }
    }
  };
  s.subscribe = (callback) => {
    subscribers.add(callback);
    return () => subscribers.delete(callback);
  };
  s.peek = () => value;
  return s;
}
function computed(fn) {
  let value;
  let stale = true;
  const subscribers = /* @__PURE__ */ new Set();
  const dependencies = /* @__PURE__ */ new Set();
  let liveSubscriptions = [];
  function trigger() {
    if (!stale) {
      stale = true;
      for (const callback of subscribers) {
        try {
          callback(value);
        } catch (error2) {
          console.error("Computed subscriber error:", error2);
        }
      }
    }
  }
  function recompute() {
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
    dependencies.clear();
    const previous = activeComputation;
    activeComputation = c;
    try {
      value = fn();
    } finally {
      activeComputation = previous;
    }
    for (const dep of dependencies) {
      liveSubscriptions.push(dep.subscribe(trigger));
    }
    stale = false;
    return value;
  }
  const c = (() => {
    return stale ? recompute() : value;
  });
  c._deps = dependencies;
  c.subscribe = (callback) => {
    subscribers.add(callback);
    return () => subscribers.delete(callback);
  };
  c.peek = () => stale ? recompute() : value;
  return c;
}
function effect(fn) {
  let cleanup;
  let stale = true;
  let liveSubscriptions = [];
  let disposed = false;
  const run = () => {
    if (!stale || disposed) return;
    stale = false;
    const tracker = { _deps: /* @__PURE__ */ new Set() };
    const previous = activeComputation;
    activeComputation = tracker;
    try {
      if (cleanup) {
        try {
          cleanup();
        } catch (e) {
          console.error("Effect cleanup error:", e);
        }
      }
      cleanup = fn();
    } finally {
      activeComputation = previous;
    }
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
    for (const dep of tracker._deps) {
      liveSubscriptions.push(dep.subscribe(run));
    }
  };
  run();
  return () => {
    disposed = true;
    if (cleanup) {
      try {
        cleanup();
      } catch (e) {
        console.error("Effect cleanup error:", e);
      }
      cleanup = void 0;
    }
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
  };
}
function createStore(initialState) {
  const signals = {};
  for (const key of Object.keys(initialState)) {
    signals[key] = signal(initialState[key]);
  }
  return {
    get: (key) => signals[key](),
    set: (key, value) => {
      signals[key].set(value);
    },
    subscribe: (key, callback) => {
      return signals[key].subscribe(callback);
    },
    peek: (key) => signals[key].peek(),
    keys: () => Object.keys(signals),
    values: () => Object.values(signals).map((s) => s()),
    entries: () => Object.entries(signals).map(([k, s]) => [k, s()])
  };
}
var batchDepth = 0;
var batchedUpdates = [];
function batch(fn) {
  batchDepth++;
  try {
    fn();
  } finally {
    batchDepth--;
    if (batchDepth === 0) {
      const updates = [...batchedUpdates];
      batchedUpdates.length = 0;
      for (const update of updates) {
        update();
      }
    }
  }
}
function reactiveArray(initial = []) {
  const signal_ = signal([...initial]);
  const arr = new Proxy([...initial], {
    get(target, prop) {
      if (prop === "push") {
        return (...items) => {
          const newLength = target.push(...items);
          signal_.set([...target]);
          return newLength;
        };
      }
      if (prop === "pop") {
        return () => {
          const result = target.pop();
          signal_.set([...target]);
          return result;
        };
      }
      if (prop === "shift") {
        return () => {
          const result = target.shift();
          signal_.set([...target]);
          return result;
        };
      }
      if (prop === "unshift") {
        return (...items) => {
          const newLength = target.unshift(...items);
          signal_.set([...target]);
          return newLength;
        };
      }
      if (prop === "splice") {
        return (start, deleteCount, ...items) => {
          const result = target.splice(start, deleteCount, ...items);
          signal_.set([...target]);
          return result;
        };
      }
      if (prop === "sort") {
        return (compareFn) => {
          target.sort(compareFn);
          signal_.set([...target]);
          return arr;
        };
      }
      if (prop === "reverse") {
        return () => {
          target.reverse();
          signal_.set([...target]);
          return arr;
        };
      }
      if (prop === "filter") {
        return (callback) => {
          return reactiveArray(target.filter(callback));
        };
      }
      if (prop === "map") {
        return (callback) => {
          return reactiveArray(target.map(callback));
        };
      }
      if (prop === "forEach") {
        return (callback) => {
          target.forEach(callback);
        };
      }
      if (prop === "find") {
        return (callback) => {
          return target.find(callback);
        };
      }
      if (prop === "findIndex") {
        return (callback) => {
          return target.findIndex(callback);
        };
      }
      if (prop === "subscribe") {
        return signal_.subscribe;
      }
      if (prop === "length") {
        return target.length;
      }
      if (prop === Symbol.iterator) {
        return target[Symbol.iterator].bind(target);
      }
      if (typeof prop === "string" && /^\d+$/.test(prop)) {
        return target[parseInt(prop)];
      }
      return target[prop];
    },
    set(target, prop, value) {
      if (typeof prop === "string" && /^\d+$/.test(prop)) {
        target[parseInt(prop)] = value;
        signal_.set([...target]);
        return true;
      }
      if (prop === "_signal") {
        target[prop] = value;
        return true;
      }
      return false;
    }
  });
  arr._signal = signal_;
  return arr;
}
function createPersistedStore(key, initialState) {
  const store = createStore(initialState);
  try {
    const saved = localStorage.getItem(key);
    if (saved) {
      const parsed = JSON.parse(saved);
      for (const key2 of Object.keys(parsed)) {
        if (key2 in store) {
          store.set(key2, parsed[key2]);
        }
      }
    }
  } catch (e) {
    console.warn(`Failed to load persisted store ${key}:`, e);
  }
  for (const key2 of Object.keys(initialState)) {
    store.subscribe(key2, (value) => {
      try {
        const current = store.entries().reduce((acc, [k, v]) => {
          acc[k] = v;
          return acc;
        }, {});
        localStorage.setItem(key2, JSON.stringify(current));
      } catch (e) {
        console.warn(`Failed to save persisted store ${key2}:`, e);
      }
    });
  }
  return {
    ...store,
    save: () => {
      try {
        const current = store.entries().reduce((acc, [k, v]) => {
          acc[k] = v;
          return acc;
        }, {});
        localStorage.setItem(key, JSON.stringify(current));
      } catch (e) {
        console.warn(`Failed to save persisted store ${key}:`, e);
      }
    },
    load: () => {
      try {
        const saved = localStorage.getItem(key);
        if (saved) {
          const parsed = JSON.parse(saved);
          for (const key2 of Object.keys(parsed)) {
            if (key2 in store) {
              store.set(key2, parsed[key2]);
            }
          }
        }
      } catch (e) {
        console.warn(`Failed to load persisted store ${key}:`, e);
      }
    }
  };
}

// web/static/lib/escape.js
function escapeText(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
function escapeAttr(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}
function escapeHtml(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

// web/static/ui/modal.js
var openModals = [];
function createModalElement(options) {
  const modal = document.createElement("dialog");
  const modalId = "modal-" + Date.now() + "-" + Math.random().toString(36).slice(2);
  const titleId = `${modalId}-title`;
  modal.className = "modal";
  modal.setAttribute("aria-labelledby", titleId);
  const sizeClass = options.size ? `modal-${options.size}` : "modal-md";
  modal.innerHTML = `
		<div class="modal-content ${sizeClass}" role="document">
			<div class="modal-header">
				<h3 id="${titleId}" class="modal-title">${escapeHtml(options.title)}</h3>
				<button type="button" class="modal-close" aria-label="${escapeHtml(t("common.close"))}" title="${escapeHtml(t("common.close"))}">
					<svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
				</button>
			</div>
			<div class="modal-body"></div>
			<div class="modal-footer"></div>
		</div>
	`;
  const body = modal.querySelector(".modal-body");
  if (typeof options.content === "string") {
    body.innerHTML = options.content;
  } else {
    body.appendChild(options.content);
  }
  const footer = modal.querySelector(".modal-footer");
  if (options.actions && options.actions.length > 0) {
    for (const action of options.actions) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `btn btn-${action.variant}`;
      btn.textContent = action.label;
      btn.addEventListener("click", () => {
        action.onClick();
      });
      footer.appendChild(btn);
    }
  }
  if ("closedby" in modal) modal.setAttribute("closedby", "any");
  modal.addEventListener("click", (e) => {
    if (e.target === modal) removeModal(modal, true);
  });
  modal.querySelector(".modal-close")?.addEventListener("click", () => removeModal(modal, true));
  const handle = {
    userOnClose: options.onClose,
    notifyClose: true,
    cleaned: false,
    // Escape fires `cancel` before `close`. Keep the user-close default in
    // case a platform closes without emitting `close` only after `cancel`.
    cancel: () => {
      handle.notifyClose = true;
    },
    closeEvent: () => finalizeModal(modal)
  };
  modal.__handle = handle;
  modal.addEventListener("cancel", handle.cancel);
  modal.addEventListener("close", handle.closeEvent);
  openModals.push({ id: modalId, close: () => removeModal(modal, true), modal });
  return modal;
}
function finalizeModal(modal) {
  const handle = modal.__handle;
  if (!handle || handle.cleaned) return;
  handle.cleaned = true;
  modal.removeEventListener("cancel", handle.cancel);
  modal.removeEventListener("close", handle.closeEvent);
  if (modal.parentNode) modal.remove();
  const idx = openModals.findIndex((m) => m.modal === modal);
  if (idx >= 0) openModals.splice(idx, 1);
  if (handle.notifyClose && typeof handle.userOnClose === "function") handle.userOnClose();
}
function removeModal(modal, notifyClose) {
  const handle = modal.__handle;
  if (handle) handle.notifyClose = notifyClose;
  if (modal.open) {
    modal.close();
  } else {
    finalizeModal(modal);
  }
}
function resolveModalTarget(modal) {
  if (!modal) return openModals[openModals.length - 1]?.modal || null;
  if (typeof modal === "string") {
    const byId = document.getElementById(modal);
    if (byId) return byId;
    return openModals.find((m) => m.id === modal)?.modal || null;
  }
  return modal;
}
var closeModal = (modal) => {
  const target = resolveModalTarget(modal);
  if (!target) return;
  if (!(target instanceof HTMLDialogElement)) {
    target.classList.remove("active");
    target.removeAttribute("open");
    return;
  }
  removeModal(target, false);
};
function openModal(options) {
  const modal = createModalElement(options);
  document.body.appendChild(modal);
  modal.showModal();
  const firstFocusable = modal.querySelector(
    '.modal-content button, .modal-content [href], .modal-content input, .modal-content select, .modal-content textarea, .modal-content [tabindex]:not([tabindex="-1"])'
  );
  (firstFocusable || modal).focus();
  return {
    close: () => removeModal(modal, true)
  };
}
function closeAllModals() {
  for (const { close } of [...openModals]) close();
}
function isModalOpen() {
  return openModals.length > 0;
}
function alertModal(title, message) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [{ label: t("common.ok"), variant: "primary", onClick: resolve }]
    });
  });
}
function confirmModal(title, message, options = {}) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [
        { label: options.cancelLabel || t("common.cancel"), variant: "secondary", onClick: () => resolve(false) },
        { label: options.confirmLabel || t("common.confirm"), variant: "primary", onClick: () => resolve(true) }
      ]
    });
  });
}

// web/static/ui/confirm.ts
function confirm(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || t("common.cancel"),
          variant: "secondary",
          onClick: () => {
            closeModal();
            resolve(false);
          }
        },
        {
          label: options.confirmLabel || t("common.confirm"),
          variant: options.variant === "danger" ? "danger" : "primary",
          onClick: () => {
            closeModal();
            resolve(true);
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}
function confirmDangerous(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || t("common.cancel"),
          variant: "secondary",
          onClick: () => {
            closeModal();
            resolve(false);
          }
        },
        {
          label: t("common.continue"),
          variant: "danger",
          onClick: () => {
            closeModal();
            openModal({
              title: options.step2Title || t("confirm.dangerous_step2_title"),
              content: options.step2Message,
              actions: [
                {
                  label: options.cancelLabel || t("common.cancel"),
                  variant: "secondary",
                  onClick: () => {
                    closeModal();
                    resolve(false);
                  }
                },
                {
                  label: options.confirmLabel || t("confirm.dangerous_yes_confirm"),
                  variant: "danger",
                  onClick: () => {
                    closeModal();
                    resolve(true);
                  }
                }
              ],
              onClose: () => resolve(false)
            });
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}

// web/static/ui/modal-dropdown.js
var previousActiveElement = null;
function trapFocus(element) {
  previousActiveElement = document.activeElement;
  const focusableSelectors = 'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])';
  const focusable = Array.from(element.querySelectorAll(focusableSelectors));
  if (!focusable.length) return;
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  function handler(e) {
    if (e.key === "Tab") {
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
    if (e.key === "Escape") {
      closeModalFromElement(element);
    }
  }
  element._trapHandler = handler;
  element.addEventListener("keydown", handler);
  if (!element.contains(document.activeElement)) {
    try {
      first.focus();
    } catch (e) {
    }
  }
}
function releaseFocusTrap(element) {
  if (element && element._trapHandler) {
    element.removeEventListener("keydown", element._trapHandler);
    element._trapHandler = null;
  }
}
function restoreFocus() {
  if (previousActiveElement && typeof previousActiveElement.focus === "function") {
    try {
      previousActiveElement.focus();
    } catch (e) {
    }
  }
  previousActiveElement = null;
}
function closeModalFromElement(modal) {
  if (!modal) return;
  if (modal instanceof HTMLDialogElement) {
    const content2 = modal.querySelector ? modal.querySelector(".modal-content") : modal;
    const triggerId2 = (content2 || modal).dataset && (content2 || modal).dataset.triggerId;
    try {
      releaseFocusTrap(modal);
    } catch {
    }
    if (modal.open) modal.close();
    if (triggerId2) {
      const trigger = document.getElementById(triggerId2);
      if (trigger) {
        trigger.focus();
        return;
      }
    }
    restoreFocus();
    return;
  }
  releaseFocusTrap(modal);
  modal.classList.remove("active");
  const content = modal.querySelector ? modal.querySelector(".modal-content") : modal;
  const triggerId = (content || modal).dataset && (content || modal).dataset.triggerId;
  if (triggerId) {
    const trigger = document.getElementById(triggerId);
    if (trigger) {
      trigger.focus();
      return;
    }
  }
  restoreFocus();
}
function closeModal2(id) {
  const modal = document.getElementById(id);
  if (!modal) return;
  closeModalFromElement(modal);
}
function toggleDropdown(id) {
  const container = document.getElementById(id);
  if (!container) return;
  const menu = container.querySelector(".dropdown-menu[popover]") || container.querySelector(".dropdown-menu");
  if (!menu || typeof menu.showPopover !== "function") return;
  const trigger = container.querySelector('[aria-controls="' + menu.id + '"]');
  const opening = !menu.matches(":popover-open");
  document.querySelectorAll(".dropdown-menu[popover]:popover-open").forEach((m) => {
    if (m !== menu) m.hidePopover();
  });
  if (opening) {
    if (trigger) menu.showPopover({ source: trigger });
    else menu.showPopover();
    if (trigger) trigger.setAttribute("aria-expanded", "true");
    if (id === "new-project-dropdown") syncMenuConnectionState();
  } else {
    menu.hidePopover();
    if (trigger) trigger.setAttribute("aria-expanded", "false");
  }
}
function setupDropdowns() {
  document.querySelectorAll(".dropdown-menu[popover]").forEach((menu) => {
    const trigger = document.querySelector('[aria-controls="' + menu.id + '"]');
    if (!trigger) return;
    menu.addEventListener("beforetoggle", (e) => {
      if (e.newState === "open") trigger.setAttribute("aria-expanded", "true");
    });
    menu.addEventListener("toggle", (e) => {
      if (e.newState === "closed") {
        trigger.setAttribute("aria-expanded", "false");
        trigger.focus();
      }
    });
  });
}
function syncMenuConnectionState() {
  const menuState = document.getElementById("menu-connection-state");
  const topText = document.getElementById("topbar-net-status-text");
  if (!menuState || !topText) return;
  menuState.textContent = topText.textContent;
}
function closeDropdown(id) {
  const container = document.getElementById(id);
  if (!container) return;
  const menu = container.querySelector(".dropdown-menu[popover]") || container.querySelector(".dropdown-menu");
  if (menu && typeof menu.hidePopover === "function" && menu.matches(":popover-open")) {
    menu.hidePopover();
  }
}
document.addEventListener("click", (e) => {
  if (!e.target.closest(".dropdown")) {
    document.querySelectorAll(".dropdown-menu[popover]:popover-open").forEach((m) => m.hidePopover());
  }
});

// web/static/features/sync/route-incoming-or-pending.js
function routeIncomingOrPending(change) {
  return change.source === "incoming" ? "incoming" : "pending";
}

// web/static/features/sync/parking-view.js
var CANCELLABLE_SOURCES = /* @__PURE__ */ new Set(["pending_inbox", "bridge_queues", "owner_push", "server_pending"]);
var CANCELLABLE_STATES = /* @__PURE__ */ new Set(["parked", "delivered"]);
var COLLAB_PIPELINE_LABELS = {
  // Etapa 1: server_pending (to_authority)
  "server_pending:to_authority": t("sync.pipeline_sending_server"),
  // Etapa 2: bridge_queues (to_authority)
  "bridge_queues:to_authority": t("sync.pipeline_on_server_to_owner"),
  // Etapa 3: incoming_changes (pending/review)
  "incoming_changes:pending": t("sync.pipeline_ready_owner_review"),
  // Etapa 4: incoming_changes (accepted/rejected/superseded)
  "incoming_changes:done": t("sync.pipeline_owner_decided")
};
var COLLAB_PIPELINE_BADGES = {
  "server_pending:to_authority": "badge-warning",
  "bridge_queues:to_authority": "badge-success",
  "incoming_changes:pending": "badge-primary",
  "incoming_changes:done": "badge-success"
};
var MEMBER_ADDED_LABEL = t("sync.member_added_label");
function memberAddedLabel(memberName) {
  const nombre = typeof memberName === "string" ? memberName.trim() : "";
  if (!nombre) return MEMBER_ADDED_LABEL;
  return t("sync.member_added_named", { name: escapeHtml(nombre) });
}
function isCancellableCollabStage(entry) {
  if (!entry || !entry.source) return false;
  const source = entry.source;
  const direction = entry.direction;
  const status = entry.review_status || entry.raw_status || entry.state;
  if (source === "server_pending" && direction === "to_authority") return true;
  if (source === "bridge_queues" && direction === "to_authority") return true;
  return false;
}
function parkingCancelButtonHtml(entry, escapeHtml2) {
  if (!entry || !isCancellableCollabStage(entry)) return "";
  const id = entry.raw_id ?? entry.id ?? "";
  const numericId = Number(id);
  if (!Number.isFinite(numericId) || numericId <= 0) return "";
  const source = escapeHtml2(String(entry.source));
  const stage = entry.source === "server_pending" ? "server_pending" : "bridge_queues";
  const stageAttr = escapeHtml2(stage);
  return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-source="${source}" data-id="${numericId}" data-stage="${stageAttr}" aria-label="${escapeHtml2(t("sync.cancel_send_stage_aria", { stage }))}">${escapeHtml2(t("common.cancel"))}</button>`;
}
function isCancellableParkingEntry(source, state, direction) {
  if (direction === "to_collaborator") return false;
  return CANCELLABLE_SOURCES.has(source) && CANCELLABLE_STATES.has(state);
}
function getParkingDirectionLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  if (entry.direction === "to_authority") return t("sync.direction_to_authority");
  if (entry.direction === "to_collaborator") return t("sync.direction_to_collaborator");
  return "";
}
function getParkingEntryLabel(entry) {
  const direction = getParkingDirectionLabel(entry);
  const state = getParkingStateLabel(entry);
  return [direction, state].filter(Boolean).join(" \xB7 ");
}
function getParkingSourceBadge(entry) {
  if (!entry || typeof entry !== "object") return "badge-secondary";
  const state = canonicalState(entry);
  if (!state) return entry.source ? "badge-warning" : "badge-secondary";
  if (state === "applied") return "badge-success";
  if (state === "rejected" || state === "expired") return "badge-danger";
  return "badge-warning";
}
var CHANGE_STATE_LABELS = Object.freeze({
  draft: t("sync.state_draft"),
  parked: t("sync.state_parked"),
  approved: t("sync.state_approved"),
  applied: t("sync.state_applied"),
  rejected: t("sync.state_rejected"),
  expired: t("sync.state_expired")
});
var DELIVERY_QUALIFIER = t("sync.qualifier_sent");
var APPLYING_QUALIFIER = t("sync.qualifier_applying");
function formatUnsentChangesMessage(count, blockedCount = 0) {
  const n = Number(count);
  const safe = Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  const b = Number(blockedCount);
  const safeBlocked = Number.isFinite(b) && b > 0 ? Math.min(Math.floor(b), safe) : 0;
  let base;
  if (safe === 0) base = t("sync.unsent_changes_none");
  else if (safe === 1) base = t("sync.unsent_changes_one");
  else base = t("sync.unsent_changes_many", { count: safe });
  if (safeBlocked > 0 && safe > 0) {
    const blockedMsg = safeBlocked === 1 ? t("sync.unsent_changes_blocked_one") : t("sync.unsent_changes_blocked_many", { count: safeBlocked });
    return `${base} ${blockedMsg}`;
  }
  return base;
}
function canonicalState(entry) {
  if (!entry || typeof entry !== "object") return "";
  const raw = typeof entry.state === "string" ? entry.state : typeof entry.status === "string" ? entry.status : "";
  return Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw) ? raw : "";
}
function isDeliveryAck(entry) {
  return entry.status === 202 || entry.httpStatus === 202 || entry.state === "delivered" || entry.acked === true;
}
function isApplyingAck(entry) {
  if (canonicalState(entry) !== "applied") return false;
  const appliedAt = entry.applied_at ?? entry.appliedAt;
  const hasAppliedAt = appliedAt != null && String(appliedAt).trim() !== "";
  return hasAppliedAt || entry.appliedAck === true || entry.applying === true || entry.applied === true;
}
function getParkingStateLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  const state = canonicalState(entry);
  const acked = isDeliveryAck(entry);
  const effective = state || (acked ? "parked" : "");
  if (!effective) return "";
  const label = CHANGE_STATE_LABELS[effective];
  let result = label;
  if (effective === "applied" && isApplyingAck(entry)) result += ` \xB7 ${APPLYING_QUALIFIER}`;
  if (acked) result += ` \xB7 ${DELIVERY_QUALIFIER}`;
  return result;
}
function resolveAuthorLabel(change) {
  if (!change || typeof change !== "object") return t("sync.collaborator_fallback");
  const pick = (v) => typeof v === "string" ? v.trim() : "";
  return pick(change.author_display_name) || pick(change.author_did) || t("sync.collaborator_fallback");
}
function membershipPendingSummary(pendingMemberships, parkingRows, approvedDIDs) {
  const list = Array.isArray(pendingMemberships) ? pendingMemberships : [];
  const approved = new Set((Array.isArray(approvedDIDs) ? approvedDIDs : []).map((d) => normalizeDidKey(String(d))));
  const norm = (v) => normalizeDidKey(typeof v === "string" ? v : "");
  const recompute = Array.isArray(parkingRows);
  const parked = recompute ? parkingRows.filter(Boolean) : [];
  const result = [];
  for (const entry of list) {
    if (!entry || typeof entry !== "object") continue;
    const did = typeof entry.did === "string" ? entry.did : "";
    const key = norm(did);
    if (!key || approved.has(key)) continue;
    let count = Number(entry.pending_count);
    let changeIds = Array.isArray(entry.change_ids) ? entry.change_ids : [];
    if (recompute) {
      const ids = parked.filter((p) => norm(p.author_did || p.authorDID || "") === key).map((p) => p.change_id ?? p.id ?? p.ChangeID).filter((v) => v != null);
      count = ids.length;
      changeIds = ids;
    }
    if (!Number.isFinite(count) || count <= 0) {
      count = Number(entry.pending_count) || 0;
    }
    if (count <= 0 && changeIds.length === 0) continue;
    result.push({
      did,
      count: count || changeIds.length,
      changeIds,
      label: (count || changeIds.length) === 1 ? t("sync.pending_changes_one") : t("sync.pending_changes_many", { count: count || changeIds.length })
    });
  }
  return result;
}
function normalizeDidKey(s) {
  const t2 = (s || "").trim();
  const m = t2.match(/^did_ed25519_(.*)$/i);
  return (m ? "did:ed25519:" + m[1] : t2).toLowerCase();
}
function membershipPendingLinkHtml(summary, escapeHtmlFn) {
  const esc = escapeHtmlFn || ((s) => String(s));
  if (!summary || typeof summary !== "object" || !(summary.count > 0)) return "";
  const label = summary.count === 1 ? t("sync.pending_changes_one") : t("sync.pending_changes_many", { count: summary.count });
  const did = typeof summary.did === "string" ? summary.did : "";
  const title = did ? t("sync.pending_membership_for", { did }) : t("sync.pending_membership");
  return `<a href="#" class="membership-pending-link" data-did="${esc(did)}" title="${esc(title)}">${esc(label)}</a>`;
}
var CAPACITY_WARNING_TEXT = t("sync.capacity_warning");
function getCapacityWarningText(info) {
  if (!info || typeof info !== "object") return "";
  if (info.capacity_warning === true || info.can_host === false) return CAPACITY_WARNING_TEXT;
  return "";
}
function renderCapacityWarning(info, escapeFn) {
  const text = getCapacityWarningText(info);
  if (!text) return "";
  const esc = typeof escapeFn === "function" ? escapeFn : escapeHtml;
  const rawDetail = info && typeof info.message === "string" ? info.message.trim() : "";
  const detail = rawDetail ? `<span class="capacity-warning-detail">${esc(rawDetail)}</span>` : "";
  return `<div class="capacity-warning" role="status" data-capacity-warning="true">${esc(text)}${detail}</div>`;
}
function renderCancelButton(entry) {
  if (!entry || !isCancellableParkingEntry(entry.source, entry.state, entry.direction)) {
    return "";
  }
  const id = escapeHtml(String(entry.raw_id ?? entry.id ?? ""));
  const source = escapeHtml(String(entry.source ?? ""));
  const stage = escapeHtml(String(entry.source ?? ""));
  return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-id="${id}" data-source="${source}" data-stage="${stage}" title="${escapeHtml(t("sync.cancel_send_title"))}">${escapeHtml(t("common.cancel"))}</button>`;
}
var WORKSPACE_COPY_LABELS = Object.freeze({
  copy: t("sync.workspace_copy"),
  pending: t("sync.workspace_pending_decision"),
  sent: t("sync.workspace_sent"),
  applied: t("sync.workspace_applied")
});
function isWorkspaceCopia(entry) {
  if (!entry || typeof entry !== "object") return false;
  return entry.rejected === true || entry.state === "rejected" || entry.decision === "cancel" || entry.decision === "rejected";
}
function getWorkspaceCopyLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  if (isWorkspaceCopia(entry)) return WORKSPACE_COPY_LABELS.copy;
  if (entry.state === "applied") return WORKSPACE_COPY_LABELS.applied;
  if (entry.state === "delivered" || entry.acked === true) return WORKSPACE_COPY_LABELS.sent;
  return WORKSPACE_COPY_LABELS.pending;
}
function renderWorkspaceCopiaRow(entry, escapeFn, projectId) {
  if (!isWorkspaceCopia(entry)) return "";
  const esc = typeof escapeFn === "function" ? escapeFn : escapeHtml;
  const id = esc(String(entry.raw_id ?? entry.id ?? ""));
  const path = esc(String(entry.path ?? entry.original_path ?? ""));
  const label = esc(getWorkspaceCopyLabel(entry));
  const pid = esc(String(projectId ?? entry.project_id ?? ""));
  return `<tr class="copia-row" data-id="${id}" data-path="${path}" data-source="workspace"><td>${path}</td><td><span class="badge badge-secondary">${label}</span></td><td><button class="btn btn-secondary btn-sm copia-resend-btn" data-action="transfer-copia-resend" data-id="${id}" data-path="${path}" data-project-id="${pid}" title="${escapeHtml(t("sync.resend_as_new_change"))}">${escapeHtml(t("sync.resend_as_new_change"))}</button></td></tr>`;
}

// web/static/ui/render-helpers.js
function formatBytes(bytes) {
  if (bytes === 0) return "0 B";
  const k = 1024, sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + " " + sizes[i];
}
function renderEmptyState(options = {}) {
  const { message = t("common.no_data"), hint = "", icon = "", action = null, colspan = null } = options;
  let html = '<div class="empty-state">';
  if (icon) html += `<span class="empty-state-icon">${escapeHtml(icon)}</span>`;
  html += `<span>${escapeHtml(message)}</span>`;
  if (hint) html += `<span class="empty-state-hint">${escapeHtml(hint)}</span>`;
  if (action) {
    const cls = action.variant === "primary" ? "btn btn-primary" : "btn btn-secondary";
    const actionAttr = action.dataAction ? ` data-action="${escapeHtml(action.dataAction)}"` : "";
    html += `<span class="empty-state-action"><button class="${cls}"${actionAttr}>${escapeHtml(action.text)}</button></span>`;
  }
  html += "</div>";
  if (colspan) return `<tr><td colspan="${escapeHtml(colspan)}">${html}</td></tr>`;
  return html;
}
function renderSkeletonGrid(cards = 6) {
  let html = "";
  for (let i = 0; i < cards; i++) {
    html += '<div class="file-grid-card skeleton-card"><div class="skeleton skeleton-thumb"></div><div class="skeleton skeleton-text" style="width:70%"></div><div class="skeleton skeleton-text" style="width:45%"></div></div>';
  }
  return `<div class="file-grid">${html}</div>`;
}
function renderSkeletonTable(rows = 5, cols = 4) {
  let html = "";
  for (let r = 0; r < rows; r++) {
    html += '<tr class="skeleton-table-row">';
    for (let c = 0; c < cols; c++) {
      html += `<td><div class="skeleton skeleton-text" style="width:${60 + Math.random() * 30}%"></div></td>`;
    }
    html += "</tr>";
  }
  return html;
}
function renderSkeletonCards(count = 3) {
  let html = "";
  for (let i = 0; i < count; i++) {
    html += '<div class="dash-card skeleton-card"><div class="skeleton skeleton-text" style="width:70%;height:1.2rem;margin-bottom:var(--space-3);"></div><div class="skeleton skeleton-text" style="width:90%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
  }
  return html;
}
function renderSkeletonList(items = 5) {
  let html = "";
  for (let i = 0; i < items; i++) {
    html += '<div style="padding:var(--space-3) var(--space-4);border-bottom:1px solid var(--border)"><div class="skeleton skeleton-text" style="width:80%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
  }
  return html;
}
function formatLastChecked(iso) {
  if (!iso) return "";
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return "";
  const secs = Math.max(0, Math.floor((Date.now() - ts) / 1e3));
  if (secs < 60) return t("time.seconds_ago", { count: secs });
  if (secs < 3600) return t("users.minutes_ago", { count: Math.floor(secs / 60) });
  return t("users.hours_ago", { count: Math.floor(secs / 3600) });
}
var CONTACT_ACTIVE_THRESHOLD_MINUTES = 5;
function formatContactActivity(lastPingAt) {
  if (!lastPingAt) return { text: t("common.no_data"), active: false };
  const diffMinutes = Math.floor((Date.now() - new Date(lastPingAt).getTime()) / 6e4);
  if (diffMinutes < CONTACT_ACTIVE_THRESHOLD_MINUTES) return { text: t("users.active_now"), active: true };
  if (diffMinutes < 60) return { text: t("users.minutes_ago", { count: diffMinutes }), active: false };
  const diffHours = Math.floor(diffMinutes / 60);
  if (diffHours < 24) return { text: t("users.hours_ago", { count: diffHours }), active: false };
  return { text: t("users.days_ago", { count: Math.floor(diffHours / 24) }), active: false };
}
function shortContactDID(did) {
  const d = did || "";
  if (d.length <= 28) return d;
  return d.slice(0, 20) + "\u2026" + d.slice(-6);
}
function shortContactURL(url) {
  const u = url || "";
  if (u.length <= 28) return u;
  return u.slice(0, 20) + "\u2026" + u.slice(-6);
}

// web/static/features/sync/alerts-view.js
function activityActionLabel(action) {
  const key = {
    upload: "sync.action_upload",
    delete: "sync.action_delete",
    mkdir: "sync.action_mkdir",
    move: "sync.action_move",
    download: "sync.action_download",
    sync_push_started: "sync.action_sync_push_started",
    sync_push_received: "sync.action_sync_push_received",
    sync_push_failed: "sync.action_sync_push_failed",
    sync_pull_started: "sync.action_sync_pull_started",
    sync_pull_received: "sync.action_sync_pull_received",
    sync_pull_failed: "sync.action_sync_pull_failed",
    sync_push_skipped: "sync.action_sync_push_skipped",
    auto_sync_applied: "sync.action_auto_sync_applied",
    changes_published: "sync.action_changes_published",
    sync_completed: "sync.action_sync_completed",
    exclusion_created: "sync.action_exclusion_created",
    exclusion_reverted: "sync.action_exclusion_reverted",
    permanent_refusal: "sync.action_permanent_refusal",
    accepted: "sync.action_accepted",
    rejected: "sync.action_rejected",
    contact_request_accepted: "sync.contact_request_accepted",
    member_revoked: "projects.member_revoked",
    // 25.6-25: acciones de bloqueo/envío forzado del backend que antes
    // caían al fallback "Notificación: Project locked" (texto en inglés).
    project_locked: "sync.action_project_locked",
    project_unlocked: "sync.action_project_unlocked",
    project_force_sync: "sync.action_project_force_sync",
    force_push: "sync.action_force_push",
    // 24.6-02 membership resolution trace
    membership_included: "sync.action_membership_included",
    membership_excluded: "sync.action_membership_excluded"
  }[action];
  if (key) return t(key);
  const raw = String(action || "").trim();
  if (!raw) return t("sync.activity_fallback");
  return t("sync.activity_fallback");
}
function activityActorName(activity) {
  const a = activity || {};
  return String(a.display_name || a.username || t("sync.someone"));
}
function activityTime(iso) {
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return "\u2014";
  return dt.toLocaleTimeString(getLocale());
}
function activityAlertHtml(activity) {
  const a = activity || {};
  const actor = escapeText(activityActorName(a));
  const action = escapeText(activityActionLabel(a.action));
  const path = a.path ? " " + escapeText(String(a.path)) : "";
  const when = escapeText(activityTime(a.created_at));
  const cls = a.is_new ? "activity-item activity-item-new" : "activity-item";
  return `<div class="${cls}" data-activity-id="${escapeAttr(String(a.id || 0))}"><div class="activity-body"><div class="activity-text">${actor} ${action}${path}</div><div class="activity-meta">${when}</div></div></div>`;
}
function expiredParkingAlertHtml(entry) {
  const e = entry || {};
  const label = escapeText(getParkingStateLabel(e) || t("sync.state_expired"));
  const target = e.target_path || e.path || e.name || "";
  const targetHtml = target ? " " + escapeText(String(target)) : "";
  const when = escapeText(activityTime(e.created_at));
  return `<div class="activity-item" data-expired-parking="true"><div class="activity-body"><div class="activity-text">${label}${targetHtml}</div><div class="activity-meta">${when}</div></div></div>`;
}
function membershipNoticeHtml(summary) {
  const s = summary || {};
  const count = Number(s.count ?? s.pending_count) || 0;
  if (count <= 0) return "";
  const label = count === 1 ? t("sync.pending_changes_one") : t("sync.pending_changes_many", { count });
  const nombre = typeof s.nombre === "string" ? s.nombre.trim() : "";
  const did = typeof s.did === "string" ? s.did : "";
  const who = nombre ? ` ${escapeText(t("sync.for_contact_name", { name: nombre }))}` : did ? ` ${escapeText(t("sync.for_unknown_contact"))}` : "";
  return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(label)}${who}</div></div></div>`;
}
function alertsPageInfoLabel(visible, total) {
  const v = Number(visible) || 0;
  const totalN = Number(total) || 0;
  return v === totalN ? t("sync.alerts_recent_count", { count: v }) : t("sync.alerts_recent_of", { visible: v, total: totalN });
}
function memberAddedHtml(memberName) {
  const nombre = typeof memberName === "string" ? memberName.trim() : "";
  if (!nombre) return "";
  return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(t("sync.member_added_named_plain", { name: nombre }))}</div></div></div>`;
}
var VIDEO_EXTENSIONS = /* @__PURE__ */ new Set([
  "mp4",
  "mov",
  "mkv",
  "avi",
  "mxf",
  "wmv",
  "flv",
  "webm",
  "m4v",
  "ts",
  "mts",
  "m2ts",
  "3gp",
  "ogv",
  "mpg",
  "mpeg"
]);
var LARGE_FILE_BYTES = 512 * 1024 * 1024;
function isLargeVideoChange(change) {
  const c = change || {};
  const path = String(c.path || c.target_path || "");
  const dot = path.lastIndexOf(".");
  if (dot < 0 || dot === path.length - 1) return false;
  if (!VIDEO_EXTENSIONS.has(path.slice(dot + 1).toLowerCase())) return false;
  const size = Number(c.size);
  return !Number.isFinite(size) || size <= 0 || size >= LARGE_FILE_BYTES;
}
function videoInclusionNoteHtml(change) {
  if (!isLargeVideoChange(change)) return "";
  return '<p class="scd-note" data-video-inclusion="true">' + escapeText(t("sync.large_video_note")) + "</p>";
}
function alertsEmptyHtml(scoped, firstPage) {
  if (scoped) {
    return renderEmptyState({
      message: t("sync.no_contact_activity"),
      hint: t("sync.contact_activity_hint")
    });
  }
  if (!firstPage) {
    return renderEmptyState({ message: t("sync.no_more_alerts") });
  }
  return renderEmptyState({
    message: t("sync.no_alerts"),
    hint: t("sync.alerts_hint")
  });
}

// web/static/features/sync/changes.js
var UI_PREFIX = ["sent", "enciador"].join("") + "-";
var matrix = signal(null);
var unsentCount = signal(0);
var unsentBlockedCount = signal(0);
var isLoading = signal(false);
var error = signal(null);
var activeFilter = signal("all");
var selectedChanges = signal(/* @__PURE__ */ new Set());
var rwCollaborators = signal([]);
var selectedChange = signal(null);
var capabilities = signal(null);
var ACTION_CAPABILITIES = {};
var NON_EXECUTABLE_ACTIONS = /* @__PURE__ */ new Set(["cancel"]);
var UNCONFIRMED_STATE_TEXT = t("changes.unconfirmed_state");
function statusLabel(change) {
  if (!change || typeof change !== "object") return "";
  const raw = typeof change.status === "string" ? change.status : "";
  if (Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw)) {
    return CHANGE_STATE_LABELS[raw];
  }
  return getParkingStateLabel(change) || UNCONFIRMED_STATE_TEXT;
}
function rejectionReasonLabel(change) {
  if (!change || typeof change !== "object") return "";
  if (typeof change.status !== "string" || change.status !== "rejected") return "";
  const reason = typeof change.rejection_reason === "string" ? change.rejection_reason.trim() : "";
  if (!reason) return "";
  return `${escapeHtml(t("changes.rejection_reason_label"))}: ${escapeHtml(reason)}`;
}
function sendNoteLabel(change) {
  if (!change || typeof change !== "object") return "";
  const details = typeof change.details === "string" ? change.details.trim() : "";
  if (!details) return "";
  if (/^(Subir |Mover |Eliminar )/.test(details)) return "";
  return `${escapeHtml(t("changes.send_note_label"))}: ${escapeHtml(details)}`;
}
function allowedRowActions(change) {
  const cap = capabilities() || {};
  const raw = change && change.allowed_actions ? change.allowed_actions : [];
  return raw.filter((action) => {
    if (NON_EXECUTABLE_ACTIONS.has(action)) return false;
    const needed = ACTION_CAPABILITIES[action];
    return !needed || cap[needed] === true;
  });
}
function bulkActionLabel(action) {
  if (action === "save_copy") return t("changes.save_copy_all");
  if (action === "accept" || action === "apply") return `${getActionLabel(action)} ${t("common.all_masc")}`;
  return `${getActionLabel(action)} ${t("common.all_neutral")}`;
}
function isOpenableChange(change) {
  if (!change || change.type === "transfer_ownership") return false;
  const id = Number(change.change_id);
  if (!Number.isFinite(id) || id <= 0) return false;
  return Boolean(change.path || change.target_path);
}
function openExternalButtonHtml(change) {
  if (!isOpenableChange(change)) return "";
  const source = change.source === "incoming" ? "incoming" : "pending";
  return `<button class="action-btn ghost sm" data-open-external="${Number(change.change_id)}" data-open-external-source="${source}" title="${escapeHtml(t("changes.open_external_title"))}">${escapeHtml(t("changes.open"))}</button>`;
}
async function openChangeExternal(rawId, source = "pending") {
  const id = Number(rawId);
  if (!Number.isFinite(id) || id <= 0) {
    publishToast("error", t("changes.invalid_open"));
    return;
  }
  const src = source === "incoming" ? "incoming" : "pending";
  try {
    await api.post(`/sync/open-external?change_id=${encodeURIComponent(id)}&source=${encodeURIComponent(src)}`, {});
    publishToast("info", t("changes.opened_external"));
  } catch (err) {
    publishToast("error", err?.data?.error ? translateError(err.data.error) : err?.message ? translateError(err.message) : t("changes.preview_open_error"));
  }
}
function showPreviewFallback(id) {
  openModal({
    title: t("changes.preview_unavailable"),
    content: `<p>${escapeHtml(t("changes.preview_unavailable_body"))}</p>`,
    actions: [{
      label: t("changes.open_external_title"),
      variant: "primary",
      onClick: () => {
        void openChangeExternal(id);
      }
    }]
  });
}
async function previewChange(rawId) {
  const id = Number(rawId);
  if (!Number.isFinite(id) || id <= 0) {
    publishToast("error", t("changes.invalid_preview"));
    return;
  }
  let response;
  try {
    response = await fetch(`/api/sync/preview?change_id=${encodeURIComponent(id)}`, { credentials: "same-origin" });
  } catch (err) {
    publishToast("error", err?.message ? translateError(err.message) : t("changes.preview_load_error"));
    return;
  }
  if (response.status === 415) {
    showPreviewFallback(id);
    return;
  }
  if (!response.ok) {
    let message = t("changes.preview_load_http_error", { status: response.status });
    try {
      const text = await response.text();
      if (text) {
        const parsed = JSON.parse(text);
        if (parsed && parsed.error) message = parsed.error;
      }
    } catch {
    }
    publishToast("error", message);
    return;
  }
  const contentType = response.headers?.get?.("content-type") || "";
  const isText = contentType.startsWith("text/");
  const isImage = contentType.startsWith("image/");
  const isPdf = contentType.includes("pdf");
  if (!isText && !isImage && !isPdf) {
    showPreviewFallback(id);
    return;
  }
  let blob;
  try {
    blob = await response.blob();
  } catch {
    publishToast("error", t("changes.preview_read_error"));
    return;
  }
  const body = document.createElement("div");
  body.className = "change-preview-body";
  let objectUrl = "";
  if (isText) {
    const pre = document.createElement("pre");
    pre.className = "change-preview-text";
    pre.textContent = typeof blob?.text === "function" ? await blob.text() : "";
    body.appendChild(pre);
  } else {
    if (typeof URL !== "undefined" && typeof URL.createObjectURL === "function") {
      objectUrl = URL.createObjectURL(blob);
    }
    const element = document.createElement(isPdf ? "iframe" : "img");
    element.className = isPdf ? "change-preview-pdf" : "change-preview-image";
    element.setAttribute("src", objectUrl);
    if (isPdf) element.setAttribute("title", t("changes.preview_title"));
    else element.setAttribute("alt", t("changes.preview_title"));
    body.appendChild(element);
  }
  openModal({
    title: t("changes.preview_change_title"),
    content: body,
    size: "lg",
    onClose: objectUrl && typeof URL.revokeObjectURL === "function" ? () => URL.revokeObjectURL(objectUrl) : void 0
  });
}
var currentProjectId = null;
var currentRole = null;
var currentGlobalProjectId = null;
var VIRTUAL_CROWN_CHANGE_ID = -1;
function changeKey(change) {
  return `${change.change_id}|${change.source || "pending"}`;
}
var crownOnDemand = false;
var eventSubs = [];
var incomingWatchTimer = null;
var incomingWatchSnapshot = null;
function startIncomingWatch(remoteProjectId) {
  stopIncomingWatch();
  if (!remoteProjectId) return;
  incomingWatchTimer = setInterval(async () => {
    try {
      const rows = await remoteProjectsApi.incoming(remoteProjectId);
      const list = rows && rows.changes || (Array.isArray(rows) ? rows : []);
      const snapshot = {};
      for (const c of list) snapshot[c.id] = { status: c.status, received_at: c.received_at };
      if (incomingWatchSnapshot !== null) {
        let changed = false;
        for (const c of list) {
          const prev = incomingWatchSnapshot[c.id];
          if (!prev || prev.status !== c.status || prev.received_at !== c.received_at) {
            changed = true;
            break;
          }
        }
        if (!changed) {
          for (const id of Object.keys(incomingWatchSnapshot)) {
            if (!list.some((c) => c.id == id)) {
              changed = true;
              break;
            }
          }
        }
        if (changed) {
          emitIncomingChanges(remoteProjectId, list);
        }
      }
      incomingWatchSnapshot = snapshot;
    } catch (e) {
    }
  }, 8e3);
}
function stopIncomingWatch() {
  if (incomingWatchTimer) {
    clearInterval(incomingWatchTimer);
    incomingWatchTimer = null;
  }
  incomingWatchSnapshot = null;
}
async function loadUnsentCount(remoteProjectId) {
  if (currentRole !== "collaborator" || !remoteProjectId) {
    unsentCount.set(0);
    unsentBlockedCount.set(0);
    return;
  }
  try {
    const data = await remoteProjectsApi.localChanges(remoteProjectId);
    const n = Number(data?.count);
    const b = Number(data?.blocked_count);
    unsentCount.set(Number.isFinite(n) && n > 0 ? Math.floor(n) : 0);
    unsentBlockedCount.set(Number.isFinite(b) && b > 0 ? Math.floor(b) : 0);
  } catch (e) {
    unsentCount.set(0);
    unsentBlockedCount.set(0);
  }
}
async function initChanges(projectId, role, globalProjectId) {
  eventSubs.forEach((sub) => {
    if (sub && typeof sub.unsubscribe === "function") sub.unsubscribe();
  });
  eventSubs.length = 0;
  stopIncomingWatch();
  matrix.set(null);
  unsentCount.set(0);
  capabilities.set(null);
  error.set(null);
  activeFilter.set("all");
  selectedChanges.set(/* @__PURE__ */ new Set());
  selectedChange.set(null);
  rwCollaborators.set([]);
  currentProjectId = projectId;
  currentRole = role;
  currentGlobalProjectId = globalProjectId ? String(globalProjectId) : null;
  crownOnDemand = false;
  await loadMatrix(projectId, role, currentGlobalProjectId);
  if (role === "owner") {
    await loadRwCollaborators(projectId);
  }
  await loadUnsentCount(projectId);
  await render();
  if (role === "collaborator") startIncomingWatch(projectId);
  eventSubs.push(events.on(EventType.SYNC_INCOMING_CHANGES, async () => {
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    await render();
  }));
  eventSubs.push(events.on(EventType.SYNC_COMPLETE, async () => {
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    await loadUnsentCount(currentProjectId);
    await render();
  }));
  eventSubs.push(events.on(EventType.PROJECT_OWNERSHIP_TRANSFERRED, async () => {
    rwCollaborators.set([]);
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    await loadRwCollaborators(currentProjectId);
    render();
  }));
}
async function loadRwCollaborators(projectId) {
  const targetProjectId = projectId || currentProjectId;
  if (!targetProjectId) return;
  try {
    const members = await projectsApi.members.list(targetProjectId);
    const selfUsername = matrix()?.user_id || "";
    const ownerId = members.find((o) => o.access === "owner")?.user_id;
    const rw = members.filter((m) => m.access === "rw" && m.user_id !== ownerId && (!selfUsername || m.username !== selfUsername)).map((m) => ({
      user_id: m.user_id,
      display_name: m.display_name || m.username,
      username: m.username
    }));
    rwCollaborators.set(rw);
  } catch (err) {
    console.error("Failed to load rw collaborators:", err);
    rwCollaborators.set([]);
  }
}
function requestCrownTransfer() {
  crownOnDemand = true;
  setActiveFilter("corona");
  if (matrix()) render();
}
function closeChangesFromReceiver() {
  document.dispatchEvent(new CustomEvent("espejo:close-changes"));
  const modal = document.getElementById("changes-modal");
  if (modal && (modal.classList.contains("active") || modal instanceof HTMLDialogElement && modal.open)) {
    if (modal instanceof HTMLDialogElement) {
      if (modal.open) modal.close();
    } else {
      modal.classList.remove("active");
    }
    destroy();
  }
}
function openChangesFromDetail(detail) {
  const projectId = Number(detail && detail.projectId);
  if (!Number.isFinite(projectId) || projectId <= 0) return;
  const modal = document.getElementById("changes-modal");
  if (!modal) return;
  const content = modal.querySelector(".modal-content");
  const trigger = document.activeElement;
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  const role = detail && detail.role === "owner" ? "owner" : "collaborator";
  const roleEl = document.getElementById("changes-modal-role");
  if (roleEl) {
    roleEl.textContent = role === "owner" ? "Propietario" : "Colaborador";
    roleEl.dataset.role = role;
  }
  if (!modal.dataset.backdropBound) {
    modal.addEventListener("click", (e) => {
      if (e.target === modal) closeChangesFromReceiver();
    });
    modal.dataset.backdropBound = "1";
  }
  if (!modal.dataset.escBound) {
    modal.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closeChangesFromReceiver();
    });
    modal.dataset.escBound = "1";
  }
  if (modal instanceof HTMLDialogElement && typeof modal.showModal === "function") {
    if (!modal.open) modal.showModal();
  } else {
    modal.classList.add("active");
    trapFocus(modal);
  }
  initChanges(projectId, role, detail && detail.globalProjectId).catch((err) => {
    console.error("changes panel open failed:", err);
    publishToast("error", t("changes.panel_unavailable"));
  });
}
if (typeof document !== "undefined") {
  document.addEventListener("espejo:open-changes", (ev) => {
    openChangesFromDetail(ev && ev.detail);
  });
  document.addEventListener("espejo:crown-transfer", () => {
    requestCrownTransfer();
  });
  document.addEventListener("espejo:destroy-changes", () => {
    destroy();
  });
  document.addEventListener("espejo:capabilities-request", (ev) => {
    if (ev && ev.detail) ev.detail.capabilities = capabilities();
  });
  document.addEventListener("espejo:reload-changes", (ev) => {
    const detail = ev && ev.detail || {};
    const projectId = Number(detail.projectId);
    if (!Number.isFinite(projectId) || projectId <= 0) return;
    initChanges(projectId, detail.role === "owner" ? "owner" : "collaborator", detail.globalProjectId).catch(() => {
    });
  });
}
function panelContainer() {
  return document.getElementById("changes-container");
}
function createChangeRowHtml(change, isOwner) {
  const statusClass = getRowStatusClass(change.status);
  const typeIcon = getTypeIcon(change.type);
  const conflictBadge = change.conflict ? `<span class="change-conflict-badge">? ${escapeHtml(t("changes.conflict"))}</span>` : "";
  const crownBadge = change.type === "transfer_ownership" ? `<span class="change-corona-badge">\u{1F451} ${escapeHtml(t("changes.filter_crown"))}</span>` : "";
  const sizeStr = formatFileSize(change.size);
  const rowClass = change.conflict ? "conflict" : change.type === "transfer_ownership" ? "corona" : "";
  const actionButtons = allowedRowActions(change).map((action) => {
    const label = getActionLabel(action);
    const variant = getActionVariant(action);
    return `<button class="action-btn ${variant} sm" data-action="${action}" data-change-key="${changeKey(change)}">${label}</button>`;
  }).join(" ");
  let ownerCol = `<td class="col-owner">${escapeHtml(change.owner_display_name || t("changes.role_owner"))}</td>`;
  let youCol = `<td class="col-you">${escapeHtml(t("common.you"))}</td>`;
  if (isOwner) {
    ownerCol = `<td class="col-owner">${escapeHtml(change.owner_display_name || t("common.you"))}</td>`;
    youCol = `<td class="col-you">${escapeHtml(resolveAuthorLabel(change))}</td>`;
  }
  const isSelected = selectedChanges().has(changeKey(change));
  const detailsOpenClass = isDetailsOpen(change) ? " details-open" : "";
  return `
		<tr data-change-key="${changeKey(change)}" class="${UI_PREFIX}row ${rowClass}${detailsOpenClass}">
			<td><input type="checkbox" class="change-checkbox" value="${changeKey(change)}"${isSelected ? " checked" : ""}></td>
			<td class="col-change">
				<div class="change-info">
					<span class="change-icon">${typeIcon}</span>
					<div class="change-details">
						<div class="change-path">${escapeHtml(change.path)}</div>
						<div class="change-meta">
							${sizeStr ? `<span class="change-size">${sizeStr}</span>` : ""}
							${conflictBadge}
							${crownBadge}
							${openExternalButtonHtml(change)}
						</div>
					</div>
				</div>
			</td>
			${ownerCol}
			${youCol}
			<td>
				<span class="owner-action ${statusClass}">${escapeHtml(statusLabel(change))}</span>
				${sendNoteLabel(change) ? `<div class="change-send-note text-secondary" style="margin-top:4px;font-size:0.85em;">${sendNoteLabel(change)}</div>` : ""}
				${change.status === "rejected" ? `<div class="rejection-reason">${rejectionReasonLabel(change)}</div>` : ""}
			</td>
			<td class="action-cell">${actionButtons}</td>
		</tr>
	`;
}
function createCrownRowHtml(collaborators) {
  const optionsHtml = collaborators.map(
    (c) => `<option value="${c.user_id}">${escapeHtml(c.display_name)} (${escapeHtml(c.username)})</option>`
  ).join("");
  return `
		<tr class="${UI_PREFIX}row crown-row" data-crown-row="true">
			<td></td>
			<td class="col-change">
				<div class="change-info">
					<span class="change-icon">\u{1F451}</span>
					<div class="change-details">
						<div class="change-path">${escapeHtml(t("changes.transfer_ownership_row_title"))}</div>
						<div class="change-meta">
							<span class="change-corona-badge">\u{1F451} Corona</span>
						</div>
					</div>
				</div>
			</td>
			<td class="col-owner">${escapeHtml(t("changes.role_you_owner"))}</td>
			<td class="col-you">
				<select class="crown-target-select" aria-label="${escapeHtml(t("changes.select_new_owner"))}">
					<option value="">${escapeHtml(t("changes.choose_collaborator"))}</option>
					${optionsHtml}
				</select>
			</td>
			<td><span class="owner-action offered">${escapeHtml(t("changes.offered"))}</span></td>
			<td class="action-cell">
				<button class="action-btn primary sm crown-transfer-btn" data-action="transfer_ownership" disabled>${escapeHtml(t("changes.transfer_btn"))}</button>
			</td>
		</tr>
	`;
}
function render() {
  if (!currentProjectId || !currentRole) return;
  const container = panelContainer();
  if (!container) {
    console.warn("changes-container not found");
    return;
  }
  const m = matrix();
  const loading = isLoading();
  const err = error();
  const collaborators = rwCollaborators();
  const isOwner = currentRole === "owner";
  const showCrownRow = crownOnDemand && isOwner && collaborators.length > 0;
  if (loading && !m) {
    container.innerHTML = `<div class="${UI_PREFIX}loading"><div class="spinner"></div></div>`;
    return;
  }
  if (err) {
    container.innerHTML = `<div class="${UI_PREFIX}error"><h3>${escapeHtml(t("common.error"))}</h3><p>${escapeHtml(err)}</p></div>`;
    return;
  }
  if (!m) {
    container.innerHTML = `<div class="${UI_PREFIX}empty"><div class="${UI_PREFIX}empty-icon">??</div><h3>${escapeHtml(t("changes.no_changes"))}</h3><p>${escapeHtml(t("changes.no_pending_project"))}</p></div>`;
    return;
  }
  const filteredChanges = getFilteredChanges()();
  const filterTabs = `
		<div class="${UI_PREFIX}filters" role="tablist">
			<button class="filter-btn ${activeFilter() === "all" ? "active" : ""}" data-filter="all" role="tab">
				${escapeHtml(t("changes.filter_all"))} <span class="count">${panelChanges().length}</span>
			</button>
			<button class="filter-btn ${activeFilter() === "conflicts" ? "active" : ""}" data-filter="conflicts" role="tab">
				${escapeHtml(t("changes.filter_conflicts"))} <span class="count">${getConflictCount()()}</span>
			</button>
			<button class="filter-btn ${activeFilter() === "pending" ? "active" : ""}" data-filter="pending" role="tab">
				${escapeHtml(t("changes.filter_pending"))} <span class="count">${getPendingCount()()}</span>
			</button>
			<button class="filter-btn ${activeFilter() === "history" ? "active" : ""}" data-filter="history" role="tab">
				${escapeHtml(t("changes.filter_history"))}
			</button>
			<button class="filter-btn ${activeFilter() === "corona" ? "active" : ""}" data-filter="corona" role="tab">
				${escapeHtml(t("changes.filter_crown"))} <span class="count">${getCoronaCount()()}</span>
			</button>
		</div>
	`;
  const selectedKeys = selectedChanges();
  const selectedAllowed = (m.changes || []).filter((c) => selectedKeys.has(changeKey(c))).flatMap((c) => allowedRowActions(c));
  const applyAllAction = selectedAllowed.find((a) => a === "accept" || a === "apply");
  const rejectAllAction = selectedAllowed.find((a) => a === "reject" || a === "save_copy");
  const bulkActions = selectedKeys.size > 0 && (applyAllAction || rejectAllAction) ? `
		<div class="${UI_PREFIX}bulk-actions" style="display: flex;">
			<span class="bulk-count">${escapeHtml(t("changes.selected_count", { count: selectedKeys.size }))}</span>
			<button class="action-btn secondary sm" data-bulk-action="select-all">${escapeHtml(t("changes.select_all"))}</button>
			${applyAllAction ? `<button class="action-btn primary sm" data-bulk-action="apply-all">${bulkActionLabel(applyAllAction)}</button>` : ""}
			${rejectAllAction ? `<button class="action-btn secondary sm" data-bulk-action="x-to-all">${bulkActionLabel(rejectAllAction)}</button>` : ""}
			<button class="action-btn secondary sm" data-bulk-action="clear">${escapeHtml(t("changes.clear_selection"))}</button>
		</div>` : "";
  const unsentCounterHtml = currentRole === "collaborator" ? `<div class="${UI_PREFIX}unsent-counter" data-testid="unsent-changes-counter" role="status">${escapeHtml(formatUnsentChangesMessage(unsentCount(), unsentBlockedCount()))}</div>` : "";
  const tableRows = filteredChanges.map((change) => createChangeRowHtml(change, isOwner)).join("");
  const crownRowHtml = showCrownRow ? createCrownRowHtml(collaborators) : "";
  const tableHtml = `
		<div class="${UI_PREFIX}toolbar">
			${filterTabs}
			${unsentCounterHtml}
		</div>
		${bulkActions}
		<div class="${UI_PREFIX}table-container">
			<table class="${UI_PREFIX}table">
				<thead>
					<tr>
						<th><input type="checkbox" id="select-all-changes"></th>
						<th>${escapeHtml(t("changes.col_file"))}</th>
						<th class="col-owner">${escapeHtml(t("changes.role_owner"))}</th>
						<th class="col-you">${escapeHtml(t("changes.col_you"))}</th>
						<th>${escapeHtml(t("changes.col_state"))}</th>
						<th>${escapeHtml(t("changes.col_actions"))}</th>
					</tr>
				</thead>
				<tbody>
					${crownRowHtml}
					${tableRows || `<tr><td colspan="6" class="${UI_PREFIX}empty" style="display:flex;flex-direction:column;align-items:center;justify-content:center;padding:var(--space-12);"><div class="${UI_PREFIX}empty-icon">??</div><h3>${escapeHtml(t("changes.no_changes"))}</h3><p>${escapeHtml(t("changes.no_filter_match"))}</p></td></tr>`}
				</tbody>
			</table>
		</div>
	`;
  const prevScrollTop = container.scrollTop;
  const prevTableScrollTop = container.querySelector(`.${UI_PREFIX}table-container`)?.scrollTop ?? 0;
  const prevActive = document.activeElement;
  const prevFocusSel = prevActive instanceof HTMLElement && container.contains(prevActive) ? prevActive.dataset.filter ? `.filter-btn[data-filter="${prevActive.dataset.filter}"]` : prevActive.dataset.changeKey !== void 0 ? `.action-btn[data-change-key="${prevActive.dataset.changeKey}"]` : null : null;
  container.innerHTML = `<div class="${UI_PREFIX}stack">${tableHtml}</div>`;
  const detail = getSelectedChangeForRender();
  if (detail) {
    const stack = container.querySelector(`.${UI_PREFIX}stack`);
    if (stack) stack.insertAdjacentHTML("beforeend", renderChangeDetailsHtml(detail));
  }
  attachEventListeners(container);
  container.scrollTop = prevScrollTop;
  const tableEl = container.querySelector(`.${UI_PREFIX}table-container`);
  if (tableEl) tableEl.scrollTop = prevTableScrollTop;
  if (prevFocusSel) {
    const restored = container.querySelector(prevFocusSel);
    if (restored) restored.focus();
  }
}
function attachEventListeners(container) {
  container.querySelectorAll(".filter-btn").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      const target = e.currentTarget;
      const filter = target.dataset.filter;
      setActiveFilter(filter);
      render();
    });
  });
  const selectAll = container.querySelector("#select-all-changes");
  if (selectAll) {
    selectAll.addEventListener("change", (e) => {
      const target = e.target;
      if (target.checked) {
        selectAllVisible();
      } else {
        clearSelection();
      }
      render();
    });
  }
  container.querySelectorAll(".change-checkbox").forEach((checkbox) => {
    checkbox.addEventListener("change", (e) => {
      toggleChangeSelection(e.target.value);
      render();
    });
  });
  const crownSelect = container.querySelector(".crown-target-select");
  const crownTransferBtn = container.querySelector(".crown-transfer-btn");
  if (crownSelect && crownTransferBtn) {
    crownSelect.addEventListener("change", () => {
      crownTransferBtn.disabled = !crownSelect.value;
    });
    crownTransferBtn.addEventListener("click", async () => {
      const targetUserId = crownSelect.value;
      if (!targetUserId) return;
      const targetOption = crownSelect.options[crownSelect.selectedIndex];
      const targetDisplayName = targetOption.text.split(" (")[0];
      const confirmed = await confirmDangerous({
        title: t("changes.transfer_crown_title"),
        message: t("changes.transfer_crown_confirm", { name: targetDisplayName }),
        step2Message: t("changes.transfer_crown_body"),
        confirmLabel: t("changes.transfer_crown_yes"),
        cancelLabel: t("common.cancel")
      });
      if (confirmed) {
        await executeCrownTransfer(targetUserId, targetDisplayName);
      }
    });
  }
  container.querySelectorAll("[data-action]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      const target = e.currentTarget;
      const action = target.dataset.action;
      const key = target.dataset.changeKey;
      const change = matrix()?.changes.find((c) => changeKey(c) === key);
      if (change) {
        await executeAction(change, action);
      } else {
        publishToast("error", t("changes.row_not_in_matrix", { n: key || "?" }));
      }
    });
  });
  container.querySelectorAll("[data-open-external]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      await openChangeExternal(btn.dataset.openExternal, btn.dataset.openExternalSource);
    });
  });
  container.querySelectorAll("[data-bulk-action]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      const target = e.currentTarget;
      const bulkAction = target.dataset.bulkAction;
      switch (bulkAction) {
        case "select-all":
          selectAllVisible();
          render();
          break;
        case "apply-default":
          const selectedDefault = Array.from(selectedChanges());
          for (const key of selectedDefault) {
            const change = matrix()?.changes.find((c) => changeKey(c) === key);
            if (change) {
              const defaultAction = allowedRowActions(change).find((a) => a === change.default_action);
              if (defaultAction) await executeAction(change, defaultAction);
            }
          }
          break;
        case "apply-all":
          const selectedApply = Array.from(selectedChanges());
          for (const key of selectedApply) {
            const change = matrix()?.changes.find((c) => changeKey(c) === key);
            if (change) {
              const applyAction = allowedRowActions(change).find((a) => a === "accept" || a === "apply");
              if (applyAction) await executeAction(change, applyAction);
            }
          }
          break;
        case "x-to-all":
        case "save-copy-all":
          const selectedX = Array.from(selectedChanges());
          for (const key of selectedX) {
            const change = matrix()?.changes.find((c) => changeKey(c) === key);
            if (change) {
              const xAction = allowedRowActions(change).find((a) => a === "reject" || a === "save_copy");
              if (xAction) await executeAction(change, xAction);
            }
          }
          break;
        case "clear":
          clearSelection();
          render();
          break;
      }
    });
  });
  container.querySelectorAll("tbody tr[data-change-key]").forEach((row) => {
    row.addEventListener("click", (e) => {
      if (e.target.tagName === "BUTTON" || e.target.tagName === "INPUT") return;
      const [rawId, rawSource] = row.dataset.changeKey.split("|");
      const change = matrix()?.changes.find((c) => String(c.change_id) === rawId && (c.source || "pending") === rawSource);
      if (change) {
        showChangeDetails(change);
      }
    });
  });
  container.querySelectorAll("[data-close-details]").forEach((btn) => {
    btn.addEventListener("click", () => {
      selectedChange.set(null);
      render();
    });
  });
  const tableContainer = container.querySelector(`.${UI_PREFIX}table-container`);
  if (tableContainer) {
    tableContainer.addEventListener("wheel", (e) => {
      tableContainer.scrollTop += e.deltaY;
      e.preventDefault();
    }, { passive: false });
  }
}
function showChangeDetails(change) {
  if (selectedChange() && changeKey(selectedChange()) === changeKey(change)) {
    selectedChange.set(null);
  } else {
    selectedChange.set(change);
  }
  render();
}
function isDetailsOpen(change) {
  return selectedChange() && changeKey(selectedChange()) === changeKey(change);
}
function getSelectedChangeForRender() {
  const sel = selectedChange();
  if (!sel) return null;
  const m = matrix();
  if (!m) return null;
  const live = m.changes.find((c) => changeKey(c) === changeKey(sel));
  if (!live) {
    selectedChange.set(null);
    return null;
  }
  return live;
}
function renderChangeDetailsHtml(change) {
  const isOwner = currentRole === "owner";
  const typeNames = {
    upload: t("changes.kind_upload"),
    delete: t("changes.kind_deletion"),
    modify: t("changes.kind_modification"),
    transfer_ownership: t("changes.ownership_transfer")
  };
  const consequenceText = {
    accept: t("changes.desc_default"),
    reject: t("changes.reject_consequence"),
    keep_both: t("changes.keep_both_versions_note"),
    overwrite: t("changes.desc_modification"),
    restore: t("changes.desc_revert"),
    forced: t("changes.desc_force_accept")
  };
  const allowedActions = allowedRowActions(change);
  const consequences = allowedActions.length > 0 ? allowedActions.map(
    (action) => `<li><strong>${getActionLabel(action)}:</strong> ${consequenceText[action] || `Ejecuta "${getActionLabel(action)}" sobre este cambio.`}</li>`
  ).join("") : `<li>${escapeHtml(t("changes.no_actions_available"))}</li>`;
  const actionButtons = allowedActions.map(
    (action) => `<button class="action-btn ${getActionVariant(action)} sm" data-action="${action}" data-change-key="${changeKey(change)}">${getActionLabel(action)}</button>`
  ).join(" ");
  const sizeStr = formatFileSize(change.size);
  const badges = [
    change.conflict ? `<span class="change-conflict-badge">? ${escapeHtml(t("changes.conflict"))}</span>` : "",
    change.type === "transfer_ownership" ? '<span class="change-corona-badge">\u{1F451} Corona</span>' : "",
    sizeStr ? `<span class="change-size">${sizeStr}</span>` : ""
  ].join("");
  let decisionNote = t("changes.owner_context_collaborator");
  if (isOwner) {
    decisionNote = t("changes.owner_context_owner");
  }
  return `
		<div class="${UI_PREFIX}change-details" data-change-details="true" data-change-key="${changeKey(change)}">
			<div class="scd-header">
				<span class="scd-type-icon">${getTypeIcon(change.type)}</span>
				<div class="scd-heading">
					<div class="scd-title">${escapeHtml(typeNames[change.type] || change.type)}</div>
					<div class="scd-path">${escapeHtml(change.path)} ${openExternalButtonHtml(change)}</div>
					<div class="scd-meta">${badges}</div>
				</div>
				<button class="btn btn-secondary btn-sm" data-close-details="true" title="${escapeHtml(t("changes.close_detail"))}">\u2715</button>
			</div>
			<div class="scd-body">
				<p class="scd-note">${decisionNote}</p>
				${sendNoteLabel(change) ? `<p class="scd-send-note"><strong>${escapeHtml(t("changes.send_note_label"))}:</strong> ${escapeHtml((change.details || "").trim())}</p>` : ""}
				${change.status === "rejected" && change.rejection_reason ? `<p class="scd-rejection-reason"><strong>${escapeHtml(t("changes.rejection_reason_label"))}:</strong> ${escapeHtml(String(change.rejection_reason).trim())}</p>` : ""}
				${isOwner ? videoInclusionNoteHtml(change) : ""}
				<ul class="scd-consequences">${consequences}</ul>
				<div class="scd-actions">${actionButtons}</div>
			</div>
		</div>`;
}
async function loadMatrix(projectId, role, globalProjectId) {
  if (!projectId || !role) return;
  isLoading.set(true);
  error.set(null);
  try {
    const data = await syncApi.decisionMatrix(projectId, role, globalProjectId || void 0);
    matrix.set(data);
    capabilities.set({
      ...data && data.capabilities ? data.capabilities : {},
      project_id: data && data.project_id != null ? data.project_id : projectId,
      role: data && data.role ? data.role : role
    });
  } catch (err) {
    console.error("Failed to load decision matrix:", err);
    error.set(err?.data?.error ? translateError(err.data.error) : t("changes.load_matrix_error"));
  } finally {
    isLoading.set(false);
  }
}
function getMatrix() {
  return matrix;
}
function getIsLoading() {
  return isLoading;
}
function getError() {
  return error;
}
function getActiveFilter() {
  return activeFilter;
}
function setActiveFilter(filter) {
  activeFilter.set(filter);
}
function panelChanges() {
  const m = matrix();
  if (!m) return [];
  return m.changes;
}
function getFilteredChanges() {
  return computed(() => {
    const m = matrix();
    if (!m) return [];
    return panelChanges().filter((change) => {
      if (change.change_id === VIRTUAL_CROWN_CHANGE_ID && change.type === "transfer_ownership") {
        return false;
      }
      switch (activeFilter()) {
        case "conflicts":
          return change.conflict;
        case "pending":
          return change.status === "pending" && !change.conflict;
        case "history":
          return ["applied", "rejected", "expired"].includes(change.status);
        case "corona":
          return change.type === "transfer_ownership";
        default:
          return true;
      }
    });
  });
}
function getConflictCount() {
  return computed(() => panelChanges().filter((c) => c.conflict && c.status === "pending").length || 0);
}
function getPendingCount() {
  return computed(() => panelChanges().filter((c) => c.status === "pending" && !c.conflict).length || 0);
}
function getCoronaCount() {
  return computed(() => panelChanges().filter((c) => c.type === "transfer_ownership").length || 0);
}
function getSelectedChanges() {
  return selectedChanges;
}
function getCurrentRole() {
  return currentRole;
}
function getCurrentProjectId() {
  return currentProjectId;
}
function toggleChangeSelection(key) {
  const selected = new Set(selectedChanges());
  if (selected.has(key)) {
    selected.delete(key);
  } else {
    selected.add(key);
  }
  selectedChanges.set(selected);
}
function selectAllVisible() {
  const filtered = getFilteredChanges()();
  selectedChanges.set(new Set(filtered.map(changeKey)));
}
function clearSelection() {
  selectedChanges.set(/* @__PURE__ */ new Set());
}
async function executeAction(change, action) {
  if (!currentProjectId) {
    publishToast("error", t("changes.no_active_project"));
    return;
  }
  if (NON_EXECUTABLE_ACTIONS.has(action)) {
    publishToast("info", t("changes.no_change_row_pending"));
    return;
  }
  let backendResult = null;
  try {
    if (change.conflict) {
      const resolution = action === "keep_both" || action === "save_copy" ? "mine" : action === "overwrite" || action === "accept" || action === "apply" ? "theirs" : action === "reject" ? "mine" : null;
      if (!resolution) {
        publishToast("error", t("changes.unsupported_action", { action }));
        return;
      }
      backendResult = await api.post("/sync/resolve", {
        project_id: currentProjectId,
        change_id: change.change_id,
        resolution
      });
    } else if (change.type === "transfer_ownership") {
      if (action === "accept") {
        backendResult = await projectsApi.transferOwnership(currentProjectId, change.new_owner_user_id);
      }
    } else {
      const route = routeIncomingOrPending(change);
      if (route === "incoming") {
        const decision = action === "reject" ? "reject" : "accept";
        const payload = {
          id: change.change_id,
          decision
        };
        if (action === "apply") payload.conflict_resolution = "overwrite";
        if (action === "save_copy") payload.conflict_resolution = "keep_both";
        backendResult = await remoteProjectsApi.incomingDecide(payload);
        emitIncomingChanges(currentProjectId, [{ id: change.change_id, decision }]);
      } else {
        backendResult = await syncApi.decide(currentProjectId, {
          change_id: change.change_id,
          decision: action === "reject" ? "reject" : "approve"
        });
      }
    }
    const returnedState = backendResult && typeof backendResult.status === "string" ? backendResult.status : "";
    const hasCanonicalState = Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, returnedState);
    const stateText = hasCanonicalState ? statusLabel({ status: returnedState }) : "";
    publishToast("success", stateText ? t("changes.decision_registered", { state: stateText }) : t("changes.decision_registered_custodian"));
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    try {
      document.dispatchEvent(new CustomEvent("espejo:refresh-surfaces", { detail: { surfaces: ["dashboard", "remote", "files"] } }));
    } catch (e) {
      console.error("post-action refresh failed:", e);
    }
    try {
      const rest = typeof matrix === "function" && matrix() ? matrix().changes || [] : [];
      const open = rest.some((c) => c && c.status === "pending");
      if (!open) {
        publishToast("info", t("changes.queue_empty"));
        document.dispatchEvent(new CustomEvent("espejo:close-changes"));
      }
    } catch (e) {
      console.error("queue-empty check failed:", e);
    }
  } catch (err) {
    console.error("Failed to execute action:", err);
    publishToast("error", err?.data?.error ? translateError(err.data.error) : err?.message ? translateError(err.message) : t("changes.run_action_error"));
  }
}
async function executeCrownTransfer(targetUserId, targetDisplayName) {
  if (!currentProjectId) return;
  const targetLocalId = parseInt(targetUserId, 10);
  if (!Number.isFinite(targetLocalId) || targetLocalId <= 0) {
    publishToast("error", t("changes.invalid_transfer_target"));
    return;
  }
  try {
    const container = panelContainer();
    const crownRow = container?.querySelector(".crown-row");
    if (crownRow) {
      crownRow.classList.add("crown-transferring");
      await new Promise((resolve) => {
        crownRow.addEventListener("animationend", () => resolve(), { once: true });
      });
    }
    await api.post("/projects/transfer-ownership", { project_id: currentProjectId, new_owner_local_id: targetLocalId });
    publishToast("success", t("changes.crown_transferred", { name: targetDisplayName }));
    events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, {
      projectId: currentProjectId,
      toLocalId: targetLocalId
    });
  } catch (err) {
    console.error("Failed to transfer ownership:", err);
    publishToast("error", err?.data?.error ? translateError(err.data.error) : t("changes.transfer_crown_error"));
    const container = panelContainer();
    const crownRow = container?.querySelector(".crown-row");
    if (crownRow) {
      crownRow.classList.remove("crown-transferring");
    }
  }
}
async function executeActionAll(action) {
  const selected = Array.from(selectedChanges());
  if (selected.length === 0) return;
  for (const key of selected) {
    const change = matrix()?.changes.find((c) => changeKey(c) === key);
    if (change && allowedRowActions(change).includes(action)) {
      await executeAction(change, action);
    }
  }
  clearSelection();
}
function getActionLabel(action) {
  const labels = {
    accept: t("common.accept"),
    reject: t("common.reject"),
    keep_both: t("common.keep_both"),
    overwrite: t("common.overwrite"),
    restore: t("common.restore"),
    forced: t("common.forced"),
    apply: t("common.apply"),
    save_copy: t("changes.save_copy")
  };
  return labels[action] || action;
}
function getActionVariant(action) {
  if (["accept", "keep_both", "apply"].includes(action)) return "primary";
  if (["overwrite", "forced"].includes(action)) return "danger";
  if (["reject", "cancel", "save_copy"].includes(action)) return "secondary";
  return "ghost";
}
function getRowStatusClass(status) {
  const classes = {
    pending: "status-pending",
    downloading: "status-downloading",
    rejected: "status-rejected",
    applied: "status-applied",
    offered: "status-offered"
  };
  return classes[status] || "";
}
function getTypeIcon(type) {
  const icons = {
    upload: "\u{1F4C4}",
    delete: "\u{1F5D1}\uFE0F",
    modify: "\u270F\uFE0F",
    transfer_ownership: "\u{1F451}"
  };
  return icons[type] || "\u{1F4C4}";
}
function formatFileSize(bytes) {
  if (!bytes) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}
function destroy() {
  eventSubs.forEach((sub) => {
    if (sub && typeof sub.unsubscribe === "function") sub.unsubscribe();
  });
  eventSubs.length = 0;
  matrix.set(null);
  capabilities.set(null);
  isLoading.set(false);
  error.set(null);
  activeFilter.set("all");
  selectedChanges.set(/* @__PURE__ */ new Set());
  selectedChange.set(null);
  currentProjectId = null;
  currentRole = null;
  currentGlobalProjectId = null;
  crownOnDemand = false;
  stopIncomingWatch();
}
export {
  allowedRowActions,
  clearSelection,
  destroy,
  executeAction,
  executeActionAll,
  formatFileSize,
  getActionLabel,
  getActionVariant,
  getActiveFilter,
  getConflictCount,
  getCoronaCount,
  getCurrentProjectId,
  getCurrentRole,
  getError,
  getFilteredChanges,
  getIsLoading,
  getMatrix,
  getPendingCount,
  getRowStatusClass,
  getSelectedChanges,
  getTypeIcon,
  initChanges,
  initChanges as initSentenciador,
  isOpenableChange,
  openChangeExternal,
  previewChange,
  rejectionReasonLabel,
  render,
  requestCrownTransfer,
  selectAllVisible,
  sendNoteLabel,
  setActiveFilter,
  statusLabel,
  toggleChangeSelection
};
//# sourceMappingURL=changes.js.map
