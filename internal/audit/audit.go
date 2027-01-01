// Package audit macht das Protokoll für Administratoren lesbar. Geschrieben wird es in den Fachmodulen.
package audit

import (
	"context"
	"encoding/json"
	"time"

	"racklore/internal/access"
	"racklore/internal/problem"
)

type Entry struct {
	ID       string
	At       time.Time
	UserName string // leer: System oder gelöschtes Konto
	Action   string
	Subject  string
	Title    string // heutiger Name des Gegenstands, falls es ihn noch gibt
	Detail   json.RawMessage
}

type Query struct {
	Group  string // Teil vor dem Punkt, etwa "login"
	UserID string
	Before string // ID des letzten bekannten Eintrags
	Limit  int
}

type Store interface {
	AuditEntries(ctx context.Context, q Query) ([]Entry, error)
	DeleteAuditBefore(ctx context.Context, before time.Time) error
}

type Service struct{ store Store }

func NewService(s Store) *Service { return &Service{s} }

func (s *Service) List(ctx context.Context, v access.Viewer, q Query) (list []Entry, more bool, err error) {
	if !v.IsAdmin() {
		return nil, false, problem.ErrForbidden
	}
	limit := q.Limit
	q.Limit++
	list, err = s.store.AuditEntries(ctx, q)
	if len(list) > limit {
		list, more = list[:limit], true
	}
	return list, more, err
}

func (s *Service) DeleteBefore(ctx context.Context, before time.Time) error {
	return s.store.DeleteAuditBefore(ctx, before)
}
