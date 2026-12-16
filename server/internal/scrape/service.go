package scrape

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/safehttp"
)

const (
	// MaxPageBytes is the largest page that the server reads.
	MaxPageBytes = 10 << 20
	// maxImageBytes is the largest picture that the server downloads. It
	// is the limit of an uploaded recipe image.
	maxImageBytes = 20 << 20

	acceptPage  = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	acceptImage = "image/avif,image/webp,image/png,image/jpeg,image/*;q=0.8,*/*;q=0.5"
)

// Warning says that an import worked, but not completely.
type Warning string

const (
	// WarnNoRecipeData means the page has no ingredients and no steps that
	// the server can read. The recipe has the name, the description and
	// the picture of the page.
	WarnNoRecipeData Warning = "no_recipe_data"
	// WarnImageFailed means the picture of the recipe was not saved.
	WarnImageFailed Warning = "image_failed"
)

var (
	// ErrBlocked means the server may not open the address, for example
	// because it is an address of the server's own network.
	ErrBlocked = errors.New("scrape: the address is not allowed")
	// ErrTooLarge means the page is larger than MaxPageBytes.
	ErrTooLarge = errors.New("scrape: the page is too large")
	// ErrEmpty means there is no text to read a recipe from.
	ErrEmpty = errors.New("scrape: nothing to read")
)

// FetchError means the page did not load. Status is the HTTP status of
// the site's answer, or 0 when there was no answer.
type FetchError struct {
	Status int
	Err    error
}

func (e *FetchError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("scrape: the site answered with status %d", e.Status)
	}
	return fmt.Sprintf("scrape: the site did not answer: %v", e.Err)
}

func (e *FetchError) Unwrap() error { return e.Err }

// Options select what an import takes from the page.
type Options struct {
	// Tags adds the keywords of the page as tags.
	Tags bool
	// Categories adds the categories of the page.
	Categories bool
	// CreateOrganizers lets the import make tags, categories and tools
	// that the group does not have. Without it, only the ones that the
	// group has are used.
	CreateOrganizers bool
}

// Result is a saved recipe and what did not work.
type Result struct {
	Recipe   recipes.Recipe
	Warnings []Warning
}

// Fetcher gets a page or a file from the web.
type Fetcher interface {
	Get(ctx context.Context, rawURL, accept string, maxBytes int64) (*safehttp.Response, error)
}

// Service imports recipes from the web.
type Service struct {
	fetch   Fetcher
	recipes *recipes.Service
	catalog *catalog.Service
	log     *slog.Logger
}

// NewService returns a Service.
func NewService(fetch Fetcher, r *recipes.Service, c *catalog.Service, log *slog.Logger) *Service {
	return &Service{fetch: fetch, recipes: r, catalog: c, log: log}
}

func fetchErr(err error) error {
	var status *safehttp.StatusError
	switch {
	case errors.Is(err, safehttp.ErrBlocked):
		return fmt.Errorf("%w: %w", ErrBlocked, err)
	case errors.Is(err, safehttp.ErrBadURL):
		return fmt.Errorf("%w: %w", ErrBadURL, err)
	case errors.Is(err, safehttp.ErrTooLarge):
		return ErrTooLarge
	case errors.As(err, &status):
		return &FetchError{Status: status.Code, Err: err}
	}
	return &FetchError{Err: err}
}

// FromURL fetches the page at the first web address in text and saves its
// recipe for the actor.
func (s *Service) FromURL(ctx context.Context, a recipes.Actor, text string, opts Options) (Result, error) {
	page, err := s.Fetch(ctx, text)
	if err != nil {
		return Result{}, err
	}
	d, err := page.Draft()
	if err != nil {
		return Result{}, err
	}
	return s.Save(ctx, a, d, opts)
}

// WebPage is a page that the server got from the web.
type WebPage struct {
	// Address is the address that the cook gave. A recipe keeps it as its source.
	Address string
	// Final is the address after redirects. It selects the reader of the site.
	Final string
	// HTML is the page in UTF-8.
	HTML []byte
}

// Fetch gets the page at the first web address in text.
func (s *Service) Fetch(ctx context.Context, text string) (WebPage, error) {
	address, err := FindURL(text)
	if err != nil {
		return WebPage{}, err
	}
	page, err := s.fetch.Get(ctx, address, acceptPage, MaxPageBytes)
	if err != nil {
		return WebPage{}, fetchErr(err)
	}
	return WebPage{Address: address, Final: page.URL, HTML: page.UTF8()}, nil
}

