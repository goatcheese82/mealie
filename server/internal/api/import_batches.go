package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/aiimport"
	"github.com/goatcheese82/mealie/server/internal/doctext"
	"github.com/goatcheese82/mealie/server/internal/imports"
)

// RecipeImportItemOut is one web address of a batch, or the files of one recipe.
type RecipeImportItemOut struct {
	ID         uuid.UUID     `json:"id"`
	Kind       string        `json:"kind" enum:"url,video,images,document,app" doc:"url: a web page. video: a video on the web. images: the photos of one recipe. document: one document. app: one recipe of the export file of another app."`
	URL        string        `json:"url" doc:"The web address. For a line without a web address, the line as you sent it. Empty for images and document. For app, the name of the recipe in the file."`
	Files      []string      `json:"files" nullable:"false" doc:"The names of the uploaded files, for images and document. For app, the files that the server keeps until the import ends."`
	Status     string        `json:"status" enum:"pending,running,done,failed" doc:"pending: it waits. running: the server imports it now."`
	Recipe     *RecipeRefOut `json:"recipe,omitempty" doc:"The recipe that the import made. Absent when the item is not done, and when the recipe was deleted."`
	Warnings   []string      `json:"warnings" nullable:"false" enum:"no_recipe_data,image_failed,made_by_ai" doc:"What to know about an item that is done. made_by_ai: a language model wrote the recipe from the source, so examine it. For the others, see the import of one address."`
	Error      string        `json:"error,omitempty" enum:"bad_url,blocked,no_recipe,too_large,fetch_failed,invalid_recipe,user_gone,interrupted,internal,ai_off,ai_failed,ai_rate_limited,ai_bad_answer,bad_file,tool_missing,video_failed,video_too_long,video_no_text" doc:"Why the item failed. bad_url: the line has no web address. blocked: the server may not open the address. no_recipe: the source has no recipe. too_large: the page or the file is too large. fetch_failed: the site did not answer, or answered with httpStatus. invalid_recipe: the server could not save the recipe. user_gone: the person who started the batch left the household. interrupted: the server stopped during the import too many times. internal: an error of the server. ai_off: the server has no model for this import. ai_failed: the provider of the model did not answer, or answered with httpStatus. ai_rate_limited: the provider refused the request because of a limit. ai_bad_answer: the model refused, or its answer was not usable. bad_file: the server cannot read the file, or the recipe in the export file. tool_missing: a program that the import needs is not installed on the server. video_failed: the server could not get the video. video_too_long: the video is longer than 2 hours or is a live stream. video_no_text: the video has no subtitles and no speech that the server can write down."`
	HTTPStatus int           `json:"httpStatus,omitempty" doc:"The status of the answer of the site (fetch_failed) or of the provider (ai_failed), when there was an answer"`
}

// RecipeImportBatchSummaryOut is a batch without its items.
type RecipeImportBatchSummaryOut struct {
	ID               uuid.UUID `json:"id"`
	CreatedAt        time.Time `json:"createdAt"`
	ImportTags       bool      `json:"importTags"`
	ImportCategories bool      `json:"importCategories"`
	UseAI            bool      `json:"useAI" doc:"True when a language model reads the sources that have no recipe data"`
	Source           string    `json:"source" enum:",chowdown,cookn,copymethat,myrecipebox,nextcloud,paprika,plantoeat,recipekeeper,tandoor" doc:"The app of an export file, or empty for the other batches"`
	Total            int       `json:"total" doc:"The number of items"`
	Done             int       `json:"done" doc:"The number of items that became a recipe"`
	Failed           int       `json:"failed" doc:"The number of items that failed"`
	Finished         bool      `json:"finished" doc:"True when no item waits"`
}

// RecipeImportBatchOut is a batch of web addresses and the state of each one.
type RecipeImportBatchOut struct {
	RecipeImportBatchSummaryOut
	Items []RecipeImportItemOut `json:"items" nullable:"false" doc:"The addresses in the order of the request"`
}

