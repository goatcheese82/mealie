package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// upload sends a multipart form with one file and decodes the JSON response.
func (c *client) upload(method, path string, fields map[string]string, fileName string, data []byte, out any) int {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = form.WriteField(k, v)
	}
	if fileName != "" {
		part, _ := form.CreateFormFile("file", fileName)
		_, _ = part.Write(data)
	}
	_ = form.Close()
	req, _ := http.NewRequest(method, c.base+path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	return res.StatusCode
}

// fetch gets a file and returns the response with its body read.
func (c *client) fetch(path string, header map[string]string) (*http.Response, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.base+path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res, data
}

func testJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type mediaRecipe struct {
	ID, Slug string
	Image    *struct{ Original, Medium, Small string }
	Assets   []struct {
		ID, Name, FileName, ContentType, URL string
		SizeBytes                            int64
	}
}

func TestRecipeMedia(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann")
	bob, _ := e.join(t, admin, "bob")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	anon := newClient(t, e.url)

	var soup mediaRecipe
	ann.want(201, "POST", "/api/v1/recipes", obj{"name": "Soup"}, &soup)
	base := "/api/v1/recipes/" + soup.ID
	if soup.Image != nil || soup.Assets == nil {
		t.Fatalf("new recipe: %+v", soup)
	}
	// Bob cannot edit a locked recipe that Ann owns.
	var locked mediaRecipe
	ann.want(201, "POST", "/api/v1/recipes", obj{"name": "Locked", "settings": obj{
		"public": true, "showNutrition": false, "showAssets": false, "landscapeView": false, "disableComments": false, "locked": true,
	}}, &locked)

	t.Run("assets", func(t *testing.T) {
		pdf := []byte("%PDF-1.7 the card")
		var card struct {
			ID, Name, FileName, ContentType, URL string
			SizeBytes                            int64
		}
		if got := ann.upload("POST", base+"/assets", map[string]string{"name": " Recipe card "}, "../Card (final).PDF", pdf, &card); got != 201 {
			t.Fatalf("upload: %d", got)
		}
		if card.Name != "Recipe card" || card.FileName != "Card (final).PDF" || card.ContentType != "application/pdf" ||
			card.SizeBytes != int64(len(pdf)) || card.URL != base+"/assets/"+card.ID {
			t.Fatalf("asset: %+v", card)
		}
		// Without a name, the file name is the name. A page is never sent as a page.
		var page struct{ ID, Name, ContentType, URL string }
		if got := bob.upload("POST", base+"/assets", nil, "notes.html", []byte("<script>alert(1)</script>"), &page); got != 201 {
			t.Fatalf("upload html: %d", got)
		}
		if page.Name != "notes" || page.ContentType != "application/octet-stream" {
			t.Fatalf("html asset: %+v", page)
		}
		var photo struct{ ID, URL string }
		if got := ann.upload("POST", base+"/assets", nil, "step.jpg", testJPEG(t, 20, 20), &photo); got != 201 {
			t.Fatalf("upload photo: %d", got)
		}

		var got mediaRecipe
		eve.want(404, "GET", base, nil, nil)
		admin.want(200, "GET", base, nil, &got)
		if len(got.Assets) != 3 || got.Assets[0].ID != card.ID || got.Assets[1].Name != "notes" {
			t.Fatalf("assets on the recipe: %+v", got.Assets)
		}

		res, data := admin.fetch(card.URL, nil)
		if res.StatusCode != 200 || !bytes.Equal(data, pdf) || res.Header.Get("Content-Type") != "application/pdf" ||
			res.Header.Get("Content-Disposition") != `attachment; filename="Card (final).PDF"` ||
			res.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("download: %d %v %q", res.StatusCode, res.Header, data)
		}
		res, _ = admin.fetch(page.URL, nil)
		if res.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
			t.Fatalf("html download: %v", res.Header)
		}
		res, _ = admin.fetch(photo.URL, nil)
		if res.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline") {
			t.Fatalf("photo download: %v", res.Header)
		}
		// A part of the file, and the version the client already has.
		res, data = admin.fetch(card.URL, map[string]string{"Range": "bytes=0-3"})
		if res.StatusCode != 206 || string(data) != "%PDF" {
			t.Fatalf("range: %d %q", res.StatusCode, data)
		}
		res, _ = admin.fetch(card.URL, map[string]string{"If-None-Match": res.Header.Get("ETag")})
		if res.StatusCode != 304 {
			t.Fatalf("etag: %d", res.StatusCode)
		}

		// Who can read and write.
		for name, c := range map[string]*client{"another group": eve, "signed out": anon} {
			if res, _ := c.fetch(card.URL, nil); res.StatusCode != 404 && res.StatusCode != 401 {
				t.Fatalf("%s reads the asset: %d", name, res.StatusCode)
			}
		}
		if got := eve.upload("POST", base+"/assets", nil, "x.txt", []byte("x"), nil); got != 404 {
			t.Fatalf("other group uploads: %d", got)
		}
		if got := anon.upload("POST", base+"/assets", nil, "x.txt", []byte("x"), nil); got != 401 {
			t.Fatalf("signed out uploads: %d", got)
		}
		if got := bob.upload("POST", "/api/v1/recipes/"+locked.ID+"/assets", nil, "x.txt", []byte("x"), nil); got != 403 {
			t.Fatalf("upload to a locked recipe: %d", got)
		}
		if got := ann.upload("POST", base+"/assets", map[string]string{"name": "no file"}, "", nil, nil); got != 422 {
			t.Fatalf("upload without a file: %d", got)
		}
		// The asset of one recipe is not an asset of another.
		admin.want(404, "DELETE", "/api/v1/recipes/"+locked.ID+"/assets/"+card.ID, nil, nil)
		eve.want(404, "DELETE", card.URL, nil, nil)

		bob.want(204, "DELETE", page.URL, nil, nil)
		bob.want(404, "DELETE", page.URL, nil, nil)
		if res, _ := admin.fetch(page.URL, nil); res.StatusCode != 404 {
			t.Fatalf("deleted asset: %d", res.StatusCode)
		}
	})

	t.Run("image", func(t *testing.T) {
		if _, err := exec.LookPath("vipsthumbnail"); err != nil {
			if got := ann.upload("PUT", base+"/image", nil, "soup.jpg", testJPEG(t, 50, 50), nil); got != 503 {
				t.Fatalf("upload without the libvips tools: %d", got)
			}
			if os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
				t.Fatal("vipsthumbnail is not installed")
			}
			t.Skip("vipsthumbnail is not installed")
		}
		var img struct{ Original, Medium, Small string }
		if got := ann.upload("PUT", base+"/image", nil, "soup.jpg", testJPEG(t, 1600, 800), &img); got != 200 {
			t.Fatalf("upload: %d", got)
		}
		if !strings.HasPrefix(img.Small, base+"/images/small.webp?v=") {
			t.Fatalf("addresses: %+v", img)
		}
		var got mediaRecipe
		bob.want(200, "GET", base, nil, &got)
		if got.Image == nil || got.Image.Small != img.Small || got.Image.Original != img.Original {
			t.Fatalf("image on the recipe: %+v", got.Image)
		}
		var list struct{ Items []mediaRecipe }
		bob.want(200, "GET", "/api/v1/recipes?q=soup", nil, &list)
		if len(list.Items) != 1 || list.Items[0].Image == nil || list.Items[0].Image.Small != img.Small {
			t.Fatalf("image in the list: %+v", list.Items)
		}

		res, data := bob.fetch(img.Small, nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || string(data[8:12]) != "WEBP" ||
			!strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
			t.Fatalf("small: %d %v", res.StatusCode, res.Header)
		}
		_, medium := bob.fetch(img.Medium, nil)
		_, original := bob.fetch(img.Original, nil)
		if !(len(data) < len(medium) && len(medium) < len(original)) {
			t.Fatalf("sizes: %d %d %d", len(data), len(medium), len(original))
		}
		// Without the version, the browser must ask again.
		res, _ = bob.fetch(base+"/images/small.webp", nil)
		if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "private, no-cache" {
			t.Fatalf("no version: %d %v", res.StatusCode, res.Header)
		}
		res, _ = bob.fetch(base+"/images/small.webp", map[string]string{"If-None-Match": res.Header.Get("ETag")})
		if res.StatusCode != 304 {
			t.Fatalf("etag: %d", res.StatusCode)
		}
		for name, path := range map[string]string{"size": "/images/huge.webp", "format": "/images/small.jpg"} {
			if res, _ := bob.fetch(base+path, nil); res.StatusCode != 422 && res.StatusCode != 404 {
				t.Fatalf("unknown %s: %d", name, res.StatusCode)
			}
		}
		if res, _ := eve.fetch(img.Small, nil); res.StatusCode != 404 {
			t.Fatalf("another group reads the image: %d", res.StatusCode)
		}
		if res, _ := anon.fetch(img.Small, nil); res.StatusCode != 401 {
			t.Fatalf("signed out reads the image: %d", res.StatusCode)
		}
		if res, _ := bob.fetch("/api/v1/recipes/"+locked.ID+"/images/small.webp", nil); res.StatusCode != 404 {
			t.Fatalf("recipe without an image: %d", res.StatusCode)
		}

		// A new upload changes the addresses. A bad one changes nothing.
		var second struct{ Small string }
		if got := bob.upload("PUT", base+"/image", nil, "new.jpg", testJPEG(t, 300, 300), &second); got != 200 {
			t.Fatalf("second upload: %d", got)
		}
		if second.Small == img.Small {
			t.Fatal("the address did not change")
		}
		for name, file := range map[string][]byte{"text": []byte("soup"), "svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)} {
			if got := ann.upload("PUT", base+"/image", nil, "soup.jpg", file, nil); got != 422 {
				t.Fatalf("upload %s: %d", name, got)
			}
		}
		if got := ann.upload("PUT", base+"/image", nil, "", nil, nil); got != 422 {
			t.Fatalf("upload without a file: %d", got)
		}
		if got := ann.upload("PUT", base+"/image", nil, "big.jpg", make([]byte, 21<<20), nil); got != 413 {
			t.Fatalf("upload over the limit: %d", got)
		}
		if res, _ := bob.fetch(second.Small, nil); res.StatusCode != 200 {
			t.Fatalf("image after bad uploads: %d", res.StatusCode)
		}

		// Who can write.
		if got := eve.upload("PUT", base+"/image", nil, "x.jpg", testJPEG(t, 10, 10), nil); got != 404 {
			t.Fatalf("other group uploads: %d", got)
		}
		if got := bob.upload("PUT", "/api/v1/recipes/"+locked.ID+"/image", nil, "x.jpg", testJPEG(t, 10, 10), nil); got != 403 {
			t.Fatalf("upload to a locked recipe: %d", got)
		}
		bob.want(403, "DELETE", "/api/v1/recipes/"+locked.ID+"/image", nil, nil)
		eve.want(404, "DELETE", base+"/image", nil, nil)

		// A recipe save keeps the image.
		ann.want(200, "PUT", base, obj{"name": "Soup"}, &got)
		if got.Image == nil || got.Image.Small != second.Small {
			t.Fatalf("image after a save: %+v", got.Image)
		}

		bob.want(204, "DELETE", base+"/image", nil, nil)
		bob.want(204, "DELETE", base+"/image", nil, nil)
		var gone mediaRecipe
		bob.want(200, "GET", base, nil, &gone)
		if gone.Image != nil {
			t.Fatalf("image after delete: %+v", gone.Image)
		}
		if res, _ := bob.fetch(second.Small, nil); res.StatusCode != 404 {
			t.Fatalf("deleted image: %d", res.StatusCode)
		}
	})

	t.Run("deleting the recipe deletes its files", func(t *testing.T) {
		dir := filepath.Join(e.dataDir, "recipes", soup.ID)
		if _, err := os.Stat(filepath.Join(dir, "assets")); err != nil {
			t.Fatalf("asset folder: %v", err)
		}
		ann.want(204, "DELETE", base, nil, nil)
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("recipe folder after delete: %v", err)
		}
	})
}
