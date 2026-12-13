// Package aiimport makes recipes with a language model from sources that
// have no recipe data: photos, documents, videos and plain web pages.
package aiimport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/doctext"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/video"
)

// WarnAI means a language model wrote the recipe from the source. The
// cook must examine it: a model can read a number or a word wrongly.
const WarnAI scrape.Warning = "made_by_ai"

var (
	// ErrNoRecipe means the model found no recipe in the source.
	ErrNoRecipe = errors.New("aiimport: the source has no recipe")
	// ErrNoSpeech means the video has no subtitles and no text in its
	// description, and the server cannot write down its speech.
	ErrNoSpeech = errors.New("aiimport: the video has no text that the server can read")
	// ErrTooManyImages means there are more pictures than one recipe can have.
	ErrTooManyImages = errors.New("aiimport: too many images")
)

const (
	// MaxImages is the largest number of photos of one recipe.
	MaxImages = ai.MaxImages
	// MaxImageBytes is the largest photo.
	MaxImageBytes = 20 << 20
	// imageSide is the longer side of a picture for the model, in pixels.
	imageSide = 2048
	// pdfPages is how many pages of a PDF without text the model reads.
	pdfPages = 5
	// minCaption is the shortest description of a video that can be a
	// recipe when the video has no speech that the server can read.
	minCaption = 200
)

// Service makes recipes with a language model.
type Service struct {
	ai     *ai.Client
	scrape *scrape.Service
	docs   *doctext.Reader
	images *media.Store
	video  *video.Reader
	log    *slog.Logger
}

// New returns a Service. client can be nil: the server then has no model.
func New(client *ai.Client, s *scrape.Service, docs *doctext.Reader, images *media.Store, v *video.Reader, log *slog.Logger) *Service {
	return &Service{ai: client, scrape: s, docs: docs, images: images, video: v, log: log}
}

// Abilities says which sources the server can make recipes from.
type Abilities struct {
	// Pages: a web page without recipe data, and the AI reader of ingredient lines.
	Pages bool
	// Photos: pictures of a recipe.
	Photos bool
	// Documents are the file name extensions of the documents, without the dot.
	Documents []string
	// Videos: a video on the web that has subtitles or a long description.
	Videos bool
	// Speech: the server can also write down the speech of a video.
	Speech bool
}

// Abilities returns what the server can do with its models and programs.
func (s *Service) Abilities() Abilities {
	a := Abilities{Documents: []string{}}
	if !s.ai.CanText() {
		return a
	}
	a.Pages = true
	a.Photos = s.ai.CanImages() && s.images.CanConvertImages()
	for _, ext := range doctext.Extensions {
		if ext == "pdf" && !s.docs.CanReadPDF() {
			continue
		}
		a.Documents = append(a.Documents, ext)
	}
	a.Videos = s.video.Available()
	a.Speech = a.Videos && s.ai.CanAudio()
	return a
}

// fields changes the recipe of a model into the fields of a draft.
func fields(r ai.Recipe) scrape.Fields {
	lines := func(in []ai.Line) []scrape.TextLine {
		out := make([]scrape.TextLine, len(in))
		for i, l := range in {
			out[i] = scrape.TextLine{Title: l.Title, Text: l.Text}
		}
		return out
	}
	return scrape.Fields{
		Name: r.Name, Description: r.Description, Yield: r.Yield,
		PrepTime: r.PrepTime, PerformTime: r.PerformTime, TotalTime: r.TotalTime,
		Ingredients: lines(r.Ingredients), Instructions: lines(r.Instructions), Notes: lines(r.Notes),
		Nutrition: r.Nutrition,
	}
}

