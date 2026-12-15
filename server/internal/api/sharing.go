package api

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/sharing"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// SharedPath is the start of the path of the web page of a share link.
// The part after it is the token of the link.
const SharedPath = "/shared/"

// ShareLinkUserOut is the person who made a share link.
type ShareLinkUserOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ShareLinkOut is a share link of a recipe.
type ShareLinkOut struct {
	ID        uuid.UUID         `json:"id"`
	RecipeID  uuid.UUID         `json:"recipeId"`
	URL       string            `json:"url" doc:"The address of the page that shows the recipe. It is a secret: each person who has it can read the recipe until the link ends."`
	ExpiresAt time.Time         `json:"expiresAt" doc:"When the link ends"`
	CreatedAt time.Time         `json:"createdAt"`
	CreatedBy *ShareLinkUserOut `json:"createdBy,omitempty" doc:"Absent when the account is deleted"`
}

// ShareLinksOut is the share links of a recipe.
type ShareLinksOut struct {
	Items []ShareLinkOut `json:"items" nullable:"false"`
}

// ShareLinkBody is what a person sends for a new share link.
type ShareLinkBody struct {
	RecipeID uuid.UUID `json:"recipeId"`
	Days     int       `json:"days,omitempty" minimum:"1" maximum:"365" default:"30" doc:"How many days the link works"`
}

func (h *handlers) shareLinkOut(l sharing.Link) ShareLinkOut {
	out := ShareLinkOut{
		ID: l.ID, RecipeID: l.RecipeID, URL: h.BaseURL + SharedPath + l.Token,
		ExpiresAt: l.ExpiresAt, CreatedAt: l.CreatedAt,
	}
	if l.UserID != nil {
		out.CreatedBy = &ShareLinkUserOut{ID: *l.UserID, Name: l.UserName}
	}
	return out
}

// SharedRecipeOut is what a share link shows.
type SharedRecipeOut struct {
	Recipe    RecipeOut `json:"recipe" doc:"The recipe. The addresses of its image and its files have the token of the link in them."`
	ExpiresAt time.Time `json:"expiresAt" doc:"When the link ends"`
	ExportURL string    `json:"exportUrl" doc:"Where to download the recipe as a zip file"`
}

// PublicRefOut names a household, a tag, a category or a tool.
type PublicRefOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

// PublicCookbookOut is a public cookbook.
type PublicCookbookOut struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Household   string    `json:"household" doc:"The name of the household of the cookbook"`
}

// PublicGroupOut is what a person who is not signed in can read about a group.
type PublicGroupOut struct {
	Name       string              `json:"name"`
	Slug       string              `json:"slug"`
	Households []PublicRefOut      `json:"households" nullable:"false" doc:"The households that are not private"`
	Cookbooks  []PublicCookbookOut `json:"cookbooks" nullable:"false" doc:"The public cookbooks of those households"`
	Categories []PublicRefOut      `json:"categories" nullable:"false" doc:"The categories that a public recipe has"`
	Tags       []PublicRefOut      `json:"tags" nullable:"false" doc:"The tags that a public recipe has"`
	Tools      []PublicRefOut      `json:"tools" nullable:"false" doc:"The tools that a public recipe has"`
}

func publicRefsOut(refs []sharing.Ref) []PublicRefOut {
	out := make([]PublicRefOut, 0, len(refs))
	for _, r := range refs {
		out = append(out, PublicRefOut(r))
	}
	return out
}

// forReader makes a recipe ready for a person who is not signed in: the
// person cannot change it, and a link to another recipe stays only when
// the person can read that recipe too. An ingredient that is another
// recipe keeps its name.
func forReader(out *RecipeOut, readable map[uuid.UUID]recipes.Summary) {
	out.CanEdit, out.CanDelete = false, false
	out.OwnerID = nil
	for i := range out.Ingredients {
		if ref := out.Ingredients[i].Recipe; ref != nil {
			if _, ok := readable[ref.ID]; !ok {
				ref.Slug = ""
			}
		}
	}
}

