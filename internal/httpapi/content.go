package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"racklore/internal/access"
	"racklore/internal/content"
	"racklore/internal/leak"
	"racklore/internal/library"
	"racklore/internal/node"
)

type draftBody struct {
	Revision  int64        `json:"revision" doc:"Fassung, auf der der Entwurf beruht"`
	UpdatedAt time.Time    `json:"updatedAt"`
	Content   EntryContent `json:"content"`
}

type draftOutput struct {
	Body struct {
		Draft   *draftBody `json:"draft,omitempty"`
		Editors []string   `json:"editors" nullable:"false" doc:"andere, die gerade bearbeiten"`
	}
}

type saveDraftInput struct {
	NodePath
	Body struct {
		Revision int64        `json:"revision" minimum:"1"`
		Content  EntryContent `json:"content"`
	}
}

type editorsOutput struct {
	Body struct {
		Editors []string       `json:"editors" nullable:"false"`
		Secrets []leak.Finding `json:"secrets" nullable:"false" doc:"vermutete Zugangsdaten im gesicherten Text"`
	}
}

type revisionBody struct {
	Number    int64     `json:"number"`
	Title     string    `json:"title"`
	UserName  string    `json:"userName"`
	CreatedAt time.Time `json:"createdAt"`
}

type revisionsOutput struct {
	Body struct {
		Revisions []revisionBody `json:"revisions" nullable:"false" doc:"neueste zuerst"`
	}
}

type RevisionPath struct {
	NodePath
	Number int64 `path:"number" minimum:"1"`
}

type revisionOutput struct{ Body EntryContent }

type restoreInput struct {
	RevisionPath
	Body struct {
		Revision int64 `json:"revision" minimum:"1" doc:"zuletzt geladene Revision"`
	}
}

type backlinksOutput struct {
	Body struct {
		Nodes  []NodeBody `json:"nodes" nullable:"false"`
		Hidden int        `json:"hidden" doc:"weitere ohne Zugriff"`
	}
}

type previewInput struct {
	Body struct {
		Markdown string `json:"markdown"`
	}
}

type previewOutput struct {
	Body struct {
		HTML string `json:"html"`
	}
}

type libraryOutput struct {
	Body struct {
		Items   []library.Text `json:"items" nullable:"false"`
		CanEdit bool           `json:"canEdit"`
	}
}

type LibraryBody struct {
	Kind   library.Kind `json:"kind" enum:"template,snippet"`
	TypeID string       `json:"typeId" maxLength:"64"`
	Name   string       `json:"name" maxLength:"200"`
	Body   string       `json:"body"`
}

type libraryInput struct{ Body LibraryBody }

type libraryUpdateInput struct {
	NodePath
	Body LibraryBody
}

type libraryItemOutput struct{ Body library.Text }

func fromContent(c node.Content) EntryContent {
	return EntryContent{Title: c.Title, Status: c.Status, Icon: c.Icon, Body: c.Body, Fields: c.Fields, Interfaces: c.Interfaces, Ports: c.Ports, Tags: c.Tags}
}

