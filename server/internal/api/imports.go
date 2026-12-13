package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/recipezip"
	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// RecipeImportOut is a recipe that an import saved.
type RecipeImportOut struct {
	Recipe   RecipeOut `json:"recipe"`
	Warnings []string  `json:"warnings" nullable:"false" enum:"no_recipe_data,image_failed,asset_failed,ingredients_as_text" doc:"What did not work. no_recipe_data: the page has no ingredients and no steps that the server can read, so the recipe has only the name, the description and the picture of the page. image_failed: the picture was not saved. asset_failed: one or more attached files of a recipe file were not saved. ingredients_as_text: one or more ingredient lines of a recipe file are saved as text, because your group does not have their unit or food and you cannot make it."`
}

// ImportOptions are the choices that every import has.
type ImportOptions struct {
	ImportTags       bool `json:"importTags,omitempty" doc:"Add the keywords of the page as tags"`
	ImportCategories bool `json:"importCategories,omitempty" doc:"Add the categories of the page"`
}

const importDoc = `

The server reads schema.org recipe data (JSON-LD and microdata), and it has its own reader for about 750 recipe sites. Each ingredient line is saved as text: nothing splits it into a quantity, a unit and a food. Tools that the page names are always added. A tag, category or tool that your group does not have is made when you can edit reference data, and left out when you cannot.

The recipe is saved also when its picture does not load, or when the page has a title but no recipe data. warnings tells you about that.`

// recipeImportOutput is the answer of every operation that imports one recipe.
type recipeImportOutput struct{ Body RecipeImportOut }

func (h *handlers) registerRecipeImports(a huma.API) {
	tags := []string{"Recipes"}
	type output = recipeImportOutput
	errs := []int{http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusBadGateway}

	// run saves the recipe that load finds, for the signed-in user.
	run := func(ctx context.Context, op string, o ImportOptions, load func(who recipes.Actor, opts scrape.Options) (scrape.Result, error)) (*output, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		res, err := load(who, scrape.Options{Tags: o.ImportTags, Categories: o.ImportCategories, CreateOrganizers: canOrganize(p.User)})
		if err != nil {
			return nil, h.fail(ctx, op, err)
		}
		out := &output{Body: RecipeImportOut{Recipe: recipeOut(res.Recipe), Warnings: make([]string, 0, len(res.Warnings))}}
		for _, w := range res.Warnings {
			out.Body.Warnings = append(out.Body.Warnings, string(w))
		}
		return out, nil
	}

	type urlInput struct {
		Body struct {
			URL string `json:"url" minLength:"1" maxLength:"4096" doc:"The address of the page. It can be inside other text, as when a phone shares \"Title - https://site/recipe\"."`
			ImportOptions
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "import-recipe-url", Method: http.MethodPost, Path: "/api/v1/recipes/import/url",
		Summary:     "Import a recipe from a web address",
		Description: "The server fetches the page and saves its recipe. You own the new recipe, and it belongs to your household. The server only opens addresses on the public internet, unless its administrator allows others." + importDoc,
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusCreated, Errors: errs,
	}, func(ctx context.Context, in *urlInput) (*output, error) {
		return run(ctx, "import recipe from url", in.Body.ImportOptions, func(who recipes.Actor, opts scrape.Options) (scrape.Result, error) {
			return h.Scrape.FromURL(ctx, who, in.Body.URL, opts)
		})
	})

	type htmlInput struct {
		Body struct {
			Data string `json:"data" minLength:"1" doc:"The HTML of a page, or schema.org recipe data as JSON"`
			URL  string `json:"url,omitempty" maxLength:"2048" doc:"Where the text is from. It becomes the source of the recipe, and it selects the reader for that site."`
			ImportOptions
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "import-recipe-html", Method: http.MethodPost, Path: "/api/v1/recipes/import/html",
		Summary:     "Import a recipe from the text of a page",
		Description: "Use this when the server cannot fetch a page, for example a page behind a sign-in: copy the source of the page from your browser and send it. The body can be 10 MB. The server still downloads the picture that the page names.\n\nThe text can also be the JSON of a recipe that Mealie exported. The server then imports it as a recipe file, without a picture, and does not use url, importTags and importCategories." + importDoc,
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusCreated, Errors: errs,
		MaxBodyBytes: scrape.MaxPageBytes,
	}, func(ctx context.Context, in *htmlInput) (*output, error) {
		if recipezip.IsDocument(in.Body.Data) {
			// The text is the JSON of a recipe that Mealie exported.
			return h.importRecipeFile(ctx, "import recipe from pasted json", func(who recipes.Actor, create bool) (recipezip.Result, error) {
				d, err := recipezip.ParseDocument([]byte(in.Body.Data))
				if err != nil {
					return recipezip.Result{}, err
				}
				return h.RecipeFiles.ImportDocument(ctx, who, d, create)
			})
		}
		return run(ctx, "import recipe from html", in.Body.ImportOptions, func(who recipes.Actor, opts scrape.Options) (scrape.Result, error) {
			return h.Scrape.FromData(ctx, who, in.Body.Data, in.Body.URL, opts)
		})
	})
}
