package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/leak"
	"racklore/internal/network"
	"racklore/internal/node"
)

type NodeBody struct {
	ID         string    `json:"id"`
	Kind       node.Kind `json:"kind" enum:"folder,entry"`
	ParentID   string    `json:"parentId" doc:"leer = oberste Ebene"`
	Title      string    `json:"title"`
	Slug       string    `json:"slug"`
	TypeID     string    `json:"typeId" doc:"leer bei Ordnern"`
	Status     string    `json:"status" enum:",planned,active,maintenance,offline,retired"`
	Icon       string    `json:"icon" doc:"eigenes Symbol; leer = nach Geräteart oder Typ"`
	DeviceType string    `json:"deviceType" doc:"Wert des Feldes device_type"`
	CanEdit    bool      `json:"canEdit"`
	CanManage  bool      `json:"canManage" doc:"darf Rechte vergeben und Freigabelinks anlegen"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type treeOutput struct {
	Body struct {
		CanEditRoot bool       `json:"canEditRoot"`
		Nodes       []NodeBody `json:"nodes" nullable:"false" doc:"je Ordner in Anzeigereihenfolge"`
	}
}

type nodeOutput struct{ Body NodeBody }

type EntryContent struct {
	Title      string              `json:"title" maxLength:"400"`
	Status     string              `json:"status" enum:",planned,active,maintenance,offline,retired"`
	Icon       *string             `json:"icon,omitempty" maxLength:"32" doc:"eigenes Symbol; leer = Vorgabe, ohne Angabe bleibt es unverändert"`
	Body       string              `json:"body" doc:"Markdown"`
	Fields     map[string]string   `json:"fields" doc:"Feldschlüssel → Wert"`
	Interfaces []network.Interface `json:"interfaces" nullable:"false"`
	Ports      []network.Port      `json:"ports" nullable:"false"`
	Tags       []string            `json:"tags,omitempty" nullable:"false" maxItems:"100"`
}

func (c EntryContent) toContent() node.Content {
	return node.Content{Title: c.Title, Status: c.Status, Icon: c.Icon, Body: c.Body, Fields: c.Fields, Interfaces: c.Interfaces, Ports: c.Ports, Tags: c.Tags}
}

type entryBody struct {
	NodeBody
	Body       string              `json:"body" doc:"Markdown"`
	HTML       string              `json:"html" doc:"serverseitig bereinigt"`
	Revision   int64               `json:"revision"`
	Fields     map[string]string   `json:"fields"`
	Interfaces []network.Interface `json:"interfaces" nullable:"false"`
	Ports      []network.Port      `json:"ports" nullable:"false"`
	Tags       []string            `json:"tags" nullable:"false"`
	Links      []linkBody          `json:"links" nullable:"false" doc:"aktuelle Titel der Wiki-Links"`
	CreatedAt  time.Time           `json:"createdAt"`
	UpdatedBy  string              `json:"updatedBy"`
	Review     reviewBody          `json:"review"`
	Secrets    []leak.Finding      `json:"secrets" nullable:"false" doc:"vermutete Zugangsdaten im Text; leer ohne Schreibrecht"`
}

type linkBody struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type entryOutput struct{ Body entryBody }

type NodePath struct {
	ID string `path:"id" format:"uuid"`
}

type createFolderInput struct {
	Body struct {
		ParentID string `json:"parentId"`
		Title    string `json:"title" maxLength:"400"`
	}
}

type createEntryInput struct {
	Body struct {
		ParentID string `json:"parentId"`
		TypeID   string `json:"typeId" maxLength:"64"`
		EntryContent
	}
}

type updateEntryInput struct {
	NodePath
	Body struct {
		Revision int64 `json:"revision" minimum:"1" doc:"zuletzt geladene Revision"`
		EntryContent
	}
}

type renameInput struct {
	NodePath
	Body struct {
		Title string `json:"title" maxLength:"400"`
	}
}

type moveInput struct {
	NodePath
	Body struct {
		ParentID string `json:"parentId" doc:"leer = oberste Ebene"`
		BeforeID string `json:"beforeId" doc:"vor diesem Geschwister einordnen; leer = ans Ende"`
	}
}

func toNode(v access.Viewer, n node.Node) NodeBody {
	return NodeBody{ID: n.ID, Kind: n.Kind, ParentID: n.ParentID, Title: n.Title, Slug: n.Slug, TypeID: n.TypeID,
		Status: n.Status, Icon: n.Icon, DeviceType: n.DeviceType, CanEdit: v.Can(n.ScopeID, access.Edit), CanManage: v.Can(n.ScopeID, access.Manage), UpdatedAt: n.UpdatedAt}
}

func (s *Server) toEntry(ctx context.Context, v access.Viewer, e node.Entry) (*entryOutput, error) {
	links := make([]linkBody, len(e.Links))
	for i, n := range e.Links {
		links[i] = linkBody{ID: n.ID, Title: n.Title}
	}
	html, err := content.HTML(e.Body, content.Context{Links: linkTargets(e.Links), Snippets: e.Snippets})
	if err != nil {
		return nil, err
	}
	secrets, err := s.secretHints(ctx, v, e.Node, e.Body)
	if err != nil {
		return nil, err
	}
	return &entryOutput{entryBody{NodeBody: toNode(v, e.Node), Body: e.Body, HTML: html, Revision: e.Revision,
		Fields: e.Fields, Interfaces: e.Interfaces, Ports: e.Ports, Tags: e.Tags, Links: links, CreatedAt: e.CreatedAt, UpdatedBy: e.UpdatedBy,
		Review: toReview(e.Review), Secrets: secrets}}, nil
}

// maxEntryBytes liegt über dem fachlichen Limit, damit zu lange Texte eine verständliche Meldung erhalten.
const maxEntryBytes = 8 << 20

func (s *Server) registerNodes() {
	tree, entries := []string{"tree"}, []string{"entries"}

	secured(s, huma.Operation{OperationID: "get-tree", Method: http.MethodGet, Path: "/tree", Tags: tree,
		Summary: "Alle sichtbaren Ordner und Einträge"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*treeOutput, error) {
			nodes, err := s.nodes.Tree(ctx, v)
			if err != nil {
				return nil, err
			}
			out := &treeOutput{}
			out.Body.CanEditRoot = v.Can(access.RootScope, access.Edit)
			out.Body.Nodes = make([]NodeBody, len(nodes))
			for i, n := range nodes {
				out.Body.Nodes[i] = toNode(v, n)
			}
			return out, nil
		})
	secured(s, huma.Operation{OperationID: "create-folder", Method: http.MethodPost, Path: "/folders", Tags: tree,
		Summary: "Ordner anlegen", DefaultStatus: http.StatusCreated, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *createFolderInput) (*nodeOutput, error) {
			n, err := s.nodes.CreateFolder(ctx, v, in.Body.ParentID, in.Body.Title)
			return &nodeOutput{toNode(v, n)}, err
		})
	secured(s, huma.Operation{OperationID: "rename-node", Method: http.MethodPatch, Path: "/nodes/{id}", Tags: tree,
		Summary: "Ordner oder Eintrag umbenennen", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *renameInput) (*nodeOutput, error) {
			n, err := s.nodes.Rename(ctx, v, in.ID, in.Body.Title)
			return &nodeOutput{toNode(v, n)}, err
		})
	secured(s, huma.Operation{OperationID: "move-node", Method: http.MethodPost, Path: "/nodes/{id}/move", Tags: tree,
		Summary: "Verschieben oder umsortieren", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *moveInput) (*struct{}, error) {
			return nil, s.nodes.Move(ctx, v, in.ID, in.Body.ParentID, in.Body.BeforeID)
		})
	secured(s, huma.Operation{OperationID: "delete-node", Method: http.MethodDelete, Path: "/nodes/{id}", Tags: tree,
		Summary: "Samt Inhalt in den Papierkorb legen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.nodes.Delete(ctx, v, in.ID)
		})

	secured(s, huma.Operation{OperationID: "create-entry", Method: http.MethodPost, Path: "/entries", Tags: entries,
		Summary: "Eintrag anlegen", DefaultStatus: http.StatusCreated, MaxBodyBytes: maxEntryBytes, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *createEntryInput) (*entryOutput, error) {
			e, err := s.nodes.CreateEntry(ctx, v, in.Body.ParentID, in.Body.TypeID, in.Body.toContent())
			if err != nil {
				return nil, err
			}
			return s.toEntry(ctx, v, e)
		})
	secured(s, huma.Operation{OperationID: "get-entry", Method: http.MethodGet, Path: "/entries/{id}", Tags: entries,
		Summary: "Eintrag lesen", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*entryOutput, error) {
			e, err := s.nodes.Entry(ctx, v, in.ID)
			if err != nil {
				return nil, err
			}
			return s.toEntry(ctx, v, e)
		})
	secured(s, huma.Operation{OperationID: "update-entry", Method: http.MethodPut, Path: "/entries/{id}", Tags: entries,
		Summary: "Eintrag speichern; 409, wenn er zwischenzeitlich geändert wurde", MaxBodyBytes: maxEntryBytes, Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *updateEntryInput) (*entryOutput, error) {
			e, err := s.nodes.UpdateEntry(ctx, v, in.ID, in.Body.Revision, in.Body.toContent())
			if err != nil {
				return nil, err
			}
			return s.toEntry(ctx, v, e)
		})
}
