package server

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"espejosync/internal/db"
)

// On-disk cleanup for a removed remote project (22.6-B2).
//
// The rule this file encodes: the internal workspace of a remote project is
// plumbing and may always be deleted; the user's actual project files may not,
// because they are hours of work and no confirmation dialog makes an
// irreversible delete of someone's renders acceptable. So "quitar proyecto
// remoto" has two scopes:
//
//	workspace (default) — delete .espejosync/ and .pending/, keep the files
//	everything           — also set the whole folder aside, recoverably
//
// Quarantine rather than delete: the folder is MOVED next to itself as
// <name>.espejosync-eliminado-<timestamp> and the user is told where it went.
// A wrong click costs a rename, not a project.

// remoteWorkspaceDirs are the per-project internals a remote project owns
// inside its local path. .espejosync holds the inbox staging area, the
// download staging area, conflict/backup copies, review snapshots, the trash
// and user snapshots; .pending holds bridge push staging. internalProjectDirs
// in snapshots.go declares the same set — the two must agree, so a dir added
// there is not silently left behind here.
var remoteWorkspaceDirs = []string{".espejosync", ".pending"}

// PurgeScope selects how much of a removed remote project to delete.
type PurgeScope string

const (
	// PurgeScopeWorkspace removes the internal staging state and all database
	// rows, keeping the user's project files in place.
	PurgeScopeWorkspace PurgeScope = "workspace"
	// PurgeScopeEverything also quarantines the whole local folder.
	PurgeScopeEverything PurgeScope = "everything"
)

// RemoteProjectPurge is the result of removing a remote project end to end.
type RemoteProjectPurge struct {
	Rows             db.RemoteProjectPurgeReport `json:"rows"`
	WorkspaceRemoved []string                    `json:"workspace_removed,omitempty"`
	QuarantinedTo    string                      `json:"quarantined_to,omitempty"`
	Scope            PurgeScope                  `json:"scope"`
}

// purgeRemoteProject removes every trace of rp from this machine.
//
// Order matters: the caller must pass the fully-loaded rp (LocalPath included),
// because the row is gone by the time the disk work runs.
func (s *Server) purgeRemoteProject(rp *db.RemoteProject, scope PurgeScope) (*RemoteProjectPurge, error) {
	if rp == nil {
		return nil, fmt.Errorf("remote project not found")
	}

	localPath := strings.TrimSpace(rp.LocalPath)
	if localPath != "" {
		if err := s.assertSafeRemoteFolder(localPath); err != nil {
			// Refusing to touch the disk must not strand the row: the user
			// asked for this project to be gone.
			slog.Warn("remote-purge: refusing to touch local path, purging rows only",
				"rp_id", rp.ID, "local_path", localPath, "reason", err.Error())
			localPath = ""
		}
	}

	var removed []string
	quarantined := ""

	if localPath != "" && scope == PurgeScopeEverything {
		dest, err := quarantineRemoteFolder(localPath)
		if err != nil {
			return nil, err
		}
		quarantined = dest
	} else if localPath != "" {
		removed = removeRemoteWorkspace(localPath)
	}

	rows, err := s.database.PurgeRemoteProject(rp)
	if err != nil {
		return nil, err
	}

	return &RemoteProjectPurge{
		Rows:             rows,
		WorkspaceRemoved: removed,
		QuarantinedTo:    quarantined,
		Scope:            scope,
	}, nil
}

// assertSafeRemoteFolder rejects paths we must never delete from: a filesystem
// root, the app's own storage root, or a folder that is not a real directory.
// A remote project whose local_path was never set must not take the storage
// root down with it.
func (s *Server) assertSafeRemoteFolder(localPath string) error {
	abs, err := filepath.Abs(localPath)
	if err != nil {
		return fmt.Errorf("resolve %q: %w", localPath, err)
	}
	abs = filepath.Clean(abs)

	if vol := filepath.VolumeName(abs); vol != "" && filepath.Dir(abs) == vol {
		return fmt.Errorf("%q is a filesystem root", abs)
	}
	if filepath.Dir(abs) == abs {
		return fmt.Errorf("%q has no parent directory", abs)
	}

	// Deleting the storage root would take every project on this instance with
	// it. Storage root is the parent of a hosted project dir, so compare
	// directly rather than trying to infer containment.
	if root := strings.TrimSpace(s.config.Storage.RootPath); root != "" {
		rootAbs, err := filepath.Abs(root)
		if err == nil && strings.EqualFold(filepath.Clean(rootAbs), abs) {
			return fmt.Errorf("%q is the storage root", abs)
		}
	}

	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // nothing to clean, but the row should still go
		}
		return fmt.Errorf("stat %q: %w", abs, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%q is not a directory", abs)
	}
	return nil
}

// removeRemoteWorkspace deletes the internal dirs of a remote project and
// returns the ones it actually removed.
func removeRemoteWorkspace(localPath string) []string {
	var removed []string
	for _, name := range remoteWorkspaceDirs {
		target := filepath.Join(localPath, name)
		info, err := os.Stat(target)
		if err != nil || !info.IsDir() {
			continue
		}
		if err := os.RemoveAll(target); err != nil {
			// Windows: a virus scanner or an open handle can hold a file for a
			// moment. Not fatal — the rows are gone, and the next pull into a
			// re-created remote project starts from a clean dir anyway.
			slog.Warn("remote-purge: could not remove workspace dir",
				"path", target, "error", err)
			continue
		}
		removed = append(removed, name)
	}
	return removed
}

// quarantineRemoteFolder moves localPath aside instead of deleting it, and
// returns the new location. The rename stays on the same volume by
// construction (the destination is a sibling), so it is atomic and instant
// even for a folder holding a hundred gigabytes.
func quarantineRemoteFolder(localPath string) (string, error) {
	abs, err := filepath.Abs(localPath)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", localPath, err)
	}
	abs = filepath.Clean(abs)

	parent := filepath.Dir(abs)
	base := filepath.Base(abs)
	stamp := time.Now().Format("20060102-150405")
	dest := filepath.Join(parent, fmt.Sprintf("%s.espejosync-eliminado-%s", base, stamp))

	// Two purges in the same second must not collide into one folder.
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			break
		}
		dest = filepath.Join(parent, fmt.Sprintf("%s.espejosync-eliminado-%s-%d", base, stamp, i))
		if i > 50 {
			return "", fmt.Errorf("could not find a free quarantine name next to %q", abs)
		}
	}

	if err := os.Rename(abs, dest); err != nil {
		return "", fmt.Errorf("could not move %q aside: %w", abs, err)
	}
	return dest, nil
}
