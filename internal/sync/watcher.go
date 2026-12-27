package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Operaciones que el watcher puede detectar en el espacio de trabajo. Son
// etiquetas de deteccion, no estados del ciclo normativo del cambio: un
// "create"/"modify"/"delete" local sigue siendo un draft hasta que el usuario
// pulsa Enviar (INV-04). No se anade ningun estado nuevo al modelo.
const (
	WorkspaceOpCreate = "create"
	WorkspaceOpModify = "modify"
	WorkspaceOpDelete = "delete"
)

// fileFingerprint evita hashlear el arbol en cada barrido. El dominio incluye
// ficheros de decenas de GB: tamano + mtime es la senal suficiente para
// detectar que un fichero cambio; el hash real se calcula solo en el push.
type fileFingerprint struct {
	size  int64
	mtime int64
}

// WorkspaceChange describe un cambio local detectado entre dos barridos.
type WorkspaceChange struct {
	Path string
	Op   string
}

// WorkspaceWatcher compara el espacio de trabajo contra su instantanea anterior.
// No tiene temporizador propio: AutoSyncLoop llama a Scan en cada ciclo, de modo
// que existe un unico bucle de deteccion + pull (R5).
type WorkspaceWatcher struct {
	root     string
	exclude  func(relPath string) bool
	callback func(relPath string, op string)
	baseline map[string]fileFingerprint
}

// NewWorkspaceWatcher toma la instantanea inicial de root. Los ficheros que ya
// existen no generan eventos: solo se notifican cambios posteriores. Las
// carpetas internas (.git, .pending, .espejosync) se excluyen siempre; exclude
// puede anadir las reglas configuradas del proyecto.
func NewWorkspaceWatcher(root string, exclude func(relPath string) bool) (*WorkspaceWatcher, error) {
	if root == "" {
		return nil, fmt.Errorf("watcher: empty workspace root")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("watcher: stat root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("watcher: root is not a directory")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("watcher: resolve root: %w", err)
	}
	w := &WorkspaceWatcher{
		root:     abs,
		exclude:  exclude,
		baseline: make(map[string]fileFingerprint),
	}
	current, err := w.walk()
	if err != nil {
		return nil, err
	}
	w.baseline = current
	return w, nil
}

// WatchWorkspace crea un watcher con una instantanea inicial. La deteccion
// ocurre en Scan; callback se guarda como valor por defecto para los Scan que
// reciban nil. Devuelve el watcher para que el llamador pueda integrarlo en su
// propio bucle en lugar de abrir un segundo temporizador.
func WatchWorkspace(root string, callback func(relPath string, op string)) (*WorkspaceWatcher, error) {
	w, err := NewWorkspaceWatcher(root, nil)
	if err != nil {
		return nil, err
	}
	w.callback = callback
	return w, nil
}

// Root devuelve la raiz absoluta observada. Permite detectar cambios de
// LocalPath en una misma instancia de SyncClient.
func (w *WorkspaceWatcher) Root() string {
	if w == nil {
		return ""
	}
	return w.root
}

// walk recorre el arbol sin seguir enlaces simbolicos y sin hashlear contenido.
func (w *WorkspaceWatcher) walk() (map[string]fileFingerprint, error) {
	current := make(map[string]fileFingerprint)
	err := filepath.Walk(w.root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == w.root {
			return nil
		}
		if info.IsDir() {
			if ShouldIgnoreDirName(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		// Nunca salir del espacio de trabajo a traves de un symlink (pathguard).
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := CleanRel(w.root, path)
		if err != nil || rel == "" {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if ShouldIgnoreFileName(info.Name()) || ShouldIgnoreRelPath(rel) {
			return nil
		}
		if w.exclude != nil && w.exclude(rel) {
			return nil
		}
		current[rel] = fileFingerprint{size: info.Size(), mtime: info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("watcher: walk %s: %w", w.root, err)
	}
	return current, nil
}

// Scan compara el arbol actual con la ultima instantanea, invoca callback para
// cada create/modify/delete y devuelve la lista ordenada. Si el barrido falla,
// conserva la instantanea anterior: un error transitorio no debe inventar
// borrados masivos.
func (w *WorkspaceWatcher) Scan(callback func(relPath string, op string)) []WorkspaceChange {
	if w == nil {
		return nil
	}
	current, err := w.walk()
	if err != nil {
		return nil
	}
	changes := make([]WorkspaceChange, 0)
	for rel, fp := range current {
		prev, ok := w.baseline[rel]
		switch {
		case !ok:
			changes = append(changes, WorkspaceChange{Path: rel, Op: WorkspaceOpCreate})
		case prev != fp:
			changes = append(changes, WorkspaceChange{Path: rel, Op: WorkspaceOpModify})
		}
	}
	for rel := range w.baseline {
		if _, ok := current[rel]; !ok {
			changes = append(changes, WorkspaceChange{Path: rel, Op: WorkspaceOpDelete})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Path == changes[j].Path {
			return changes[i].Op < changes[j].Op
		}
		return changes[i].Path < changes[j].Path
	})
	w.baseline = current

	cb := callback
	if cb == nil {
		cb = w.callback
	}
	if cb != nil {
		for _, ch := range changes {
			cb(ch.Path, ch.Op)
		}
	}
	return changes
}
