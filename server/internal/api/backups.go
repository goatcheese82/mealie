package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/goatcheese82/mealie/server/internal/backup"
)

// BackupOut is a file in the backup folder.
type BackupOut struct {
	Name            string    `json:"name"`
	Size            int64     `json:"size" doc:"Bytes"`
	CreatedAt       time.Time `json:"createdAt" doc:"When the backup was made. For a file that is not a backup, when it was saved."`
	Valid           bool      `json:"valid" doc:"True when the file is a backup that this server reads"`
	Fits            bool      `json:"fits" doc:"True when the backup has the database version of this server, so that it can be restored here"`
	Version         string    `json:"version" doc:"The version of the server that made the backup. Empty when not valid."`
	DatabaseVersion int64     `json:"databaseVersion" doc:"The database version of the backup. 0 when not valid."`
	Recipes         int64     `json:"recipes"`
	Users           int64     `json:"users"`
	Files           int       `json:"files" doc:"The number of images and other files of recipes"`
}

// BackupsOut is the backup folder.
type BackupsOut struct {
	Items           []BackupOut `json:"items" nullable:"false" doc:"The newest first"`
	DatabaseVersion int64       `json:"databaseVersion" doc:"The database version of this server"`
}

// RestoredOut is the backup that a restore put in place.
type RestoredOut struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	Recipes   int64     `json:"recipes"`
	Users     int64     `json:"users"`
	Files     int       `json:"files"`
}

func backupOut(i backup.Info) BackupOut {
	out := BackupOut{Name: i.Name, Size: i.Size, CreatedAt: i.CreatedAt, Fits: i.Fits}
	if m := i.Manifest; m != nil {
		out.Valid, out.Version, out.DatabaseVersion, out.CreatedAt = true, m.Version, m.Schema, m.CreatedAt
		out.Recipes, out.Users, out.Files = m.Rows("recipes"), m.Rows("users"), m.Files
	}
	return out
}

func (h *handlers) failBackup(ctx context.Context, op string, err error) error {
	var schema *backup.SchemaError
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, backup.ErrNotFound), errors.Is(err, backup.ErrBadName):
		return huma.Error404NotFound("No backup has this name.")
	case errors.Is(err, backup.ErrExists):
		return huma.Error409Conflict("A backup with this name exists. Delete it or rename the file.")
	case errors.Is(err, backup.ErrTooLarge):
		return huma.Error413RequestEntityTooLarge("A backup can have at most " + strconv.Itoa(backup.MaxUpload>>30) + " GB.")
	case errors.As(err, &schema):
		return huma.Error409Conflict("The backup has the database version " + strconv.FormatInt(schema.Backup, 10) +
			" and this server has " + strconv.FormatInt(schema.Server, 10) + ". Restore it on a server of the version that made it.")
	case errors.Is(err, backup.ErrNotBackup):
		msg := strings.TrimPrefix(err.Error(), backup.ErrNotBackup.Error()+": ")
		return huma.Error422UnprocessableEntity("The file is not a backup that this server can restore: " + msg + ".")
	case errors.As(err, &pg) && pg.Code == "55P03":
		return huma.Error503ServiceUnavailable("The server is busy. Try again in a minute.")
	}
	return h.fail(ctx, op, err)
}

type backupOutput struct{ Body BackupOut }

// backupUploadInput reads the body itself, so that a large file goes to
// the disk as it arrives.
type backupUploadInput struct {
	Name string `query:"name" maxLength:"255" doc:"The name of the file. The server keeps letters, digits, dots, dashes and underscores, and ends it with .zip."`
	body io.Reader
}

func (i *backupUploadInput) Resolve(ctx huma.Context) []error {
	i.body = ctx.BodyReader()
	return nil
}

const backupsDoc = `A backup has every row of the database and the images and files of the recipes, in one zip file. The backups are in the folder backups of the data folder.

A backup restores only on a server with the same database version, which GET /api/v1/admin/backups names. It does not hold the settings of the server, which are environment variables.`

