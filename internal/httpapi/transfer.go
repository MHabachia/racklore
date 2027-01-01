package httpapi

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"

	"racklore/internal/access"
	"racklore/internal/transfer"
)

type importMarkdownInput struct {
	Parent string `query:"parent" maxLength:"64" doc:"Ordner, in dem der neue Ordner entsteht"`
	Title  string `query:"title" maxLength:"200" doc:"Name des neuen Ordners"`
	DryRun bool   `query:"dryRun" doc:"nur prüfen und zählen"`
	rawBody
}

type importMarkdownOutput struct {
	Body struct {
		Summary *transfer.Summary `json:"summary,omitempty" doc:"bei dryRun"`
		Job     *transfer.Job     `json:"job,omitempty"`
	}
}

type BookStackAccess struct {
	URL         string `json:"url" maxLength:"2000"`
	TokenID     string `json:"tokenId" maxLength:"200"`
	TokenSecret string `json:"tokenSecret" maxLength:"200" doc:"wird nicht gespeichert"`
}

type bookstackPreviewInput struct{ Body BookStackAccess }

type summaryOutput struct{ Body transfer.Summary }

type bookstackInput struct {
	Body struct {
		BookStackAccess
		ParentID string `json:"parentId" maxLength:"64"`
		Title    string `json:"title" maxLength:"200"`
	}
}

type jobOutput struct{ Body transfer.Job }

type exportInput struct {
	Node   string `query:"node" maxLength:"64" doc:"Ordner oder Eintrag, leer = alles Sichtbare"`
	Format string `query:"format" enum:"markdown,html" default:"markdown"`
}

type exportEntryInput struct {
	NodePath
	Format string `query:"format" enum:"markdown,html,pdf" default:"markdown"`
}

type featuresOutput struct {
	Body struct {
		PDF             bool   `json:"pdf" doc:"PDF-Dienst eingerichtet; sonst hilft die Druckansicht"`
		PasswordManager string `json:"passwordManager" doc:"Adresse des Passwortmanagers, leer = nicht eingetragen"`
	}
}

// patientWriter verlängert die Frist, solange der Empfänger Daten abnimmt.
type patientWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func (p patientWriter) Write(b []byte) (int, error) {
	if err := p.rc.SetWriteDeadline(time.Now().Add(stall)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return p.w.Write(b)
}

func (s *Server) sendBundle(b transfer.Bundle) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(hc huma.Context) {
		r, w := humachi.Unwrap(hc)
		h := w.Header()
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": b.Name}))
		h.Set("Cache-Control", "no-store")
		if err := b.Write(r.Context(), patientWriter{w, http.NewResponseController(w)}); err != nil {
			if r.Context().Err() == nil {
				s.log.Error("export", "fehler", err)
			}
			panic(http.ErrAbortHandler) // sonst sähe ein halbes Archiv vollständig aus
		}
	}}
}

func (s *Server) registerTransfer() {
	imports, exports := []string{"import"}, []string{"export"}

	secured(s, huma.Operation{OperationID: "import-markdown", Method: http.MethodPost, Path: "/import/markdown", Tags: imports,
		Summary: "ZIP mit Markdown-Dateien prüfen oder einlesen", Errors: []int{403, 404, 409, 413},
		RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}}},
		func(ctx context.Context, v access.Viewer, in *importMarkdownInput) (*importMarkdownOutput, error) {
			sum, job, err := s.transfer.Markdown(ctx, v, in.Parent, in.Title, io.Reader(in.reader), in.DryRun)
			if err != nil {
				return nil, err
			}
			out := &importMarkdownOutput{}
			if in.DryRun {
				out.Body.Summary = &sum
			} else {
				out.Body.Job = &job
			}
			return out, nil
		})
	personal(s, huma.Operation{OperationID: "preview-bookstack", Method: http.MethodPost, Path: "/import/bookstack/preview", Tags: imports,
		Summary: "Bestand einer BookStack-Instanz zählen", Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *bookstackPreviewInput) (*summaryOutput, error) {
			sum, err := s.transfer.BookStackPreview(ctx, v, transfer.BookStack(in.Body))
			return &summaryOutput{sum}, err
		})
	personal(s, huma.Operation{OperationID: "import-bookstack", Method: http.MethodPost, Path: "/import/bookstack", Tags: imports,
		Summary: "Aus BookStack einlesen", Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *bookstackInput) (*jobOutput, error) {
			job, err := s.transfer.BookStackImport(ctx, v, transfer.BookStack(in.Body.BookStackAccess), in.Body.ParentID, in.Body.Title)
			return &jobOutput{job}, err
		})
	secured(s, huma.Operation{OperationID: "get-import", Method: http.MethodGet, Path: "/import/job", Tags: imports,
		Summary: "Stand des eigenen letzten Imports", Errors: []int{404}},
		func(_ context.Context, v access.Viewer, _ *struct{}) (*jobOutput, error) {
			job, err := s.transfer.Status(v)
			return &jobOutput{job}, err
		})
	secured(s, huma.Operation{OperationID: "cancel-import", Method: http.MethodDelete, Path: "/import/job", Tags: imports,
		Summary: "Laufenden Import abbrechen; Angelegtes landet im Papierkorb", DefaultStatus: http.StatusNoContent, Errors: []int{404}},
		func(_ context.Context, v access.Viewer, _ *struct{}) (*struct{}, error) {
			return nil, s.transfer.Cancel(v)
		})

	secured(s, huma.Operation{OperationID: "get-features", Method: http.MethodGet, Path: "/features", Tags: exports, Summary: "Eingerichtete Zusatzdienste"},
		func(context.Context, access.Viewer, *struct{}) (*featuresOutput, error) {
			out := &featuresOutput{}
			out.Body.PDF, out.Body.PasswordManager = s.cfg.GotenbergURL != "", s.cfg.PasswordManagerURL
			return out, nil
		})
	secured(s, huma.Operation{OperationID: "export-archive", Method: http.MethodGet, Path: "/export", Tags: exports,
		Summary: "Ordner, Eintrag oder alles Sichtbare als ZIP", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *exportInput) (*huma.StreamResponse, error) {
			b, err := s.transfer.Archive(ctx, v, in.Node, transfer.Format(in.Format))
			if err != nil {
				return nil, err
			}
			return s.sendBundle(b), nil
		})
	secured(s, huma.Operation{OperationID: "export-entry", Method: http.MethodGet, Path: "/entries/{id}/export", Tags: exports,
		Summary: "Eintrag als einzelne Datei; Markdown mit Anhängen als ZIP", Errors: []int{404, 501, 502}},
		func(ctx context.Context, v access.Viewer, in *exportEntryInput) (*huma.StreamResponse, error) {
			var b transfer.Bundle
			var err error
			switch {
			case in.Format != "pdf":
				b, err = s.transfer.Single(ctx, v, in.ID, transfer.Format(in.Format))
			case s.cfg.GotenbergURL == "":
				return nil, huma.Error501NotImplemented("pdf_unavailable")
			default:
				b, err = s.transfer.PDF(ctx, v, in.ID, s.cfg.GotenbergURL)
			}
			if err != nil {
				return nil, err
			}
			return s.sendBundle(b), nil
		})
}
