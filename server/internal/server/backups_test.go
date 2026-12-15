package server

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sendRaw sends a body of bytes with a content type.
func (c *client) sendRaw(method, path, contentType string, data []byte) int {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", contentType)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func TestBackups(t *testing.T) {
	e := newEnv(t, true)
	ben, _ := e.setup(t, "ben") // admin
	ann, _ := e.join(t, ben, "ann")
	anon := newClient(t, e.url)
	const base = "/api/v1/admin/backups"

	type backupOut struct {
		Name                            string
		Size                            int64
		Valid, Fits                     bool
		Version                         string
		DatabaseVersion, Recipes, Users int64
		Files                           int
	}
	type backups struct {
		Items           []backupOut
		DatabaseVersion int64
	}

	var soup struct{ ID string }
	ann.want(201, "POST", "/api/v1/recipes", obj{"name": "Soup"}, &soup)
	card := []byte("%PDF-1.7 the card")
	var asset struct{ ID, URL string }
	if got := ann.upload("POST", "/api/v1/recipes/"+soup.ID+"/assets", nil, "card.pdf", card, &asset); got != 201 {
		t.Fatalf("upload asset: %d", got)
	}

	t.Run("only an admin", func(t *testing.T) {
		ann.want(403, "GET", base, nil, nil)
		anon.want(401, "GET", base, nil, nil)
		ann.want(403, "POST", base, nil, nil)
		if got := ann.sendRaw("POST", base+"/upload?name=x.zip", "application/zip", []byte("PK")); got != 403 {
			t.Errorf("upload by a member: %d", got)
		}
		ann.want(403, "POST", base+"/x.zip/restore", nil, nil)
		ann.want(403, "DELETE", base+"/x.zip", nil, nil)
		if res, _ := ann.fetch(base+"/x.zip", nil); res.StatusCode != 403 {
			t.Errorf("download by a member: %d", res.StatusCode)
		}
		// Nothing was saved by the upload of the member.
		if entries, _ := os.ReadDir(filepath.Join(e.dataDir, "backups")); len(entries) != 0 {
			t.Errorf("backups folder: %v", entries)
		}
	})

	var first backupOut
	var file []byte
	t.Run("create and download", func(t *testing.T) {
		var empty backups
		ben.want(200, "GET", base, nil, &empty)
		if len(empty.Items) != 0 || empty.DatabaseVersion < 16 {
			t.Errorf("empty: %+v", empty)
		}
		ben.want(201, "POST", base, nil, &first)
		if !first.Valid || !first.Fits || first.Recipes != 1 || first.Users != 2 || first.Files != 1 || first.Version != "test" ||
			!strings.HasPrefix(first.Name, "mealie-") || first.Size == 0 {
			t.Errorf("backup: %+v", first)
		}
		res, data := ben.fetch(base+"/"+first.Name, nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/zip" ||
			!strings.Contains(res.Header.Get("Content-Disposition"), first.Name) || int64(len(data)) != first.Size {
			t.Fatalf("download: %d %v %d", res.StatusCode, res.Header, len(data))
		}
		file = data
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
		}
		for _, want := range []string{"mealie-backup.json", "database/users.tsv", "database/recipes.tsv", "database/sessions.tsv"} {
			if !names[want] {
				t.Errorf("the backup has no %s", want)
			}
		}
		for _, no := range []string{"database/instance.tsv", "database/goose_db_version.tsv", "database/river_job.tsv"} {
			if names[no] {
				t.Errorf("the backup has %s", no)
			}
		}
		if res, _ := ben.fetch(base+"/..%2Fsecret.zip", nil); res.StatusCode != 404 {
			t.Errorf("download a bad name: %d", res.StatusCode)
		}
		ben.want(404, "GET", base+"/nothing.zip", nil, nil)
	})

	t.Run("restore", func(t *testing.T) {
		// After the backup: a new recipe, Soup is gone, and a new person.
		var stew struct{ ID string }
		ann.want(201, "POST", "/api/v1/recipes", obj{"name": "Stew"}, &stew)
		if got := ann.upload("POST", "/api/v1/recipes/"+stew.ID+"/assets", nil, "stew.pdf", card, nil); got != 201 {
			t.Fatalf("upload asset: %d", got)
		}
		ann.want(204, "DELETE", "/api/v1/recipes/"+soup.ID, nil, nil)
		cat, _ := e.join(t, ben, "cat")

		var restored struct {
			Name           string
			Recipes, Users int64
			Files          int
		}
		ben.want(200, "POST", base+"/"+first.Name+"/restore", nil, &restored)
		if restored.Name != first.Name || restored.Recipes != 1 || restored.Users != 2 || restored.Files != 1 {
			t.Errorf("restored: %+v", restored)
		}
		// Ben and Ann were signed in when the backup was made. Cat was not there.
		ben.want(200, "GET", "/api/v1/me", nil, nil)
		cat.want(401, "GET", "/api/v1/me", nil, nil)
		var soupAgain struct{ Name string }
		ann.want(200, "GET", "/api/v1/recipes/"+soup.ID, nil, &soupAgain)
		if soupAgain.Name != "Soup" {
			t.Errorf("soup: %+v", soupAgain)
		}
		ann.want(404, "GET", "/api/v1/recipes/"+stew.ID, nil, nil)
		if res, data := ann.fetch(asset.URL, nil); res.StatusCode != 200 || !bytes.Equal(data, card) {
			t.Errorf("asset: %d %q", res.StatusCode, data)
		}
		if _, err := os.Stat(filepath.Join(e.dataDir, "recipes", stew.ID)); err == nil {
			t.Error("the files of Stew are still there")
		}
		// No folder of the restore stays.
		entries, _ := os.ReadDir(e.dataDir)
		for _, en := range entries {
			if strings.HasPrefix(en.Name(), ".restore-") {
				t.Errorf("left over: %s", en.Name())
			}
		}
	})

	t.Run("another database version", func(t *testing.T) {
		ctx := context.Background()
		if _, err := e.pool.Exec(ctx, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)`); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := e.pool.Exec(ctx, `DELETE FROM goose_db_version WHERE version_id = 99999`); err != nil {
				t.Fatal(err)
			}
		}()
		var list backups
		ben.want(200, "GET", base, nil, &list)
		if list.DatabaseVersion != 99999 || len(list.Items) != 1 || list.Items[0].Fits || !list.Items[0].Valid {
			t.Errorf("list: %+v", list)
		}
		ben.want(409, "POST", base+"/"+first.Name+"/restore", nil, nil)
		ann.want(200, "GET", "/api/v1/recipes/"+soup.ID, nil, nil)
	})

	t.Run("upload and delete", func(t *testing.T) {
		if got := ben.sendRaw("POST", base+"/upload?name="+"My%20backup%20(2).zip", "application/zip", file); got != 201 {
			t.Fatalf("upload: %d", got)
		}
		if got := ben.sendRaw("POST", base+"/upload?name=My-backup--2-.zip", "application/zip", file); got != 409 {
			t.Errorf("upload the same name: %d", got)
		}
		if got := ben.sendRaw("POST", base+"/upload?name=junk.zip", "application/zip", []byte("not a zip")); got != 422 {
			t.Errorf("upload junk: %d", got)
		}
		var list backups
		ben.want(200, "GET", base, nil, &list)
		var names []string
		for _, b := range list.Items {
			names = append(names, b.Name)
		}
		if len(names) != 2 || !strings.Contains(strings.Join(names, " "), "My-backup--2-.zip") {
			t.Errorf("names: %v", names)
		}
		ben.want(200, "POST", base+"/My-backup--2-.zip/restore", nil, nil)
		ben.want(204, "DELETE", base+"/My-backup--2-.zip", nil, nil)
		ben.want(404, "DELETE", base+"/My-backup--2-.zip", nil, nil)
		ben.want(404, "POST", base+"/My-backup--2-.zip/restore", nil, nil)
	})
}
