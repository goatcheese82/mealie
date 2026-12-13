package mealieimport

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

var (
	// imgTag finds an HTML image and captures its address.
	imgTag = regexp.MustCompile(`(?is)<img\b[^>]*?\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)')[^>]*>`)
	// assetURL finds the Mealie address of an attached file, with or
	// without the site in front. It captures the recipe and the file name.
	// tagAddress reads the same address when it is the whole text.
	tagAddress = regexp.MustCompile(`^(?:https?://[^/\s]+)?/api/media/recipes/([0-9a-fA-F-]{32,36})/assets/([^?#]+)`)
	assetURL   = regexp.MustCompile(`(?:https?://[^/\s"'()<>]+)?/api/media/recipes/([0-9a-fA-F-]{32,36})/assets/([^\s"'()<>?#]+)`)
)

// newAddress returns the address that an imported file has here. The
// recipe and the file name come from a Mealie address.
func (b *builder) newAddress(recipeID, fileName string) (string, bool) {
	recipe, err := uuid.Parse(recipeID)
	if err != nil {
		return "", false
	}
	if name, err := url.PathUnescape(fileName); err == nil {
		fileName = name
	}
	id, ok := b.assets[assetKey{recipe: recipe, fileName: fileName}]
	if !ok {
		return "", false
	}
	return "/api/v1/recipes/" + recipe.String() + "/assets/" + id.String(), true
}

// rewrite makes a Mealie text show its images here. Mealie puts an image
// in a step as an HTML tag that points at an attached file. This server
// does not show HTML in a text, so the tag becomes a Markdown image, and
// the address of an imported file becomes its new address.
func (b *builder) rewrite(text string) string {
	if !strings.Contains(text, "<img") && !strings.Contains(text, "<IMG") && !strings.Contains(text, "/api/media/recipes/") {
		return text
	}
	text = imgTag.ReplaceAllStringFunc(text, func(tag string) string {
		m := imgTag.FindStringSubmatch(tag)
		src := strings.TrimSpace(m[1] + m[2])
		if src == "" {
			return ""
		}
		// A file name can have spaces, which the search below does not follow.
		if m := tagAddress.FindStringSubmatch(src); m != nil {
			if address, ok := b.newAddress(m[1], m[2]); ok {
				return "![](" + address + ")"
			}
		}
		if strings.ContainsAny(src, " ()") {
			src = "<" + src + ">"
		}
		return "![](" + src + ")"
	})
	return assetURL.ReplaceAllStringFunc(text, func(address string) string {
		m := assetURL.FindStringSubmatch(address)
		if address, ok := b.newAddress(m[1], m[2]); ok {
			return address
		}
		b.tally("%d images in recipe texts point at a file that is not in the backup. They do not show.")
		return address
	})
}
