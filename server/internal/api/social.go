package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/social"
)

// RecipeMarksOut is what your group, you and your household think of a recipe.
type RecipeMarksOut struct {
	Rating      *float64   `json:"rating,omitempty" doc:"The average of the ratings of your group, from 0.5 to 5. Absent when nobody gave a rating."`
	RatingCount int        `json:"ratingCount" doc:"How many people gave a rating"`
	MyRating    *float64   `json:"myRating,omitempty" doc:"Your rating. Absent when you gave none."`
	Favorite    bool       `json:"favorite" doc:"True when the recipe is one of your favorites"`
	LastMade    *time.Time `json:"lastMade,omitempty" doc:"The last time your household made the recipe. Absent when it never did."`
	TimesMade   int        `json:"timesMade" doc:"How many times your household made the recipe"`
}

func recipeMarksOut(m social.Marks) *RecipeMarksOut {
	return &RecipeMarksOut{
		Rating: m.Rating, RatingCount: m.RatingCount, MyRating: m.MyRating,
		Favorite: m.Favorite, LastMade: m.LastMade, TimesMade: m.TimesMade,
	}
}

// withMarks puts the marks on recipes that go to a client.
func (h *handlers) withMarks(ctx context.Context, who recipes.Actor, items ...*RecipeSummaryOut) error {
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	marks, err := h.Social.Marks(ctx, who, ids)
	if err != nil {
		return err
	}
	for _, it := range items {
		if m, ok := marks[it.ID]; ok {
			it.Marks = recipeMarksOut(m)
		}
	}
	return nil
}

// RecipeRatingBody is a rating of a recipe.
type RecipeRatingBody struct {
	Rating float64 `json:"rating" minimum:"0.5" maximum:"5" multipleOf:"0.5" doc:"From 0.5 to 5 in steps of a half"`
}

// PersonRefOut is a person of your group.
type PersonRefOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func personRefOut(id *uuid.UUID, name string) *PersonRefOut {
	if id == nil {
		return nil
	}
	return &PersonRefOut{ID: *id, Name: name}
}

// RecipeCommentOut is a comment on a recipe.
type RecipeCommentOut struct {
	ID        uuid.UUID     `json:"id"`
	RecipeID  uuid.UUID     `json:"recipeId"`
	User      *PersonRefOut `json:"user,omitempty" doc:"The writer. Absent when the account is deleted."`
	Text      string        `json:"text"`
	CanEdit   bool          `json:"canEdit" doc:"True when you wrote the comment"`
	CanDelete bool          `json:"canDelete" doc:"True when you wrote the comment, or you are an admin"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt" doc:"Later than createdAt when the writer changed the text"`
}

// RecipeCommentsOut is the comments of a recipe.
type RecipeCommentsOut struct {
	Items []RecipeCommentOut `json:"items" nullable:"false"`
}

// RecipeCommentBody is the text of a comment.
type RecipeCommentBody struct {
	Text string `json:"text" minLength:"1" maxLength:"5000"`
}

