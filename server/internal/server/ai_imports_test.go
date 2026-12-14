package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/video"
)

// modelCall is one request that the test provider got.
type modelCall struct {
	Path   string
	Model  string
	Schema string
	System string
	User   string
	// Images are the pictures of the request, decoded.
	Images [][]byte
	// File is the uploaded file of a speech request, and FileName its name.
	File, FileName string
}

// fakeModels is a provider of language models on this machine.
type fakeModels struct {
	*httptest.Server
	mu    sync.Mutex
	calls []modelCall
	// limited is how many of the next recipe requests get status 429.
	limited int
	// gate, when not nil, holds every request until it is closed.
	gate chan struct{}
}

const modelPancakes = `{"name":"Pancakes","description":"Thin ones.","recipe_yield":"4 servings","total_time":"PT30M","prep_time":null,"perform_time":"about an evening",
"ingredients":[{"title":"Batter","text":"250 g flour"},{"title":null,"text":"3 eggs"}],
"instructions":[{"title":null,"text":"Mix the flour and the eggs."},{"title":null,"text":"Fry each pancake."}],
"notes":[{"title":null,"text":"Good with jam."}],"nutrition":{"calories":"250"}}`

func (f *fakeModels) take() []modelCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := f.calls
	f.calls = nil
	return calls
}

func newFakeModels(t *testing.T) *fakeModels {
	t.Helper()
	f := &fakeModels{}
	chat := func(content string) string {
		raw, _ := json.Marshal(obj{"choices": []obj{{"finish_reason": "stop", "message": obj{"role": "assistant", "content": content}}}})
		return string(raw)
	}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := modelCall{Path: r.URL.Path}
		if strings.HasSuffix(r.URL.Path, "/audio/transcriptions") {
			_ = r.ParseMultipartForm(1 << 20)
			call.Model = r.FormValue("model")
			if file, h, err := r.FormFile("file"); err == nil {
				data, _ := io.ReadAll(file)
				call.File, call.FileName = string(data), h.Filename
			}
		} else {
			var body struct {
				Model    string
				Messages []struct {
					Role    string
					Content json.RawMessage
				}
				ResponseFormat struct {
					JSONSchema struct{ Name string } `json:"json_schema"`
				} `json:"response_format"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			call.Model, call.Schema = body.Model, body.ResponseFormat.JSONSchema.Name
			for _, m := range body.Messages {
				var text string
				if json.Unmarshal(m.Content, &text) != nil {
					var parts []struct {
						Type, Text string
						ImageURL   struct{ URL string } `json:"image_url"`
					}
					_ = json.Unmarshal(m.Content, &parts)
					for _, p := range parts {
						text += p.Text
						if _, data, ok := strings.Cut(p.ImageURL.URL, ";base64,"); ok {
							img, _ := base64.StdEncoding.DecodeString(data)
							call.Images = append(call.Images, img)
						}
					}
				}
				if m.Role == "system" {
					call.System = text
				} else {
					call.User = text
				}
			}
		}
		f.mu.Lock()
		f.calls = append(f.calls, call)
		gate := f.gate
		limited := false
		if call.Schema == "recipe" && f.limited > 0 {
			f.limited--
			limited = true
		}
		f.mu.Unlock()
		if gate != nil {
			select {
			case <-gate:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case limited:
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"slow down"}`)
		case call.Path == "/v1/audio/transcriptions":
			_, _ = io.WriteString(w, `{"text":"first we mix the flour and the eggs then we fry each pancake"}`)
		case strings.Contains(call.User, "THE MODEL IS BROKEN"):
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"the secret name of the host is gpu-7.internal"}`)
		case call.Schema == "source":
			_, _ = io.WriteString(w, chat(`{"contains_recipe":true,"content":"# Pancakes from a photo\n250 g flour\n3 eggs"}`))
		case call.Schema == "ingredients":
			n := strings.Count(call.User, "\n")
			items := make([]string, n)
			for i := range items {
				items[i] = `{"quantity":null,"unit":null,"food":null,"note":"a line"}`
			}
			if n == 3 {
				items = []string{
					`{"quantity":250,"unit":"grammes","food":"farine","note":"tamisée"}`,
					`{"quantity":3,"unit":null,"food":"oeufs","note":null}`,
					`{"quantity":null,"unit":null,"food":null,"note":"sel"}`,
				}
			}
			_, _ = io.WriteString(w, chat(`{"ingredients":[`+strings.Join(items, ",")+`]}`))
		case strings.Contains(call.User, "nothing"), strings.Contains(call.User, "NO RECIPE HERE"):
			_, _ = io.WriteString(w, chat(`{"name":"","ingredients":[],"instructions":[],"notes":[]}`))
		case strings.Contains(call.User, "NO NAME"):
			_, _ = io.WriteString(w, chat(strings.Replace(modelPancakes, `"name":"Pancakes"`, `"name":""`, 1)))
		default:
			_, _ = io.WriteString(w, chat(modelPancakes))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

// fakeVideos is a program that stands in for yt-dlp. The path of the
// address selects what it does. thumbnail is the address of the picture
// of each video.
func fakeVideos(t *testing.T, thumbnail string) *video.Reader {
	t.Helper()
	path := filepath.Join(t.TempDir(), "yt-dlp")
	script := `#!/bin/sh
for last; do :; done
info=no
for a; do [ "$a" = "--skip-download" ] && info=yes; done
case "$last" in
*/broken) echo "ERROR: Sign in to confirm that you are not a bot" >&2; exit 1 ;;
esac
if [ "$info" = yes ]; then
  case "$last" in
  */long) echo '{"title": "A day of cooking", "duration": 9000}' > video.info.json ;;
  */caption) printf '{"title": "NO NAME", "description": "%s"}' "$(printf 'Mix 250 g flour and 3 eggs, then fry. %.0s' 1 2 3 4 5 6 7 8)" > video.info.json ;;
  *) echo '{"title": "Pancakes in 5 minutes", "description": "My favourite.", "thumbnail": "` + thumbnail + `"}' > video.info.json ;;
  esac
  case "$last" in
  */subs) printf 'WEBVTT\n\n00:00:00.000 --> 00:00:02.000\nmix the flour with the eggs\n' > video.en.vtt ;;
  esac