// withToken changes the addresses of the image and the files of a recipe
// to the addresses of a share link. The text of the recipe can show a
// file of the recipe as a picture, so the text changes too.
func withToken(out *RecipeOut, token string) {
	from := "/api/v1/recipes/" + out.ID.String() + "/"
	to := "/api/v1/shared/" + token + "/"
	swap := func(s string) string { return strings.ReplaceAll(s, from, to) }
	if out.Image != nil {
		out.Image.Original, out.Image.Medium, out.Image.Small = swap(out.Image.Original), swap(out.Image.Medium), swap(out.Image.Small)
	}
	for i := range out.Assets {
		out.Assets[i].URL = swap(out.Assets[i].URL)
	}
	out.Description = swap(out.Description)
	for i := range out.Instructions {
		out.Instructions[i].Text = swap(out.Instructions[i].Text)
	}
	for i := range out.Notes {
		out.Notes[i].Text = swap(out.Notes[i].Text)
	}
}

const shareLinkDoc = `A share link lets a person who is not signed in read one recipe, also when the recipe is not public. The address of the link has a secret token, and each person who has the address can read the recipe, its picture and its files until the link ends.

Every person of your group can make, read and delete the links of the recipes of the group. A recipe can have 20 links at a time.`

const publicDoc = `No sign-in is necessary. The public pages of a group show the recipes that are public (the setting ` + "`public`" + ` of a recipe) and that are of a household that is not private (the setting ` + "`private`" + ` of a household). A group has public pages when one of its households is not private. If not, the answer is 404, the same as for a group that does not exist.`

func (h *handlers) registerSharing(a huma.API) {
	h.registerShareLinks(a)
	h.registerShared(a)
	h.registerPublic(a)
}

func (h *handlers) registerShareLinks(a huma.API) {
	tags := []string{"Sharing"}
	type listInput struct {
		RecipeID uuid.UUID `query:"recipeId" required:"true" doc:"The recipe"`
	}
	type listOutput struct{ Body ShareLinksOut }
	type itemOutput struct{ Body ShareLinkOut }
	type createInput struct{ Body ShareLinkBody }

	huma.Register(a, huma.Operation{
		OperationID: "list-share-links", Method: http.MethodGet, Path: "/api/v1/share-links",
		Summary: "The share links of a recipe", Description: shareLinkDoc + "\n\nThe answer has the links that have not ended, the oldest first.",
		Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		links, err := h.Sharing.Links(ctx, who, in.RecipeID)
		if err != nil {
			return nil, h.fail(ctx, "list share links", err)
		}
		out := &listOutput{Body: ShareLinksOut{Items: make([]ShareLinkOut, 0, len(links))}}
		for _, l := range links {
			out.Body.Items = append(out.Body.Items, h.shareLinkOut(l))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-share-link", Method: http.MethodPost, Path: "/api/v1/share-links",
		Summary: "Make a share link for a recipe", Description: shareLinkDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		link, err := h.Sharing.CreateLink(ctx, who, in.Body.RecipeID, in.Body.Days, time.Now())
		if err != nil {
			return nil, h.fail(ctx, "create share link", err)
		}
		return &itemOutput{Body: h.shareLinkOut(link)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-share-link", Method: http.MethodDelete, Path: "/api/v1/share-links/{id}",
		Summary: "Delete a share link", Description: "The address of the link stops working at once.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Sharing.DeleteLink(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete share link", err)
		}
		return nil, nil
	})
}

// sharedHeaders are for every answer that a share link gives: the address
// has a secret, so no cache between the server and the person keeps the
// answer, and a link on the page does not send the address to another site.
func sharedHeaders(hd http.Header) {
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("X-Robots-Tag", "noindex")
}