// Draft reads the recipe of the page. The error is ErrNoRecipe when the
// page has no recipe data and no title.
func (p WebPage) Draft() (Draft, error) {
	d, err := Parse(p.HTML, p.Final)
	if err != nil {
		return Draft{}, err
	}
	d.Recipe.SourceURL = p.Address
	return d, nil
}

// CheckURL reports whether the server may open the web address: nil, or
// ErrBadURL or ErrBlocked. It opens no connection to the address.
func (s *Service) CheckURL(ctx context.Context, address string) error {
	if _, err := FindURL(address); err != nil {
		return err
	}
	if c, ok := s.fetch.(interface {
		Check(ctx context.Context, rawURL string) error
	}); ok {
		if err := c.Check(ctx, address); err != nil {
			return fetchErr(err)
		}
	}
	return nil
}

// FromData saves the recipe in pasted text for the actor. The text is the
// HTML of a page, or schema.org recipe data as JSON. sourceURL is where the
// text is from, or empty.
func (s *Service) FromData(ctx context.Context, a recipes.Actor, data, sourceURL string, opts Options) (Result, error) {
	if strings.TrimSpace(data) == "" {
		return Result{}, ErrEmpty
	}
	if sourceURL = strings.TrimSpace(sourceURL); sourceURL != "" {
		u, err := url.Parse(sourceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(sourceURL) > maxURL {
			return Result{}, ErrBadURL
		}
	}
	d, err := Parse(Page(data), sourceURL)
	if err != nil {
		return Result{}, err
	}
	return s.Save(ctx, a, d, opts)
}

// Save saves a draft for the actor and gets its picture.
func (s *Service) Save(ctx context.Context, a recipes.Actor, d Draft, opts Options) (Result, error) {
	sc := catalog.Scope{GroupID: a.GroupID, HouseholdID: a.HouseholdID}
	var err error
	if opts.Tags {
		if d.Recipe.TagIDs, err = s.catalog.EnsureOrganizers(ctx, catalog.Tags, sc, d.Tags, opts.CreateOrganizers); err != nil {
			return Result{}, err
		}
	}
	if opts.Categories {
		if d.Recipe.CategoryIDs, err = s.catalog.EnsureOrganizers(ctx, catalog.Categories, sc, d.Categories, opts.CreateOrganizers); err != nil {
			return Result{}, err
		}
	}
	if d.Recipe.ToolIDs, err = s.catalog.EnsureOrganizers(ctx, catalog.Tools, sc, d.Tools, opts.CreateOrganizers); err != nil {
		return Result{}, err
	}
	saved, err := s.recipes.Create(ctx, a, d.Recipe)
	if err != nil {
		return Result{}, err
	}
	res := Result{Recipe: saved, Warnings: []Warning{}}
	if d.Stub {
		res.Warnings = append(res.Warnings, WarnNoRecipeData)
	}
	if d.ImageURL != "" {
		// The recipe is saved. A picture that does not work is a warning.
		if err := s.image(ctx, a, saved, d.ImageURL); err != nil {
			s.log.WarnContext(ctx, "the image of an imported recipe was not saved", "recipe", saved.ID, "image", d.ImageURL, "error", err)
			res.Warnings = append(res.Warnings, WarnImageFailed)
		} else if res.Recipe, err = s.recipes.Get(ctx, a, saved.ID); err != nil {
			return Result{}, err
		}
	}
	return res, nil
}

// SaveDraft saves a draft for the actor with its picture: image, or the
// picture at the draft's ImageURL when image is nil. A picture that does
// not work is a warning.
func (s *Service) SaveDraft(ctx context.Context, a recipes.Actor, d Draft, image []byte, opts Options) (Result, error) {
	if image == nil {
		return s.Save(ctx, a, d, opts)
	}
	d.ImageURL = ""
	res, err := s.Save(ctx, a, d, opts)
	if err != nil {
		return Result{}, err
	}
	if _, err := s.recipes.SetImage(ctx, a, res.Recipe.ID, bytes.NewReader(image)); err != nil {
		s.log.WarnContext(ctx, "the image of an imported recipe was not saved", "recipe", res.Recipe.ID, "error", err)
		res.Warnings = append(res.Warnings, WarnImageFailed)
		return res, nil
	}
	if res.Recipe, err = s.recipes.Get(ctx, a, res.Recipe.ID); err != nil {
		return Result{}, err
	}
	return res, nil
}

func (s *Service) image(ctx context.Context, a recipes.Actor, r recipes.Recipe, address string) error {
	file, err := s.fetch.Get(ctx, address, acceptImage, maxImageBytes)
	if err != nil {
		return err
	}
	_, err = s.recipes.SetImage(ctx, a, r.ID, bytes.NewReader(file.Body))
	return err
}