// RecipeImportBatchesOut is a list of batches.
type RecipeImportBatchesOut struct {
	Items []RecipeImportBatchSummaryOut `json:"items" nullable:"false" doc:"The newest first, 20 at most"`
}

func recipeImportSummaryOut(s imports.Summary) RecipeImportBatchSummaryOut {
	return RecipeImportBatchSummaryOut{
		ID: s.ID, CreatedAt: s.CreatedAt, ImportTags: s.ImportTags, ImportCategories: s.ImportCategories, UseAI: s.UseAI,
		Source: s.Source, Total: s.Total, Done: s.Done, Failed: s.Failed, Finished: s.Finished(),
	}
}

func recipeImportBatchOut(b imports.Batch) RecipeImportBatchOut {
	out := RecipeImportBatchOut{
		RecipeImportBatchSummaryOut: recipeImportSummaryOut(b.Summary),
		Items:                       make([]RecipeImportItemOut, len(b.Items)),
	}
	for i, item := range b.Items {
		o := RecipeImportItemOut{
			ID: item.ID, Kind: item.Kind, URL: item.URL, Files: orEmpty(item.Files), Status: item.Status, Warnings: orEmpty(item.Warnings),
			Error: item.ErrorCode, HTTPStatus: item.HTTPStatus,
		}
		if r := item.Recipe; r != nil {
			o.Recipe = &RecipeRefOut{ID: r.ID, Name: r.Name, Slug: r.Slug}
		}
		out.Items[i] = o
	}
	return out
}

const importBatchDoc = `Starts the import of a list of web addresses and returns at once. The server imports the addresses after that, two at a time, each one as the import of one address does. You own the new recipes.

Send one address in each line. A line can have other text around the address. An address that is in the list two times is imported one time. A line without a web address becomes an item that failed. A batch can have 200 addresses.

With useAI, a language model reads each page that has no recipe data. A page with recipe data is imported without the model. With source "videos", each address is a video: the server reads its subtitles, or has its speech written down, and a language model makes the recipe. Both need a model on the server: see GET /api/v1/recipes/import/options. Without it the answer is 409.

To follow the work, read the batch again, or open its events.`

const importUploadDoc = `Starts the import of the photos of one recipe, or of one document, and returns at once with a batch of one item. A language model makes the recipe after that. Follow the batch as for a list of web addresses.

Send a multipart form with the files in the field "files".

- Photos: 1 to 10 images (JPEG, PNG, WebP, GIF, TIFF, HEIC or AVIF), 20 MB each. They are the pages of one recipe, in their order. The model gets a smaller copy of each photo without the data of the camera.
- Document: one file of at most 50 MB. GET /api/v1/recipes/import/options lists the kinds. For a PDF without text, such as a scan, the model reads pictures of the first 5 pages.

The server deletes the files when the import ends. The answer is 409 when the server has no model for the files.`

// RecipeImportOptionsOut says which imports the server can do with a language model.
type RecipeImportOptionsOut struct {
	AIPages     bool     `json:"aiPages" doc:"True when a model can read web pages that have no recipe data (useAI), and can read ingredient lines"`
	Photos      bool     `json:"photos" doc:"True when the server can make a recipe from photos"`
	MaxPhotos   int      `json:"maxPhotos" doc:"The largest number of photos of one recipe"`
	Documents   []string `json:"documents" nullable:"false" doc:"The file name extensions of the documents that the server can make a recipe from, without the dot. Empty when it cannot."`
	Videos      bool     `json:"videos" doc:"True when the server can make a recipe from a video on the web"`
	VideoSpeech bool     `json:"videoSpeech" doc:"True when the server can write down the speech of a video. If not, a video needs subtitles or a recipe in its description."`
}

// RecipeUploadForm is the multipart form of an import from files.
type RecipeUploadForm struct {
	Files []huma.FormFile `form:"files" required:"true" doc:"The photos of one recipe, or one document"`
}

// maxUploadBytes is the largest body of an import from files: ten photos of the largest size.
const maxUploadBytes = 10*(20<<20) + (1 << 20)