func (h *handlers) registerShared(a huma.API) {
	tags := []string{"Sharing"}
	notFound := []int{http.StatusNotFound}
	type tokenInput struct {
		Token string `path:"token" maxLength:"128" doc:"The token of the share link"`
	}
	type sharedOutput struct {
		CacheControl   string `header:"Cache-Control"`
		ReferrerPolicy string `header:"Referrer-Policy"`
		Robots         string `header:"X-Robots-Tag"`
		Body           SharedRecipeOut
	}

	huma.Register(a, huma.Operation{
		OperationID: "get-shared-recipe", Method: http.MethodGet, Path: "/api/v1/shared/{token}",
		Summary:     "The recipe of a share link",
		Description: "No sign-in is necessary: the token in the address is the secret. The answer is 404 when no link has the token, and when the link has ended.\n\nThe recipe has no marks, comments or timeline. A line that uses another recipe as its ingredient has the name of that recipe and an empty slug, because the link is for one recipe.",
		Tags:        tags, Errors: notFound,
	}, func(ctx context.Context, in *tokenInput) (*sharedOutput, error) {
		link, reader, err := h.Sharing.Shared(ctx, in.Token)
		if err != nil {
			return nil, h.fail(ctx, "get shared recipe", err)
		}
		r, err := h.Recipes.Get(ctx, reader, link.RecipeID)
		if err != nil {
			return nil, h.fail(ctx, "get shared recipe", err)
		}
		out := &sharedOutput{
			CacheControl: "private, no-store", ReferrerPolicy: "no-referrer", Robots: "noindex",
			Body: SharedRecipeOut{
				Recipe: recipeOut(r), ExpiresAt: link.ExpiresAt,
				ExportURL: "/api/v1/shared/" + link.Token + "/export/recipe.zip",
			},
		}
		forReader(&out.Body.Recipe, nil)
		withToken(&out.Body.Recipe, link.Token)
		return out, nil
	})

	type imageInput struct {
		Token string `path:"token" maxLength:"128" doc:"The token of the share link"`
		File  string `path:"file" enum:"original.webp,medium.webp,small.webp"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "get-shared-recipe-image", Method: http.MethodGet, Path: "/api/v1/shared/{token}/images/{file}",
		Summary: "The image of the recipe of a share link", Description: "The addresses are in the image field of the recipe of the link.",
		Tags: tags, Errors: notFound, Responses: binary("The image", "image/webp"),
	}, func(ctx context.Context, in *imageInput) (*huma.StreamResponse, error) {
		link, reader, err := h.Sharing.Shared(ctx, in.Token)
		if err != nil {
			return nil, h.fail(ctx, "get shared recipe image", err)
		}
		size, _ := media.ParseSize(strings.TrimSuffix(in.File, ".webp"))
		f, err := h.Recipes.Image(ctx, reader, link.RecipeID, size)
		if err != nil {
			return nil, h.fail(ctx, "get shared recipe image", err)
		}
		return sendFile(f, in.File, func(hd http.Header) {
			hd.Set("Content-Type", "image/webp")
			hd.Set("Cache-Control", "private, no-cache")
			sharedHeaders(hd)
		}), nil
	})

	type assetInput struct {
		Token   string    `path:"token" maxLength:"128" doc:"The token of the share link"`
		AssetID uuid.UUID `path:"assetId"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "get-shared-recipe-asset", Method: http.MethodGet, Path: "/api/v1/shared/{token}/assets/{assetId}",
		Summary:     "A file of the recipe of a share link",
		Description: "Bitmap images are sent to show in a page. Every other file is sent as a download.",
		Tags:        tags, Errors: notFound, Responses: binary("The file", "application/octet-stream"),
	}, func(ctx context.Context, in *assetInput) (*huma.StreamResponse, error) {
		link, reader, err := h.Sharing.Shared(ctx, in.Token)
		if err != nil {
			return nil, h.fail(ctx, "get shared recipe asset", err)
		}
		asset, f, err := h.Recipes.Asset(ctx, reader, link.RecipeID, in.AssetID)
		if err != nil {
			return nil, h.fail(ctx, "get shared recipe asset", err)
		}
		return sendFile(f, asset.FileName, func(hd http.Header) {
			assetHeaders(hd, asset)
			hd.Set("Cache-Control", "private, no-cache")
			sharedHeaders(hd)
		}), nil
	})

	type exportInput struct {
		Token string `path:"token" maxLength:"128" doc:"The token of the share link"`
		File  string `path:"file" enum:"recipe.zip,recipe.json"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "export-shared-recipe", Method: http.MethodGet, Path: "/api/v1/shared/{token}/export/{file}",
		Summary:     "The recipe of a share link as a file",
		Description: "The same file as GET /api/v1/recipes/{id}/export/{file}. A person with an account on a Mealie server can import it there.",
		Tags:        tags, Errors: notFound, Responses: binary("The recipe", "application/zip", "application/json"),
	}, func(ctx context.Context, in *exportInput) (*huma.StreamResponse, error) {
		link, reader, err := h.Sharing.Shared(ctx, in.Token)
		if err != nil {
			return nil, h.fail(ctx, "export shared recipe", err)
		}
		asZip := in.File != "recipe.json"
		e, err := h.RecipeFiles.Export(ctx, reader, link.RecipeID, asZip)
		if err != nil {
			return nil, h.fail(ctx, "export shared recipe", err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer e.Close()
			contentType, ext := "application/zip", ".zip"
			if !asZip {
				contentType, ext = "application/json", ".json"
			}
			hctx.SetHeader("Content-Type", contentType)
			hctx.SetHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": e.Slug + ext}))
			hctx.SetHeader("Cache-Control", "private, no-store")
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			hctx.SetHeader("Referrer-Policy", "no-referrer")
			hctx.SetHeader("X-Robots-Tag", "noindex")
			var err error
			if asZip {
				err = e.WriteZip(hctx.BodyWriter())
			} else {
				enc := json.NewEncoder(hctx.BodyWriter())
				enc.SetIndent("", "  ")
				err = enc.Encode(e.Document)
			}
			if err != nil && hctx.Context().Err() == nil {
				h.Log.ErrorContext(hctx.Context(), "request failed", "op", "write shared recipe export", "recipe", link.RecipeID, "error", err)
			}
		}}, nil
	})
}

func (h *handlers) registerPublic(a huma.API) {
	tags := []string{"Public pages"}
	notFound := []int{http.StatusNotFound}
	type groupInput struct {
		Group string `path:"group" maxLength:"128" doc:"The slug of the group"`
	}
	type groupOutput struct{ Body PublicGroupOut }

	huma.Register(a, huma.Operation{
		OperationID: "get-public-group", Method: http.MethodGet, Path: "/api/v1/public/groups/{group}",
		Summary: "The public data of a group", Description: publicDoc,
		Tags: tags, Errors: notFound,
	}, func(ctx context.Context, in *groupInput) (*groupOutput, error) {
		g, err := h.Sharing.Group(ctx, in.Group)
		if err != nil {
			return nil, h.fail(ctx, "get public group", err)
		}
		out := &groupOutput{Body: PublicGroupOut{
			Name: g.Name, Slug: g.Slug, Households: publicRefsOut(g.Households),
			Cookbooks:  make([]PublicCookbookOut, 0, len(g.Cookbooks)),
			Categories: publicRefsOut(g.Categories), Tags: publicRefsOut(g.Tags), Tools: publicRefsOut(g.Tools),
		}}
		for _, b := range g.Cookbooks {
			out.Body.Cookbooks = append(out.Body.Cookbooks, PublicCookbookOut{
				ID: b.ID, Name: b.Name, Slug: b.Slug, Description: b.Description, Household: b.HouseholdName,
			})
		}
		return out, nil
	})

	type listInput struct {
		Group    string `path:"group" maxLength:"128" doc:"The slug of the group"`
		Q        string `query:"q" maxLength:"200" doc:"Search text. Every word must be in the name, the description or the ingredients."`
		Filter   string `query:"filter" maxLength:"2000"`
		Cookbook string `query:"cookbook" maxLength:"128" doc:"The id or the slug of a public cookbook of the group. Only the recipes of the cookbook are in the list."`
		Sort     string `query:"sort" enum:"relevance,name,createdAt,updatedAt,rating,random" doc:"Default: relevance when there is search text, name otherwise. rating is the average of the group."`
		Order    string `query:"order" enum:"asc,desc" default:"asc" doc:"Not used by relevance and random"`
		Seed     string `query:"seed" maxLength:"64" doc:"Makes a random order repeatable. The cursor remembers it for the next pages."`
		Limit    int    `query:"limit" minimum:"1" maximum:"200" default:"50" doc:"Page size"`
		Cursor   string `query:"cursor" maxLength:"2048" doc:"nextCursor of the previous page. Send the same sort and order with it."`
	}
	type listOutput struct{ Body Page[RecipeSummaryOut] }
	const listPath = "/api/v1/public/groups/{group}/recipes"

	huma.Register(a, huma.Operation{
		OperationID: "list-public-recipes", Method: http.MethodGet, Path: listPath,
		Summary:     "List the public recipes of a group",
		Description: publicDoc + "\n\nThe list works as GET /api/v1/recipes does. The recipes have no marks.",
		Tags:        tags, Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		g, err := h.Sharing.Group(ctx, in.Group)
		if err != nil {
			return nil, h.fail(ctx, "list public recipes", err)
		}
		// The filter of a visitor cannot use the fields that are about
		// one person. The filter of a cookbook can: a person of the
		// group wrote it.
		if err := recipes.CheckPublicFilter(in.Filter); err != nil {
			return nil, h.fail(ctx, "list public recipes", err)
		}
		where := in.Filter
		if in.Cookbook != "" {
			book, err := g.PublicCookbook(in.Cookbook)
			if err != nil {
				return nil, h.fail(ctx, "list public recipes of a cookbook", err)
			}
			where = recipes.BothFilters(book.Filter, in.Filter)
		}
		p, err := h.Recipes.List(ctx, recipes.Visitor(g.ID), recipes.ListQuery{
			Q: in.Q, Filter: where, Sort: recipes.Sort(in.Sort), Descending: in.Order == "desc",
			Seed: in.Seed, Limit: in.Limit, Cursor: in.Cursor,
		})
		if err != nil {
			return nil, h.fail(ctx, "list public recipes", err)
		}
		out := &listOutput{Body: Page[RecipeSummaryOut]{Items: make([]RecipeSummaryOut, 0, len(p.Items))}}
		for _, s := range p.Items {
			item := recipeSummaryOut(s)
			item.OwnerID = nil
			out.Body.Items = append(out.Body.Items, item)
		}
		if p.NextCursor != "" {
			out.Body.NextCursor = &p.NextCursor
		}
		return out, nil
	})
	for _, param := range a.OpenAPI().Paths[listPath].Get.Parameters {
		if param.Name == "filter" {
			param.Description = recipeFilterDoc + strings.Join(recipes.PublicFields.Fields(), ", ") + "."
		}
	}

	type recipeInput struct {
		Group string `path:"group" maxLength:"128" doc:"The slug of the group"`
		Slug  string `path:"slug" maxLength:"128" doc:"The slug of the recipe"`
	}
	type recipeOutput struct{ Body RecipeOut }
	huma.Register(a, huma.Operation{
		OperationID: "get-public-recipe", Method: http.MethodGet, Path: "/api/v1/public/groups/{group}/recipes/{slug}",
		Summary:     "A public recipe of a group",
		Description: publicDoc + "\n\nThe recipe has no marks, comments or timeline. A line that uses another recipe as its ingredient has the slug of that recipe only when that recipe is public too. If not, the slug is empty.\n\nThe addresses of the image and the files of a public recipe need no sign-in.",
		Tags:        tags, Errors: notFound,
	}, func(ctx context.Context, in *recipeInput) (*recipeOutput, error) {
		g, err := h.Sharing.Group(ctx, in.Group)
		if err != nil {
			return nil, h.fail(ctx, "get public recipe", err)
		}
		visitor := recipes.Visitor(g.ID)
		r, err := h.Recipes.GetBySlug(ctx, visitor, in.Slug)
		if err != nil {
			return nil, h.fail(ctx, "get public recipe", err)
		}
		out := &recipeOutput{Body: recipeOut(r)}
		var used []uuid.UUID
		for _, i := range r.Ingredients {
			if i.Recipe != nil {
				used = append(used, i.Recipe.ID)
			}
		}
		readable, err := h.Recipes.Summaries(ctx, visitor, used)
		if err != nil {
			return nil, h.fail(ctx, "get public recipe", err)
		}
		forReader(&out.Body, readable)
		return out, nil
	})
	h.registerPublicFinder(a, tags)
}

// PublicFoodsOut is the list of the foods of the public recipes of a group.
type PublicFoodsOut struct {
	Items []FoodRefOut `json:"items" nullable:"false" doc:"By name"`
}

const publicSuggestionsDoc = `Finds public recipes of the group for the foods and the tools that a visitor has. It works as GET /api/v1/recipes/suggestions does, without the foods and the tools on hand: a visitor has no household.`

// registerPublicFinder registers the recipe finder of the public pages.
func (h *handlers) registerPublicFinder(a huma.API, tags []string) {
	type foodsInput struct {
		Group string `path:"group" maxLength:"128" doc:"The slug of the group"`
	}
	type foodsOutput struct{ Body PublicFoodsOut }
	huma.Register(a, huma.Operation{
		OperationID: "list-public-foods", Method: http.MethodGet, Path: "/api/v1/public/groups/{group}/foods",
		Summary:     "The foods of the public recipes of a group",
		Description: publicDoc + "\n\nThe foods that an ingredient line of a public recipe has, for the recipe finder.",
		Tags:        tags, Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, in *foodsInput) (*foodsOutput, error) {
		g, err := h.Sharing.Group(ctx, in.Group)
		if err != nil {
			return nil, h.fail(ctx, "list public foods", err)
		}
		foods, err := h.Sharing.Foods(ctx, g.ID)
		if err != nil {
			return nil, h.fail(ctx, "list public foods", err)
		}
		out := &foodsOutput{Body: PublicFoodsOut{Items: make([]FoodRefOut, 0, len(foods))}}
		for _, f := range foods {
			out.Body.Items = append(out.Body.Items, FoodRefOut(f))
		}
		return out, nil
	})

	type suggestInput struct {
		Group                string      `path:"group" maxLength:"128" doc:"The slug of the group"`
		FoodIDs              []uuid.UUID `query:"foodIds,explode" maxItems:"100" doc:"Foods that you have. Repeat the parameter for each food."`
		ToolIDs              []uuid.UUID `query:"toolIds,explode" maxItems:"100" doc:"Tools that you have. Repeat the parameter for each tool."`
		IncludeSubstitutions bool        `query:"includeSubstitutions" default:"true"`
		MaxMissingFoods      int         `query:"maxMissingFoods" minimum:"0" maximum:"100" default:"5"`
		MaxMissingTools      int         `query:"maxMissingTools" minimum:"0" maximum:"100" default:"5"`
		Filter               string      `query:"filter" maxLength:"2000"`
		Limit                int         `query:"limit" minimum:"1" maximum:"100" default:"20"`
	}
	type suggestOutput struct{ Body RecipeSuggestionsOut }
	const path = "/api/v1/public/groups/{group}/suggestions"
	huma.Register(a, huma.Operation{
		OperationID: "suggest-public-recipes", Method: http.MethodGet, Path: path,
		Summary:     "Find public recipes for what you have",
		Description: publicDoc + "\n\n" + publicSuggestionsDoc,
		Tags:        tags, Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *suggestInput) (*suggestOutput, error) {
		g, err := h.Sharing.Group(ctx, in.Group)
		if err != nil {
			return nil, h.fail(ctx, "suggest public recipes", err)
		}
		found, err := h.Recipes.Suggest(ctx, recipes.Visitor(g.ID), recipes.SuggestQuery{
			FoodIDs: in.FoodIDs, ToolIDs: in.ToolIDs, Substitutions: in.IncludeSubstitutions,
			MaxMissingFoods: in.MaxMissingFoods, MaxMissingTools: in.MaxMissingTools,
			Filter: in.Filter, Limit: in.Limit,
		})
		if err != nil {
			return nil, h.fail(ctx, "suggest public recipes", err)
		}
		out := &suggestOutput{Body: suggestionsOut(found)}
		for i := range out.Body.Items {
			out.Body.Items[i].Recipe.OwnerID = nil
		}
		return out, nil
	})
	for _, param := range a.OpenAPI().Paths[path].Get.Parameters {
		if param.Name == "filter" {
			param.Description = recipeFilterDoc + strings.Join(recipes.PublicFields.Fields(), ", ") + "."
		}
	}
}

// assetHeaders sets the headers for a file of a recipe.
func assetHeaders(hd http.Header, asset store.RecipeAsset) {
	disposition := "attachment"
	if media.ShowsInline(asset.FileName) {
		disposition = "inline"
	}
	hd.Set("Content-Type", media.ContentType(asset.FileName))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": asset.FileName}))
	// An uploaded file must never run as a page of this site.
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
}
