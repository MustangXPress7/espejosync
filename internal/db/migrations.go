package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

var migrations = []func(db *Database) error{
	// v1 â€” esquema base.
	mig(`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			role TEXT DEFAULT 'user',
			confirmed BOOLEAN DEFAULT 0,
			quota_bytes INTEGER DEFAULT 107374182400,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS invite_tokens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token TEXT UNIQUE NOT NULL,
			created_by INTEGER REFERENCES users(id),
			target_folder TEXT DEFAULT '',
			expires_at DATETIME NOT NULL,
			used BOOLEAN DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			owner_id INTEGER REFERENCES users(id),
			storage_path TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS project_members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
			folder_path TEXT NOT NULL DEFAULT '/',
			access TEXT DEFAULT 'rw',
			UNIQUE(project_id, user_id, folder_path)
		)`,
		`CREATE TABLE IF NOT EXISTS project_invites (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			token TEXT UNIQUE NOT NULL,
			created_by INTEGER REFERENCES users(id),
			target_user_id INTEGER REFERENCES users(id),
			folder_path TEXT DEFAULT '/',
			access TEXT DEFAULT 'rw',
			expires_at DATETIME NOT NULL,
			used BOOLEAN DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS pending_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			user_id INTEGER REFERENCES users(id),
			action TEXT NOT NULL,
			source_path TEXT NOT NULL,
			target_path TEXT NOT NULL,
			details TEXT DEFAULT '',
			status TEXT DEFAULT 'pending',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			reviewed_at DATETIME,
			reviewed_by INTEGER REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS persistent_resources (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			resource_path TEXT NOT NULL,
			created_by INTEGER REFERENCES users(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, resource_path)
		)`,
		`CREATE TABLE IF NOT EXISTS activity_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER REFERENCES users(id),
			action TEXT NOT NULL,
			path TEXT NOT NULL,
			details TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS activity_seen (
			activity_id INTEGER REFERENCES activity_log(id) ON DELETE CASCADE,
			user_id INTEGER REFERENCES users(id),
			seen_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (activity_id, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS remote_projects (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			server_url TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			project_name TEXT NOT NULL,
			folder_path TEXT NOT NULL,
			access TEXT NOT NULL,
			joined_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(server_url, project_id)
		)`),
	// v2 â€” ubicaciÃ³n externa de proyectos, invites con usuario objetivo y
	// credenciales de proyectos remotos + tabla settings.
	mig(`ALTER TABLE projects ADD COLUMN storage_path TEXT DEFAULT ''`,
		`ALTER TABLE project_invites ADD COLUMN target_user_id INTEGER REFERENCES users(id)`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT)`,
		`ALTER TABLE remote_projects ADD COLUMN username TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN password TEXT DEFAULT ''`),
	// v3 â€” sync entre instancias: metadatos de revisiÃ³n en pending_changes,
	// estado remoto extendido e inbox de entrantes.
	mig(`ALTER TABLE pending_changes ADD COLUMN applied_at DATETIME`,
		`ALTER TABLE pending_changes ADD COLUMN auto_revert_at DATETIME`,
		`ALTER TABLE pending_changes ADD COLUMN snapshot_path TEXT DEFAULT ''`,
		`ALTER TABLE pending_changes ADD COLUMN source_instance TEXT DEFAULT ''`,
		`ALTER TABLE pending_changes ADD COLUMN source_instance_name TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN local_path TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN last_manifest TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN outgoing_manifest TEXT DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN revoked_at DATETIME`,
		`ALTER TABLE remote_projects ADD COLUMN auto_apply INTEGER DEFAULT 0`,
		`CREATE TABLE IF NOT EXISTS incoming_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			remote_project_id INTEGER REFERENCES remote_projects(id) ON DELETE CASCADE,
			action TEXT NOT NULL,
			path TEXT NOT NULL,
			target_path TEXT DEFAULT '',
			size INTEGER DEFAULT 0,
			status TEXT DEFAULT 'pending',
			received_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`),
	// v4 â€” cachÃ© de manifests por proyecto y comparticiones LAN entrantes.
	mig(`CREATE TABLE IF NOT EXISTS project_manifest_cache (
			project_id INTEGER PRIMARY KEY,
			manifest TEXT DEFAULT '{}',
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS incoming_shares (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token TEXT NOT NULL,
			from_name TEXT DEFAULT '',
			from_url TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			project_name TEXT NOT NULL,
			folder_path TEXT DEFAULT '/',
			access TEXT DEFAULT 'rw',
			expires_at DATETIME NOT NULL,
			status TEXT DEFAULT 'pending',
			local_path TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`),
	// v5 â€” rol puente store-and-forward (FASE 6).
	mig(`ALTER TABLE projects ADD COLUMN bridge_node_id INTEGER REFERENCES users(id)`,
		`CREATE TABLE IF NOT EXISTS bridge_queues (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			source_instance_id TEXT NOT NULL,
			target_instance_id TEXT NOT NULL,
			direction TEXT NOT NULL CHECK(direction IN ('up','down')),
			payload TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','forwarded','acked','failed')),
			attempts INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			forwarded_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bridge_queues_project_status ON bridge_queues(project_id, status)`,
		`CREATE TABLE IF NOT EXISTS bridge_state (
			project_id INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
			bridge_instance_id TEXT NOT NULL,
			last_owner_manifest TEXT DEFAULT '{}',
			last_bridge_manifest TEXT DEFAULT '{}',
			last_sync_at DATETIME
		)`),
	// v6 â€” conflict policy: huella del propietario en incoming_changes + tabla local_backups
	mig(
		// Add columns to incoming_changes for owner fingerprint (size, mtime, hash)
		`ALTER TABLE incoming_changes ADD COLUMN mtime INTEGER DEFAULT 0`,
		`ALTER TABLE incoming_changes ADD COLUMN hash TEXT DEFAULT ''`,
		// New table for local backups (backup + keep_both renamed files)
		`CREATE TABLE IF NOT EXISTS local_backups (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			original_path TEXT NOT NULL,
			backup_path TEXT NOT NULL,
			category TEXT NOT NULL CHECK(category IN ('proyecto','recurso')),
			size INTEGER NOT NULL,
			decision TEXT NOT NULL CHECK(decision IN ('overwrite','keep_both','cancel','restored')),
			incoming_change_id INTEGER REFERENCES incoming_changes(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			restored_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_local_backups_project ON local_backups(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_local_backups_incoming ON local_backups(incoming_change_id)`,
	),
	// v19 â€” cuotas por proyecto + modo de almacenamiento (FASE 0.10.0).
	// quota_bytes NULL = sin lÃ­mite; storage_mode: 'hosted' | 'passthrough'.
	mig(
		`ALTER TABLE projects ADD COLUMN quota_bytes INTEGER`,
		`ALTER TABLE projects ADD COLUMN storage_mode TEXT DEFAULT 'hosted'`,
	),
	// v20 â€” rol puente completo (0.9.1): columnas is_bridge en remote_projects y
	// local_project_id en bridge_state (id del proyecto espejo local del bridge).
	mig(
		`ALTER TABLE remote_projects ADD COLUMN is_bridge INTEGER DEFAULT 0`,
		`ALTER TABLE remote_projects ADD COLUMN bridge_instance_id TEXT DEFAULT ''`,
		`ALTER TABLE bridge_state ADD COLUMN local_project_id INTEGER DEFAULT 0`,
	),
	// v21 â€” transporte tailcat embebido (0.10.3): tailcat_addr en remote_projects.
	// DirecciÃ³n `tc...` (capability) del propietario cuando se conecta por el
	// tÃºnel tailcat embebido; vacÃ­o = HTTP directo habitual.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN tailcat_addr TEXT DEFAULT ''`,
	),
	// v22 â€” identidad de usuario: display_name mutable + username inmutable validado.
	mig(
		`ALTER TABLE users ADD COLUMN display_name TEXT`,
	),
	// v23 â€” rechazo definitivo (D-03/D-05/D-20): exclusiones permanentes
	// ancladas al hash de contenido. La ruta es contexto para el humano; la
	// clave de la decisiÃ³n es content_hash. La tabla nace VACÃA (D-20): ningÃºn
	// rechazo histÃ³rico se convierte en exclusiÃ³n.
	mig(
		`CREATE TABLE IF NOT EXISTS project_exclusions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			content_hash TEXT NOT NULL,
			resource_path TEXT DEFAULT '',
			reason TEXT DEFAULT '',
			created_by INTEGER REFERENCES users(id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			reverted_at DATETIME,
			UNIQUE(project_id, content_hash)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_exclusions_project ON project_exclusions(project_id)`,
	),
	// v24 â€” presencia por actividad (D-14/D-19): Ãºltima vez que este nodo tuvo
	// un intercambio real con el par. La escribe Ãºnicamente la actividad de
	// sync en el lado colaborador; ningÃºn input remoto puede alcanzarla.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN last_seen_at DATETIME`,
	),
	// v25 â€” persistentes configurables (D-07/D-08/R22-04): kind elegido por el
	// owner ('persistent' | 'project_file') y flag auto_sync. Defaults =
	// comportamiento preexistente: toda fila previa lee como kind ordinario
	// con auto_sync apagado. Sin UPDATE: la migraciÃ³n no convierte ninguna
	// fila existente en auto-sincronizada (D-20-style no-backfill).
	mig(
		`ALTER TABLE persistent_resources ADD COLUMN kind TEXT DEFAULT 'persistent'`,
		`ALTER TABLE persistent_resources ADD COLUMN auto_sync INTEGER DEFAULT 0`,
	),
	// v26 â€” content hash on pending_changes for permanent refusal (22-07).
	// Nullable TEXT defaulting to empty; no backfill of historical rows (D-20).
	mig(
		`ALTER TABLE pending_changes ADD COLUMN content_hash TEXT DEFAULT ''`,
	),
	// v27 â€” invitaciones del flujo actual (share links firmados por HMAC):
	// la columna server_url permite reconstruir el enlace de invitaciÃ³n
	// completo en el modal GestiÃ³n de Miembros. Las filas del sistema legacy
	// (token DB + target_user_id) quedan con server_url vacÃ­o.
	mig(
		`ALTER TABLE project_invites ADD COLUMN server_url TEXT DEFAULT ''`,
	),
	// v28 â€” puerto TCP del servicio tailcat del owner. El server_url pÃºblico
	// (frp) lleva el puerto del vhost (80/443/8080â€¦), que NO es el puerto que
	// el servidor tailcat embebido sirve (el puerto HTTP del owner): el dial
	// por tailcat necesita este valor exacto para llegar a la app. Viaja en el
	// token firmado; aquÃ­ se persiste para reconexiones estables.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN tailcat_port INTEGER DEFAULT 0`,
	),
	// v29 â€” papelera: un delete del owner no destruye los bytes del
	// colaborador, los aparca 7 dÃ­as en .espejosync/trash. trash_path es
	// absoluto a propÃ³sito: el purge job corre sin conocer la raÃ­z de cada
	// proyecto y sÃ³lo borra rutas que pasan trashPathGuard. remote_project_id
	// es lo que devuelve la raÃ­z local en un restore. Sin backfill: la tabla
	// nace vacÃ­a (D-20), los borrados previos no se reconstructen.
	mig(
		`CREATE TABLE IF NOT EXISTS trash_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			remote_project_id INTEGER NOT NULL DEFAULT 0,
			original_path TEXT NOT NULL,
			trash_path TEXT NOT NULL DEFAULT '',
			original_hash TEXT DEFAULT '',
			size INTEGER DEFAULT 0,
			trashed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			restored_at DATETIME,
			purged_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_trash_items_scope ON trash_items(project_id, user_id, trashed_at)`,
		`CREATE INDEX IF NOT EXISTS idx_trash_items_purge ON trash_items(purged_at, trashed_at)`,
	),
	// v30 â€” auditorÃ­a de invitaciones (22-12/R22-06): used_by/used_at
	// registran quÃ© usuario consumiÃ³ la invitaciÃ³n (al aceptarla o
	// rechazarla) y cuÃ¡ndo, cerrando el loop de auditorÃ­a del owner. Sin
	// backfill (D-20): las invitaciones ya usadas quedan con NULL.
	mig(
		`ALTER TABLE project_invites ADD COLUMN used_by INTEGER REFERENCES users(id)`,
		`ALTER TABLE project_invites ADD COLUMN used_at DATETIME`,
	),
	// v31 â€” fuerza de sincronizaciÃ³n (22-13/R22-04): el owner encola una
	// intenciÃ³n de entregar paths NO persistentes a un colaborador. El owner
	// no puede escribir la DB del colaborador, asÃ­ que la intenciÃ³n se drena
	// en el siguiente /api/sync/pull del target (entrega como ops + campo
	// force_push_paths) y se borra. UNIQUE(project_id, user_id) hace que
	// re-encolar al mismo miembro REEMPLACE la intenciÃ³n previa (INSERT OR
	// REPLACE): gana la fuerza mÃ¡s reciente. Sin backfill (D-20): la tabla
	// nace vacÃ­a.
	mig(
		`CREATE TABLE IF NOT EXISTS force_push_intents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			paths_json TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, user_id)
		)`,
	),
	// v32 â€” persistentes SIEMPRE auto-sincronizados (22-14/R22-04): ser
	// persistente implica auto-sync, sin checkbox. SQLite no puede cambiar el
	// DEFAULT de una columna existente, asÃ­ que la tabla se reconstruye con
	// auto_sync INTEGER NOT NULL DEFAULT 1 y todas las filas existentes se
	// rellenan a 1 â€” la semÃ¡ntica previa "persistente sin auto-sync" deja de
	// existir. id se copia explÃ­citamente para no tocar el autoincremento.
	mig(
		`DROP TABLE IF EXISTS persistent_resources_new`,
		`CREATE TABLE persistent_resources_new (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			resource_path TEXT NOT NULL,
			created_by INTEGER REFERENCES users(id),
			kind TEXT NOT NULL DEFAULT 'persistent',
			auto_sync INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, resource_path)
		)`,
		`INSERT INTO persistent_resources_new (id, project_id, resource_path, created_by, kind, auto_sync, created_at)
			SELECT id, project_id, resource_path, created_by, COALESCE(kind, 'persistent'), 1, created_at
			FROM persistent_resources`,
		`DROP TABLE persistent_resources`,
		`ALTER TABLE persistent_resources_new RENAME TO persistent_resources`,
	),
	// v33 â€” Ã­ndice (user_id, created_at) en activity_log: el hub de
	// conexiones de 22-20 ordena los candidatos conocidos por su Ãºltima
	// actividad con un subquery correlado; sin Ã­ndice cada candidato
	// recorre la tabla entera.
	mig(
		`CREATE INDEX IF NOT EXISTS idx_activity_log_user_created ON activity_log (user_id, created_at)`,
	),
	// v34 â€” ping de propietario a colaboradores (22-23): last_ping_at
	// registra cuÃ¡ndo el owner hizo push/modificÃ³ el proyecto. El
	// colaborador consulta este timestamp vÃ­a /api/projects/ping-status
	// (gate) y /api/sync/ping-status (Basic Auth dual-mount) para saber
	// si hay cambios nuevos y notificar al usuario.
	mig(
		`ALTER TABLE projects ADD COLUMN last_ping_at DATETIME`,
	),
	// v35 â€” base de datos de contactos (22.5-A1): tabla contacts para
	// rastrear personas con las que el usuario local ha colaborado.
	// local_user_id = usuario de esta instancia; remote_user_id = ID del
	// usuario en el servidor del owner (para correlacionar al re-unirse).
	// display_name editable por el usuario; tailcat_addr/last_seen se
	// actualizan en conexiones exitosas.
	mig(
		`CREATE TABLE IF NOT EXISTS contacts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			local_user_id INTEGER NOT NULL,
			remote_user_id INTEGER NOT NULL,
			display_name TEXT,
			tailcat_addr TEXT,
			last_seen DATETIME,
			added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(local_user_id, remote_user_id)
		)`,
	),
	// v36 â€” lock until synced (22.5-I1): locked_until_synced flag on
	// remote_projects. When set by owner via POST /api/remote-projects/lock,
	// the collaborator is forced to pull on next sync and the flag auto-clears.
	mig(
		`ALTER TABLE remote_projects ADD COLUMN locked_until_synced INTEGER DEFAULT 0`,
	),
	// v37 — DID-indexed contact identity (22.10-02, D-01/D-02): did column
	// plus index plus the one-way duplicate merge (owner verdict
	// "merge-now (with backup)"). Empty DIDs stay empty and bind
	// opportunistically on the next connection (see BindContactDID) — the
	// migration never blocks on unknowable DIDs. Order inside the step
	// matters: the partial unique index is created AFTER the merge, because
	// pre-merge duplicate (local_user_id, did) rows would violate it.
	func(db *Database) error {
		if err := execM(db,
			`ALTER TABLE contacts ADD COLUMN did TEXT DEFAULT ''`,
			`CREATE INDEX IF NOT EXISTS idx_contacts_did ON contacts(did)`,
		); err != nil {
			return err
		}
		if err := db.MergeDuplicateContactsByDID(); err != nil {
			return err
		}
		return execM(db,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_contacts_local_did ON contacts(local_user_id, did) WHERE did <> ''`,
		)
	},
	// v38 — reachable tunnel address on contacts (22.11-01, D-15, owner
	// verdict "one-way"): server_url plus verified_at columns (TEXT DEFAULT
	// empty; tailcat_addr re-asserted for convergence — v35 already carries
	// it on fresh DBs, execM tolerates the duplicate), a secondary index,
	// then the merge plus the partial unique index AFTER it (v37
	// merge-then-index shape — the re-asserted partial index is a
	// convergence no-op via IF NOT EXISTS). The backfill writes nothing:
	// existing rows keep empty server_url/verified_at (never invented);
	// addresses bind on the next accept, verification only on the first
	// authenticated peer exchange (MarkContactVerified).
	// Deshacer exige migracion inversa.
	func(db *Database) error {
		if err := execM(db,
			`ALTER TABLE contacts ADD COLUMN server_url TEXT DEFAULT ''`,
			`ALTER TABLE contacts ADD COLUMN tailcat_addr TEXT DEFAULT ''`,
			`ALTER TABLE contacts ADD COLUMN verified_at TEXT DEFAULT ''`,
			`CREATE INDEX IF NOT EXISTS idx_contacts_server_url ON contacts(server_url)`,
		); err != nil {
			return err
		}
		if err := db.MergeDuplicateContactsByDID(); err != nil {
			return err
		}
		return execM(db,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_contacts_local_did ON contacts(local_user_id, did) WHERE did <> ''`,
		)
	},
	// v39 — aislamiento de sync por proyecto (22.11-02, D-13/F-04):
	// bridge_state pierde project_id como PRIMARY KEY. Con la PK vieja dos
	// filas remotas del mismo proyecto del propietario (forma
	// bridge-mas-directo en distintos servidores) no podian tener estado
	// propio: el segundo INSERT/upssert pisaba o violaba la fila del primero.
	// La tabla se reconstruye con id surrogate (estilo v32) mas el scope de
	// fila remota: remote_project_id (NULL en filas de propietario) con
	// indice unico. Los lectores/escritores del lado cliente (SyncClient)
	// usan la variante ByRemote; el lado propietario (bridge.go, por
	// project_id local) sigue funcionando sobre las filas NULL.
	// Backfill conservador durante la copia: solo enlaza filas con registro
	// espejo real (local_project_id != 0) cuando existe EXACTAMENTE una fila
	// remota puente con el mismo project_id; el resto queda NULL y los
	// bucles crean su fila remota al primer tick (la huesped huerfana es
	// inocua: ningun lector del lado cliente la usa ya).
	// Deshacer exige migracion inversa (D-13 costly).
	func(db *Database) error {
		if err := execM(db,
			`DROP TABLE IF EXISTS bridge_state_new`,
			`CREATE TABLE bridge_state_new (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
				bridge_instance_id TEXT NOT NULL,
				last_owner_manifest TEXT DEFAULT '{}',
				last_bridge_manifest TEXT DEFAULT '{}',
				local_project_id INTEGER DEFAULT 0,
				remote_project_id INTEGER REFERENCES remote_projects(id) ON DELETE CASCADE,
				last_sync_at DATETIME
			)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_bridge_state_remote ON bridge_state_new(remote_project_id)`,
		); err != nil {
			return err
		}
		if _, err := db.conn.Exec(
			`INSERT INTO bridge_state_new (project_id, bridge_instance_id, last_owner_manifest, last_bridge_manifest, local_project_id, remote_project_id, last_sync_at)
			SELECT b.project_id, b.bridge_instance_id, b.last_owner_manifest, b.last_bridge_manifest,
				COALESCE(b.local_project_id, 0),
				CASE WHEN COALESCE(b.local_project_id, 0) != 0
				          AND (SELECT COUNT(*) FROM remote_projects r2
				               WHERE r2.project_id = b.project_id AND r2.is_bridge = 1) = 1
				     THEN (SELECT r.id FROM remote_projects r
				           WHERE r.project_id = b.project_id AND r.is_bridge = 1
				           ORDER BY r.id LIMIT 1)
				     ELSE NULL END,
				b.last_sync_at
			FROM bridge_state b`,
		); err != nil {
			return err
		}
		return execM(db,
			`DROP TABLE bridge_state`,
			`ALTER TABLE bridge_state_new RENAME TO bridge_state`,
		)
	},
	// v40 — owner-side D-14 lock (BL-01, 22.12 review): locked_until_synced
	// on projects. The v36 remote_projects flag is unwritable on the owner
	// (the owner keeps no remote_projects row for its own projects), so the
	// lock gate read/wrote a table that is always empty where it runs.
	// SetProjectLock/IsProjectLocked target this column; the legacy
	// remote_projects write stays as a best-effort no-op for single-DB
	// deployments. Deshacer exige migracion inversa.
	mig(
		`ALTER TABLE projects ADD COLUMN locked_until_synced INTEGER DEFAULT 0`,
	),
	// v41 — admin delegado de servidor (fase 23, D-23-34): flag sobre users.
	mig(
		`ALTER TABLE users ADD COLUMN server_admin INTEGER DEFAULT 0`,
	),
	// v42 — tailcat address y puerto en incoming_shares para fallback
	// de túnel al aceptar invitación. El owner envía su tc_addr/tc_port
	// en el payload de la invitación; el joiner debe guardarlos para
	// construir la URL de fallback correcta (del owner, no del joiner).
	mig(
		`ALTER TABLE incoming_shares ADD COLUMN tc_addr TEXT DEFAULT ''`,
		`ALTER TABLE incoming_shares ADD COLUMN tc_port INTEGER DEFAULT 0`,
	),
	// v43 — control plane async (fase 23.6): registro de miembros por proyecto
	// alojado + inbox persistente de cambios/comandos con retry/backoff/TTL/
	// dead-letter. La tabla project_members existente es para proyectos LOCALES
	// (user_id); la nueva es para proyectos REMOTOS alojados en el servidor
	// (contact_id + did). Migración one-shot: poblar remote_project_members
	// desde los remote_projects ya alojados, derivando el DID del owner.
	mig(
		`CREATE TABLE IF NOT EXISTS remote_project_members (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			contact_id INTEGER,
			did TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'collaborator',
			status TEXT NOT NULL DEFAULT 'approved',
			verified_at DATETIME,
			last_seen_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, did)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rpm_project ON remote_project_members(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rpm_did ON remote_project_members(did)`,
		`CREATE TABLE IF NOT EXISTS pending_inbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL DEFAULT 0,
			member_did TEXT NOT NULL,
			kind TEXT NOT NULL,
			payload TEXT NOT NULL DEFAULT '{}',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL,
			status TEXT NOT NULL DEFAULT 'queued',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			delivered_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_pi_status_retry ON pending_inbox(status, next_retry_at)`,
		`CREATE INDEX IF NOT EXISTS idx_pi_project ON pending_inbox(project_id)`,
		// backfill: un miembro por remote_project ya alojado. El DID del owner
		// no es derivable de remote_projects (sin FK a contacts), asi que se
		// inserta como placeholder vacio y se enlaza oportunamente en el
		// proximo intercambio de contacto (patron v37: "Empty DIDs stay empty
		// and bind opportunistically"). Idempotente por UNIQUE(project_id,did)
		// — pero did='' colisionaria entre proyectos distintos, asi que el
		// UNIQUE permite (project_id, '') una sola vez por proyecto.
		`INSERT OR IGNORE INTO remote_project_members (project_id, contact_id, did, role, status, verified_at, created_at)
		 SELECT rp.id, NULL, '', 'owner', 'approved', NULL, CURRENT_TIMESTAMP
		 FROM remote_projects rp
		 WHERE rp.revoked_at IS NULL`,
	),
	// v44 — parking: una cola única para cambios que esperan decisión o
	// entrega. Primer writer migrado: pending_inbox. Las nuevas escrituras van
	// a parking; pending_inbox se conserva como legado para rollback.
	mig(
		`CREATE TABLE IF NOT EXISTS parking (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL DEFAULT 0,
			source TEXT NOT NULL DEFAULT 'pending_inbox',
			direction TEXT NOT NULL DEFAULT 'to_authority',
			kind TEXT NOT NULL DEFAULT 'change_delta',
			state TEXT NOT NULL DEFAULT 'parked',
			raw_status TEXT NOT NULL DEFAULT 'queued',
			recipient TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL DEFAULT '{}',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL,
			delivered_at DATETIME,
			legacy_source TEXT NOT NULL DEFAULT '',
			legacy_id INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_parking_state_retry ON parking(state, next_retry_at)`,
		`CREATE INDEX IF NOT EXISTS idx_parking_project ON parking(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_parking_source ON parking(source, project_id)`,
		`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
		 SELECT project_id, 'pending_inbox', 'to_authority', kind,
		        CASE status WHEN 'queued' THEN 'parked' WHEN 'delivered' THEN 'delivered' WHEN 'dead' THEN 'rejected' WHEN 'expired' THEN 'expired' ELSE 'parked' END,
		        status, 'owner', member_did, payload, attempts, next_retry_at, expires_at, delivered_at, 'pending_inbox', id, created_at, COALESCE(delivered_at, created_at)
		 FROM pending_inbox`,
	),
	// v45 — parking: segundo writer, bridge_queues. La tabla antigua queda como
	// legado; las nuevas escrituras van a parking con source='bridge_queues'.
	mig(
		`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
		 SELECT project_id, 'bridge_queues',
		        CASE direction WHEN 'up' THEN 'to_authority' ELSE 'to_collaborator' END,
		        'change',
		        CASE status WHEN 'queued' THEN 'parked' WHEN 'forwarded' THEN 'delivered' WHEN 'acked' THEN 'applied' WHEN 'failed' THEN 'rejected' ELSE 'parked' END,
		        status, target_instance_id, source_instance_id, payload, attempts,
		        COALESCE(forwarded_at, created_at), datetime(COALESCE(forwarded_at, created_at), '+30 days'), forwarded_at,
		        'bridge_queues', id, created_at, COALESCE(forwarded_at, created_at)
		 FROM bridge_queues`,
	),
	// v46 — parking: tercer writer, pending_changes (la cola de revisión del
	// propietario). parking gana las columnas específicas de revisión; la tabla
	// pending_changes se conserva como legado para rollback.
	mig(
		`ALTER TABLE parking ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN action TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN source_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN target_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN details TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN reviewed_at DATETIME`,
		`ALTER TABLE parking ADD COLUMN reviewed_by INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN applied_at DATETIME`,
		`ALTER TABLE parking ADD COLUMN auto_revert_at DATETIME`,
		`ALTER TABLE parking ADD COLUMN snapshot_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN source_instance TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN instance_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''`,
		`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, user_id, action, source_path, target_path, details, reviewed_at, reviewed_by, applied_at, auto_revert_at, snapshot_path, source_instance, instance_name, content_hash)
		 SELECT project_id, 'pending_changes', 'to_authority', action,
		        CASE status WHEN 'pending' THEN 'parked' WHEN 'applied' THEN 'applied' WHEN 'accepted' THEN 'applied' WHEN 'rejected' THEN 'rejected' WHEN 'reverted' THEN 'expired' ELSE 'parked' END,
		        status, 'authority', source_instance, target_path, '{}', 0, created_at, datetime(created_at, '+30 days'), 'pending_changes', id, created_at, COALESCE(applied_at, reviewed_at, created_at),
		        user_id, action, source_path, target_path, details, reviewed_at, reviewed_by, applied_at, auto_revert_at, snapshot_path, source_instance, source_instance_name, content_hash
		 FROM pending_changes`,
	),
	// v47 — parking: cuarto writer, incoming_changes (la cola del colaborador).
	// parking gana remote_project_id y la huella del owner (size/mtime/hash).
	mig(
		`ALTER TABLE parking ADD COLUMN remote_project_id INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN size INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN mtime INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE parking ADD COLUMN hash TEXT NOT NULL DEFAULT ''`,
		`INSERT OR IGNORE INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
		 SELECT 0, remote_project_id, 'incoming_changes', 'to_collaborator', action, action,
		        CASE status WHEN 'pending' THEN 'delivered' WHEN 'downloading' THEN 'delivered' WHEN 'accepted' THEN 'applied' WHEN 'superseded' THEN 'applied' WHEN 'rejected' THEN 'rejected' ELSE 'delivered' END,
		        status, 'collaborator', 'owner', path, target_path, '{}', 0, received_at, datetime(received_at, '+30 days'), 'incoming_changes', id, received_at, COALESCE(received_at, CURRENT_TIMESTAMP),
		        COALESCE(size, 0), COALESCE(mtime, 0), COALESCE(hash, '')
		 FROM incoming_changes`,
	),
	// v48 — contacto unilateral: el DID del solicitante viaja con la share
	// para que el servidor pueda crear el contacto localmente sin llamarle
	// de vuelta (varias personas pueden añadirse al mismo servidor).
	mig(
		`ALTER TABLE incoming_shares ADD COLUMN from_did TEXT NOT NULL DEFAULT ''`,
	),
	// v49 — handshake de contacto completo: la fila deja de ser solo
	// "solicitud recibida". direction distingue la solicitud que envío (out) de
	// la que recibo (in); to_did fija a quién se la envié para que la respuesta
	// solo pueda cerrar esa fila; local_user_id recuerda en qué agenda caerá el
	// contacto al aceptar. Los dos índices son las dos consultas del flujo:
	// buscar por token (respuesta del peer) y listar pendientes por dirección.
	mig(
		`ALTER TABLE incoming_shares ADD COLUMN direction TEXT NOT NULL DEFAULT 'in'`,
		`ALTER TABLE incoming_shares ADD COLUMN to_did TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE incoming_shares ADD COLUMN local_user_id INTEGER NOT NULL DEFAULT 0`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_shares_token ON incoming_shares(token)`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_shares_direction_status ON incoming_shares(direction, status)`,
	),
	// v50 — tipo de contacto: 'user' (persona) o 'server' (nodo custodio). El
	// servidor no es un miembro: la UI no le ofrece "Invitar" y el servidor
	// lista a los usuarios que aceptó como conexiones que puede eliminar. Las
	// filas existentes son personas, así que el DEFAULT no inventa nada.
	mig(
		`ALTER TABLE contacts ADD COLUMN kind TEXT NOT NULL DEFAULT 'user'`,
	),
	// v51 — parking: limpieza retroactiva de filas resueltas pre-fix. Borra
	// filas resueltas (applied/rejected/expired) dejadas por decisiones
	// anteriores al delete-on-decision (planes 23.13-01/02) sin tocar filas en
	// tránsito ('parked'/'delivered'). Idempotente: segunda corrida borra 0.
	func(db *Database) error {
		n, err := db.DeleteResolvedParkingRows()
		if err != nil {
			return fmt.Errorf("v51 delete resolved parking rows: %w", err)
		}
		slog.Info("v51 parking cleanup", "resolved_rows_deleted", n)
		return nil
	},
	// v52 — Parking 2.0: normaliza timestamps de parking a UTC (strftime) para
	// que las comparaciones de tiempo sean consistentes entre formatos mezclados
	// (RFC3339 vs 'YYYY-MM-DD HH:MM:SS'). Idempotente. Agrega discriminador
	// origin_local a pending_inbox (default 1 = local).
	mig(
		`UPDATE parking SET expires_at = COALESCE(strftime('%Y-%m-%d %H:%M:%S', expires_at), expires_at)`,
		`UPDATE parking SET next_retry_at = COALESCE(strftime('%Y-%m-%d %H:%M:%S', next_retry_at), next_retry_at)`,
		`UPDATE parking SET delivered_at = COALESCE(strftime('%Y-%m-%d %H:%M:%S', delivered_at), delivered_at)`,
		`ALTER TABLE pending_inbox ADD COLUMN origin_local INTEGER NOT NULL DEFAULT 1`,
	),
	// v53 — Parking 2.0: agrega origin_local a parking (default 1 = fila
	// saliente local) para que los selectores de reintento (GetDue*) puedan
	// discriminar filas que esta instancia debe reintentar. Las filas recibidas
	// de un peer (origin_local=0) solo se muestran y expiran, nunca se
	// reintentan localmente.
	mig(
		`ALTER TABLE parking ADD COLUMN origin_local INTEGER NOT NULL DEFAULT 1`,
	),
	// v54 - Parking 2.0: backfill origin_local=0 for rows this instance
	// received (project_id references a locally-owned project). Outgoing
	// shipments keep origin_local=1.
	mig(
		`UPDATE parking SET origin_local = 0
		 WHERE source = 'pending_inbox' AND project_id > 0
		   AND project_id IN (SELECT id FROM projects)`,
	),
	// v55 — owner_push marker identity: unique per project+member, not global.
	// The old index on (legacy_source, legacy_id) conflicts when the same member
	// is in multiple projects. Replace with (legacy_source, project_id, legacy_id).
	mig(
		`DROP INDEX IF EXISTS idx_parking_legacy`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_parking_legacy ON parking(legacy_source, project_id, legacy_id) WHERE legacy_source <> ''`,
	),
	// v56 — Parking 2.0 collaborator pipeline: add forwarded_change_id to
	// parking for correlating bridge_queues with owner's pending_changes.
	// Index for efficient lookups by path during forward loop correlation.
	mig(
		`ALTER TABLE parking ADD COLUMN forwarded_change_id INTEGER`,
		`CREATE INDEX IF NOT EXISTS idx_parking_forwarded_change ON parking(forwarded_change_id)`,
	),
	// v57 — Unified parking queue: fixed project+DID addressing plus origin,
	// destination and physical actor; transactional backfill of in-transit
	// legacy rows and DROP of the four legacy tables in the same step.
	migrateV57,
	// v58 — 23.18: the authority-signed invitation token is the read-only
	// credential. Store it on the collaborator's existing remote_projects row
	// so read calls can present it as a bearer token; no new table or second
	// credential (INV-10/16). migrate() sets user_version = len(migrations).
	mig(`ALTER TABLE remote_projects ADD COLUMN invite_token TEXT NOT NULL DEFAULT ''`),
	// v59 — 23.19-03: persistent per-extension rules for a project (D-07/D-08).
	// Rules live in the Proyecto surface, never in a feature settings system
	// (INV-15/DELETE.md). One rule per extension per project; migrate() sets
	// user_version = len(migrations).
	mig(
		`CREATE TABLE IF NOT EXISTS project_extension_rules (
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			ext TEXT NOT NULL,
			rule TEXT NOT NULL CHECK (rule IN ('include','exclude','persistent')),
			PRIMARY KEY (project_id, ext)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_extension_rules_project ON project_extension_rules(project_id)`,
	),
	// v60 — 24.3-02 (C-07/D-24.3-01): internal anti-replay table for the
	// signed share-incoming payload. A (nonce, from_did) pair is single-use;
	// rows carry a TTL (expires_at, unix seconds) and are purged once expired.
	// No new credential: replay protection sits beside, not instead of, the
	// Ed25519 signature; migrate() sets user_version = len(migrations).
	mig(
		`CREATE TABLE IF NOT EXISTS share_nonce (
			nonce TEXT NOT NULL,
			from_did TEXT NOT NULL,
			seen_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			PRIMARY KEY (nonce, from_did)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_share_nonce_expires ON share_nonce(expires_at)`,
	),
	// v61 — 24.3-05 (C-05/D-24.3-04): staged_key único por cambio. La ruta de staging
	// depende de esta clave, no solo de usuario+ruta; filas antiguas sin clave se leen
	// por respaldo de lectura. Append-only: no edita pasos anteriores.
	mig(
		`ALTER TABLE parking ADD COLUMN staged_key TEXT NOT NULL DEFAULT ''`,
	),
	// v62 — 24.6: real-author attribution + honest single-use token trace.
	// `author_did` on parking carries the real collaborator DID, never the
	// transport credential. `invite_token_redemption` stores only a SHA-256
	// fingerprint of the token — never the secret — keyed by outcome
	// ('consumido' / 'rechazado_ya_usado'). Append-only; no old step is edited.
	mig(
		`CREATE TABLE IF NOT EXISTS invite_token_redemption (
			token_fp TEXT NOT NULL,
			project_id INTEGER NOT NULL,
			consumer_did TEXT NOT NULL,
			outcome TEXT NOT NULL CHECK (outcome IN ('consumido','rechazado_ya_usado')),
			consumed_at DATETIME NOT NULL,
			PRIMARY KEY (token_fp, outcome)
		)`,
		`ALTER TABLE parking ADD COLUMN author_did TEXT NOT NULL DEFAULT ''`,
	),
	// v63 — 24.7-12: motivo de rechazo persistente. Cuando la autoridad rechaza
	// un cambio, el motivo se guarda en la fila de parking para que el
	// colaborador pueda leerlo sin que se cree un cambio nuevo observable.
	mig(`ALTER TABLE parking ADD COLUMN rejection_reason TEXT NOT NULL DEFAULT ''`),
	// v64 — 24.15-14 (G-24.15-5A): the local project_id is not a global
	// identity. Add a stable global id to projects and to remote_projects,
	// backfill deterministically, and rekey the hosted settings/username that
	// used to collide between two owners whose local project is 1. Append-only:
	// no previous step is edited. migrate() sets user_version = len(migrations).
	migrateV64,
	// v65 — 24.15-14 (G-24.15-5A): the manifest cache also stores the stable
	// global identity, so two projects sharing a local id on one custodian do
	// not share a cached manifest. Backfill from the local project row, or
	// from the remote row's global id for collaborator-side caches keyed by
	// the owner's local id. Append-only: v64 above is not edited.
	mig(
		`ALTER TABLE project_manifest_cache ADD COLUMN global_project_id TEXT NOT NULL DEFAULT ''`,
		`UPDATE project_manifest_cache SET global_project_id = COALESCE(
			(SELECT global_id FROM projects WHERE projects.id = project_manifest_cache.project_id),
			(SELECT global_project_id FROM remote_projects WHERE remote_projects.project_id = project_manifest_cache.project_id AND remote_projects.global_project_id <> '' ORDER BY id LIMIT 1), '')
		 WHERE (global_project_id = '' OR global_project_id IS NULL)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_manifest_cache_global ON project_manifest_cache(global_project_id) WHERE global_project_id <> ''`,
	),
	// v66 — 24.19-07: content-addressable store for backups/snapshots.
	// Each file content is stored once, identified by its SHA-256 hash.
	// local_backups and trash_items gain content_hash to reference it.
	// Append-only: no previous step is edited.
	mig(
		`CREATE TABLE IF NOT EXISTS content_store (
			hash TEXT PRIMARY KEY,
			size INTEGER NOT NULL,
			path TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			ref_count INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE INDEX IF NOT EXISTS idx_content_store_path ON content_store(path)`,
		`ALTER TABLE local_backups ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE trash_items ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS idx_local_backups_content_hash ON local_backups(content_hash) WHERE content_hash <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_trash_items_content_hash ON trash_items(content_hash) WHERE content_hash <> ''`,
	),
	// v67 — 24.19-08: restricciones de sincronización por colaborador.
	// Política por proyecto+usuario (extensión denegada, tamaño máximo, carpeta
	// denegada). Se evalúa en el servidor antes de aceptar cambios (draft->parked).
	// No es "lista negra" de plataforma/hosting (DELETE.md la retira); es una
	// política de proyecto por colaborador. Append-only.
	mig(
		`CREATE TABLE IF NOT EXISTS project_collaborator_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			kind TEXT NOT NULL CHECK (kind IN ('deny_ext','max_size_bytes','deny_folder')),
			value TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(project_id, user_id, kind, value)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_collaborator_rules_project_user ON project_collaborator_rules(project_id, user_id)`,
	),
	// v68 — 24.21-04: retira la tabla project_extension_rules (reglas de
	// extensiÃ³n por proyecto). Las reglas de extensiÃ³n son ahora solo
	// globales (settings.extension_rules); no hay migraciÃ³n de datos
	// (Opción A de 24.21-PLAN.md, aceptado por INV-18).
	mig(
		`DROP INDEX IF EXISTS idx_project_extension_rules_project`,
		`DROP TABLE IF EXISTS project_extension_rules`,
	),
}

// GenerateGlobalProjectID returns a UUID v4 string. It is the stable identity
// of a project across nodes; the local integer id stays an internal detail.
func GenerateGlobalProjectID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand.Read failed: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// migrateV64 adds and backfills the global project identity in a single
// transactional step. Existing rows get one generated id (stable on replay);
// remote rows inherit the id of their local project; orphan rows stay empty.
// Hosted settings keys and hosted_* usernames are migrated to the global
// format with the old keys removed, so no two live keys survive.
func migrateV64(db *Database) error {
	if err := execM(db,
		`ALTER TABLE projects ADD COLUMN global_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE remote_projects ADD COLUMN global_project_id TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS idx_projects_global_id ON projects(global_id)`,
		`CREATE INDEX IF NOT EXISTS idx_remote_projects_global ON remote_projects(global_project_id)`,
	); err != nil {
		return err
	}

	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	// One stable id per project; replay leaves already-filled rows untouched.
	rows, err := tx.Query(`SELECT id FROM projects WHERE global_id = '' OR global_id IS NULL`)
	if err != nil {
		return err
	}
	var projectIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		projectIDs = append(projectIDs, id)
	}
	rows.Close()
	for _, id := range projectIDs {
		if _, err := tx.Exec(`UPDATE projects SET global_id = ? WHERE id = ? AND (global_id = '' OR global_id IS NULL)`, GenerateGlobalProjectID(), id); err != nil {
			return fmt.Errorf("v64 backfill projects: %w", err)
		}
	}

	// Remote rows inherit the local project's global id; orphans stay empty.
	if _, err := tx.Exec(`UPDATE remote_projects SET global_project_id =
		(SELECT global_id FROM projects WHERE projects.id = remote_projects.project_id)
		WHERE (global_project_id = '' OR global_project_id IS NULL)
		  AND EXISTS (SELECT 1 FROM projects WHERE projects.id = remote_projects.project_id)`); err != nil {
		return fmt.Errorf("v64 backfill remote_projects: %w", err)
	}

	// Rekey hosted settings that were keyed by the local id. The mapping uses
	// both projects (owner namespace) and remote rows (custodian namespace).
	mapping := map[int64]string{}
	if rows, err := tx.Query(`SELECT id, global_id FROM projects WHERE global_id <> ''`); err == nil {
		for rows.Next() {
			var id int64
			var gid string
			if err := rows.Scan(&id, &gid); err == nil {
				mapping[id] = gid
			}
		}
		rows.Close()
	}
	if rows, err := tx.Query(`SELECT project_id, global_project_id FROM remote_projects WHERE global_project_id <> ''`); err == nil {
		for rows.Next() {
			var id int64
			var gid string
			if err := rows.Scan(&id, &gid); err == nil {
				if _, exists := mapping[id]; !exists {
					mapping[id] = gid
				}
			}
		}
		rows.Close()
	}
	for _, prefix := range []string{"hosted_owner_did:", "hosted_sync_user:", "hosted_sync_pass:"} {
		keyRows, err := tx.Query(`SELECT key, value FROM settings WHERE key LIKE ?`, prefix+"%")
		if err != nil {
			continue
		}
		type rekey struct{ old, newer, value string }
		var rekeys []rekey
		for keyRows.Next() {
			var key, value string
			if err := keyRows.Scan(&key, &value); err != nil {
				continue
			}
			suffix := strings.TrimPrefix(key, prefix)
			id, perr := strconv.ParseInt(suffix, 10, 64)
			gid, mapped := mapping[id]
			if perr != nil || !mapped || gid == suffix {
				continue
			}
			rekeys = append(rekeys, rekey{old: key, newer: prefix + gid, value: value})
		}
		keyRows.Close()
		for _, rk := range rekeys {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`, rk.newer, rk.value); err != nil {
				return fmt.Errorf("v64 rekey settings: %w", err)
			}
			if _, err := tx.Exec(`DELETE FROM settings WHERE key = ?`, rk.old); err != nil {
				return fmt.Errorf("v64 delete old setting: %w", err)
			}
		}
	}

	// Rename hosted_<id> users to hosted_<global> when a mapping exists and
	// the target name is free, so the credential pair stays project-scoped.
	userRows, err := tx.Query(`SELECT id, username FROM users WHERE username LIKE 'hosted_%'`)
	if err == nil {
		type rename struct {
			id int64
			to string
		}
		var renames []rename
		for userRows.Next() {
			var id int64
			var username string
			if err := userRows.Scan(&id, &username); err != nil {
				continue
			}
			suffix := strings.TrimPrefix(username, "hosted_")
			gid, mapped := mapping[parseHostedSuffix(suffix)]
			if !mapped || gid == suffix {
				continue
			}
			var exists int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE username = ?`, "hosted_"+gid).Scan(&exists); err != nil || exists > 0 {
				continue
			}
			renames = append(renames, rename{id: id, to: "hosted_" + gid})
		}
		userRows.Close()
		for _, r := range renames {
			if _, err := tx.Exec(`UPDATE users SET username = ? WHERE id = ?`, r.to, r.id); err != nil {
				return fmt.Errorf("v64 rename hosted user: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// parseHostedSuffix accepts either the local integer id or a global id string;
// only integer suffixes are rekeyed by migrateV64.
func parseHostedSuffix(s string) int64 {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return -1
	}
	return id
}

// mig converts a list of SQL statements into a versioned migration step.
func mig(stmts ...string) func(*Database) error {
	return func(db *Database) error { return execM(db, stmts...) }
}

// execM runs migration statements. "duplicate column"/"already exists"
// errors are tolerated so databases created before versioning converge with
// fresh ones; any other error aborts startup (the old code silently
// swallowed every error).
func execM(db *Database, stmts ...string) error {
	for _, s := range stmts {
		if _, err := db.conn.Exec(s); err != nil {
			msg := strings.ToLower(err.Error())
			if strings.Contains(msg, "duplicate column") || strings.Contains(msg, "already exists") || strings.Contains(msg, "no such table") {
				continue
			}
			return fmt.Errorf("migration statement failed: %w", err)
		}
	}
	return nil
}

// migrateV57 is the unified-queue migration step. It adds the address columns,
// backfills ONLY in-transit legacy rows into parking, verifies the migrated
// count, and drops the four legacy tables inside ONE transaction (D-20/D-21,
// Open Q8). execM tolerates "duplicate column"; the row count and sqlite_master
// checks are what actually prove the step succeeded (Pitfall 6).
func migrateV57(db *Database) error {
	if err := execM(db,
		`ALTER TABLE parking ADD COLUMN dest_did TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN origin_did TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN actor TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE parking ADD COLUMN ack_at DATETIME`,
		`CREATE INDEX IF NOT EXISTS idx_parking_dest ON parking(project_id, dest_did)`,
	); err != nil {
		return err
	}

	inTransit := map[string]string{
		"pending_inbox":    "status IN ('queued','delivered')",
		"bridge_queues":    "status IN ('queued','forwarded')",
		"pending_changes":  "status IN ('pending')",
		"incoming_changes": "status IN ('pending','downloading')",
	}
	// Only tables that exist are migrated/dropped. A retry after a partially
	// applied step sees fewer tables and is still safe.
	var present []string
	for _, table := range []string{"pending_inbox", "bridge_queues", "pending_changes", "incoming_changes"} {
		var name string
		err := db.conn.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		present = append(present, table)
	}
	if len(present) == 0 {
		return nil
	}

	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	// Count the rows that must survive the migration, before touching anything.
	expected := 0
	for _, table := range present {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM ` + table + ` WHERE ` + inTransit[table]).Scan(&n); err != nil {
			return err
		}
		expected += n
	}

	// Fill address fields on rows already copied by v44-v47, then insert the
	// ones added after those migrations. INSERT OR IGNORE respects the unique
	// (legacy_source, project_id, legacy_id) index from v55.
	for _, stmt := range v57BackfillStatements(present) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("v57 backfill: %w", err)
		}
	}

	migrated := 0
	for _, table := range present {
		var n int
		query := `SELECT COUNT(*) FROM parking p WHERE p.legacy_source = ?
		          AND p.legacy_id IN (SELECT id FROM ` + table + ` WHERE ` + inTransit[table] + `)`
		if err := tx.QueryRow(query, table).Scan(&n); err != nil {
			return err
		}
		migrated += n
	}
	if migrated != expected {
		return fmt.Errorf("v57 backfill count mismatch: expected %d, migrated %d", expected, migrated)
	}

	for _, table := range present {
		if _, err := tx.Exec(`DROP TABLE ` + table); err != nil {
			return fmt.Errorf("v57 drop %s: %w", table, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// v57BackfillStatements returns the per-table UPDATE + INSERT statements that
// map legacy status values to the in-transit states parked/delivered and fill
// dest_did, origin_did and actor. Resolved legacy states are never selected.
func v57BackfillStatements(present []string) []string {
	all := map[string][]string{
		"pending_inbox": {
			`UPDATE parking SET
			   state = CASE pi.status WHEN 'queued' THEN 'parked' WHEN 'delivered' THEN 'delivered' ELSE state END,
			   raw_status = pi.status, recipient = 'owner', origin = pi.member_did,
			   dest_did = 'owner', origin_did = pi.member_did, actor = 'pending_inbox',
			   delivered_at = COALESCE(parking.delivered_at, pi.delivered_at), updated_at = CURRENT_TIMESTAMP
			 FROM pending_inbox pi
			 WHERE parking.legacy_source = 'pending_inbox' AND parking.legacy_id = pi.id
			   AND pi.status IN ('queued','delivered')`,
			`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
			 SELECT project_id, 'pending_inbox', 'to_authority', kind,
			   CASE status WHEN 'queued' THEN 'parked' ELSE 'delivered' END,
			   status, 'owner', member_did, 'owner', member_did, 'pending_inbox',
			   payload, attempts, next_retry_at, expires_at, delivered_at, 'pending_inbox', id, created_at, COALESCE(delivered_at, created_at)
			 FROM pending_inbox WHERE status IN ('queued','delivered')`,
		},
		"bridge_queues": {
			`UPDATE parking SET
			   state = CASE bq.status WHEN 'queued' THEN 'parked' WHEN 'forwarded' THEN 'delivered' ELSE state END,
			   raw_status = bq.status,
			   direction = CASE bq.direction WHEN 'up' THEN 'to_authority' ELSE 'to_collaborator' END,
			   recipient = bq.target_instance_id, origin = bq.source_instance_id,
			   dest_did = bq.target_instance_id, origin_did = bq.source_instance_id, actor = 'bridge_queues',
			   delivered_at = COALESCE(delivered_at, bq.forwarded_at), updated_at = CURRENT_TIMESTAMP
			 FROM bridge_queues bq
			 WHERE parking.legacy_source = 'bridge_queues' AND parking.legacy_id = bq.id
			   AND bq.status IN ('queued','forwarded')`,
			`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, payload, attempts, next_retry_at, expires_at, delivered_at, legacy_source, legacy_id, created_at, updated_at)
			 SELECT project_id, 'bridge_queues',
			   CASE direction WHEN 'up' THEN 'to_authority' ELSE 'to_collaborator' END, 'change',
			   CASE status WHEN 'queued' THEN 'parked' ELSE 'delivered' END,
			   status, target_instance_id, source_instance_id, target_instance_id, source_instance_id, 'bridge_queues',
			   payload, attempts, COALESCE(forwarded_at, created_at), datetime(COALESCE(forwarded_at, created_at), '+30 days'), forwarded_at,
			   'bridge_queues', id, created_at, COALESCE(forwarded_at, created_at)
			 FROM bridge_queues WHERE status IN ('queued','forwarded')`,
		},
		"pending_changes": {
			`UPDATE parking SET
			   state = 'parked', raw_status = pc.status, recipient = 'authority', origin = pc.source_instance,
			   dest_did = 'authority', origin_did = COALESCE(NULLIF(pc.source_instance, ''), 'owner'),
			   actor = 'pending_changes', updated_at = CURRENT_TIMESTAMP
			 FROM pending_changes pc
			 WHERE parking.legacy_source = 'pending_changes' AND parking.legacy_id = pc.id
			   AND pc.status IN ('pending')`,
			`INSERT OR IGNORE INTO parking (project_id, source, direction, kind, state, raw_status, recipient, origin, dest_did, origin_did, actor, path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, user_id, action, source_path, target_path, details, source_instance, content_hash)
			 SELECT project_id, 'pending_changes', 'to_authority', action, 'parked', status, 'authority', source_instance,
			   'authority', COALESCE(NULLIF(source_instance, ''), 'owner'), 'pending_changes',
			   target_path, '{}', 0, created_at, datetime(created_at, '+30 days'), 'pending_changes', id, created_at, COALESCE(applied_at, reviewed_at, created_at),
			   user_id, action, source_path, target_path, details, source_instance, content_hash
			 FROM pending_changes WHERE status IN ('pending')`,
		},
		"incoming_changes": {
			`UPDATE parking SET
			   state = 'delivered', raw_status = ic.status, recipient = 'collaborator', origin = 'owner',
			   dest_did = 'collaborator', origin_did = 'owner', actor = 'incoming_changes', updated_at = CURRENT_TIMESTAMP
			 FROM incoming_changes ic
			 WHERE parking.legacy_source = 'incoming_changes' AND parking.legacy_id = ic.id
			   AND ic.status IN ('pending','downloading')`,
			`INSERT OR IGNORE INTO parking (project_id, remote_project_id, source, direction, kind, action, state, raw_status, recipient, origin, dest_did, origin_did, actor, path, target_path, payload, attempts, next_retry_at, expires_at, legacy_source, legacy_id, created_at, updated_at, size, mtime, hash)
			 SELECT 0, remote_project_id, 'incoming_changes', 'to_collaborator', action, action, 'delivered', status, 'collaborator', 'owner',
			   'collaborator', 'owner', 'incoming_changes', path, target_path, '{}', 0, received_at, datetime(received_at, '+30 days'),
			   'incoming_changes', id, received_at, COALESCE(received_at, CURRENT_TIMESTAMP),
			   COALESCE(size, 0), COALESCE(mtime, 0), COALESCE(hash, '')
			 FROM incoming_changes WHERE status IN ('pending','downloading')`,
		},
	}
	var out []string
	for _, table := range present {
		out = append(out, all[table]...)
	}
	return out
}