else
  case "$last" in
  */speech) printf 'the sound of the video' > audio.m4a ;;
  esac
fi
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return video.NewWithProgram(path, "")
}

type namedFile struct {
	Name string
	Data []byte
}

// uploadFiles sends a multipart form with the files in the field "files".
func (c *client) uploadFiles(path string, files []namedFile, out any) int {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, f := range files {
		part, _ := form.CreateFormFile("files", f.Name)
		_, _ = part.Write(f.Data)
	}
	_ = form.Close()
	req, _ := http.NewRequest("POST", c.base+path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("POST %s: decode %q: %v", path, raw, err)
		}
	}
	return res.StatusCode
}

type importOptions struct {
	AIPages, Photos, Videos, VideoSpeech bool
	MaxPhotos                            int
	Documents                            []string
}

const (
	batches = "/api/v1/recipes/import/batches"
	uploads = "/api/v1/recipes/import/uploads"
)

func TestAIImportsWithoutAModel(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	var can importOptions
	admin.want(200, "GET", "/api/v1/recipes/import/options", nil, &can)
	if can.AIPages || can.Photos || can.Videos || can.VideoSpeech || len(can.Documents) != 0 || can.Documents == nil {
		t.Fatalf("options: %+v", can)
	}
	newClient(t, e.url).want(401, "GET", "/api/v1/recipes/import/options", nil, nil)
	admin.want(409, "POST", batches, obj{"urls": []string{"https://example.com/a"}, "useAI": true}, nil)
	admin.want(409, "POST", batches, obj{"urls": []string{"https://example.com/a"}, "source": "videos"}, nil)
	if got := admin.uploadFiles(uploads, []namedFile{{"notes.txt", []byte("250 g flour and 3 eggs, mix and fry")}}, nil); got != 409 {
		t.Errorf("a document: status %d", got)
	}
	if got := admin.uploadFiles(uploads, []namedFile{{"page.jpg", testJPEG(t, 100, 100)}}, nil); got != 409 {
		t.Errorf("a photo: status %d", got)
	}
	admin.want(409, "POST", "/api/v1/ingredients/parse", obj{"lines": []string{"1 egg"}, "reader": "ai"}, nil)
	// The reader with rules works without a model.
	admin.want(200, "POST", "/api/v1/ingredients/parse", obj{"lines": []string{"1 egg"}, "reader": "rules"}, nil)
	// A batch without useAI is as before.
	var b importBatch
	admin.want(202, "POST", batches, obj{"urls": []string{"not an address"}}, &b)
	if b.UseAI || b.Items[0].Kind != "url" || b.Items[0].Files == nil {
		t.Errorf("batch: %+v", b)
	}
}

