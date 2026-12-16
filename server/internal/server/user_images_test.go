package server

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestUserImages(t *testing.T) {
	e := newEnv(t, true)
	ben, benMe := e.setup(t, "ben")
	ann, annMe := e.join(t, ben, "ann")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	anon := newClient(t, e.url)

	type user struct {
		ID    string
		Image *string
	}
	var got user
	ben.want(200, "GET", "/api/v1/me", nil, &got)
	if got.Image != nil {
		t.Fatalf("a new user has the picture %q", *got.Image)
	}
	address := "/api/v1/users/" + benMe.ID + "/image.webp"
	if res, _ := ben.fetch(address, nil); res.StatusCode != 404 {
		t.Fatalf("no picture: %d", res.StatusCode)
	}
	if status := anon.upload("PUT", "/api/v1/me/image", nil, "me.jpg", testJPEG(t, 50, 50), nil); status != 401 {
		t.Fatalf("upload without a sign-in: %d", status)
	}

	if _, err := exec.LookPath("vipsthumbnail"); err != nil {
		if status := ben.upload("PUT", "/api/v1/me/image", nil, "me.jpg", testJPEG(t, 50, 50), nil); status != 503 {
			t.Fatalf("upload without the libvips tools: %d", status)
		}
		if os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
			t.Fatal("vipsthumbnail is not installed")
		}
		t.Skip("vipsthumbnail is not installed")
	}

	if status := ben.upload("PUT", "/api/v1/me/image", nil, "notes.txt", []byte("not an image"), nil); status != 422 {
		t.Fatalf("upload a text file: %d", status)
	}
	if status := ben.upload("PUT", "/api/v1/me/image", nil, "me.jpg", testJPEG(t, 900, 400), &got); status != 200 {
		t.Fatalf("upload: %d", status)
	}
	if got.ID != benMe.ID || got.Image == nil || !strings.HasPrefix(*got.Image, address+"?v=") {
		t.Fatalf("after the upload: %+v", got)
	}
	first := *got.Image
	var again user
	ben.want(200, "GET", "/api/v1/me", nil, &again)
	if again.Image == nil || *again.Image != first {
		t.Fatalf("the profile has %v, want %q", again.Image, first)
	}

	// The picture is a WebP file. With its version, a browser can keep it.
	res, data := ben.fetch(first, nil)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || len(data) < 12 || string(data[8:12]) != "WEBP" ||
		!strings.Contains(res.Header.Get("Cache-Control"), "immutable") || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("picture: %d %v", res.StatusCode, res.Header)
	}
	if res, _ := ben.fetch(address, nil); res.StatusCode != 200 || res.Header.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("picture without a version: %d %q", res.StatusCode, res.Header.Get("Cache-Control"))
	}
	if res, _ := ben.fetch(address, map[string]string{"If-None-Match": res.Header.Get("ETag")}); res.StatusCode != 304 {
		t.Fatalf("picture that the browser has: %d", res.StatusCode)
	}

	// A person of the same group sees the picture. Another group and a
	// person who is not signed in do not.
	if res, _ := ann.fetch(first, nil); res.StatusCode != 200 {
		t.Fatalf("a person of the group: %d", res.StatusCode)
	}
	if res, _ := eve.fetch(first, nil); res.StatusCode != 404 {
		t.Fatalf("a person of another group: %d", res.StatusCode)
	}
	if res, _ := anon.fetch(first, nil); res.StatusCode != 401 {
		t.Fatalf("without a sign-in: %d", res.StatusCode)
	}
	// The upload of Ben did not give Ann a picture.
	var annUser user
	ann.want(200, "GET", "/api/v1/me", nil, &annUser)
	if annUser.ID != annMe.ID || annUser.Image != nil {
		t.Fatalf("ann: %+v", annUser)
	}

	// A new picture has a new address.
	if status := ben.upload("PUT", "/api/v1/me/image", nil, "me.jpg", testJPEG(t, 300, 300), &got); status != 200 {
		t.Fatalf("second upload: %d", status)
	}
	if got.Image == nil || *got.Image == first {
		t.Fatalf("the second picture has the address of the first: %v", got.Image)
	}

	ben.want(204, "DELETE", "/api/v1/me/image", nil, nil)
	ben.want(204, "DELETE", "/api/v1/me/image", nil, nil)
	again = user{}
	ben.want(200, "GET", "/api/v1/me", nil, &again)
	if again.Image != nil {
		t.Fatalf("after the removal: %q", *again.Image)
	}
	if res, _ := ben.fetch(address, nil); res.StatusCode != 404 {
		t.Fatalf("removed picture: %d", res.StatusCode)
	}

	// The picture goes with the account.
	if status := ann.upload("PUT", "/api/v1/me/image", nil, "ann.jpg", testJPEG(t, 100, 100), nil); status != 200 {
		t.Fatalf("upload of ann: %d", status)
	}
	ben.want(204, "DELETE", "/api/v1/admin/users/"+annMe.ID, nil, nil)
	var left int
	if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM user_images").Scan(&left); err != nil || left != 0 {
		t.Fatalf("pictures after the account is gone: %d, %v", left, err)
	}
}