func (h *handlers) registerAdminBackups(a huma.API) {
	tags := []string{"Admin"}
	errs := []int{http.StatusUnauthorized, http.StatusForbidden}
	const base = "/api/v1/admin/backups"
	type nameInput struct {
		Name string `path:"name" maxLength:"255"`
	}

	type listOutput struct{ Body BackupsOut }
	huma.Register(a, huma.Operation{
		OperationID: "admin-list-backups", Method: http.MethodGet, Path: base,
		Summary: "List the backups", Description: backupsDoc,
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		infos, schema, err := h.Backups.Infos(ctx)
		if err != nil {
			return nil, h.fail(ctx, "list backups", err)
		}
		out := &listOutput{Body: BackupsOut{Items: make([]BackupOut, len(infos)), DatabaseVersion: schema}}
		for i, info := range infos {
			out.Body.Items[i] = backupOut(info)
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-create-backup", Method: http.MethodPost, Path: base,
		Summary: "Make a backup", Description: "Makes a backup of the whole server now. The rows come from one snapshot of the database. The answer comes when the file is ready.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated, Errors: append(errs, http.StatusConflict),
	}, func(ctx context.Context, _ *struct{}) (*backupOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		name, err := h.Backups.Create(ctx, time.Now())
		if err != nil {
			return nil, h.failBackup(ctx, "create backup", err)
		}
		return h.backupInfo(ctx, name)
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-upload-backup", Method: http.MethodPost, Path: base + "/upload",
		Summary: "Upload a backup", Description: "Keeps a backup file that you send as the body (application/zip), for example from another server. It does not restore it. The answer is 422 when the file is not a backup of this program. A backup of another database version is kept: it can be restored after an upgrade.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: append(errs, http.StatusConflict, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity),
		RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
			"application/zip": {Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}},
		}},
	}, func(ctx context.Context, in *backupUploadInput) (*backupOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		info, err := h.Backups.Save(backup.SafeName(in.Name), in.body)
		if err != nil {
			return nil, h.failBackup(ctx, "upload backup", err)
		}
		return &backupOutput{Body: backupOut(info)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-download-backup", Method: http.MethodGet, Path: base + "/{name}",
		Summary: "Download a backup", Description: "The backup file. It has the password hashes and every other secret of the database: keep it safe.",
		Tags: tags, Security: signedIn, Errors: append(errs, http.StatusNotFound),
		Responses: binary("The backup file", "application/zip"),
	}, func(ctx context.Context, in *nameInput) (*huma.StreamResponse, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		f, err := h.Backups.Open(in.Name)
		if err != nil {
			return nil, h.failBackup(ctx, "open backup", err)
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, h.fail(ctx, "open backup", err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer f.Close()
			r, w := humago.Unwrap(hctx)
			hd := w.Header()
			hd.Set("Content-Type", "application/zip")
			hd.Set("Content-Disposition", `attachment; filename="`+in.Name+`"`)
			hd.Set("Cache-Control", "no-store")
			hd.Set("X-Content-Type-Options", "nosniff")
			http.ServeContent(w, r, in.Name, st.ModTime(), f)
		}}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-delete-backup", Method: http.MethodDelete, Path: base + "/{name}",
		Summary: "Delete a backup", Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *nameInput) (*struct{}, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		if err := h.Backups.Delete(in.Name); err != nil {
			return nil, h.failBackup(ctx, "delete backup", err)
		}
		return nil, nil
	})

	type restoredOutput struct{ Body RestoredOut }
	huma.Register(a, huma.Operation{
		OperationID: "admin-restore-backup", Method: http.MethodPost, Path: base + "/{name}/restore",
		Summary: "Restore a backup",
		Description: `Replaces every row of the database and every file of the recipes with the backup. The people, sessions and API tokens come from the backup too, so everybody who is signed in now is signed out, you too.

The server checks the whole backup first, and nothing changes when the restore fails. The answer is 409 when the backup has another database version.`,
		Tags: tags, Security: signedIn, Errors: append(errs, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusServiceUnavailable),
	}, func(ctx context.Context, in *nameInput) (*restoredOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		// A restore that started ends, even when the browser goes away.
		m, err := h.Backups.Restore(context.WithoutCancel(ctx), in.Name)
		if err != nil {
			return nil, h.failBackup(ctx, "restore backup", err)
		}
		return &restoredOutput{Body: RestoredOut{
			Name: in.Name, CreatedAt: m.CreatedAt, Recipes: m.Rows("recipes"), Users: m.Rows("users"), Files: m.Files,
		}}, nil
	})
}

func (h *handlers) backupInfo(ctx context.Context, name string) (*backupOutput, error) {
	infos, _, err := h.Backups.Infos(ctx)
	if err != nil {
		return nil, h.fail(ctx, "list backups", err)
	}
	for _, i := range infos {
		if i.Name == name {
			return &backupOutput{Body: backupOut(i)}, nil
		}
	}
	return nil, h.fail(ctx, "list backups", errors.New("the new backup is not in the folder"))
}
