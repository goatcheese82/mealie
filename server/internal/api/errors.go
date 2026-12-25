package api

import (
	"context"
	"errors"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/avatar"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/cookbooks"
	"github.com/goatcheese82/mealie/server/internal/filter"
	"github.com/goatcheese82/mealie/server/internal/imports"
	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/mstodo"
	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/recipezip"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/sharing"
	"github.com/goatcheese82/mealie/server/internal/shopping"
	"github.com/goatcheese82/mealie/server/internal/social"
)

// StatusClientClosed is the status of a request that the client stopped
// before the server had an answer. It is not in the HTTP standard; nginx
// uses the same number.
const StatusClientClosed = 499

// fail maps a service error to an HTTP error. It logs every error that becomes a 500.
func (h *handlers) fail(ctx context.Context, op string, err error) error {
	var (
		badFilter  *filter.Error
		badRecipe  *recipes.InvalidError
		noPage     *scrape.FetchError
		noModel    *ai.ProviderError
		badAddress *integrations.AddressError
		blocked    *recipes.BlockedError
		microsoft  *mstodo.GraphError
		ready      huma.StatusError
	)
	switch {
	case errors.As(err, &ready):
		// A request body check already made the HTTP error.
		return err
	case errors.As(err, &badFilter):
		return huma.Error422UnprocessableEntity("The filter is not valid: " + badFilter.Msg + " (position " + strconv.Itoa(badFilter.Pos+1) + ").")
	case errors.As(err, &badRecipe):
		return huma.Error422UnprocessableEntity(badRecipe.Msg)
	case errors.Is(err, imports.ErrNotFound), errors.Is(err, planner.ErrNotFound), errors.Is(err, avatar.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	case errors.Is(err, planner.ErrBadRecipe):
		return huma.Error422UnprocessableEntity("The recipe does not exist.")
	case errors.Is(err, planner.ErrNoContent):
		return huma.Error422UnprocessableEntity("An entry needs a recipe or a title.")
	case errors.Is(err, planner.ErrRange):
		return huma.Error422UnprocessableEntity("The last day must not be before the first day, and the range can be 371 days.")
	case errors.Is(err, planner.ErrBadOrder):
		return huma.Error422UnprocessableEntity("A list or an entry is in the order two times.")
	case errors.Is(err, planner.ErrChanged):
		return huma.Error409Conflict("The meal plan changed. Load it again and try again.")
	case errors.Is(err, planner.ErrNoMatch):
		return huma.Error409Conflict("No recipe fits the rules of the planner for this day and this meal.")
	case errors.Is(err, planner.ErrNoFilter):
		return huma.Error422UnprocessableEntity("A rule needs a filter.")
	case errors.Is(err, planner.ErrTooManyRules):
		return huma.Error409Conflict("Your household has the most rules it can have. Remove one first.")
	case errors.Is(err, shopping.ErrNotFound), errors.Is(err, cookbooks.ErrNotFound), errors.Is(err, social.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	case errors.Is(err, sharing.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	case errors.As(err, &badAddress):
		return huma.Error422UnprocessableEntity("The address of the notifier does not work: " + badAddress.Detail + ".")
	case errors.Is(err, integrations.ErrBadEvent):
		return huma.Error422UnprocessableEntity("A notifier can get only the kinds of events in eventTypes.")
	case errors.Is(err, integrations.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	case errors.Is(err, integrations.ErrNoName):
		return huma.Error422UnprocessableEntity("A name of 1 to 100 characters is necessary.")
	case errors.Is(err, integrations.ErrBadURL):
		return huma.Error422UnprocessableEntity("The address must start with http:// or https://, name a host and have no spaces.")
	case errors.Is(err, integrations.ErrBadTime):
		return huma.Error422UnprocessableEntity("The time of day must be from 00:00 to 23:59.")
	case errors.Is(err, integrations.ErrNotPost):
		return huma.Error422UnprocessableEntity("The server runs only the actions that send. The browser opens a link action.")
	case errors.Is(err, integrations.ErrTooMany):
		return huma.Error409Conflict("Your household has the most actions or webhooks it can have. Remove one first.")
	case errors.Is(err, mstodo.ErrOff):
		return huma.Error409Conflict("This server is not set up for Microsoft To Do. Its administrator can set MSTODO_CLIENT_ID and MSTODO_CLIENT_SECRET.")
	case errors.Is(err, mstodo.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	case errors.Is(err, mstodo.ErrNoAccount):
		return huma.Error409Conflict("Your household has no Microsoft account. Connect one first.")
	case errors.Is(err, mstodo.ErrSignIn):
		return huma.Error409Conflict("Microsoft does not take the sign-in of the account any more. Connect the account again.")
	case errors.Is(err, mstodo.ErrLinked):
		return huma.Error409Conflict("The shopping list or the list of Microsoft To Do has a link already.")
	case errors.Is(err, mstodo.ErrNoTodoList):
		return huma.Error422UnprocessableEntity("The Microsoft account does not have that list.")
	case errors.As(err, &microsoft):
		// The answer of Microsoft stays in the log.
		h.Log.WarnContext(ctx, "Microsoft answered with an error", "op", op, "error", err)
		return huma.Error502BadGateway("Microsoft answered with an error. Try again later.")
	case errors.Is(err, mstodo.ErrUnreachable):
		h.Log.WarnContext(ctx, "Microsoft did not answer", "op", op, "error", err)
		return huma.Error502BadGateway("Microsoft did not answer. Try again later.")
	case errors.Is(err, sharing.ErrTooMany):
		return huma.Error409Conflict("This recipe has the most share links it can have. Delete one first.")
	case errors.Is(err, sharing.ErrBadDays):
		return huma.Error422UnprocessableEntity("A share link works for 1 to 365 days.")
	case errors.Is(err, social.ErrForbidden):
		return errForbidden
	case errors.Is(err, social.ErrBadRating):
		return huma.Error422UnprocessableEntity("A rating is from 0.5 to 5 in steps of a half.")
	case errors.Is(err, social.ErrNoText):
		return huma.Error422UnprocessableEntity("Write some text.")
	case errors.Is(err, social.ErrTooLong):
		return huma.Error422UnprocessableEntity("The text is too long.")
	case errors.Is(err, social.ErrBadKind):
		return huma.Error422UnprocessableEntity("A timeline entry is \"made\" or \"note\".")
	case errors.Is(err, social.ErrBadMeal):
		return huma.Error422UnprocessableEntity("Only a made entry can have a meal, and it must be a meal of the planner.")
	case errors.Is(err, social.ErrBadTime):
		return huma.Error422UnprocessableEntity("The time must not be more than a day in the future.")
	case errors.Is(err, social.ErrCommentsOff):
		return huma.Error409Conflict("Comments are off for this recipe.")
	case errors.Is(err, social.ErrTooMany):
		return huma.Error409Conflict("This recipe has the most comments or timeline entries it can have. Remove some first.")
	case errors.Is(err, cookbooks.ErrNoName):
		return huma.Error422UnprocessableEntity("A cookbook needs a name.")
	case errors.Is(err, cookbooks.ErrBadOrder):
		return huma.Error422UnprocessableEntity("A cookbook is in the order two times.")
	case errors.Is(err, cookbooks.ErrTooMany):
		return huma.Error409Conflict("Your household has the most cookbooks it can have. Remove one first.")
	case errors.Is(err, shopping.ErrNoName):
		return huma.Error422UnprocessableEntity("A list needs a name.")
	case errors.Is(err, shopping.ErrNoContent):
		return huma.Error422UnprocessableEntity("An item needs a food or a note.")
	case errors.Is(err, shopping.ErrBadUnit):
		return huma.Error422UnprocessableEntity("The unit does not exist.")
	case errors.Is(err, shopping.ErrBadFood):
		return huma.Error422UnprocessableEntity("The food does not exist.")
	case errors.Is(err, shopping.ErrBadLabel):
		return huma.Error422UnprocessableEntity("A label does not exist.")
	case errors.Is(err, shopping.ErrBadRecipe):
		return huma.Error422UnprocessableEntity("A recipe does not exist.")
	case errors.Is(err, shopping.ErrBadOrder):
		return huma.Error422UnprocessableEntity("An id is in the order two times.")
	case errors.Is(err, shopping.ErrTooManyLists):
		return huma.Error409Conflict("Your household has the most shopping lists it can have. Remove one first.")
	case errors.Is(err, shopping.ErrTooManyItems):
		return huma.Error409Conflict("A shopping list can have 1000 items. Remove some first.")
	case errors.Is(err, imports.ErrNoURLs):
		return huma.Error422UnprocessableEntity("There is no web address to import.")
	case errors.Is(err, imports.ErrTooMany):
		return huma.Error422UnprocessableEntity("A batch can have 200 web addresses. Send the rest in another batch.")
	case errors.Is(err, imports.ErrBusy):
		return huma.Error409Conflict("Too many web addresses of your household wait for an import. Try again when some are done.")
	case errors.Is(err, imports.ErrAIOff), errors.Is(err, ai.ErrOff):
		return huma.Error409Conflict("This server has no AI model for that. Its administrator can set one.")
	case errors.Is(err, imports.ErrNoFiles):
		return huma.Error422UnprocessableEntity("Send one file or more in the field \"files\".")
	case errors.Is(err, imports.ErrMixedFiles):
		return huma.Error422UnprocessableEntity("Send the photos of one recipe, or one document, but not both and not two documents.")
	case errors.Is(err, imports.ErrFileType):
		return huma.Error422UnprocessableEntity("Mealie cannot read a file of this kind. Use photos, or a PDF, DOCX, ODT, RTF, HTML, Markdown or text file.")
	case errors.Is(err, imports.ErrFileTooLarge):
		return huma.Error413RequestEntityTooLarge("A file is too large. A photo can be 20 MB and a document 50 MB.")
	case errors.Is(err, ai.ErrRateLimited):
		return huma.Error503ServiceUnavailable("The AI provider refused the request because of a limit. Try again later.")
	case errors.As(err, &noModel):
		// The answer of the provider stays in the log: it can have details of its network.
		h.Log.WarnContext(ctx, "the AI provider failed", "op", op, "error", err)
		return huma.Error502BadGateway("The AI provider did not answer, or answered with an error.")
	case errors.Is(err, ai.ErrRefused), errors.Is(err, ai.ErrCutOff), errors.Is(err, ai.ErrBadAnswer):
		h.Log.WarnContext(ctx, "the AI model gave no usable answer", "op", op, "error", err)
		return huma.Error502BadGateway("The AI model gave an answer that Mealie cannot use. Try again, or use the reader with rules.")
	case errors.Is(err, scrape.ErrBadURL):
		return huma.Error422UnprocessableEntity("That is not a web address. Use an address that starts with http:// or https://.")
	case errors.Is(err, scrape.ErrBlocked):
		return huma.Error422UnprocessableEntity("This server may not open that address. It is not an address on the public internet, or the administrator blocked it.")
	case errors.Is(err, scrape.ErrNoRecipe):
		return huma.Error422UnprocessableEntity("No recipe was found. The page has no recipe data that Mealie can read.")
	case errors.Is(err, scrape.ErrEmpty):
		return huma.Error422UnprocessableEntity("There is no text to read a recipe from.")
	case errors.Is(err, scrape.ErrTooLarge):
		return huma.Error422UnprocessableEntity("The page is too large to read.")
	case errors.As(err, &noPage):
		h.Log.WarnContext(ctx, "a page did not load", "op", op, "error", err)
		if noPage.Status != 0 {
			return huma.Error502BadGateway("The site did not send the page. It answered with status " + strconv.Itoa(noPage.Status) + ".")
		}
		return huma.Error502BadGateway("The site did not answer. Check the address and try again.")
	case errors.Is(err, recipezip.ErrNewerVersion):
		return huma.Error422UnprocessableEntity("A newer version of Mealie made this file. Update this server to read it.")
	case errors.Is(err, recipezip.ErrTooLarge):
		return huma.Error413RequestEntityTooLarge("The file, or a file inside it, is too large.")
	case errors.Is(err, recipezip.ErrNotRecipe):
		return huma.Error422UnprocessableEntity("This is not a recipe file from Mealie. Use the zip or JSON file that the export of a recipe gives.")
	case errors.Is(err, media.ErrNotImage):
		return huma.Error422UnprocessableEntity("The file is not an image that Mealie can read. Use a JPEG, PNG, WebP, GIF, TIFF, HEIC or AVIF image.")
	case errors.Is(err, media.ErrTooManyPixels):
		return huma.Error422UnprocessableEntity("The image has too many pixels. Make it smaller and try again.")
	case errors.Is(err, media.ErrNoImageTools):
		h.Log.ErrorContext(ctx, "image upload refused: the libvips tools are not installed", "op", op)
		return huma.Error503ServiceUnavailable("This server cannot convert images. Its administrator must install the libvips tools.")
	case errors.Is(err, recipes.ErrTooManyAssets):
		return huma.Error422UnprocessableEntity("The recipe has the largest number of files it can have. Remove one first.")
	case errors.As(err, &blocked):
		return huma.Error403Forbidden("You don't have permission to change these recipes, so nothing changed: " + blocked.Text() + ".")
	case errors.Is(err, recipes.ErrForbidden):
		return huma.Error403Forbidden("You don't have permission to change this recipe.")
	case errors.Is(err, auth.ErrInvalidCredentials):
		return huma.Error401Unauthorized("Wrong email, username or password.")
	case errors.Is(err, auth.ErrUnauthenticated):
		return huma.Error401Unauthorized("Sign in to continue.")
	case errors.Is(err, auth.ErrDirectory):
		return huma.Error503ServiceUnavailable("The LDAP server did not answer. Try again later, or ask an admin.")
	case errors.Is(err, auth.ErrNoHousehold):
		return huma.Error503ServiceUnavailable("There is no household for new accounts. An admin can check DEFAULT_GROUP and DEFAULT_HOUSEHOLD.")
	case errors.Is(err, auth.ErrBadAccount):
		return huma.Error403Forbidden("Your account in the directory has no valid email address, so the server cannot make an account for you.")
	case errors.Is(err, auth.ErrLocked):
		return huma.Error423Locked("This account is locked after too many failed logins. Try again later or ask an admin to unlock it.")
	case errors.Is(err, auth.ErrWeakPassword):
		return huma.Error422UnprocessableEntity("Passwords must be 8 to 72 characters.")
	case errors.Is(err, auth.ErrSetupDone):
		return huma.Error409Conflict("Setup is already complete.")
	case errors.Is(err, auth.ErrInvalidInvite):
		return huma.Error422UnprocessableEntity("This invite link is invalid, used up or expired.")
	case errors.Is(err, auth.ErrInviteEmail):
		return huma.Error422UnprocessableEntity("This invite is for a different email address.")
	case errors.Is(err, auth.ErrSignupClosed):
		return huma.Error403Forbidden("You need an invite to create an account.")
	case errors.Is(err, auth.ErrInvalidReset):
		return huma.Error422UnprocessableEntity("This reset link is invalid, used or expired.")
	case errors.Is(err, auth.ErrEmailTaken):
		return huma.Error409Conflict("That email is already in use.")
	case errors.Is(err, auth.ErrUsernameTaken):
		return huma.Error409Conflict("That username is already in use.")
	case errors.Is(err, auth.ErrNameTaken):
		return huma.Error409Conflict("That name is already in use.")
	case errors.Is(err, catalog.ErrNameTaken):
		return huma.Error409Conflict("That name is already in use.")
	case errors.Is(err, catalog.ErrBadReference), errors.Is(err, recipes.ErrBadReference):
		return huma.Error422UnprocessableEntity("A referenced item does not exist.")
	case errors.Is(err, catalog.ErrSameItem):
		return huma.Error422UnprocessableEntity("The two items are the same.")
	case errors.Is(err, catalog.ErrBadCursor), errors.Is(err, recipes.ErrBadCursor), errors.Is(err, social.ErrBadCursor):
		return huma.Error422UnprocessableEntity("The cursor is not valid.")
	case errors.Is(err, catalog.ErrBadLocale):
		return huma.Error422UnprocessableEntity("There is no starter data for that language.")
	case errors.Is(err, auth.ErrNotFound), errors.Is(err, catalog.ErrNotFound), errors.Is(err, recipes.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	}
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		// The client closed the connection, so nobody reads this answer.
		return huma.NewError(StatusClientClosed, "The client closed the request.")
	}
	h.Log.ErrorContext(ctx, "request failed", "op", op, "error", err)
	return huma.Error500InternalServerError("Something went wrong.")
}

var errForbidden = huma.Error403Forbidden("You don't have permission to do that.")
