package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// sendFile sends a body of bytes and decodes the JSON answer into out.
func (c *client) sendFile(path string, data []byte, out any) (int, string) {
	c.t.Helper()
	req, _ := http.NewRequest("POST", c.base+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/octet-stream")
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(body, out); err != nil {
			c.t.Fatalf("decode %s: %v", body, err)
		}
	}
	return res.StatusCode, string(body)
}

type appBatch struct {
	importBatch
	Source string
}

func TestAppImports(t *testing.T) {
	_, vipsErr := exec.LookPath("vipsthumbnail")
	hasVips := vipsErr == nil
	if !hasVips && os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
		t.Fatal("vipsthumbnail is not installed")
	}
	// The picture that a Plan to Eat export links to.
	jpeg, err := os.ReadFile("../appimport/testdata/chowdown.zip")
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(jpeg), int64(len(jpeg)))
	var photo []byte
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "roasted-okra.jpg") {
			rc, _ := f.Open()
			photo, _ = io.ReadAll(rc)
			rc.Close()
		}
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(photo)
	}))
	defer web.Close()

	e := newEnv(t, true)
	ben, _ := e.setup(t, "ben")
	ann, _ := e.join(t, ben, "ann")
	const path = "/api/v1/recipes/import/apps"

	read := func(name string) []byte {
		data, err := os.ReadFile("../appimport/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	finish := func(c *client, b appBatch) importBatch {
		t.Helper()
		_, last := events(t, c, "/api/v1/recipes/import/batches/"+b.ID+"/events")
		if !last.Finished {
			t.Fatalf("the batch did not finish: %v", last.show())
		}
		return last
	}

	t.Run("paprika", func(t *testing.T) {
		var b appBatch
		if code, body := ben.sendFile(path+"?app=paprika&importTags=true&importCategories=true", read("paprika.zip"), &b); code != 202 {
			t.Fatalf("status %d: %s", code, body)
		}
		if b.Source != "paprika" || b.Total != 5 || b.Items[0].Kind != "app" || b.Items[0].URL != "Zucchini Rolls with Goat Cheese and Mint" {
			t.Fatalf("batch = %+v", b)
		}
		last := finish(ben, b)
		for _, item := range last.Items {
			wantWarnings := []string{}
			if !hasVips {
				wantWarnings = []string{"image_failed"}
			}
			if item.Status != "done" || item.Recipe == nil || !slices.Equal(item.Warnings, wantWarnings) {
				t.Errorf("item %s: %s", item.URL, last.show())
			}
		}
		var r struct {
			Name        string
			Tags        []struct{ Name string }
			Categories  []struct{ Name string }
			Image       *struct{}
			Ingredients []struct{ Note string }
		}
		ben.want(200, "GET", "/api/v1/recipes/"+last.Items[0].Recipe.ID, nil, &r)
		if len(r.Tags) != 4 || len(r.Categories) != 4 || r.Tags[0].Name != "Grill" || len(r.Ingredients) != 12 {
			t.Errorf("recipe = %+v", r)
		}
		if hasVips && r.Image == nil {
			t.Error("the recipe has no image")
		}
		// The files of the items are gone.
		entries, _ := os.ReadDir(e.dataDir + "/imports")
		for _, en := range entries {
			t.Errorf("a file stayed in imports: %s", en.Name())
		}
	})

	t.Run("plan to eat with a picture on the web and a rating", func(t *testing.T) {
		csv := "Title,Ingredients,Directions,Photo Url,Rating,Tags\n" +
			"Toast,\"1 slice bread\n, Topping\nbutter\",Toast it.," + web.URL + "/toast.jpg,4,breakfast\n"
		var b appBatch
		if code, body := ann.sendFile(path+"?app=plantoeat", []byte(csv), &b); code != 202 {
			t.Fatalf("status %d: %s", code, body)
		}
		last := finish(ann, b)
		item := last.Items[0]
		if item.Status != "done" {
			t.Fatalf("items = %v", last.show())
		}
		var r struct {
			Tags        []struct{ Name string }
			Image       *struct{}
			Marks       *struct{ MyRating *float64 }
			Ingredients []struct{ Title, Note string }
		}
		ann.want(200, "GET", "/api/v1/recipes/"+item.Recipe.ID, nil, &r)
		if len(r.Tags) != 0 {
			t.Errorf("tags without importTags: %+v", r.Tags)
		}
		if r.Marks == nil || r.Marks.MyRating == nil || *r.Marks.MyRating != 4 {
			t.Errorf("marks = %+v", r.Marks)
		}
		if len(r.Ingredients) != 2 || r.Ingredients[1].Title != "Topping" {
			t.Errorf("ingredients = %+v", r.Ingredients)
		}
		if hasVips && r.Image == nil {
			t.Error("the picture on the web was not downloaded")
		}
	})

	t.Run("a recipe that cannot be read", func(t *testing.T) {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, _ := w.Create("Broken.paprikarecipe")
		f.Write([]byte("not gzip"))
		w.Close()
		var b appBatch
		if code, body := ben.sendFile(path+"?app=paprika", buf.Bytes(), &b); code != 202 {
			t.Fatalf("status %d: %s", code, body)
		}
		if b.Total != 1 || b.Failed != 1 || !b.Finished || b.Items[0].Error != "bad_file" || b.Items[0].URL != "Broken" {
			t.Errorf("batch = %v", b.show())
		}
	})

	t.Run("refused", func(t *testing.T) {
		for _, c := range []struct {
			query string
			body  []byte
			code  int
		}{
			{"?app=paprika", []byte("hello"), 422},
			{"?app=paprika", read("nextcloud.zip"), 422},
			{"?app=nope", read("paprika.zip"), 422},
			{"", read("paprika.zip"), 422},
			{"?app=nextcloud", nil, 422},
		} {
			if code, body := ben.sendFile(path+c.query, c.body, nil); code != c.code {
				t.Errorf("%s: status %d, want %d: %s", c.query, code, c.code, body)
			}
		}
		anon := newClient(t, e.url)
		if code, _ := anon.sendFile(path+"?app=paprika", read("paprika.zip"), nil); code != 401 {
			t.Errorf("signed out: %d", code)
		}
		// Nothing stays in the data folder.
		entries, _ := os.ReadDir(e.dataDir + "/imports")
		for _, en := range entries {
			t.Errorf("a file stayed in imports: %s", en.Name())
		}
	})
}