func recipeCommentOut(c social.Comment, a recipes.Actor) RecipeCommentOut {
	return RecipeCommentOut{
		ID: c.ID, RecipeID: c.RecipeID, User: personRefOut(c.UserID, c.UserName), Text: c.Body,
		CanEdit: c.CanEdit(a), CanDelete: c.CanDelete(a), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// TimelineRecipeOut is the recipe of a timeline entry.
type TimelineRecipeOut struct {
	ID    uuid.UUID       `json:"id"`
	Name  string          `json:"name"`
	Slug  string          `json:"slug"`
	Image *RecipeImageOut `json:"image,omitempty"`
}

// TimelineHouseholdOut is the household of a timeline entry.
type TimelineHouseholdOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// TimelineEventOut is an entry of the timeline.
type TimelineEventOut struct {
	ID         uuid.UUID            `json:"id" doc:"For a created entry, this is the id of the recipe"`
	Kind       string               `json:"kind" enum:"made,note,created" doc:"made: a household made the recipe. note: free text. created: the recipe was added."`
	Recipe     TimelineRecipeOut    `json:"recipe"`
	Household  TimelineHouseholdOut `json:"household" doc:"The household that made the recipe, wrote the note, or has the recipe"`
	User       *PersonRefOut        `json:"user,omitempty" doc:"The person who wrote the entry, or the owner of a new recipe. Absent when the account is deleted."`
	Meal       string               `json:"meal,omitempty" enum:"breakfast,lunch,dinner,side,snack,drink,dessert" doc:"The meal that the recipe was made for, when somebody said"`
	Message    string               `json:"message"`
	HappenedAt time.Time            `json:"happenedAt"`
	CanEdit    bool                 `json:"canEdit" doc:"True for a made entry or a note of your household, and for an admin"`
	CreatedAt  time.Time            `json:"createdAt"`
	UpdatedAt  time.Time            `json:"updatedAt"`
}

// TimelineEventBody is a new timeline entry.
type TimelineEventBody struct {
	Kind       string     `json:"kind" enum:"made,note"`
	Meal       string     `json:"meal,omitempty" enum:"breakfast,lunch,dinner,side,snack,drink,dessert" doc:"Only for a made entry"`
	Message    string     `json:"message,omitempty" maxLength:"2000" doc:"A note needs it"`
	HappenedAt *time.Time `json:"happenedAt,omitempty" doc:"Leave out for now. Not more than a day in the future."`
}

// TimelineEventChangeBody is a change of a timeline entry. It replaces the
// meal and the message.
type TimelineEventChangeBody struct {
	Meal       string     `json:"meal,omitempty" enum:"breakfast,lunch,dinner,side,snack,drink,dessert" doc:"Only for a made entry"`
	Message    string     `json:"message,omitempty" maxLength:"2000" doc:"A note needs it"`
	HappenedAt *time.Time `json:"happenedAt,omitempty" doc:"Leave out to keep the time"`
}

func eventTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// timelineOut joins timeline entries with their recipes.
func (h *handlers) timelineOut(ctx context.Context, who recipes.Actor, events []social.Event) ([]TimelineEventOut, error) {
	ids := make([]uuid.UUID, 0, len(events))
	for _, e := range events {
		ids = append(ids, e.RecipeID)
	}
	found, err := h.Recipes.Summaries(ctx, who, ids)
	if err != nil {
		return nil, err
	}
	out := make([]TimelineEventOut, 0, len(events))
	for _, e := range events {
		r, ok := found[e.RecipeID]
		if !ok {
			// The recipe was deleted a moment before.
			continue
		}
		out = append(out, TimelineEventOut{
			ID: e.ID, Kind: e.Kind,
			Recipe:    TimelineRecipeOut{ID: r.ID, Name: r.Name, Slug: r.Slug, Image: recipeImageOut(r.ID, r.ImageVersion)},
			Household: TimelineHouseholdOut{ID: e.HouseholdID, Name: e.HouseholdName},
			User:      personRefOut(e.UserID, e.UserName),
			Meal:      e.Meal, Message: e.Message, HappenedAt: e.HappenedAt,
			CanEdit: e.CanEdit(who), CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		})
	}
	return out, nil
}

const marksDoc = "Each person has their own favorites and their own rating of a recipe. The rating of a recipe is the average of the ratings of your group."

const timelineDoc = `The timeline has what happened with the recipes of your group, newest first:

- made: a household made a recipe. The latest one is the "last made" of the recipe for that household.
- note: free text of a household about a recipe.
- created: a recipe was added. This entry comes from the recipe, and nobody can change it.

The people of a household can change and delete its made entries and its notes. An admin can do that for all households.`

func (h *handlers) registerSocial(a huma.API) {
	errs := []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity}
	marks := []string{"Favorites and ratings"}
	type marksOutput struct{ Body RecipeMarksOut }
	type ratingInput struct {
		ID   uuid.UUID `path:"id"`
		Body RecipeRatingBody
	}
	answerMarks := func(ctx context.Context, what string, m social.Marks, err error) (*marksOutput, error) {
		if err != nil {
			return nil, h.fail(ctx, what, err)
		}
		return &marksOutput{Body: *recipeMarksOut(m)}, nil
	}

	huma.Register(a, huma.Operation{
		OperationID: "rate-recipe", Method: http.MethodPut, Path: "/api/v1/recipes/{id}/rating",
		Summary: "Give a recipe your rating", Description: marksDoc + " The answer has the new average.",
		Tags: marks, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *ratingInput) (*marksOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		m, err := h.Social.Rate(ctx, who, in.ID, &in.Body.Rating)
		return answerMarks(ctx, "rate recipe", m, err)
	})
	huma.Register(a, huma.Operation{
		OperationID: "unrate-recipe", Method: http.MethodDelete, Path: "/api/v1/recipes/{id}/rating",
		Summary: "Take your rating away", Tags: marks, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idPath) (*marksOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		m, err := h.Social.Rate(ctx, who, in.ID, nil)
		return answerMarks(ctx, "remove rating", m, err)
	})
	huma.Register(a, huma.Operation{
		OperationID: "favorite-recipe", Method: http.MethodPut, Path: "/api/v1/recipes/{id}/favorite",
		Summary: "Make a recipe one of your favorites", Description: marksDoc + " `GET /api/v1/recipes?filter=favorite = true` gives your favorites.",
		Tags: marks, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idPath) (*marksOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		m, err := h.Social.SetFavorite(ctx, who, in.ID, true)
		return answerMarks(ctx, "favorite recipe", m, err)
	})
	huma.Register(a, huma.Operation{
		OperationID: "unfavorite-recipe", Method: http.MethodDelete, Path: "/api/v1/recipes/{id}/favorite",
		Summary: "Take a recipe out of your favorites", Tags: marks, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idPath) (*marksOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		m, err := h.Social.SetFavorite(ctx, who, in.ID, false)
		return answerMarks(ctx, "unfavorite recipe", m, err)
	})

	comments := []string{"Comments"}
	type commentsOutput struct{ Body RecipeCommentsOut }
	type commentOutput struct{ Body RecipeCommentOut }
	type commentInput struct {
		ID   uuid.UUID `path:"id"`
		Body RecipeCommentBody
	}
	type commentsInput struct {
		RecipeID uuid.UUID `query:"recipeId" required:"true" doc:"The recipe"`
	}
	changeErrs := []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity}

	huma.Register(a, huma.Operation{
		OperationID: "list-recipe-comments", Method: http.MethodGet, Path: "/api/v1/comments",
		Summary: "List the comments of a recipe", Description: "Every person of your group can read and write comments. The oldest comment is first.",
		Tags: comments, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *commentsInput) (*commentsOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		list, err := h.Social.Comments(ctx, who, in.RecipeID)
		if err != nil {
			return nil, h.fail(ctx, "list comments", err)
		}
		out := &commentsOutput{Body: RecipeCommentsOut{Items: make([]RecipeCommentOut, 0, len(list))}}
		for _, c := range list {
			out.Body.Items = append(out.Body.Items, recipeCommentOut(c, who))
		}
		return out, nil
	})
	huma.Register(a, huma.Operation{
		OperationID: "create-recipe-comment", Method: http.MethodPost, Path: "/api/v1/recipes/{id}/comments",
		Summary:     "Write a comment on a recipe",
		Description: "A recipe with the setting \"disable comments\" takes no new comments (409). A recipe can have 1000 comments.",
		Tags:        comments, Security: signedIn, DefaultStatus: http.StatusCreated, Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *commentInput) (*commentOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		c, err := h.Social.AddComment(ctx, who, in.ID, in.Body.Text)
		if err != nil {
			return nil, h.fail(ctx, "create comment", err)
		}
		return &commentOutput{Body: recipeCommentOut(c, who)}, nil
	})
	huma.Register(a, huma.Operation{
		OperationID: "update-recipe-comment", Method: http.MethodPut, Path: "/api/v1/comments/{id}",
		Summary: "Change the text of your comment", Description: "Only the writer can change a comment.",
		Tags: comments, Security: signedIn, Errors: changeErrs,
	}, func(ctx context.Context, in *commentInput) (*commentOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		c, err := h.Social.EditComment(ctx, who, in.ID, in.Body.Text)
		if err != nil {
			return nil, h.fail(ctx, "update comment", err)
		}
		return &commentOutput{Body: recipeCommentOut(c, who)}, nil
	})
	huma.Register(a, huma.Operation{
		OperationID: "delete-recipe-comment", Method: http.MethodDelete, Path: "/api/v1/comments/{id}",
		Summary: "Delete a comment", Description: "The writer and an admin can delete a comment.",
		Tags: comments, Security: signedIn, DefaultStatus: http.StatusNoContent, Errors: changeErrs,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Social.RemoveComment(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete comment", err)
		}
		return nil, nil
	})

	timeline := []string{"Timeline"}
	type timelineInput struct {
		RecipeID    string   `query:"recipeId" format:"uuid" doc:"Only the entries of this recipe"`
		HouseholdID string   `query:"householdId" format:"uuid" doc:"Only the entries of this household"`
		Kinds       []string `query:"kinds" enum:"made,note,created" doc:"Only these kinds, with commas between them. Leave out for all kinds."`
		Limit       int      `query:"limit" minimum:"1" maximum:"100" default:"30" doc:"Page size"`
		Cursor      string   `query:"cursor" maxLength:"512" doc:"nextCursor of the previous page. Send the same options with it."`
	}
	type timelineOutput struct{ Body Page[TimelineEventOut] }
	type eventOutput struct{ Body TimelineEventOut }
	type eventInput struct {
		ID   uuid.UUID `path:"id"`
		Body TimelineEventBody
	}
	type eventChange struct {
		ID   uuid.UUID `path:"id"`
		Body TimelineEventChangeBody
	}
	answerEvent := func(ctx context.Context, what string, who recipes.Actor, e social.Event, err error) (*eventOutput, error) {
		if err != nil {
			return nil, h.fail(ctx, what, err)
		}
		out, err := h.timelineOut(ctx, who, []social.Event{e})
		if err != nil {
			return nil, h.fail(ctx, what, err)
		}
		if len(out) == 0 {
			return nil, h.fail(ctx, what, social.ErrNotFound)
		}
		return &eventOutput{Body: out[0]}, nil
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-timeline", Method: http.MethodGet, Path: "/api/v1/timeline",
		Summary: "List the timeline", Description: timelineDoc,
		Tags: timeline, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *timelineInput) (*timelineOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		tq := social.TimelineQuery{Kinds: in.Kinds, Limit: in.Limit, Cursor: in.Cursor}
		for _, f := range []struct {
			text string
			to   **uuid.UUID
		}{{in.RecipeID, &tq.RecipeID}, {in.HouseholdID, &tq.HouseholdID}} {
			if f.text == "" {
				continue
			}
			id, err := uuid.Parse(f.text)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("An id is not valid.")
			}
			*f.to = &id
		}
		p, err := h.Social.Timeline(ctx, who, tq)
		if err != nil {
			return nil, h.fail(ctx, "list timeline", err)
		}
		items, err := h.timelineOut(ctx, who, p.Items)
		if err != nil {
			return nil, h.fail(ctx, "list timeline", err)
		}
		out := &timelineOutput{Body: Page[TimelineEventOut]{Items: items}}
		if p.NextCursor != "" {
			out.Body.NextCursor = &p.NextCursor
		}
		return out, nil
	})
	huma.Register(a, huma.Operation{
		OperationID: "create-timeline-event", Method: http.MethodPost, Path: "/api/v1/recipes/{id}/timeline",
		Summary:     "Say that your household made a recipe, or write a note",
		Description: "The entry is of your household. A made entry moves the \"last made\" of the recipe when it is the latest one.",
		Tags:        timeline, Security: signedIn, DefaultStatus: http.StatusCreated, Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *eventInput) (*eventOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		e, err := h.Social.AddEvent(ctx, who, in.ID, social.EventInput{
			Kind: in.Body.Kind, Meal: in.Body.Meal, Message: in.Body.Message, HappenedAt: eventTime(in.Body.HappenedAt),
		})
		return answerEvent(ctx, "create timeline entry", who, e, err)
	})
	huma.Register(a, huma.Operation{
		OperationID: "update-timeline-event", Method: http.MethodPut, Path: "/api/v1/timeline/{id}",
		Summary: "Change a timeline entry", Description: "The kind of an entry stays. A created entry cannot change.",
		Tags: timeline, Security: signedIn, Errors: changeErrs,
	}, func(ctx context.Context, in *eventChange) (*eventOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		e, err := h.Social.EditEvent(ctx, who, in.ID, social.EventInput{
			Meal: in.Body.Meal, Message: in.Body.Message, HappenedAt: eventTime(in.Body.HappenedAt),
		})
		return answerEvent(ctx, "update timeline entry", who, e, err)
	})
	huma.Register(a, huma.Operation{
		OperationID: "delete-timeline-event", Method: http.MethodDelete, Path: "/api/v1/timeline/{id}",
		Summary:     "Delete a timeline entry",
		Description: "When the latest made entry goes, the \"last made\" of the recipe goes back to the entry before it.",
		Tags:        timeline, Security: signedIn, DefaultStatus: http.StatusNoContent, Errors: changeErrs,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Social.RemoveEvent(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete timeline entry", err)
		}
		return nil, nil
	})
}
