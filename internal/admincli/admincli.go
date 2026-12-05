// Package admincli implements the read-only `espejosync admin` subcommand:
// it inspects a database without starting the server or opening the UI.
package admincli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"espejosync/internal/db"
)

const usage = `Uso: espejosync.exe admin <ruta.db> <comando> [args]

Comandos (solo lectura):
  schema                  Versión de esquema aplicada y migraciones totales
  usuarios                Lista de usuarios
  proyectos               Lista de proyectos con propietario
  miembros <project_id>   Miembros de un proyecto
  pendientes <project_id> Cambios pendientes de revisión de un proyecto
  remotos                 Proyectos remotos registrados en esta instancia
  integridad              Check de integridad de la BD (report-only)
  settings                Tabla settings completa (¡incluye hashes!)
  actividad [n]           Últimas n entradas del registro (default 20)
`

// Run executes the admin subcommand. argv is os.Args[2:] (after "admin").
// It returns an exit code.
func Run(argv []string) int {
	if len(argv) < 2 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	dbPath, cmd := argv[0], argv[1]
	args := argv[2:]

	if _, err := os.Stat(dbPath); err != nil {
		fmt.Fprintf(os.Stderr, "admin: %s no existe (%v)\n", dbPath, err)
		return 1
	}
	d, err := db.New(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "admin: no se pudo abrir %s: %v\n", dbPath, err)
		return 1
	}
	defer d.Close()

	switch cmd {
	case "schema":
		fmt.Printf("versión de esquema: %d\n", d.SchemaVersion())
	case "usuarios":
		users, err := d.ListUsers()
		if err != nil {
			return fail("usuarios", err)
		}
		w := tabWriter()
		fmt.Fprintln(w, "ID\tUSUARIO\tROL\tCUOTA\tCREADO")
		for _, u := range users {
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n",
				u.ID, u.Username, u.Role, humanIBytes(u.QuotaBytes), u.CreatedAt.Format("2006-01-02"))
		}
		w.Flush()

	case "proyectos":
		projects, err := d.ListProjects(0)
		if err != nil {
			return fail("proyectos", err)
		}
		w := tabWriter()
		fmt.Fprintln(w, "ID\tNOMBRE\tOWNER\tRUTA")
		for _, p := range projects {
			dir := p.StoragePath
			fmt.Fprintf(w, "%d\t%s\t%d\t%s\n", p.ID, p.Name, p.OwnerID, dir)
		}
		w.Flush()

	case "miembros":
		id, ok := parseID(args)
		if !ok {
			return 2
		}
		// Admin CLI: no specific viewer, pass 0 to use usernames as fallback
		members, err := d.GetProjectMembers(id, 0)
		if err != nil {
			return fail("miembros", err)
		}
		w := tabWriter()
		fmt.Fprintln(w, "USER_ID\tCARPETA\tACCESO")
		for _, m := range members {
			fmt.Fprintf(w, "%d\t%s\t%s\n", m.UserID, m.FolderPath, m.Access)
		}
		w.Flush()

	case "pendientes":
		id, ok := parseID(args)
		if !ok {
			return 2
		}
		changes, err := d.GetPendingChanges(id)
		if err != nil {
			return fail("pendientes", err)
		}
		w := tabWriter()
		fmt.Fprintln(w, "ID\tACCIÓN\tRUTA\tESTADO\tINSTANCIA")
		for _, c := range changes {
			inst := c.InstanceName
			if inst == "" {
				inst = c.SourceInstance
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", c.ID, c.Action, c.TargetPath, c.Status, inst)
		}
		w.Flush()

	case "remotos":
		rps, err := d.ListRemoteProjects()
		if err != nil {
			return fail("remotos", err)
		}
		w := tabWriter()
		fmt.Fprintln(w, "ID\tSERVIDOR\tPROYECTO\tACCESO\tUSUARIO\tLOCAL\tREVOCADO")
		for _, rp := range rps {
			revoked := "-"
			if rp.RevokedAt != nil {
				revoked = rp.RevokedAt.Format("2006-01-02")
			}
			fmt.Fprintf(w, "%d\t%s\t%s (%d)\t%s\t%s\t%s\t%s\n",
				rp.ID, rp.ServerURL, rp.ProjectName, rp.ProjectID, rp.Access, rp.Username, rp.LocalPath, revoked)
		}
		w.Flush()

	case "settings":
		keys := []string{
			"operator_user_id", "network_mode", "transport_mode",
			"instance_name", "gate_configured",
		}
		w := tabWriter()
		fmt.Fprintln(w, "CLAVE\tVALOR")
		for _, k := range keys {
			v, err := d.GetSetting(k)
			if err != nil || v == "" {
				continue
			}
			fmt.Fprintf(w, "%s\t%s\n", k, v)
		}
		w.Flush()
		fmt.Println("(master_password_hash, gate_secret y join_secret se ocultan)")

	case "actividad":
		n := 20
		if len(args) > 0 {
			fmt.Sscanf(args[0], "%d", &n)
			if n <= 0 {
				n = 20
			}
		}
		acts, err := d.GetActivity(1, n, 0) // userID=1: operador ve todo lo propio
		if err != nil {
			return fail("actividad", err)
		}
		w := tabWriter()
		fmt.Fprintln(w, "FECHA\tUSUARIO\tACCIÓN\tRUTA")
		for _, a := range acts {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				a.CreatedAt.Format("2006-01-02 15:04"), a.Username, a.Action, a.Path)
		}
		w.Flush()

	case "integridad":
		rep := d.RunIntegrityCheck()
		w := tabWriter()
		fmt.Fprintln(w, "TABLA\tTIPO\tID\tDETALLE")
		for _, f := range rep.Findings {
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", f.Table, f.Kind, f.ID, f.Detail)
		}
		w.Flush()
		if len(rep.Findings) == 0 {
			fmt.Println("sin hallazgos")
		}

	case "-h", "--help", "help":
		fmt.Print(usage)

	default:
		fmt.Fprintf(os.Stderr, "admin: comando desconocido %q\n\n%s", cmd, usage)
		return 2
	}
	return 0
}

func tabWriter() *tabwriter.Writer {
	return tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
}

func parseID(args []string) (int64, bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "admin: falta <id>")
		return 0, false
	}
	var id int64
	if _, err := fmt.Sscanf(args[0], "%d", &id); err != nil || id <= 0 {
		fmt.Fprintf(os.Stderr, "admin: id inválido %q\n", args[0])
		return 0, false
	}
	return id, true
}

func fail(what string, err error) int {
	fmt.Fprintf(os.Stderr, "admin: %s: %v\n", what, err)
	return 1
}

func humanIBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
