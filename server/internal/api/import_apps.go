package api

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/appimport"
	"github.com/goatcheese82/mealie/server/internal/imports"
)

const importAppDoc = `Starts the import of the export file of another recipe app and returns at once with a batch that has an item for each recipe of the file. The server imports the recipes after that, two at a time. Follow the batch as for a list of web addresses. You own the new recipes.

Send the file as the body of the request, as it is. The files that each app exports:

- chowdown: a zip file of the Chowdown site, with the folders _recipes and images.
- cookn: a zip file of a Cook'n cookbook (.dsv files), or a zip file of such zip files.
- copymethat: the zip file that Copy Me That exports, with an HTML file and the folder images.
- myrecipebox: the CSV file that My Recipe Box exports.
- nextcloud: a zip file of the folders of Nextcloud Cookbook, each with recipe.json and full.jpg.
- paprika: the .paprikarecipes file that Paprika 3 exports, or a zip file of .paprikarecipe files.
- plantoeat: the CSV file that Plan to Eat exports, or a zip file with it.
- recipekeeper: the zip file that Recipe Keeper exports, with recipes.html and the folder images.
- tandoor: the zip file that Tandoor Recipes exports: a zip file of the zip file of each recipe.

The file can be 4 GB and have 10,000 recipes. A recipe that the server cannot read is an item that failed with bad_file. A picture that the file only links to is downloaded. The answer is 422 when the file is not an export of the app.`

// appImportInput reads the body itself, so that a large file goes to the
// disk as it arrives.
type appImportInput struct {
	App              string `query:"app" required:"true" enum:"chowdown,cookn,copymethat,myrecipebox,nextcloud,paprika,plantoeat,recipekeeper,tandoor" doc:"The app that made the file"`
	ImportTags       bool   `query:"importTags" doc:"Add the tags of the recipes, or what the app has in place of tags"`
	ImportCategories bool   `query:"importCategories" doc:"Add the categories of the recipes"`
	body             io.Reader
}

func (i *appImportInput) Resolve(ctx huma.Context) []error {
	i.body = ctx.BodyReader()
	return nil
}

func (h *handlers) registerRecipeImportApps(a huma.API) {
	type output struct{ Body RecipeImportBatchOut }
	huma.Register(a, huma.Operation{
		OperationID: "create-recipe-import-from-app", Method: http.MethodPost, Path: "/api/v1/recipes/import/apps",
		Summary: "Import the recipes of another app", Description: importAppDoc,
		Tags: []string{"Recipes"}, Security: signedIn, DefaultStatus: http.StatusAccepted, MaxBodyBytes: imports.MaxAppFileBytes,
		RequestBody: &huma.RequestBody{
			Description: "The export file",
			Content:     map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}},
		},
		Errors: []int{http.StatusUnauthorized, http.StatusConflict, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *appImportInput) (*output, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		batch, err := h.Imports.CreateFromApp(ctx, who, in.App, in.body, imports.Options{
			Tags: in.ImportTags, Categories: in.ImportCategories,
		})
		if err != nil {
			return nil, h.failApp(ctx, err)
		}
		return &output{Body: recipeImportBatchOut(batch)}, nil
	})
}

func (h *handlers) failApp(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, appimport.ErrUnknownApp):
		return huma.Error422UnprocessableEntity("The server cannot read the files of this app.")
	case errors.Is(err, appimport.ErrNotExport):
		return huma.Error422UnprocessableEntity("The file is not an export of this app, or it has no recipe.")
	case errors.Is(err, appimport.ErrTooLarge):
		return huma.Error422UnprocessableEntity("The file is over a limit: a zip file can have 100,000 files of 100 MB each, and unpack to 5 GB.")
	case errors.Is(err, appimport.ErrTooMany):
		return huma.Error422UnprocessableEntity("The file has more than 10,000 recipes.")
	case errors.Is(err, imports.ErrFileTooLarge):
		return huma.Error413RequestEntityTooLarge("The file is larger than 4 GB.")
	case errors.Is(err, imports.ErrNoFiles):
		return huma.Error422UnprocessableEntity("Send the export file as the body of the request.")
	case errors.Is(err, imports.ErrBusy):
		return huma.Error409Conflict("Too many recipes of your household wait for an import. Try again when some are done.")
	}
	return h.fail(ctx, "import recipes of an app", err)
}