// build asks the model for a recipe from text and saves it. name is the
// name of the recipe when the model gives none.
func (s *Service) build(ctx context.Context, a recipes.Actor, source string, isVideo bool, name string, fill func(*scrape.Fields), opts scrape.Options) (scrape.Result, error) {
	r, err := s.ai.BuildRecipe(ctx, source, isVideo)
	if err != nil {
		return scrape.Result{}, err
	}
	if r.Empty() {
		return scrape.Result{}, ErrNoRecipe
	}
	f := fields(r)
	if fill != nil {
		fill(&f)
	}
	d := f.Draft()
	if d.Recipe.Name == "" {
		if d.Recipe.Name = strings.TrimSpace(name); d.Recipe.Name == "" {
			d.Recipe.Name = "Untitled recipe"
		}
	}
	return s.saved(ctx, a, d, opts)
}

func (s *Service) saved(ctx context.Context, a recipes.Actor, d scrape.Draft, opts scrape.Options) (scrape.Result, error) {
	res, err := s.scrape.Save(ctx, a, d, opts)
	if err != nil {
		return scrape.Result{}, err
	}
	res.Warnings = append([]scrape.Warning{WarnAI}, res.Warnings...)
	return res, nil
}

// FromURL imports the page at the first web address in text. A page with
// recipe data is imported without the model. For a page without recipe
// data, the model makes the recipe from the text of the page.
func (s *Service) FromURL(ctx context.Context, a recipes.Actor, text string, opts scrape.Options) (scrape.Result, error) {
	page, err := s.scrape.Fetch(ctx, text)
	if err != nil {
		return scrape.Result{}, err
	}
	d, err := page.Draft()
	switch {
	case err == nil && !d.Stub:
		return s.scrape.Save(ctx, a, d, opts)
	case err != nil && !errors.Is(err, scrape.ErrNoRecipe):
		return scrape.Result{}, err
	case !s.ai.CanText():
		if err != nil {
			return scrape.Result{}, err
		}
		return s.scrape.Save(ctx, a, d, opts)
	}
	// stub is what the page gave without the model: a name, a description
	// and a picture, or nothing.
	stub, hasStub := d, err == nil
	body, err := doctext.HTMLText(page.HTML)
	if err != nil || strings.TrimSpace(body) == "" {
		if hasStub {
			return s.scrape.Save(ctx, a, stub, opts)
		}
		return scrape.Result{}, scrape.ErrNoRecipe
	}
	r, err := s.ai.BuildRecipe(ctx, "Source URL: "+page.Address+"\n\n"+body, false)
	if err != nil {
		return scrape.Result{}, err
	}
	if r.Empty() {
		if hasStub {
			return s.scrape.Save(ctx, a, stub, opts)
		}
		return scrape.Result{}, ErrNoRecipe
	}
	f := fields(r)
	f.SourceURL = page.Address
	made := f.Draft()
	if hasStub {
		// The page knows its own name and picture better than the model.
		made.ImageURL, made.Tags, made.Categories, made.Tools = stub.ImageURL, stub.Tags, stub.Categories, stub.Tools
		if made.Recipe.Name == "" {
			made.Recipe.Name = stub.Recipe.Name
		}
		if made.Recipe.Description == "" {
			made.Recipe.Description = stub.Recipe.Description
		}
	}
	if made.Recipe.Name == "" {
		made.Recipe.Name = "Untitled recipe"
	}
	return s.saved(ctx, a, made, opts)
}

// FromImages makes a recipe from photos, which are the pages of one
// recipe in their order.
func (s *Service) FromImages(ctx context.Context, a recipes.Actor, photos [][]byte, opts scrape.Options) (scrape.Result, error) {
	if !s.ai.CanImages() {
		return scrape.Result{}, ai.ErrOff
	}
	if len(photos) == 0 {
		return scrape.Result{}, ErrNoRecipe
	}
	if len(photos) > MaxImages {
		return scrape.Result{}, ErrTooManyImages
	}
	images := make([]ai.Image, len(photos))
	for i, photo := range photos {
		// A smaller JPEG without metadata: the model does not need more,
		// and the provider does not get where the photo was taken.
		small, err := s.images.JPEG(ctx, photo, imageSide)
		if err != nil {
			return scrape.Result{}, err
		}
		images[i] = ai.Image{MIME: "image/jpeg", Data: small}
	}
	return s.fromJPEGs(ctx, a, images, opts)
}

