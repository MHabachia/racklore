package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/file"
	"racklore/internal/node"
	"racklore/internal/social"
)

type commentBody struct {
	ID        string     `json:"id"`
	Author    string     `json:"author" doc:"leer bei gelöschten Konten"`
	Body      string     `json:"body" doc:"Markdown"`
	HTML      string     `json:"html" doc:"serverseitig bereinigt"`
	CreatedAt time.Time  `json:"createdAt"`
	EditedAt  *time.Time `json:"editedAt,omitempty"`
	Own       bool       `json:"own"`
}

type commentsOutput struct {
	Body struct {
		Comments []commentBody `json:"comments" nullable:"false"`
	}
}

type commentOutput struct{ Body commentBody }

type commentInput struct {
	NodePath
	Body struct {
		Body string `json:"body" maxLength:"20000"`
	}
}

type marksBody struct {
	Favorite  bool `json:"favorite"`
	Watching  bool `json:"watching"`
	Inherited bool `json:"inherited" doc:"wird schon über einen Ordner darüber beobachtet"`
}

type marksOutput struct{ Body marksBody }

type marksInput struct {
	NodePath
	Body struct {
		Favorite bool `json:"favorite"`
		Watching bool `json:"watching"`
	}
}

type shelfOutput struct {
	Body struct {
		Favorites []NodeBody `json:"favorites" nullable:"false"`
		Watched   []NodeBody `json:"watched" nullable:"false"`
		Recent    []NodeBody `json:"recent" nullable:"false"`
	}
}

type notificationBody struct {
	ID        string    `json:"id"`
	NodeID    string    `json:"nodeId"`
	Kind      node.Kind `json:"kind" enum:"folder,entry"`
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Actor     string    `json:"actor"`
	Event     string    `json:"event"`
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
}

type notificationsOutput struct {
	Body struct {
		Unread        int                `json:"unread"`
		Notifications []notificationBody `json:"notifications" nullable:"false"`
	}
}

type unreadOutput struct {
	Body struct {
		Unread int `json:"unread"`
	}
}

type readInput struct {
	Body struct {
		ID string `json:"id" maxLength:"64" doc:"leer = alle"`
	}
}

type trashBody struct {
	ID         string    `json:"id"`
	Kind       node.Kind `json:"kind" enum:"folder,entry"`
	Title      string    `json:"title"`
	TypeID     string    `json:"typeId"`
	Icon       string    `json:"icon"`
	DeviceType string    `json:"deviceType"`
	Count      int       `json:"count" doc:"Zahl der Elemente einschließlich des Inhalts"`
	DeletedAt  time.Time `json:"deletedAt"`
	DeletedBy  string    `json:"deletedBy"`
	CanPurge   bool      `json:"canPurge"`
}

type trashOutput struct {
	Body struct {
		Nodes []trashBody    `json:"nodes" nullable:"false"`
		Files []file.Trashed `json:"files" nullable:"false"`
	}
}

func toComment(v access.Viewer, c social.Comment) (commentBody, error) {
	html, err := content.HTML(c.Body, content.Context{})
	return commentBody{ID: c.ID, Author: c.UserName, Body: c.Body, HTML: html, CreatedAt: c.CreatedAt,
		EditedAt: optional(c.EditedAt), Own: c.UserID == v.UserID()}, err
}

func toNodes(v access.Viewer, nodes []node.Node) []NodeBody {
	out := make([]NodeBody, len(nodes))
	for i, n := range nodes {
		out[i] = toNode(v, n)
	}
	return out
}

