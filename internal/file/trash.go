package file

import (
	"context"
	"slices"
	"time"

	"racklore/internal/access"
	"racklore/internal/problem"
)

type Trashed struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size" doc:"aktuelle Fassung"`
	DeletedAt time.Time `json:"deletedAt"`
	CanPurge  bool      `json:"canPurge"`
	Home      string    `json:"-"` // Bereich; leer, wenn der Eintrag im Papierkorb liegt
}

type TrashTx interface {
	TrashedFiles() ([]Trashed, error)
	UndeleteFile(id string) error
	PurgeFile(id string) error
	// OrphanBlobs nennt Inhalte ohne Fassung, ForgetBlob streicht einen davon aus der Datenbank.
	OrphanBlobs() ([]string, error)
	ForgetBlob(sum string) error
	IsUsedIn(fileID, nodeID string) (bool, error)
}

func (s *Service) Trash(ctx context.Context, v access.Viewer) (out []Trashed, err error) {
	err = s.store.ViewFiles(ctx, func(tx Tx) error {
		all, err := tx.TrashedFiles()
		out = slices.DeleteFunc(all, func(t Trashed) bool { return !v.Can(t.Home, access.Edit) })
		for i := range out {
			out[i].CanPurge = v.Can(out[i].Home, access.Manage)
		}
		return err
	})
	return out, err
}

func trashedFile(tx Tx, v access.Viewer, id string, min access.Level) (Trashed, error) {
	all, err := tx.TrashedFiles()
	if err != nil {
		return Trashed{}, err
	}
	i := slices.IndexFunc(all, func(t Trashed) bool { return t.ID == id })
	if i < 0 || !v.Can(all[i].Home, access.Edit) {
		return Trashed{}, problem.ErrNotFound
	}
	if !v.Can(all[i].Home, min) {
		return Trashed{}, problem.ErrForbidden
	}
	return all[i], nil
}

func (s *Service) Undelete(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateFiles(ctx, func(tx Tx) error {
		t, err := trashedFile(tx, v, id, access.Edit)
		if err != nil {
			return err
		}
		if err := tx.UndeleteFile(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "file.undelete", id, map[string]any{"name": t.Name})
	})
}

func (s *Service) Purge(ctx context.Context, v access.Viewer, id string) error {
	return s.store.UpdateFiles(ctx, func(tx Tx) error {
		t, err := trashedFile(tx, v, id, access.Manage)
		if err != nil {
			return err
		}
		if err := tx.PurgeFile(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "file.purge", id, map[string]any{"name": t.Name})
	})
}

func (s *Service) PurgeBefore(ctx context.Context, before time.Time) (count int, err error) {
	err = s.store.UpdateFiles(ctx, func(tx Tx) error {
		all, err := tx.TrashedFiles()
		if err != nil {
			return err
		}
		for _, t := range all {
			if !t.DeletedAt.Before(before) {
				continue
			}
			if err := tx.PurgeFile(t.ID); err != nil {
				return err
			}
			if err := tx.Audit("", "file.purge", t.ID, map[string]any{"name": t.Name}); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	return count, err
}

// Sweep löscht Inhalte, auf die keine Fassung mehr verweist. Uploads warten so lange: Sie legen den Inhalt
// ab, bevor die Datenbank davon weiß.
func (s *Service) Sweep(ctx context.Context) (count int, err error) {
	s.gate.Lock()
	defer s.gate.Unlock()
	var orphans []string
	if err := s.store.ViewFiles(ctx, func(tx Tx) (err error) { orphans, err = tx.OrphanBlobs(); return err }); err != nil {
		return 0, err
	}
	for _, sum := range orphans {
		// Erst der Inhalt, dann der Vermerk: Bricht es dazwischen ab, holt der nächste Lauf den Rest nach.
		if err := s.blobs.Delete(ctx, sum); err != nil {
			return count, err
		}
		if err := s.store.UpdateFiles(ctx, func(tx Tx) error { return tx.ForgetBlob(sum) }); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// OpenShared liefert eine im Eintrag eingebundene Datei ohne Benutzer. Der Aufrufer hat die Freigabe geprüft.
func (s *Service) OpenShared(ctx context.Context, nodeID, id string) (Content, error) {
	return s.open(ctx, id, 0, func(tx Tx) (File, error) {
		used, err := tx.IsUsedIn(id, nodeID)
		if err != nil {
			return File{}, err
		}
		if !used {
			return File{}, problem.ErrNotFound
		}
		return tx.File(id)
	})
}
