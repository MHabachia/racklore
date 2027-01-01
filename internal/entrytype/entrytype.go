// Package entrytype verwaltet Eintragstypen, ihre Felder und die Prüfung von Feldwerten.
package entrytype

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
	"uuid"

	"racklore/internal/access"
	"racklore/internal/problem"
)

type Kind string

const (
	KindText       Kind = "text"
	KindNumber     Kind = "number"
	KindSelect     Kind = "select"
	KindDate       Kind = "date"
	KindURL        Kind = "url"
	KindSize       Kind = "size"
	KindIP         Kind = "ip"
	KindCIDR       Kind = "cidr"
	KindBool       Kind = "bool"
	KindRef        Kind = "ref"
	KindInterfaces Kind = "interfaces" // Werte liegen in eigenen Tabellen
	KindPorts      Kind = "ports"      // Werte liegen in eigenen Tabellen
)

var kinds = []Kind{KindText, KindNumber, KindSelect, KindDate, KindURL, KindSize, KindIP, KindCIDR,
	KindBool, KindRef, KindInterfaces, KindPorts}

// Structured meldet, ob die Werte außerhalb von field_values gespeichert werden.
func (k Kind) Structured() bool { return k == KindInterfaces || k == KindPorts }

type Category string

const (
	CategoryDoc    Category = "doc"
	CategoryInfra  Category = "infra"
	CategoryCustom Category = "custom"
)

type Field struct {
	ID       string   `json:"id"`
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Kind     Kind     `json:"kind" enum:"text,number,select,date,url,size,ip,cidr,bool,ref,interfaces,ports"`
	Options  []string `json:"options" nullable:"false"`
	Required bool     `json:"required"`
}

type Type struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category Category `json:"category" enum:"doc,infra,custom"`
	Icon     string   `json:"icon"`
	Builtin  bool     `json:"builtin"`
	Fields   []Field  `json:"fields" nullable:"false"`
}

// Has meldet, ob der Typ ein Feld dieser Art besitzt.
func (t Type) Has(k Kind) bool {
	return slices.ContainsFunc(t.Fields, func(f Field) bool { return f.Kind == k })
}

type Tx interface {
	Types() ([]Type, error)
	Type(id string) (Type, error)
	// SaveType legt den Typ an oder ersetzt ihn. Fehlende Felder werden samt Werten gelöscht.
	SaveType(t Type) error
	DeleteType(id string) error
	TypeInUse(id string) (bool, error)
	Audit(userID, action, subject string, detail map[string]any) error
}

type Store interface {
	ViewTypes(ctx context.Context, fn func(Tx) error) error
	UpdateTypes(ctx context.Context, fn func(Tx) error) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{store: s} }

func (s *Service) List(ctx context.Context) (out []Type, err error) {
	err = s.store.ViewTypes(ctx, func(tx Tx) error {
		out, err = tx.Types()
		return err
	})
	return out, err
}

// SyncBuiltins bringt die eingebauten Typen auf den Stand dieses Programms.
func (s *Service) SyncBuiltins(ctx context.Context) error {
	return s.store.UpdateTypes(ctx, func(tx Tx) error {
		for _, t := range Builtins() {
			if err := tx.SaveType(t); err != nil {
				return fmt.Errorf("typ %s: %w", t.ID, err)
			}
		}
		return nil
	})
}

func (s *Service) Create(ctx context.Context, v access.Viewer, t Type) (Type, error) {
	if !v.IsAdmin() {
		return Type{}, problem.ErrForbidden
	}
	t.ID = uuid.NewV7().String()
	t, err := normalize(t, nil)
	if err != nil {
		return Type{}, err
	}
	return t, s.store.UpdateTypes(ctx, func(tx Tx) error {
		if err := tx.SaveType(t); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "type.create", t.ID, map[string]any{"name": t.Name})
	})
}