func linkTargets(nodes []node.Node) map[string]content.Target {
	out := make(map[string]content.Target, len(nodes))
	for _, n := range nodes {
		out[n.ID] = content.Target{Title: n.Title, Href: "/e/" + n.ID}
	}
	return out
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (s *Server) registerContent() {
	entries, lib := []string{"entries"}, []string{"library"}

	secured(s, huma.Operation{OperationID: "get-draft", Method: http.MethodGet, Path: "/entries/{id}/draft", Tags: entries,
		Summary: "Eigener Entwurf und wer gerade mitbearbeitet", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*draftOutput, error) {
			d, editors, ok, err := s.nodes.Draft(ctx, v, in.ID)
			if err != nil {
				return nil, err
			}
			out := &draftOutput{}
			out.Body.Editors = orEmpty(editors)
			if ok {
				out.Body.Draft = &draftBody{Revision: d.BaseRevision, UpdatedAt: d.UpdatedAt, Content: fromContent(d.Content)}
			}
			return out, nil
		})
	secured(s, huma.Operation{OperationID: "save-draft", Method: http.MethodPut, Path: "/entries/{id}/draft", Tags: entries,
		Summary: "Entwurf sichern", MaxBodyBytes: maxEntryBytes, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *saveDraftInput) (*editorsOutput, error) {
			editors, err := s.nodes.SaveDraft(ctx, v, in.ID, in.Body.Revision, in.Body.Content.toContent())
			if err != nil {
				return nil, err
			}
			out := &editorsOutput{}
			out.Body.Editors = orEmpty(editors)
			out.Body.Secrets, err = s.nodes.Secrets(ctx, v, in.ID, in.Body.Content.Body)
			return out, err
		})
	secured(s, huma.Operation{OperationID: "delete-draft", Method: http.MethodDelete, Path: "/entries/{id}/draft", Tags: entries,
		Summary: "Eigenen Entwurf verwerfen", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.nodes.DeleteDraft(ctx, v, in.ID)
		})

	secured(s, huma.Operation{OperationID: "list-revisions", Method: http.MethodGet, Path: "/entries/{id}/revisions", Tags: entries,
		Summary: "Versionsverlauf", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*revisionsOutput, error) {
			list, err := s.nodes.Revisions(ctx, v, in.ID)
			out := &revisionsOutput{}
			out.Body.Revisions = make([]revisionBody, len(list))
			for i, r := range list {
				out.Body.Revisions[i] = revisionBody(r)
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "get-revision", Method: http.MethodGet, Path: "/entries/{id}/revisions/{number}", Tags: entries,
		Summary: "Inhalt einer Fassung", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *RevisionPath) (*revisionOutput, error) {
			c, err := s.nodes.Revision(ctx, v, in.ID, in.Number)
			return &revisionOutput{fromContent(c)}, err
		})
	secured(s, huma.Operation{OperationID: "restore-revision", Method: http.MethodPost, Path: "/entries/{id}/revisions/{number}/restore", Tags: entries,
		Summary: "Alte Fassung als neue speichern", Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *restoreInput) (*entryOutput, error) {
			e, err := s.nodes.Restore(ctx, v, in.ID, in.Number, in.Body.Revision)
			if err != nil {
				return nil, err
			}
			return s.toEntry(ctx, v, e)
		})
	secured(s, huma.Operation{OperationID: "list-backlinks", Method: http.MethodGet, Path: "/entries/{id}/backlinks", Tags: entries,
		Summary: "Einträge, die hierher verweisen", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*backlinksOutput, error) {
			nodes, hidden, err := s.nodes.Backlinks(ctx, v, in.ID)
			out := &backlinksOutput{}
			out.Body.Hidden = hidden
			out.Body.Nodes = make([]NodeBody, len(nodes))
			for i, n := range nodes {
				out.Body.Nodes[i] = toNode(v, n)
			}
			return out, err
		})
	secured(s, huma.Operation{OperationID: "preview", Method: http.MethodPost, Path: "/preview", Tags: entries,
		Summary: "Markdown bereinigt darstellen, ohne zu speichern", MaxBodyBytes: maxEntryBytes},
		func(ctx context.Context, v access.Viewer, in *previewInput) (*previewOutput, error) {
			links, snippets, err := s.nodes.Resolve(ctx, v, in.Body.Markdown)
			if err != nil {
				return nil, err
			}
			out := &previewOutput{}
			out.Body.HTML, err = content.HTML(in.Body.Markdown, content.Context{Links: linkTargets(links), Snippets: snippets})
			return out, err
		})

	secured(s, huma.Operation{OperationID: "list-library", Method: http.MethodGet, Path: "/library", Tags: lib,
		Summary: "Vorlagen und Textbausteine"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*libraryOutput, error) {
			items, err := s.library.List(ctx)
			out := &libraryOutput{}
			out.Body.Items, out.Body.CanEdit = items, library.CanEdit(v)
			return out, err
		})
	save := func(ctx context.Context, v access.Viewer, id string, b LibraryBody) (*libraryItemOutput, error) {
		item, err := s.library.Save(ctx, v, library.Text{ID: id, Kind: b.Kind, TypeID: b.TypeID, Name: b.Name, Body: b.Body})
		return &libraryItemOutput{item}, err
	}
	secured(s, huma.Operation{OperationID: "create-library-item", Method: http.MethodPost, Path: "/library", Tags: lib,
		Summary: "Vorlage oder Baustein anlegen", DefaultStatus: http.StatusCreated, Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *libraryInput) (*libraryItemOutput, error) {
			return save(ctx, v, "", in.Body)
		})
	secured(s, huma.Operation{OperationID: "update-library-item", Method: http.MethodPut, Path: "/library/{id}", Tags: lib,
		Summary: "Vorlage oder Baustein ändern", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *libraryUpdateInput) (*libraryItemOutput, error) {
			return save(ctx, v, in.ID, in.Body)
		})
	secured(s, huma.Operation{OperationID: "delete-library-item", Method: http.MethodDelete, Path: "/library/{id}", Tags: lib,
		Summary: "Vorlage oder Baustein löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.library.Delete(ctx, v, in.ID)
		})
}
