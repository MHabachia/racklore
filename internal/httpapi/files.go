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
	"racklore/internal/file"
	"racklore/internal/problem"
)

const (
	stall        = time.Minute // so lange darf eine Übertragung stillstehen
	slowestBytes = 32 << 10    // je Sekunde, bemisst die Höchstdauer eines Downloads
)

// rawBody reicht den Inhalt der Anfrage durch, statt ihn in den Arbeitsspeicher zu lesen.
type rawBody struct {
	reader io.Reader
	size   int64
	writer http.ResponseWriter
}

func (b *rawBody) Resolve(ctx huma.Context) []error {
	r, w := humachi.Unwrap(ctx)
	b.reader, b.size, b.writer = &patientReader{r.Body, http.NewResponseController(w)}, r.ContentLength, w
	return nil
}

// patientReader verlängert die Frist, solange Daten ankommen. Die allgemeine Frist des Servers
// würde große Uploads über langsame Leitungen abbrechen.
type patientReader struct {
	r  io.Reader
	rc *http.ResponseController
}

func (p *patientReader) Read(b []byte) (int, error) {
	// Ohne Unterstützung für Fristen, etwa in Tests, gilt die des Servers.
	if err := p.rc.SetReadDeadline(time.Now().Add(stall)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	return p.r.Read(b)
}

type uploadInput struct {
	Name   string `query:"name" maxLength:"1000" doc:"Dateiname"`
	Folder string `query:"folder" maxLength:"64"`
	Entry  string `query:"entry" maxLength:"64" doc:"Eintrag, dem die Datei gehört und dessen Rechten sie folgt"`
	rawBody
}

type versionInput struct {
	NodePath
	rawBody
}

type uploadOutput struct {
	Body struct {
		File       file.File   `json:"file"`
		Duplicates []file.File `json:"duplicates" nullable:"false" doc:"sichtbare Dateien mit gleichem Inhalt"`
		Unchanged  bool        `json:"unchanged"`
	}
}

type listFilesInput struct {
	Folder   string `query:"folder" maxLength:"64"`
	All      bool   `query:"all" doc:"Dateien aus allen Ordnern und Einträgen, neueste zuerst"`
	Entry    string `query:"entry" maxLength:"64"`
	Category string `query:"category" enum:"image,pdf,office,config,script,log,archive,media,diagram,other"`
	Tag      string `query:"tag" maxLength:"64"`
	Name     string `query:"name" maxLength:"200"`
	Limit    int    `query:"limit" default:"100" minimum:"1" maximum:"200"`
	Offset   int    `query:"offset" minimum:"0"`
}

type listFilesOutput struct {
	Body struct {
		Files     []file.File `json:"files" nullable:"false"`
		More      bool        `json:"more"`
		MaxUpload int64       `json:"maxUpload" doc:"Größenlimit in Bytes"`
	}
}

type fileOutput struct{ Body file.File }

type fileDetailOutput struct {
	Body struct {
		File       file.File      `json:"file"`
		Versions   []file.Version `json:"versions" nullable:"false" doc:"neueste zuerst"`
		Duplicates []file.File    `json:"duplicates" nullable:"false"`
		UsedIn     []string       `json:"usedIn" nullable:"false" doc:"IDs sichtbarer Einträge"`
		Hidden     int            `json:"hidden" doc:"weitere Verwendungen ohne Zugriff"`
	}
}

type fileUpdateInput struct {
	NodePath
	Body struct {
		Name     string   `json:"name" maxLength:"1000"`
		FolderID string   `json:"folderId" maxLength:"64"`
		EntryID  string   `json:"entryId" maxLength:"64"`
		Tags     []string `json:"tags" nullable:"false" maxItems:"100"`
	}
}

type FileVersionPath struct {
	NodePath
	Version int64 `query:"version" minimum:"0" doc:"0 oder leer für die aktuelle"`
}

type FileRevisionPath struct {
	NodePath
	Number int64 `path:"number" minimum:"1"`
}

type contentInput struct {
	FileVersionPath
	Download bool   `query:"download" doc:"immer als Download ausliefern"`
	Range    string `header:"Range"`
}

type previewFileOutput struct{ Body file.Preview }

type fileTextInput struct {
	FileRevisionPath
	Body struct {
		Text string `json:"text"`
	}
}

type fileFoldersOutput struct {
	Body struct {
		Folders []file.Folder `json:"folders" nullable:"false"`
		CanEdit bool          `json:"canEdit"`
	}
}

type fileFolderOutput struct{ Body file.Folder }

type FileFolderBody struct {
	ParentID string `json:"parentId" maxLength:"64"`
	Title    string `json:"title" maxLength:"1000"`
}

type fileFolderInput struct{ Body FileFolderBody }

type fileFolderUpdateInput struct {
	NodePath
	Body FileFolderBody
}

func (s *Server) upload(ctx context.Context, v access.Viewer, u file.Upload, b rawBody) (*uploadOutput, error) {
	if b.size > s.files.MaxSize() {
		return nil, problem.ErrTooLarge
	}
	u.Body = b.reader
	up, err := s.files.Upload(ctx, v, u)
	// Die Schreibfrist läuft seit Beginn der Anfrage und wäre nach einem langen Upload abgelaufen.
	if derr := http.NewResponseController(b.writer).SetWriteDeadline(time.Now().Add(stall)); derr != nil && !errors.Is(derr, http.ErrNotSupported) {
		return nil, errors.Join(err, derr)
	}
	if err != nil {
		return nil, err
	}
	out := &uploadOutput{}
	out.Body.File, out.Body.Duplicates, out.Body.Unchanged = up.File, up.Duplicates, up.Unchanged
	if out.Body.Duplicates == nil {
		out.Body.Duplicates = []file.File{}
	}
	return out, nil
}

func (s *Server) registerFiles() {
	tags := []string{"files"}
	binary := &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
		"application/octet-stream": {Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}}}

	secured(s, huma.Operation{OperationID: "list-files", Method: http.MethodGet, Path: "/files", Tags: tags, Summary: "Dateien auflisten"},
		func(ctx context.Context, v access.Viewer, in *listFilesInput) (*listFilesOutput, error) {
			files, more, err := s.files.List(ctx, v, file.Query(*in))
			out := &listFilesOutput{}
			out.Body.Files, out.Body.More, out.Body.MaxUpload = files, more, s.files.MaxSize()
			return out, err
		})
	secured(s, huma.Operation{OperationID: "upload-file", Method: http.MethodPost, Path: "/files", Tags: tags,
		Summary: "Datei hochladen, Inhalt als Rohdaten im Body", RequestBody: binary, DefaultStatus: http.StatusCreated, Errors: []int{403, 404, 413, 507}},
		func(ctx context.Context, v access.Viewer, in *uploadInput) (*uploadOutput, error) {
			return s.upload(ctx, v, file.Upload{Name: in.Name, FolderID: in.Folder, EntryID: in.Entry}, in.rawBody)
		})
	secured(s, huma.Operation{OperationID: "get-file", Method: http.MethodGet, Path: "/files/{id}", Tags: tags,
		Summary: "Datei mit Fassungen und Verwendung", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*fileDetailOutput, error) {
			d, err := s.files.Get(ctx, v, in.ID)
			out := &fileDetailOutput{}
			out.Body.File, out.Body.Versions, out.Body.Duplicates, out.Body.UsedIn, out.Body.Hidden = d.File, d.Versions, d.Duplicates, d.UsedIn, d.Hidden
			return out, err
		})
	secured(s, huma.Operation{OperationID: "update-file", Method: http.MethodPut, Path: "/files/{id}", Tags: tags,
		Summary: "Name, Ort und Schlagworte ändern", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *fileUpdateInput) (*fileOutput, error) {
			f, err := s.files.Update(ctx, v, in.ID, file.Change(in.Body))
			return &fileOutput{f}, err
		})
	secured(s, huma.Operation{OperationID: "delete-file", Method: http.MethodDelete, Path: "/files/{id}", Tags: tags,
		Summary: "In den Papierkorb legen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.files.Delete(ctx, v, in.ID)
		})
	secured(s, huma.Operation{OperationID: "upload-file-version", Method: http.MethodPost, Path: "/files/{id}/versions", Tags: tags,
		Summary: "Neue Fassung hochladen", RequestBody: binary, DefaultStatus: http.StatusCreated, Errors: []int{403, 404, 413, 507}},
		func(ctx context.Context, v access.Viewer, in *versionInput) (*uploadOutput, error) {
			return s.upload(ctx, v, file.Upload{FileID: in.ID}, in.rawBody)
		})
	secured(s, huma.Operation{OperationID: "restore-file-version", Method: http.MethodPost, Path: "/files/{id}/versions/{number}/restore", Tags: tags,
		Summary: "Alte Fassung als neue übernehmen", Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *FileRevisionPath) (*fileOutput, error) {
			f, err := s.files.RestoreVersion(ctx, v, in.ID, in.Number)
			return &fileOutput{f}, err
		})
	secured(s, huma.Operation{OperationID: "set-file-text", Method: http.MethodPut, Path: "/files/{id}/versions/{number}/text", Tags: tags,
		Summary: "Aus einem PDF gelesenen Text für die Suche nachreichen", MaxBodyBytes: 4 << 20, DefaultStatus: http.StatusNoContent, Errors: []int{403, 404}},
		func(ctx context.Context, v access.Viewer, in *fileTextInput) (*struct{}, error) {
			return nil, s.files.SetText(ctx, v, in.ID, in.Number, in.Body.Text)
		})
	secured(s, huma.Operation{OperationID: "preview-file", Method: http.MethodGet, Path: "/files/{id}/preview", Tags: tags,
		Summary: "Text, Tabelle oder Inhaltsliste einer Datei", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *FileVersionPath) (*previewFileOutput, error) {
			p, err := s.files.Preview(ctx, v, in.ID, in.Version)
			return &previewFileOutput{p}, err
		})
	secured(s, huma.Operation{OperationID: "get-file-content", Method: http.MethodGet, Path: "/files/{id}/content", Tags: tags,
		Summary: "Inhalt ausliefern", Errors: []int{404}},
		func(ctx context.Context, v access.Viewer, in *contentInput) (*huma.StreamResponse, error) {
			c, err := s.files.Open(ctx, v, in.ID, in.Version)
			if err != nil {
				return nil, err
			}
			return &huma.StreamResponse{Body: func(hc huma.Context) {
				defer c.Close()
				r, w := humachi.Unwrap(hc)
				s.deliver(w, r, c, in.Download)
			}}, nil
		})

	secured(s, huma.Operation{OperationID: "list-file-folders", Method: http.MethodGet, Path: "/file-folders", Tags: tags, Summary: "Ordner der Dateiablage"},
		func(ctx context.Context, v access.Viewer, _ *struct{}) (*fileFoldersOutput, error) {
			folders, err := s.files.Folders(ctx, v)
			out := &fileFoldersOutput{}
			out.Body.Folders, out.Body.CanEdit = folders, v.Can(access.RootScope, access.Edit)
			return out, err
		})
	save := func(ctx context.Context, v access.Viewer, id string, b FileFolderBody) (*fileFolderOutput, error) {
		f, err := s.files.SaveFolder(ctx, v, file.Folder{ID: id, ParentID: b.ParentID, Title: b.Title})
		return &fileFolderOutput{f}, err
	}
	secured(s, huma.Operation{OperationID: "create-file-folder", Method: http.MethodPost, Path: "/file-folders", Tags: tags,
		Summary: "Ordner anlegen", DefaultStatus: http.StatusCreated, Errors: []int{403}},
		func(ctx context.Context, v access.Viewer, in *fileFolderInput) (*fileFolderOutput, error) {
			return save(ctx, v, "", in.Body)
		})
	secured(s, huma.Operation{OperationID: "update-file-folder", Method: http.MethodPut, Path: "/file-folders/{id}", Tags: tags,
		Summary: "Ordner umbenennen oder verschieben", Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *fileFolderUpdateInput) (*fileFolderOutput, error) {
			return save(ctx, v, in.ID, in.Body)
		})
	secured(s, huma.Operation{OperationID: "delete-file-folder", Method: http.MethodDelete, Path: "/file-folders/{id}", Tags: tags,
		Summary: "Leeren Ordner löschen", DefaultStatus: http.StatusNoContent, Errors: []int{403, 404, 409}},
		func(ctx context.Context, v access.Viewer, in *NodePath) (*struct{}, error) {
			return nil, s.files.DeleteFolder(ctx, v, in.ID)
		})
}

// deliver liefert fremde Inhalte so aus, dass sie im Namen der Anwendung nichts ausführen können.
func (s *Server) deliver(w http.ResponseWriter, r *http.Request, c file.Content, download bool) {
	contentType, inline := file.Delivery(c.Version.MIME)
	disposition := "attachment"
	if inline && !download {
		disposition = "inline"
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": c.Name}))
	// Gilt, falls ein Browser den Inhalt trotzdem als Dokument öffnet.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; media-src 'self'; sandbox; frame-ancestors 'none'")
	h.Set("ETag", `"`+c.Version.SHA256+`"`)
	h.Set("Cache-Control", "private, no-cache") // Rechte werden bei jedem Abruf geprüft
	limit := time.Now().Add(stall + time.Duration(c.Version.Size/slowestBytes)*time.Second)
	if err := http.NewResponseController(w).SetWriteDeadline(limit); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.log.Warn("frist setzen", "fehler", err)
	}
	http.ServeContent(w, r, "", c.Version.CreatedAt, c)
}