const importEventsDoc = `A stream of server-sent events (text/event-stream) for one batch.

- progress: the data is the batch as JSON, in the form of the batch that GET returns. The server sends it when the stream opens and each time the batch changes.
- gone: the batch was deleted. The data is an empty object.

The stream ends after the progress event of a finished batch and after a gone event. A line that starts with a colon is a comment that keeps the connection open.`

// eventInterval is how often a stream reads its batch when nothing tells it of a change.
const eventInterval = 3 * time.Second

func (h *handlers) registerRecipeImportBatches(a huma.API) {
	tags := []string{"Recipes"}
	const base = "/api/v1/recipes/import/batches"
	type idInput struct {
		ID uuid.UUID `path:"id"`
	}
	type output struct{ Body RecipeImportBatchOut }

	type createInput struct {
		Body struct {
			URLs []string `json:"urls" minItems:"1" maxItems:"1000" maxLength:"4096" doc:"The web addresses, one in each line. Empty lines are ignored."`
			ImportOptions
			UseAI  bool   `json:"useAI,omitempty" doc:"Let a language model read the pages that have no recipe data"`
			Source string `json:"source,omitempty" enum:"pages,videos" default:"pages" doc:"What the addresses are"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "create-recipe-import-batch", Method: http.MethodPost, Path: base,
		Summary: "Import recipes from several web addresses", Description: importBatchDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusAccepted,
		Errors: []int{http.StatusUnauthorized, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *createInput) (*output, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		for _, line := range in.Body.URLs {
			if len(line) > imports.MaxLineLength {
				return nil, huma.Error422UnprocessableEntity("A line is longer than 4096 bytes.")
			}
		}
		batch, err := h.Imports.Create(ctx, who, in.Body.URLs, imports.Options{
			Tags: in.Body.ImportTags, Categories: in.Body.ImportCategories,
			UseAI: in.Body.UseAI, Videos: in.Body.Source == "videos",
		})
		if err != nil {
			return nil, h.fail(ctx, "create recipe import batch", err)
		}
		return &output{Body: recipeImportBatchOut(batch)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-recipe-import-options", Method: http.MethodGet, Path: "/api/v1/recipes/import/options",
		Summary:     "See which imports need a language model and work on this server",
		Description: "The administrator of the server sets the models. See the README of the server.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body RecipeImportOptionsOut }, error) {
		if _, err := member(ctx); err != nil {
			return nil, err
		}
		can := h.Imports.Abilities()
		out := &struct{ Body RecipeImportOptionsOut }{}
		out.Body = RecipeImportOptionsOut{
			AIPages: can.Pages, Photos: can.Photos, MaxPhotos: aiimport.MaxImages, Documents: orEmpty(can.Documents),
			Videos: can.Videos, VideoSpeech: can.Speech,
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-recipe-import-from-files", Method: http.MethodPost, Path: "/api/v1/recipes/import/uploads",
		Summary: "Import a recipe from photos or from a document", Description: importUploadDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusAccepted, MaxBodyBytes: maxUploadBytes,
		Errors: []int{http.StatusUnauthorized, http.StatusConflict, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct {
		RawBody huma.MultipartFormFiles[RecipeUploadForm]
	}) (*output, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		files := in.RawBody.Data().Files
		if len(files) > aiimport.MaxImages {
			return nil, huma.Error422UnprocessableEntity("One recipe can have 10 photos.")
		}
		uploads := make([]imports.Upload, len(files))
		for i, f := range files {
			// The largest file is a document. Photos have a smaller limit, which the service examines.
			if f.Size > doctext.MaxFileBytes {
				return nil, h.fail(ctx, "import recipe from files", imports.ErrFileTooLarge)
			}
			data, err := io.ReadAll(io.LimitReader(f, doctext.MaxFileBytes+1))
			if err != nil {
				return nil, h.fail(ctx, "import recipe from files", err)
			}
			uploads[i] = imports.Upload{Name: f.Filename, Data: data}
		}
		batch, err := h.Imports.CreateFromFiles(ctx, who, uploads)
		if err != nil {
			return nil, h.fail(ctx, "import recipe from files", err)
		}
		return &output{Body: recipeImportBatchOut(batch)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "list-recipe-import-batches", Method: http.MethodGet, Path: base,
		Summary:     "List the batches of your household",
		Description: "The batches that people of your household started, the newest first. The server deletes a batch after 30 days. The recipes stay.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body RecipeImportBatchesOut }, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		list, err := h.Imports.List(ctx, sc)
		if err != nil {
			return nil, h.fail(ctx, "list recipe import batches", err)
		}
		out := &struct{ Body RecipeImportBatchesOut }{}
		out.Body.Items = make([]RecipeImportBatchSummaryOut, len(list))
		for i, s := range list {
			out.Body.Items[i] = recipeImportSummaryOut(s)
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-recipe-import-batch", Method: http.MethodGet, Path: base + "/{id}",
		Summary: "Get a batch and the state of each address",
		Tags:    tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusNotFound},
	}, func(ctx context.Context, in *idInput) (*output, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		batch, err := h.Imports.Get(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get recipe import batch", err)
		}
		return &output{Body: recipeImportBatchOut(batch)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-recipe-import-batch", Method: http.MethodDelete, Path: base + "/{id}",
		Summary:     "Delete a batch",
		Description: "The addresses of the batch that wait are not imported. An import that runs now can still make its recipe. The recipes that the batch made stay.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusNotFound},
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Imports.Delete(ctx, sc, in.ID); err != nil {
			return nil, h.fail(ctx, "delete recipe import batch", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "watch-recipe-import-batch", Method: http.MethodGet, Path: base + "/{id}/events",
		Summary: "Follow a batch as the server works on it", Description: importEventsDoc,
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusNotFound},
		Responses: map[string]*huma.Response{"200": {
			Description: "A stream of server-sent events",
			Content:     map[string]*huma.MediaType{"text/event-stream": {Schema: &huma.Schema{Type: huma.TypeString}}},
		}},
	}, func(ctx context.Context, in *idInput) (*huma.StreamResponse, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		// Watch before the first read, so that no change is lost between the two.
		changes, stop := h.Imports.Watch(in.ID)
		first, err := h.Imports.Get(ctx, sc, in.ID)
		if err != nil {
			stop()
			return nil, h.fail(ctx, "watch recipe import batch", err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer stop()
			hctx.SetHeader("Content-Type", "text/event-stream")
			hctx.SetHeader("Cache-Control", "no-store")
			// nginx sends each event at once with this header.
			hctx.SetHeader("X-Accel-Buffering", "no")
			w := hctx.BodyWriter()
			send := func(format string, args ...any) bool {
				if _, err := fmt.Fprintf(w, format, args...); err != nil {
					return false
				}
				if rw, ok := w.(http.ResponseWriter); ok {
					return http.NewResponseController(rw).Flush() == nil
				}
				return true
			}
			ctx := hctx.Context()
			tick, beat := time.NewTicker(eventInterval), time.NewTicker(20*time.Second)
			defer tick.Stop()
			defer beat.Stop()
			batch, err := first, error(nil)
			var last []byte
			for {
				switch {
				case errors.Is(err, imports.ErrNotFound):
					send("event: gone\ndata: {}\n\n")
					return
				case err != nil:
					if ctx.Err() == nil {
						h.Log.ErrorContext(ctx, "watch recipe import batch", "error", err)
					}
					return
				}
				data, jsonErr := json.Marshal(recipeImportBatchOut(batch))
				if jsonErr != nil {
					h.Log.ErrorContext(ctx, "watch recipe import batch", "error", jsonErr)
					return
				}
				if !bytes.Equal(data, last) {
					if !send("event: progress\ndata: %s\n\n", data) {
						return
					}
					last = data
				}
				if batch.Finished() {
					return
				}
			wait:
				for {
					select {
					case <-ctx.Done():
						return
					case <-h.Imports.Closing():
						return
					case <-beat.C:
						if !send(": keep-alive\n\n") {
							return
						}
					case <-changes:
						break wait
					case <-tick.C:
						break wait
					}
				}
				batch, err = h.Imports.Get(ctx, sc, in.ID)
			}
		}}, nil
	})
}