func (s *Service) Update(ctx context.Context, v access.Viewer, t Type) (Type, error) {
	if !v.IsAdmin() {
		return Type{}, problem.ErrForbidden
	}
	err := s.store.UpdateTypes(ctx, func(tx Tx) error {
		old, err := tx.Type(t.ID)
		if err != nil {
			return err
		}
		if old.Builtin {
			return problem.ErrForbidden
		}
		if t, err = normalize(t, old.Fields); err != nil {
			return err
		}
		if err := tx.SaveType(t); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "type.update", t.ID, map[string]any{"name": t.Name})
	})
	return t, err
}

func (s *Service) Delete(ctx context.Context, v access.Viewer, id string) error {
	if !v.IsAdmin() {
		return problem.ErrForbidden
	}
	return s.store.UpdateTypes(ctx, func(tx Tx) error {
		t, err := tx.Type(id)
		if err != nil {
			return err
		}
		if t.Builtin {
			return problem.ErrForbidden
		}
		used, err := tx.TypeInUse(id)
		if err != nil {
			return err
		}
		if used {
			return problem.ErrInUse
		}
		if err := tx.DeleteType(id); err != nil {
			return err
		}
		return tx.Audit(v.UserID(), "type.delete", id, map[string]any{"name": t.Name})
	})
}

// ValidIcon prüft nur die Form. Welche Symbole es gibt, weiß die Oberfläche; bei unbekannten nimmt sie die Vorgabe.
func ValidIcon(name string) bool { return iconPattern.MatchString(name) }

var iconPattern = regexp.MustCompile(`^[a-z][a-z-]{0,31}$`)

func normalize(t Type, old []Field) (Type, error) {
	var bad problem.Validation
	t.Category, t.Builtin = CategoryCustom, false
	if t.Name = strings.TrimSpace(t.Name); t.Name == "" {
		bad.Add("name", "required")
	} else if utf8.RuneCountInString(t.Name) > 64 {
		bad.Add("name", "too_long")
	}
	if !ValidIcon(t.Icon) {
		bad.Add("icon", "invalid_option")
	}
	if len(t.Fields) > 64 {
		return t, problem.Invalid("fields", "too_many")
	}

	fields := make([]Field, 0, len(t.Fields))
	usedKeys, usedIDs, structured := map[string]bool{}, map[string]bool{}, map[Kind]bool{}
	for i, f := range t.Fields {
		path := fmt.Sprintf("fields[%d]", i)
		f.Label = strings.TrimSpace(f.Label)
		if f.Label == "" {
			bad.Add(path+".label", "required")
		} else if utf8.RuneCountInString(f.Label) > 64 {
			bad.Add(path+".label", "too_long")
		}
		if !slices.Contains(kinds, f.Kind) {
			bad.Add(path+".kind", "invalid_option")
		}
		if f.Kind.Structured() {
			if structured[f.Kind] {
				bad.Add(path+".kind", "duplicate")
			}
			structured[f.Kind] = true
			f.Required = false
		}

		// Bestehende Felder behalten ID und Schlüssel, sonst gingen ihre Werte verloren.
		k := slices.IndexFunc(old, func(o Field) bool { return o.ID == f.ID })
		if k >= 0 && !usedIDs[f.ID] {
			f.Key = old[k].Key
			if old[k].Kind != f.Kind {
				bad.Add(path+".kind", "immutable")
			}
		} else {
			f.ID = uuid.NewV7().String()
			f.Key = "f_" + strings.ReplaceAll(f.ID, "-", "")
		}
		usedIDs[f.ID] = true
		if usedKeys[f.Key] {
			bad.Add(path+".key", "duplicate")
		}
		usedKeys[f.Key] = true

		f.Options = cleanOptions(f)
		if f.Kind == KindSelect && len(f.Options) == 0 {
			bad.Add(path+".options", "required")
		}
		fields = append(fields, f)
	}
	t.Fields = fields
	return t, bad.Err()
}

func cleanOptions(f Field) []string {
	out := []string{}
	if f.Kind != KindSelect {
		return out
	}
	for _, o := range f.Options {
		if o = strings.TrimSpace(o); o != "" && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}