func (s *Service) fromJPEGs(ctx context.Context, a recipes.Actor, images []ai.Image, opts scrape.Options) (scrape.Result, error) {
	content, found, err := s.ai.ReadImages(ctx, images)
	if err != nil {
		return scrape.Result{}, err
	}
	if !found {
		return scrape.Result{}, ErrNoRecipe
	}
	return s.build(ctx, a, content, false, "", nil, opts)
}

// FromDocument makes a recipe from a document. The extension of the file
// name selects the reader. For a PDF without text, such as a scan, the
// model reads pictures of the first pages.
func (s *Service) FromDocument(ctx context.Context, a recipes.Actor, fileName string, data []byte, opts scrape.Options) (scrape.Result, error) {
	if !s.ai.CanText() {
		return scrape.Result{}, ai.ErrOff
	}
	body, err := s.docs.Text(ctx, fileName, data)
	if errors.Is(err, doctext.ErrNoText) && doctext.Extension(fileName) == "pdf" && s.ai.CanImages() && s.docs.CanDrawPDF() {
		pages, perr := s.docs.PDFPages(ctx, data, pdfPages)
		if perr != nil {
			return scrape.Result{}, perr
		}
		images := make([]ai.Image, len(pages))
		for i, p := range pages {
			images[i] = ai.Image{MIME: "image/jpeg", Data: p}
		}
		return s.fromJPEGs(ctx, a, images, opts)
	}
	if err != nil {
		return scrape.Result{}, err
	}
	name := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	return s.build(ctx, a, body, false, name, nil, opts)
}

// FromVideo makes a recipe from a video on the web: from its subtitles,
// or from its speech when it has no subtitles and the server has a model
// for speech, together with its title and its description.
func (s *Service) FromVideo(ctx context.Context, a recipes.Actor, text string, opts scrape.Options) (scrape.Result, error) {
	if !s.ai.CanText() {
		return scrape.Result{}, ai.ErrOff
	}
	if !s.video.Available() {
		return scrape.Result{}, video.ErrNoTool
	}
	address, err := scrape.FindURL(text)
	if err != nil {
		return scrape.Result{}, err
	}
	// yt-dlp opens the address, not the guarded client of the server.
	if err := s.scrape.CheckURL(ctx, address); err != nil {
		return scrape.Result{}, err
	}
	dir, err := os.MkdirTemp("", "mealie-video-*")
	if err != nil {
		return scrape.Result{}, err
	}
	defer os.RemoveAll(dir)

	v, err := s.video.Info(ctx, dir, address)
	if err != nil {
		return scrape.Result{}, err
	}
	transcript := v.Subtitles
	if transcript == "" && s.ai.CanAudio() {
		transcript, err = s.speech(ctx, dir, address)
		if err != nil {
			return scrape.Result{}, err
		}
	}
	if transcript == "" && len(v.Description) < minCaption {
		return scrape.Result{}, ErrNoSpeech
	}
	var source strings.Builder
	fmt.Fprintf(&source, "# Caption\n\nTitle: %s\n\n%s\n\n# Transcript\n\n", v.Title, v.Description)
	if transcript == "" {
		source.WriteString("(The video has no transcript.)")
	} else {
		source.WriteString(transcript)
	}
	return s.build(ctx, a, source.String(), true, v.Title, func(f *scrape.Fields) {
		f.SourceURL, f.ImageURL = address, v.Thumbnail
	}, opts)
}

// speech downloads the sound of the video and writes down its speech. It
// gives no text and no error when the video has no sound that the server can use.
func (s *Service) speech(ctx context.Context, dir, address string) (string, error) {
	path, err := s.video.Audio(ctx, dir, address)
	if errors.Is(err, video.ErrNoAudio) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return s.ai.Speech(ctx, "audio"+filepath.Ext(path), f)
}