func (s *Server) registerSocial() {
	entries, me, trash := []string{"entries"}, []string{"me"}, []string{"trash"}

	secured(s, huma.Operation{OperationID: "list-comments", Method: http.MethodGet, Path: "/entries/{id}/comments", Tags: entries,
		Summary: "Kommentare lesen", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*commentsOutput, error) {
			list, err := s.social.Comments(ctx, v, in.ID)
			if err != nil {
				return nil, err
			}
			out := &commentsOutput{}
			out.Body.Comments = make([]commentBody, len(list))
			for i, c := range list {
				if out.Body.Comments[i], err = toComment(v, c); err != nil {
					return nil, err
				}
			}
			return out, nil
		})
	reply := func(v access.Viewer, c social.Comment, err error) (*commentOutput, error) {
		if err != nil {
			return nil, err
		}
		b, err := toComment(v, c)
		return &commentOutput{b}, err
	}
	secured(s, huma.Operation{OperationID: "create-comment", Method: http.MethodPost, Path: "/entries/{id}/comments", Tags: entries,
		Summary: "Kommentieren", DefaultStatus: http.StatusCreated, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *commentInput) (*commentOutput, error) {
			c, err := s.social.AddComment(ctx, v, in.ID, in.Body.Body)
			return reply(v, c, err)
		})
	secured(s, huma.Operation{OperationID: "update-comment", Method: http.MethodPut, Path: "/comments/{id}", Tags: entries,
		Summary: "Eigenen Kommentar ändern", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *commentInput) (*commentOutput, error) {
			c, err := s.social.EditComment(ctx, v, in.ID, in.Body.Body)
			return reply(v, c, err)
		})
	secured(s, huma.Operation{OperationID: "delete-comment", Method: http.MethodDelete, Path: "/comments/{id}", Tags: entries,
		Summary: "Kommentar löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.social.DeleteComment(ctx, v, in.ID)
		})

	secured(s, huma.Operation{OperationID: "get-marks", Method: http.MethodGet, Path: "/nodes/{id}/marks", Tags: me,
		Summary: "Favorit und Beobachtung", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*marksOutput, error) {
			m, err := s.social.Marks(ctx, v, in.ID)
			return &marksOutput{marksBody(m)}, err
		})
	secured(s, huma.Operation{OperationID: "set-marks", Method: http.MethodPut, Path: "/nodes/{id}/marks", Tags: me,
		Summary: "Favorit und Beobachtung setzen", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *marksInput) (*struct{}, error) {
			return nil, s.social.SetMarks(ctx, v, in.ID, in.Body.Favorite, in.Body.Watching)
		})
	secured(s, huma.Operation{OperationID: "visit-entry", Method: http.MethodPost, Path: "/entries/{id}/visit", Tags: me,
		Summary: "Als zuletzt angesehen merken", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.social.Visit(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "get-shelf", Method: http.MethodGet, Path: "/me/shelf", Tags: me,
		Summary: "Favoriten, Beobachtetes und zuletzt Angesehenes"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*shelfOutput, error) {
			shelf, err := s.social.Shelf(ctx, v)
			out := &shelfOutput{}
			out.Body.Favorites, out.Body.Watched, out.Body.Recent = toNodes(v, shelf.Favorites), toNodes(v, shelf.Watched), toNodes(v, shelf.Recent)
			return out, err
		})

	secured(s, huma.Operation{OperationID: "list-notifications", Method: http.MethodGet, Path: "/me/notifications", Tags: me, Summary: "Neueste Hinweise"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*notificationsOutput, error) {
			list, unread, err := s.social.Notifications(ctx, v)
			out := &notificationsOutput{}
			out.Body.Unread, out.Body.Notifications = unread, make([]notificationBody, len(list))
			for i, n := range list {
				out.Body.Notifications[i] = notificationBody{ID: n.ID, NodeID: n.Node.ID, Kind: n.Node.Kind, Slug: n.Node.Slug, Title: n.Node.Title,
					Actor: n.ActorName, Event: n.Event, CreatedAt: n.CreatedAt, Read: n.Read}
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "count-notifications", Method: http.MethodGet, Path: "/me/notifications/unread", Tags: me, Summary: "Zahl ungelesener Hinweise"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*unreadOutput, error) {
			n, err := s.social.Unread(ctx, v)
			out := &unreadOutput{}
			out.Body.Unread = n
			return out, err
		})
	secured(s, huma.Operation{OperationID: "read-notifications", Method: http.MethodPost, Path: "/me/notifications/read", Tags: me,
		Summary: "Als gelesen markieren", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, v access.Viewer, in *readInput) (*struct{}, error) {
			return nil, s.social.MarkRead(ctx, v, in.Body.ID)
		})

	secured(s, huma.Operation{OperationID: "list-trash", Method: http.MethodGet, Path: "/trash", Tags: trash, Summary: "Gelöschtes auflisten"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*trashOutput, error) {
			nodes, err := s.nodes.Trash(ctx, v)
			if err != nil {
				return nil, err
			}
			out := &trashOutput{}
			out.Body.Nodes = make([]trashBody, len(nodes))
			for i, n := range nodes {
				out.Body.Nodes[i] = trashBody{ID: n.ID, Kind: n.Kind, Title: n.Title, TypeID: n.TypeID, Icon: n.Icon, DeviceType: n.DeviceType, Count: n.Count,
					DeletedAt: n.DeletedAt, DeletedBy: n.DeletedBy, CanPurge: v.Can(n.ScopeID, access.Manage)}
			}
			out.Body.Files, err = s.files.Trash(ctx, v)
			return out, err
		})
	secured(s, huma.Operation{OperationID: "undelete-node", Method: http.MethodPost, Path: "/trash/nodes/{id}/restore", Tags: trash,
		Summary: "Samt Inhalt am alten Ort wiederherstellen; 409, wenn der Ordner darüber im Papierkorb liegt", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.nodes.Undelete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "purge-node", Method: http.MethodDelete, Path: "/trash/nodes/{id}", Tags: trash,
		Summary: "Samt Inhalt und Anhängen endgültig löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.nodes.Purge(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "undelete-file", Method: http.MethodPost, Path: "/trash/files/{id}/restore", Tags: trash,
		Summary: "Datei wiederherstellen", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.files.Undelete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "purge-file", Method: http.MethodDelete, Path: "/trash/files/{id}", Tags: trash,
		Summary: "Datei mit allen Fassungen endgültig löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.files.Purge(ctx, v, in.ID)
		})
}
