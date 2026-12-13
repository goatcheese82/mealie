package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/imports"
)

// RecipeImportItemOut is one web address of a batch.
type RecipeImportItemOut struct {
	ID         uuid.UUID     `json:"id"`
	URL        string        `json:"url" doc:"The web address. For a line without a web address, the line as you sent it."`
	Status     string        `json:"status" enum:"pending,running,done,failed" doc:"pending: it waits. running: the server imports it now."`
	Recipe     *RecipeRefOut `json:"recipe,omitempty" doc:"The recipe that the import made. Absent when the item is not done, and when the recipe was deleted."`
	Warnings   []string      `json:"warnings" nullable:"false" enum:"no_recipe_data,image_failed" doc:"What did not work for an item that is done. See the import of one address."`
	Error      string        `json:"error,omitempty" enum:"bad_url,blocked,no_recipe,too_large,fetch_failed,invalid_recipe,user_gone,interrupted,internal" doc:"Why the item failed. bad_url: the line has no web address. blocked: the server may not open the address. no_recipe: the page has no recipe and no title. too_large: the page is too large. fetch_failed: the site did not answer, or answered with httpStatus. invalid_recipe: the server could not save the recipe of the page. user_gone: the person who started the batch left the household. interrupted: the server stopped during the import too many times. internal: an error of the server."`
	HTTPStatus int           `json:"httpStatus,omitempty" doc:"The status of the site's answer, for fetch_failed when the site answered"`
}

// RecipeImportBatchSummaryOut is a batch without its items.
type RecipeImportBatchSummaryOut struct {
	ID               uuid.UUID `json:"id"`
	CreatedAt        time.Time `json:"createdAt"`
	ImportTags       bool      `json:"importTags"`
	ImportCategories bool      `json:"importCategories"`
	Total            int       `json:"total" doc:"The number of addresses"`
	Done             int       `json:"done" doc:"The number of addresses that became a recipe"`
	Failed           int       `json:"failed" doc:"The number of addresses that failed"`
	Finished         bool      `json:"finished" doc:"True when no address waits"`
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
		ID: s.ID, CreatedAt: s.CreatedAt, ImportTags: s.ImportTags, ImportCategories: s.ImportCategories,
		Total: s.Total, Done: s.Done, Failed: s.Failed, Finished: s.Finished(),
	}
}

func recipeImportBatchOut(b imports.Batch) RecipeImportBatchOut {
	out := RecipeImportBatchOut{
		RecipeImportBatchSummaryOut: recipeImportSummaryOut(b.Summary),
		Items:                       make([]RecipeImportItemOut, len(b.Items)),
	}
	for i, item := range b.Items {
		o := RecipeImportItemOut{
			ID: item.ID, URL: item.URL, Status: item.Status, Warnings: orEmpty(item.Warnings),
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

To follow the work, read the batch again, or open its events.`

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
		})
		if err != nil {
			return nil, h.fail(ctx, "create recipe import batch", err)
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