func TestAIImports(t *testing.T) {
	models := newFakeModels(t)
	aiClient, err := ai.New(ai.Config{
		Text:    ai.Provider{BaseURL: models.URL + "/v1", APIKey: "key", Model: "text-model"},
		Image:   ai.Provider{BaseURL: models.URL + "/v1", APIKey: "key", Model: "image-model"},
		Audio:   ai.Provider{BaseURL: models.URL + "/v1", APIKey: "key", Model: "audio-model"},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	web, hits := site(t)
	e := newEnvWith(t, true, aiClient, fakeVideos(t, web.URL+"/img/soup.jpg"))
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // the same household, cannot organize
	eve := newClient(t, e.url)        // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)

	_, vipsErr := exec.LookPath("vipsthumbnail")
	hasVips := vipsErr == nil
	if !hasVips && os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
		t.Fatal("vipsthumbnail is not installed")
	}
	_, pdfErr := exec.LookPath("pdftotext")
	_, ppmErr := exec.LookPath("pdftoppm")
	hasPDF := pdfErr == nil && ppmErr == nil
	if !hasPDF && os.Getenv("MEALIE_REQUIRE_PDFTOTEXT") != "" {
		t.Fatal("pdftotext and pdftoppm are not installed")
	}

	wait := func(c *client, id string) importBatch {
		t.Helper()
		var b importBatch
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			c.want(200, "GET", batches+"/"+id, nil, &b)
			if b.Finished {
				return b
			}
		}
		t.Fatalf("the batch did not finish: %v", b.show())
		return b
	}
	same := func(t *testing.T, got, want []string) {
		t.Helper()
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	// noFiles reports whether the folder of uploaded files is empty.
	noFiles := func(t *testing.T) {
		t.Helper()
		entries, err := os.ReadDir(filepath.Join(e.dataDir, "imports"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("%d folders of uploaded files are left", len(entries))
		}
	}
	doc := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "doctext", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	t.Run("options", func(t *testing.T) {
		var can importOptions
		ann.want(200, "GET", "/api/v1/recipes/import/options", nil, &can)
		if !can.AIPages || can.Photos != hasVips || !can.Videos || !can.VideoSpeech || can.MaxPhotos != 10 {
			t.Fatalf("options: %+v", can)
		}
		list := strings.Join(can.Documents, ",")
		if !strings.Contains(list, "docx") || !strings.Contains(list, "txt") || strings.Contains(list, "pdf") != (pdfErr == nil) {
			t.Errorf("documents: %s", list)
		}
	})

	t.Run("photos", func(t *testing.T) {
		if !hasVips {
			t.Skip("vipsthumbnail is not installed")
		}
		models.take()
		var b importBatch
		if got := ann.uploadFiles(uploads, []namedFile{{"IMG 0001.JPG", testJPEG(t, 3000, 2000)}, {"../../etc/page two.jpg", testJPEG(t, 400, 300)}}, &b); got != 202 {
			t.Fatalf("status %d", got)
		}
		if b.Total != 1 || !b.UseAI || b.Items[0].Kind != "images" || b.Items[0].URL != "" || len(b.Items[0].Files) != 2 {
			t.Fatalf("new batch: %+v", b)
		}
		if names := b.Items[0].Files; names[0] != "IMG 0001.JPG" || strings.ContainsAny(names[1], `/\`) {
			t.Errorf("file names: %q", names)
		}
		done := wait(ann, b.ID)
		same(t, done.show(), []string{"done  0 Pancakes [made_by_ai]"})
		var r recipe
		ann.want(200, "GET", "/api/v1/recipes/"+done.Items[0].Recipe.ID, nil, &r)
		if r.Description != "Thin ones." || r.Servings != 4 || r.TotalSeconds == nil || *r.TotalSeconds != 1800 || r.TotalTime != "" || !r.CanDelete {
			t.Errorf("recipe: %+v", r)
		}
		if len(r.Ingredients) != 2 || r.Ingredients[0].Title != "Batter" || r.Ingredients[0].Note != "250 g flour" || r.Ingredients[0].OriginalText != "250 g flour" {
			t.Errorf("ingredients: %+v", r.Ingredients)
		}
		if len(r.Instructions) != 2 || len(r.Notes) != 1 || r.Nutrition["calories"] != "250" || r.Image != nil {
			t.Errorf("steps %d, notes %d, nutrition %v, image %v", len(r.Instructions), len(r.Notes), r.Nutrition, r.Image)
		}
		calls := models.take()
		if len(calls) != 2 {
			t.Fatalf("%d requests to the provider", len(calls))
		}
		// First the image model reads the photos, then the text model makes the recipe from what it read.
		if c := calls[0]; c.Model != "image-model" || c.Schema != "source" || len(c.Images) != 2 || !strings.Contains(c.User, "2 attached images") {
			t.Fatalf("first request: model %s, schema %s, %d images, %q", c.Model, c.Schema, len(c.Images), c.User)
		}
		// The model gets a smaller JPEG without the data of the camera.
		cfg, format, err := image.DecodeConfig(bytes.NewReader(calls[0].Images[0]))
		if err != nil || format != "jpeg" || cfg.Width != 2048 || cfg.Height != 1365 {
			t.Errorf("the first picture for the model: %s %dx%d, %v", format, cfg.Width, cfg.Height, err)
		}
		if c := calls[1]; c.Model != "text-model" || c.Schema != "recipe" || c.User != "# Pancakes from a photo\n250 g flour\n3 eggs" {
			t.Errorf("second request: %+v", c)
		}
		noFiles(t)
		// The batch is in the list of the household, and not in the list of another group.
		var list struct{ Items []importBatch }
		admin.want(200, "GET", batches, nil, &list)
		if len(list.Items) != 1 || list.Items[0].ID != b.ID || !list.Items[0].UseAI {
			t.Errorf("list: %+v", list.Items)
		}
		eve.want(404, "GET", batches+"/"+b.ID, nil, nil)
	})

	t.Run("documents", func(t *testing.T) {
		models.take()
		var b importBatch
		if got := admin.uploadFiles(uploads, []namedFile{{"Grandma's pancakes.docx", doc("pancakes.docx")}}, &b); got != 202 {
			t.Fatalf("status %d", got)
		}
		if b.Items[0].Kind != "document" || b.Items[0].Files[0] != "Grandma's pancakes.docx" {
			t.Fatalf("new batch: %+v", b.Items[0])
		}
		same(t, wait(admin, b.ID).show(), []string{"done  0 Pancakes [made_by_ai]"})
		calls := models.take()
		if len(calls) != 1 || calls[0].Model != "text-model" || !strings.Contains(calls[0].User, "Grandma's Pancakes") || !strings.Contains(calls[0].User, "250 g flour") {
			t.Fatalf("requests: %+v", calls)
		}

		// A document without a recipe, and a model that gives no name.
		admin.uploadFiles(uploads, []namedFile{{"list.txt", []byte("NO RECIPE HERE, only a list of things to buy for the garden")}}, &b)
		same(t, wait(admin, b.ID).show(), []string{"failed no_recipe 0  []"})
		admin.uploadFiles(uploads, []namedFile{{"Sunday treat.md", []byte("NO NAME\n\n250 g flour, 3 eggs. Mix and fry.")}}, &b)
		same(t, wait(admin, b.ID).show(), []string{"done  0 Sunday treat [made_by_ai]"})
		// A file that is not what its name says.
		admin.uploadFiles(uploads, []namedFile{{"fake.docx", []byte("this is not a zip file, so it is not a DOCX file")}}, &b)
		same(t, wait(admin, b.ID).show(), []string{"failed bad_file 0  []"})
		noFiles(t)
	})

	t.Run("a PDF without text goes to the image model", func(t *testing.T) {
		if !hasPDF {
			t.Skip("pdftotext and pdftoppm are not installed")
		}
		models.take()
		var b importBatch
		if got := admin.uploadFiles(uploads, []namedFile{{"scan.pdf", doc("scan.pdf")}}, &b); got != 202 {
			t.Fatalf("status %d", got)
		}
		same(t, wait(admin, b.ID).show(), []string{"done  0 Pancakes [made_by_ai]"})
		calls := models.take()
		if len(calls) != 2 || calls[0].Model != "image-model" || len(calls[0].Images) != 1 {
			t.Fatalf("requests: %d, first %s with %d images", len(calls), calls[0].Model, len(calls[0].Images))
		}
		if _, format, err := image.DecodeConfig(bytes.NewReader(calls[0].Images[0])); err != nil || format != "jpeg" {
			t.Errorf("the picture of the page: %s, %v", format, err)
		}
		// A PDF with text goes to the text model only.
		admin.uploadFiles(uploads, []namedFile{{"pancakes.pdf", doc("pancakes.pdf")}}, &b)
		same(t, wait(admin, b.ID).show(), []string{"done  0 Pancakes [made_by_ai]"})
		if calls := models.take(); len(calls) != 1 || calls[0].Model != "text-model" || !strings.Contains(calls[0].User, "Fry each pancake for 2 minutes.") {
			t.Fatalf("requests: %+v", calls)
		}
	})

	t.Run("refused uploads", func(t *testing.T) {
		jpg := testJPEG(t, 50, 50)
		cases := []struct {
			name  string
			files []namedFile
			want  int
		}{
			{"no file", nil, 422},
			{"a photo and a document", []namedFile{{"a.jpg", jpg}, {"b.txt", []byte("250 g flour and 3 eggs, mix and fry")}}, 422},
			{"two documents", []namedFile{{"a.txt", []byte("one")}, {"b.txt", []byte("two")}}, 422},
			{"a program", []namedFile{{"setup.exe", []byte("MZ\x90\x00")}}, 422},
			{"a zip file", []namedFile{{"recipes.zip", []byte("PK\x03\x04")}}, 422},
		}
		if hasVips {
			eleven := make([]namedFile, 11)
			for i := range eleven {
				eleven[i] = namedFile{fmt.Sprintf("%d.jpg", i), jpg}
			}
			cases = append(cases, struct {
				name  string
				files []namedFile
				want  int
			}{"eleven photos", eleven, 422})
		}
		for _, c := range cases {
			if got := admin.uploadFiles(uploads, c.files, nil); got != c.want {
				t.Errorf("%s: status %d, want %d", c.name, got, c.want)
			}
		}
		if got := newClient(t, e.url).uploadFiles(uploads, []namedFile{{"a.txt", []byte("x")}}, nil); got != 401 {
			t.Errorf("not signed in: status %d", got)
		}
		noFiles(t)
	})

	t.Run("pages without recipe data", func(t *testing.T) {
		models.take()
		before := hits.Load()
		var b importBatch
		admin.want(202, "POST", batches, obj{"useAI": true, "urls": []string{
			web.URL + "/soup",       // recipe data: no model
			web.URL + "/title-only", // a title and no recipe
			web.URL + "/empty",      // the model finds nothing
			web.URL + "/forbidden",
		}}, &b)
		if !b.UseAI || b.Items[0].Kind != "url" {
			t.Fatalf("new batch: %+v", b)
		}
		done := wait(admin, b.ID)
		same(t, done.show(), []string{
			"done  0 Tomato Soup []",
			"done  0 Pancakes [made_by_ai]",
			"failed no_recipe 0  []",
			"failed fetch_failed 403  []",
		})
		calls := models.take()
		if len(calls) != 2 {
			t.Fatalf("%d requests to the provider, want 2: %+v", len(calls), calls)
		}
		for _, c := range calls {
			if c.Model != "text-model" || c.Schema != "recipe" || !strings.HasPrefix(c.User, "Source URL: "+web.URL) {
				t.Errorf("request: %+v", c)
			}
		}
		var r recipe
		admin.want(200, "GET", "/api/v1/recipes/"+done.Items[1].Recipe.ID, nil, &r)
		if r.SourceURL != web.URL+"/title-only" || len(r.Ingredients) != 2 {
			t.Errorf("recipe: %+v", r)
		}
		if n := hits.Load() - before; n != 1 {
			t.Errorf("the site got %d requests for pages with recipe data, want 1", n)
		}
	})

	t.Run("videos", func(t *testing.T) {
		models.take()
		// The addresses are on this machine, which the test server may
		// open. The stand-in for yt-dlp opens nothing.
		const host = "http://127.0.0.1:9"
		var b importBatch
		admin.want(202, "POST", batches, obj{"source": "videos", "urls": []string{
			host + "/subs",
			host + "/speech",
			host + "/silent",
			host + "/caption",
			host + "/long",
			host + "/broken",
			"http://169.254.169.254/video",
			"not an address",
		}}, &b)
		if !b.UseAI || b.Items[0].Kind != "video" || b.Items[7].Error != "bad_url" {
			t.Fatalf("new batch: %+v", b)
		}
		done := wait(admin, b.ID)
		// Without the libvips tools the server cannot save the picture of a video.
		made := "done  0 Pancakes [made_by_ai]"
		if !hasVips {
			made = "done  0 Pancakes [made_by_ai image_failed]"
		}
		same(t, done.show(), []string{
			made,
			made,
			"failed video_no_text 0  []",
			"done  0 NO NAME [made_by_ai]",
			"failed video_too_long 0  []",
			"failed video_failed 0  []",
			"failed blocked 0  []",
			"failed bad_url 0  []",
		})
		var r recipe
		admin.want(200, "GET", "/api/v1/recipes/"+done.Items[0].Recipe.ID, nil, &r)
		// The picture of the video is the picture of the recipe.
		if r.SourceURL != host+"/subs" || (hasVips && r.Image == nil) {
			t.Errorf("source %q, image %v", r.SourceURL, r.Image)
		}
		var speech, recipes []modelCall
		for _, c := range models.take() {
			if c.Path == "/v1/audio/transcriptions" {
				speech = append(speech, c)
			} else {
				recipes = append(recipes, c)
			}
		}
		// Only the videos without subtitles go to the speech model: speech, silent and caption.
		// Of those, only one has sound.
		if len(speech) != 1 || speech[0].Model != "audio-model" || speech[0].File != "the sound of the video" || speech[0].FileName != "audio.m4a" {
			t.Errorf("speech requests: %+v", speech)
		}
		if len(recipes) != 3 {
			t.Fatalf("%d recipe requests, want 3", len(recipes))
		}
		byText := func(part string) *modelCall {
			for i := range recipes {
				if strings.Contains(recipes[i].User, part) {
					return &recipes[i]
				}
			}
			t.Fatalf("no recipe request with %q", part)
			return nil
		}
		if c := byText("mix the flour with the eggs"); !strings.Contains(c.User, "Title: Pancakes in 5 minutes") || !strings.Contains(c.System, "The source is a video") {
			t.Errorf("the video with subtitles: %q", c.User)
		}
		byText("first we mix the flour and the eggs then we fry each pancake")
		if c := byText("(The video has no transcript.)"); !strings.Contains(c.User, "Mix 250 g flour and 3 eggs") {
			t.Errorf("the video with a recipe in its description: %q", c.User)
		}
	})

	t.Run("the provider has a limit, and then answers", func(t *testing.T) {
		models.take()
		models.mu.Lock()
		models.limited = 1
		models.mu.Unlock()
		var b importBatch
		admin.uploadFiles(uploads, []namedFile{{"pancakes.txt", []byte("Pancakes: 250 g flour, 3 eggs. Mix and fry.")}}, &b)
		same(t, wait(admin, b.ID).show(), []string{"done  0 Pancakes [made_by_ai]"})
		if calls := models.take(); len(calls) != 2 {
			t.Errorf("%d requests, want 2", len(calls))
		}
		noFiles(t)
	})

	t.Run("the provider fails", func(t *testing.T) {
		var b importBatch
		admin.uploadFiles(uploads, []namedFile{{"x.txt", []byte("THE MODEL IS BROKEN, so this text gets status 500")}}, &b)
		done := wait(admin, b.ID)
		same(t, done.show(), []string{"failed ai_failed 500  []"})
		// The answer of the provider does not go to the person.
		res, body := admin.fetch(batches+"/"+b.ID, nil)
		if res.StatusCode != 200 || strings.Contains(string(body), "gpu-7") {
			t.Errorf("the batch: %s", body)
		}
		noFiles(t)
	})

	t.Run("delete while the model works", func(t *testing.T) {
		gate := make(chan struct{})
		models.mu.Lock()
		models.gate = gate
		models.mu.Unlock()
		defer func() {
			models.mu.Lock()
			models.gate = nil
			models.mu.Unlock()
		}()
		var b importBatch
		admin.uploadFiles(uploads, []namedFile{{"slow.txt", []byte("Pancakes: 250 g flour, 3 eggs. Mix and fry.")}}, &b)
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			admin.want(200, "GET", batches+"/"+b.ID, nil, &b)
			if b.Items[0].Status == "running" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the item did not start: %v", b.show())
			}
		}
		if entries, _ := os.ReadDir(filepath.Join(e.dataDir, "imports")); len(entries) != 1 {
			t.Fatalf("%d folders of uploaded files while the item runs", len(entries))
		}
		admin.want(204, "DELETE", batches+"/"+b.ID, nil, nil)
		noFiles(t)
		close(gate)
		admin.want(404, "GET", batches+"/"+b.ID, nil, nil)
	})

	t.Run("ingredient lines", func(t *testing.T) {
		admin.want(201, "POST", "/api/v1/units", obj{"name": "gram", "pluralName": "grams", "abbreviation": "g", "aliases": []string{"grammes"}}, nil)
		admin.want(201, "POST", "/api/v1/foods", obj{"name": "flour", "aliases": []string{"farine"}}, nil)
		models.take()
		var out struct {
			Items []struct {
				Input              string
				Quantity           *float64
				Unit, Food         *struct{ Name string }
				UnitText, FoodText string
				Note               string
			}
		}
		lines := []string{"250 grammes de farine tamisée", "3 oeufs", "sel"}
		ann.want(200, "POST", "/api/v1/ingredients/parse", obj{"reader": "ai", "lines": lines}, &out)
		if len(out.Items) != 3 {
			t.Fatalf("%d items", len(out.Items))
		}
		// The model read the line. The server found the unit and the food of the group by their aliases.
		if i := out.Items[0]; i.Input != lines[0] || i.Quantity == nil || *i.Quantity != 250 || i.Unit == nil || i.Unit.Name != "gram" ||
			i.Food == nil || i.Food.Name != "flour" || i.Note != "tamisée" || i.UnitText != "grammes" || i.FoodText != "farine" {
			t.Errorf("first line: %+v", i)
		}
		if i := out.Items[1]; i.Quantity == nil || *i.Quantity != 3 || i.Unit != nil || i.Food != nil || i.FoodText != "oeufs" {
			t.Errorf("second line: %+v", i)
		}
		if i := out.Items[2]; i.Quantity != nil || i.Food != nil || i.Note != "sel" {
			t.Errorf("third line: %+v", i)
		}
		calls := models.take()
		if len(calls) != 1 || calls[0].Schema != "ingredients" || calls[0].User != "1. 250 grammes de farine tamisée\n2. 3 oeufs\n3. sel\n" {
			t.Errorf("requests: %+v", calls)
		}
		// A provider that fails gives 502 without its answer.
		res := ann.call("POST", "/api/v1/ingredients/parse", obj{"reader": "ai", "lines": []string{"THE MODEL IS BROKEN"}}, nil)
		if res != 502 {
			t.Errorf("a provider that fails: status %d", res)
		}
	})
}
