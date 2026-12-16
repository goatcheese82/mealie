package mealieimport

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Plan holds the rows and the files that an import writes. The lists are
// in the order in which the database needs them.
type Plan struct {
	Groups                  []store.ImportGroupParams
	Households              []store.ImportHouseholdParams
	Users                   []store.ImportUserParams
	Labels                  []store.ImportLabelParams
	Tags                    []store.ImportTagParams
	Categories              []store.ImportCategoryParams
	Tools                   []store.ImportToolParams
	HouseholdTools          []store.ImportHouseholdToolParams
	Units                   []store.ImportUnitParams
	Foods                   []store.ImportFoodParams
	HouseholdFoods          []store.ImportHouseholdFoodParams
	FoodSubstitutions       []store.ImportFoodSubstitutionParams
	Recipes                 []store.ImportRecipeParams
	Ingredients             []store.ImportRecipeIngredientParams
	IngredientSubstitutions []store.ImportRecipeIngredientSubstitutionParams
	Instructions            []store.ImportRecipeInstructionParams
	InstructionIngredients  []store.ImportRecipeInstructionIngredientParams
	Notes                   []store.ImportRecipeNoteParams
	RecipeTags              []store.ImportRecipeTagParams
	RecipeCategories        []store.ImportRecipeCategoryParams
	RecipeTools             []store.ImportRecipeToolParams
	Marks                   []store.ImportRecipeMarkParams
	Comments                []store.ImportRecipeCommentParams
	ShareLinks              []store.ImportRecipeShareLinkParams
	Events                  []store.ImportRecipeEventParams
	Cookbooks               []store.ImportCookbookParams
	MealPlanEntries         []store.ImportMealPlanEntryParams
	MealPlanRules           []store.ImportMealPlanRuleParams
	ShoppingLists           []store.ImportShoppingListParams
	ShoppingListItems       []store.ImportShoppingListItemParams
	ShoppingListItemRecipes []store.ImportShoppingListItemRecipeParams
	ShoppingListLabels      []store.ImportShoppingListLabelParams
	RecipeActions           []store.ImportRecipeActionParams
	Webhooks                []store.ImportWebhookParams
	Notifiers               []store.ImportNotifierParams

	// Images lists the recipes that have an image file in the backup.
	Images []ImageJob
	// Assets lists the attached files to copy.
	Assets []AssetJob

	// Warnings says what the import changed or left out, one sentence each.
	Warnings []string
	// NotImported lists the kinds of data that this version does not read.
	NotImported []Count
}

// ImageJob is the image of one recipe.
type ImageJob struct {
	RecipeID, GroupID uuid.UUID
	RecipeName        string
}

// AssetJob is one attached file. SourceName is its name in the backup.
type AssetJob struct {
	ID, RecipeID     uuid.UUID
	RecipeName       string
	Name, SourceName string
}

// Count is a number of things with a name, for the report.
type Count struct {
	Name string
	N    int
}

// fileIndex says which recipe files the backup has.
type fileIndex interface {
	hasImage(recipe uuid.UUID) bool
	hasAsset(recipe uuid.UUID, fileName string) bool
}

// later names the Mealie tables that this version does not import yet,
// in the order of the report.
var later = []struct{ table, name string }{
	{"invite_tokens", "invites"},
	{"long_live_tokens", "API tokens (the API is new, so make new tokens)"},
	{"ai_providers", "AI providers"},
}

var (
	slugPattern     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	colorPattern    = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	shortColor      = regexp.MustCompile(`^#[0-9A-Fa-f]{3}$`)
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{2,64}$`)
	bcryptPattern   = regexp.MustCompile(`^\$2[abxy]?\$\d\d\$[./A-Za-z0-9]{53}$`)
)

const (
	maxSlug      = 128
	defaultColor = "#959595"
)

var standardUnits = map[string]bool{
	"fluid_ounce": true, "cup": true, "ounce": true, "pound": true,
	"milliliter": true, "liter": true, "gram": true, "kilogram": true,
}

// names gives out names that are unique in a scope.
type names map[string]bool

// take returns name, or name with a number when the scope has the name
// already. fold makes the comparison ignore case.
func (n names) take(scope uuid.UUID, name string, fold bool, suffix func(name string, i int) string) string {
	key := func(s string) string {
		if fold {
			s = strings.ToLower(s)
		}
		return scope.String() + "\x00" + s
	}
	out := name
	for i := 2; n[key(out)]; i++ {
		out = suffix(name, i)
	}
	n[key(out)] = true
	return out
}

// has says whether the scope has the name, without regard to case.
func (n names) has(scope uuid.UUID, name string) bool {
	return n[scope.String()+"\x00"+strings.ToLower(name)]
}

func numbered(name string, i int) string { return fmt.Sprintf("%s (%d)", name, i) }

func dashed(max int) func(string, int) string {
	return func(name string, i int) string {
		tail := fmt.Sprintf("-%d", i)
		if len(name)+len(tail) > max {
			name = strings.TrimRight(name[:max-len(tail)], "-._")
		}
		return name + tail
	}
}

// str returns the text without NUL characters, which PostgreSQL refuses.
func str(t Text) string { return strings.ReplaceAll(string(t), "\x00", "") }

func trim(t Text) string { return strings.TrimSpace(str(t)) }

// seconds returns a count of seconds that fits the database column.
func seconds(n Number) *int32 {
	if !n.Set || n.Value < 0 || n.Value > math.MaxInt32 {
		return nil
	}
	s := int32(n.Value)
	return &s
}

// amount returns a number that is zero or more.
func amount(n Number) float64 {
	if !n.Set || n.Value < 0 {
		return 0
	}
	return n.Value
}

type builder struct {
	d     *dump
	files fileIndex
	now   time.Time
	p     *Plan

	tallies    map[string]int
	tallyOrder []string

	groups         map[uuid.UUID]bool
	households     map[uuid.UUID]uuid.UUID // household to group
	firstHousehold map[uuid.UUID]uuid.UUID // group to its oldest household
	users          map[uuid.UUID]userInfo
	labels         map[uuid.UUID]uuid.UUID // label to group; the same for the next five
	tags           map[uuid.UUID]uuid.UUID
	categories     map[uuid.UUID]uuid.UUID
	tools          map[uuid.UUID]uuid.UUID
	units          map[uuid.UUID]uuid.UUID
	foods          map[uuid.UUID]uuid.UUID
	foodLabels     map[uuid.UUID]uuid.UUID // food to its label
	recipes        map[uuid.UUID]recipeInfo
	assets         map[assetKey]uuid.UUID
	ingredientRefs map[refKey]uuid.UUID      // a line's Mealie reference id to its new id
	uses           map[uuid.UUID][]uuid.UUID // recipe to the recipes that are its ingredients
}

type userInfo struct {
	group, household uuid.UUID
	fullName         string
}

type recipeInfo struct {
	group, household uuid.UUID
	name             string
}

type assetKey struct {
	recipe   uuid.UUID
	fileName string
}

// build makes the plan for a dump. It does not read or write the database.
func build(d *dump, files fileIndex, now time.Time) *Plan {
	b := &builder{
		d: d, files: files, now: now, p: &Plan{}, tallies: map[string]int{},
		groups: map[uuid.UUID]bool{}, households: map[uuid.UUID]uuid.UUID{}, firstHousehold: map[uuid.UUID]uuid.UUID{},
		users: map[uuid.UUID]userInfo{}, labels: map[uuid.UUID]uuid.UUID{}, tags: map[uuid.UUID]uuid.UUID{},
		categories: map[uuid.UUID]uuid.UUID{}, tools: map[uuid.UUID]uuid.UUID{}, units: map[uuid.UUID]uuid.UUID{},
		foods: map[uuid.UUID]uuid.UUID{}, recipes: map[uuid.UUID]recipeInfo{}, assets: map[assetKey]uuid.UUID{},
		ingredientRefs: map[refKey]uuid.UUID{}, foodLabels: map[uuid.UUID]uuid.UUID{},
		uses: map[uuid.UUID][]uuid.UUID{},
	}
	b.addGroups()
	b.addHouseholds()
	b.addUsers()
	b.addLabels()
	b.addOrganizers()
	b.addUnits()
	b.addFoods()
	b.addRecipes()
	b.addMarks()
	b.addComments()
	b.addShareLinks()
	b.addEvents()
	b.addCookbooks()
	b.addMealPlans()
	b.addMealPlanRules()
	b.addShoppingLists()
	b.addRecipeActions()
	b.addWebhooks()
	b.addNotifiers()
	for _, key := range b.tallyOrder {
		b.p.Warnings = append(b.p.Warnings, fmt.Sprintf(key, b.tallies[key]))
	}
	for _, l := range later {
		if n := d.Other[l.table]; n > 0 {
			b.p.NotImported = append(b.p.NotImported, Count{Name: l.name, N: n})
		}
	}
	return b.p
}

func (b *builder) warn(format string, args ...any) {
	b.p.Warnings = append(b.p.Warnings, fmt.Sprintf(format, args...))
}

// tally counts one more case of a problem that can occur on many rows.
// The format takes the count, for example "%d rows ...".
func (b *builder) tally(format string) {
	if b.tallies[format] == 0 {
		b.tallyOrder = append(b.tallyOrder, format)
	}
	b.tallies[format]++
}

// slugFor keeps a Mealie slug that is valid here, or makes one from the
// name. It returns a slug that is unique in the scope.
func slugFor(taken names, scope uuid.UUID, old, name, fallback string) string {
	s := old
	if !slugPattern.MatchString(s) || len(s) > maxSlug {
		s = slug.Make(name, fallback)
	}
	return taken.take(scope, s, false, dashed(maxSlug))
}

func (b *builder) addGroups() {
	taken, slugs := names{}, names{}
	for _, g := range b.d.Groups {
		if !g.ID.Valid {
			continue
		}
		name := trim(g.Name)
		if name == "" {
			name = "Group"
		}
		created := first(b.now, g.CreatedAt)
		b.p.Groups = append(b.p.Groups, store.ImportGroupParams{
			ID: g.ID.UUID, Name: taken.take(uuid.Nil, name, false, numbered),
			Slug:      slugFor(slugs, uuid.Nil, str(g.Slug), name, "group"),
			CreatedAt: created, UpdatedAt: first(created, g.UpdatedAt),
		})
		b.groups[g.ID.UUID] = true
	}
}

func (b *builder) addHouseholds() {
	prefs := map[uuid.UUID]householdPreferencesRow{}
	for _, p := range b.d.HouseholdPreferences {
		prefs[p.HouseholdID.UUID] = p
	}
	// Mealie has a switch for the public pages of a whole group, and this
	// server has one for each household only. So a household of a group
	// without public pages is private here. A group without the setting
	// is private, as in Mealie.
	openGroups := map[uuid.UUID]bool{}
	for _, p := range b.d.GroupPreferences {
		openGroups[p.GroupID.UUID] = !p.Private.Or(true)
	}
	rows := append([]householdRow(nil), b.d.Households...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].CreatedAt.Before(rows[j].CreatedAt.Time) })
	taken, slugs := names{}, names{}
	for _, h := range rows {
		if !h.ID.Valid || !b.groups[h.GroupID.UUID] {
			b.tally("%d households were not in a group of the backup. They were left out.")
			continue
		}
		group := h.GroupID.UUID
		name := trim(h.Name)
		if name == "" {
			name = "Household"
		}
		pref := prefs[h.ID.UUID]
		day := int16(0)
		if d := pref.FirstDayOfWeek; d.Set && d.Value >= 0 && d.Value <= 6 {
			day = int16(d.Value)
		}
		created := first(b.now, h.CreatedAt)
		b.p.Households = append(b.p.Households, store.ImportHouseholdParams{
			ID: h.ID.UUID, GroupID: group, Name: taken.take(group, name, false, numbered),
			Slug:    slugFor(slugs, group, str(h.Slug), name, "household"),
			Private: pref.Private.Or(true) || !openGroups[group], FirstDayOfWeek: day, LockRecipeEdits: pref.LockRecipeEdits.Or(true),
			CreatedAt: created, UpdatedAt: first(created, h.UpdatedAt),
		})
		b.households[h.ID.UUID] = group
		if _, ok := b.firstHousehold[group]; !ok {
			b.firstHousehold[group] = h.ID.UUID
		}
	}
}

// cleanUsername makes a username that this server accepts: letters,
// digits, dot, underscore and hyphen, 2 to 64 characters.
func cleanUsername(username, email string) string {
	clean := func(s string) string {
		var out strings.Builder
		dash := false
		for _, r := range strings.TrimSpace(s) {
			ok := r < 128 && (r == '.' || r == '_' || r == '-' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'))
			switch {
			case ok:
				out.WriteRune(r)
				dash = false
			case out.Len() > 0 && !dash:
				out.WriteByte('-')
				dash = true
			}
		}
		c := out.String()
		if len(c) > 64 {
			c = c[:64]
		}
		return strings.TrimRight(c, "-")
	}
	local, _, _ := strings.Cut(email, "@")
	for _, c := range []string{clean(username), clean(local)} {
		if len(c) >= 2 {
			return c
		}
	}
	return "user"
}

func (b *builder) addUsers() {
	emails, usernames := names{}, names{}
	admins := 0
	for _, u := range b.d.Users {
		email := trim(u.Email)
		label := email
		if label == "" {
			label = trim(u.Username)
		}
		if !u.ID.Valid || !b.groups[u.GroupID.UUID] {
			b.warn("User %q was not in a group of the backup. The user was left out.", label)
			continue
		}
		group := u.GroupID.UUID
		if email == "" || !strings.Contains(email, "@") {
			b.warn("User %q has no email address. The user was left out.", label)
			continue
		}
		if emails.has(uuid.Nil, email) {
			b.warn("Two users have the email address %q. The second user was left out.", email)
			continue
		}
		emails.take(uuid.Nil, email, true, numbered)

		household := u.HouseholdID.UUID
		if b.households[household] != group || !u.HouseholdID.Valid {
			fallback, ok := b.firstHousehold[group]
			if !ok {
				b.warn("User %q is in a group that has no household. The user was left out.", label)
				continue
			}
			b.warn("User %q had no household in the backup. The user is now in the first household of the group.", label)
			household = fallback
		}

		old := trim(u.Username)
		username, reason := old, ""
		if !usernamePattern.MatchString(username) {
			username = cleanUsername(old, email)
			reason = "a username here has only letters, digits, dots, underscores and hyphens"
		}
		if unique := usernames.take(uuid.Nil, username, true, dashed(64)); unique != username {
			username = unique
			reason = "another user has that username"
		}
		if username != old {
			b.warn("User %q: the username %q is now %q, because %s. The email address signs in as before.", label, old, username, reason)
		}

		method := "password"
		switch strings.ToUpper(trim(u.AuthMethod)) {
		case "LDAP":
			method = "ldap"
		case "OIDC":
			method = "oidc"
		}
		var hash *string
		switch pw := str(u.Password); {
		case method != "password":
			b.warn("User %q signs in with %s in Mealie. This version has no %s sign-in yet, so the account cannot sign in until it has.", label, strings.ToUpper(method), strings.ToUpper(method))
		case bcryptPattern.MatchString(pw):
			hash = &pw
		default:
			b.warn("User %q has a password that this server cannot read. The user must use \"Forgot password\".", label)
		}

		if u.Admin.Value {
			admins++
		}
		created := first(b.now, u.CreatedAt)
		b.p.Users = append(b.p.Users, store.ImportUserParams{
			ID: u.ID.UUID, GroupID: group, HouseholdID: household, Email: email, Username: username,
			FullName: trim(u.FullName), PasswordHash: hash, AuthMethod: method,
			IsAdmin: u.Admin.Value, CanManageGroup: u.CanManage.Value, CanManageHousehold: u.CanManageHousehold.Value,
			CanInvite: u.CanInvite.Value, CanOrganize: u.CanOrganize.Value,
			CreatedAt: created, UpdatedAt: first(created, u.UpdatedAt),
		})
		b.users[u.ID.UUID] = userInfo{group: group, household: household, fullName: trim(u.FullName)}
	}
	if admins == 0 && len(b.p.Users) > 0 {
		b.warn("No user of the backup is an admin.")
	}
}

func cleanColor(c string) string {
	switch {
	case colorPattern.MatchString(c):
		return c
	case shortColor.MatchString(c):
		return "#" + strings.Repeat(c[1:2], 2) + strings.Repeat(c[2:3], 2) + strings.Repeat(c[3:4], 2)
	case len(c) == 9 && colorPattern.MatchString(c[:7]):
		return c[:7]
	}
	return defaultColor
}

func (b *builder) addLabels() {
	taken := names{}
	for _, l := range b.d.Labels {
		name := trim(l.Name)
		if !l.ID.Valid || !b.groups[l.GroupID.UUID] || name == "" {
			b.tally("%d labels had no name or no group. They were left out.")
			continue
		}
		created := first(b.now, l.CreatedAt)
		b.p.Labels = append(b.p.Labels, store.ImportLabelParams{
			ID: l.ID.UUID, GroupID: l.GroupID.UUID, Name: taken.take(l.GroupID.UUID, name, false, numbered),
			Color: cleanColor(trim(l.Color)), CreatedAt: created, UpdatedAt: first(created, l.UpdatedAt),
		})
		b.labels[l.ID.UUID] = l.GroupID.UUID
	}
}

// organizer is a tag, a category or a tool that the import accepts.
type organizer struct {
	ID, GroupID          uuid.UUID
	Name, Slug           string
	CreatedAt, UpdatedAt time.Time
}

func (b *builder) organizers(rows []organizerRow, fallback string, known map[uuid.UUID]uuid.UUID) []organizer {
	var out []organizer
	slugs := names{}
	for _, r := range rows {
		name := trim(r.Name)
		if !r.ID.Valid || !b.groups[r.GroupID.UUID] || name == "" {
			b.tally("%d tags, categories or tools had no name or no group. They were left out.")
			continue
		}
		created := first(b.now, r.CreatedAt)
		out = append(out, organizer{
			ID: r.ID.UUID, GroupID: r.GroupID.UUID, Name: name,
			Slug:      slugFor(slugs, r.GroupID.UUID, str(r.Slug), name, fallback),
			CreatedAt: created, UpdatedAt: first(created, r.UpdatedAt),
		})
		known[r.ID.UUID] = r.GroupID.UUID
	}
	return out
}

func (b *builder) addOrganizers() {
	for _, o := range b.organizers(b.d.Tags, "tag", b.tags) {
		b.p.Tags = append(b.p.Tags, store.ImportTagParams(o))
	}
	for _, o := range b.organizers(b.d.Categories, "category", b.categories) {
		b.p.Categories = append(b.p.Categories, store.ImportCategoryParams(o))
	}
	for _, o := range b.organizers(b.d.Tools, "tool", b.tools) {
		b.p.Tools = append(b.p.Tools, store.ImportToolParams(o))
	}
	seen := map[[2]uuid.UUID]bool{}
	for _, r := range b.d.HouseholdTools {
		pair := [2]uuid.UUID{r.HouseholdID.UUID, r.ToolID.UUID}
		group, ok := b.tools[r.ToolID.UUID]
		if !ok || b.households[r.HouseholdID.UUID] != group || seen[pair] {
			continue
		}
		seen[pair] = true
		b.p.HouseholdTools = append(b.p.HouseholdTools, store.ImportHouseholdToolParams{
			HouseholdID: r.HouseholdID.UUID, ToolID: r.ToolID.UUID, GroupID: group,
		})
	}
}

// aliases returns the alias names without empty names, without the item's
// own name and without a name twice.
func aliases(all []string, own string) []string {
	out := []string{}
	seen := map[string]bool{strings.ToLower(own): true}
	for _, a := range all {
		a = strings.TrimSpace(a)
		if a == "" || seen[strings.ToLower(a)] {
			continue
		}
		seen[strings.ToLower(a)] = true
		out = append(out, a)
	}
	return out
}

func (b *builder) addUnits() {
	alias := map[uuid.UUID][]string{}
	for _, a := range b.d.UnitAliases {
		alias[a.UnitID.UUID] = append(alias[a.UnitID.UUID], str(a.Name))
	}
	taken := names{}
	for _, u := range b.d.Units {
		name := trim(u.Name)
		if !u.ID.Valid || !b.groups[u.GroupID.UUID] || name == "" {
			b.tally("%d units had no name or no group. They were left out.")
			continue
		}
		var quantity *float64
		var standard *string
		if s := trim(u.StandardUnit); standardUnits[s] && u.StandardQuantity.Set && u.StandardQuantity.Value > 0 {
			quantity, standard = &u.StandardQuantity.Value, &s
		}
		created := first(b.now, u.CreatedAt)
		b.p.Units = append(b.p.Units, store.ImportUnitParams{
			ID: u.ID.UUID, GroupID: u.GroupID.UUID, Name: taken.take(u.GroupID.UUID, name, false, numbered),
			PluralName: trim(u.PluralName), Description: trim(u.Description),
			Abbreviation: trim(u.Abbreviation), PluralAbbreviation: trim(u.PluralAbbreviation),
			UseAbbreviation: u.UseAbbreviation.Value, Fraction: u.Fraction.Or(true),
			Aliases: aliases(alias[u.ID.UUID], name), StandardQuantity: quantity, StandardUnit: standard,
			CreatedAt: created, UpdatedAt: first(created, u.UpdatedAt),
		})
		b.units[u.ID.UUID] = u.GroupID.UUID
	}
}

func (b *builder) addFoods() {
	alias := map[uuid.UUID][]string{}
	for _, a := range b.d.FoodAliases {
		alias[a.FoodID.UUID] = append(alias[a.FoodID.UUID], str(a.Name))
	}
	extras := map[uuid.UUID]map[string]string{}
	for _, e := range b.d.FoodExtras {
		if key := trim(e.Key); key != "" {
			if extras[e.FoodID.UUID] == nil {
				extras[e.FoodID.UUID] = map[string]string{}
			}
			extras[e.FoodID.UUID][key] = str(e.Value)
		}
	}
	taken := names{}
	for _, f := range b.d.Foods {
		name := trim(f.Name)
		if !f.ID.Valid || !b.groups[f.GroupID.UUID] || name == "" {
			b.tally("%d foods had no name or no group. They were left out.")
			continue
		}
		group := f.GroupID.UUID
		var label *uuid.UUID
		if f.LabelID.Valid && b.labels[f.LabelID.UUID] == group {
			label = f.LabelID.Ptr()
		}
		created := first(b.now, f.CreatedAt)
		b.p.Foods = append(b.p.Foods, store.ImportFoodParams{
			ID: f.ID.UUID, GroupID: group, Name: taken.take(group, name, false, numbered),
			PluralName: trim(f.PluralName), Description: trim(f.Description), LabelID: label,
			Aliases: aliases(alias[f.ID.UUID], name), Extras: object(extras[f.ID.UUID]),
			CreatedAt: created, UpdatedAt: first(created, f.UpdatedAt),
		})
		b.foods[f.ID.UUID] = group
		if label != nil {
			b.foodLabels[f.ID.UUID] = *label
		}
	}

	seen := map[[2]uuid.UUID]bool{}
	for _, r := range b.d.HouseholdFoods {
		pair := [2]uuid.UUID{r.HouseholdID.UUID, r.FoodID.UUID}
		group, ok := b.foods[r.FoodID.UUID]
		if !ok || b.households[r.HouseholdID.UUID] != group || seen[pair] {
			continue
		}
		seen[pair] = true
		b.p.HouseholdFoods = append(b.p.HouseholdFoods, store.ImportHouseholdFoodParams{
			HouseholdID: r.HouseholdID.UUID, FoodID: r.FoodID.UUID, GroupID: group,
		})
	}

	subs := append([]foodSubstitutionRow(nil), b.d.FoodSubstitutions...)
	sort.SliceStable(subs, func(i, j int) bool { return subs[i].Position.Value < subs[j].Position.Value })
	position := map[uuid.UUID]int32{}
	seen = map[[2]uuid.UUID]bool{}
	for _, s := range subs {
		group, ok := b.foods[s.FoodID.UUID]
		if !ok {
			continue
		}
		substitute, note, ok := b.substitute(group, s.FoodID.Ptr(), s.SubstituteFoodID, s.Note)
		pair := [2]uuid.UUID{s.FoodID.UUID, s.SubstituteFoodID.UUID}
		if !ok || (substitute != nil && seen[pair]) {
			b.tally("%d substitutions of foods were empty or were in the list twice. They were left out.")
			continue
		}
		seen[pair] = true
		b.p.FoodSubstitutions = append(b.p.FoodSubstitutions, store.ImportFoodSubstitutionParams{
			ID: newID(s.ID), FoodID: s.FoodID.UUID, GroupID: group, SubstituteFoodID: substitute,
			Note: note, Position: position[s.FoodID.UUID],
		})
		position[s.FoodID.UUID]++
	}
}

// substitute checks one substitution: the substitute food must be a food
// of the group and not the food it replaces. A substitution without a
// usable food needs a note.
func (b *builder) substitute(group uuid.UUID, own *uuid.UUID, food ID, note Text) (*uuid.UUID, string, bool) {
	var substitute *uuid.UUID
	if food.Valid && b.foods[food.UUID] == group && (own == nil || *own != food.UUID) {
		substitute = food.Ptr()
	}
	n := trim(note)
	return substitute, n, substitute != nil || n != ""
}

// newID keeps a Mealie id, or makes an id for a row that has none.
func newID(id ID) uuid.UUID {
	if id.Valid {
		return id.UUID
	}
	return uuid.Must(uuid.NewV7())
}

// object returns the JSON object of a map. A nil map gives {}.
func object[V any](m map[string]V) []byte {
	if m == nil {
		return []byte("{}")
	}
	out, err := json.Marshal(m)
	if err != nil {
		return []byte("{}")
	}
	return out
}

func (b *builder) addRecipes() {
	settings := map[uuid.UUID]recipeSettingsRow{}
	for _, s := range b.d.RecipeSettings {
		settings[s.RecipeID.UUID] = s
	}
	nutrition := map[uuid.UUID]recipeNutritionRow{}
	for _, n := range b.d.RecipeNutrition {
		nutrition[n.RecipeID.UUID] = n
	}
	extras := map[uuid.UUID]map[string]string{}
	for _, e := range b.d.RecipeExtras {
		if key := trim(e.Key); key != "" {
			if extras[e.RecipeID.UUID] == nil {
				extras[e.RecipeID.UUID] = map[string]string{}
			}
			extras[e.RecipeID.UUID][key] = str(e.Value)
		}
	}

	// First find the recipes that the import accepts, so that the texts
	// and the ingredients of one recipe can point at another recipe.
	type accepted struct {
		row       recipeRow
		household uuid.UUID
		user      *uuid.UUID
		name      string
	}
	var rows []accepted
	for _, r := range b.d.Recipes {
		name := trim(r.Name)
		if name == "" {
			name = "Recipe without a name"
		}
		if !r.ID.Valid || !b.groups[r.GroupID.UUID] {
			b.warn("Recipe %q was not in a group of the backup. The recipe was left out.", name)
			continue
		}
		group := r.GroupID.UUID
		// In Mealie a recipe is in the household of its owner.
		var user *uuid.UUID
		household, ok := uuid.Nil, false
		if owner, known := b.users[r.UserID.UUID]; known && r.UserID.Valid && owner.group == group {
			user, household, ok = r.UserID.Ptr(), owner.household, true
		}
		if !ok {
			if household, ok = b.firstHousehold[group]; !ok {
				b.warn("Recipe %q is in a group that has no household. The recipe was left out.", name)
				continue
			}
			b.warn("Recipe %q has no owner in its group. The recipe is now in the first household of the group.", name)
		}
		rows = append(rows, accepted{row: r, household: household, user: user, name: name})
		b.recipes[r.ID.UUID] = recipeInfo{group: group, household: household, name: name}
	}

	b.addAssets()

	slugs := names{}
	for _, a := range rows {
		r := a.row
		group := r.GroupID.UUID
		recipeSlug := slugFor(slugs, group, str(r.Slug), a.name, "recipe")
		if old := str(r.Slug); recipeSlug != old {
			b.warn("Recipe %q: the address name %q is now %q.", a.name, old, recipeSlug)
		}
		prep, perform, total := trim(r.PrepTime), trim(r.PerformTime), trim(r.TotalTime)
		set := settings[r.ID.UUID]
		created := first(b.now, r.CreatedAt, r.DateAdded)
		b.p.Recipes = append(b.p.Recipes, store.ImportRecipeParams{
			ID: r.ID.UUID, GroupID: group, HouseholdID: a.household, UserID: a.user,
			Name: a.name, Slug: recipeSlug, Description: b.rewrite(str(r.Description)),
			PrepTime: prep, PerformTime: perform, TotalTime: total,
			PrepSeconds: duration(r.PrepSeconds, prep), PerformSeconds: duration(r.PerformSeconds, perform),
			TotalSeconds: duration(r.TotalSeconds, total),
			Servings:     amount(r.Servings), YieldQuantity: amount(r.YieldQuantity), YieldText: trim(r.YieldText),
			SourceUrl: trim(r.SourceURL), Nutrition: nutrients(nutrition[r.ID.UUID]), Extras: object(extras[r.ID.UUID]),
			IsPublic: set.Public.Value, ShowNutrition: set.ShowNutrition.Value, ShowAssets: set.ShowAssets.Value,
			LandscapeView: set.LandscapeView.Value, DisableComments: set.DisableComments.Value, Locked: set.Locked.Value,
			CreatedAt: created, UpdatedAt: first(created, r.DateUpdated, r.UpdatedAt),
		})
		if b.files.hasImage(r.ID.UUID) {
			b.p.Images = append(b.p.Images, ImageJob{RecipeID: r.ID.UUID, GroupID: group, RecipeName: a.name})
		}
	}

	b.addIngredients()
	b.addInstructions()
	b.addNotes()
	b.addRecipeOrganizers()
}

// duration returns the seconds that Mealie stored, or reads them from the
// text when Mealie stored none.
func duration(stored Number, text string) *int32 {
	if s := seconds(stored); s != nil {
		return s
	}
	return recipes.ParseDuration(text)
}

// nutrients returns the nutrition document of a recipe, with the names
// that the API uses.
func nutrients(n recipeNutritionRow) []byte {
	out := map[string]string{}
	for key, value := range map[string]Text{
		"calories": n.Calories, "carbohydrateContent": n.CarbohydrateContent, "cholesterolContent": n.CholesterolContent,
		"fatContent": n.FatContent, "fiberContent": n.FiberContent, "proteinContent": n.ProteinContent,
		"saturatedFatContent": n.SaturatedFatContent, "sodiumContent": n.SodiumContent, "sugarContent": n.SugarContent,
		"transFatContent": n.TransFatContent, "unsaturatedFatContent": n.UnsaturatedFatContent,
	} {
		if v := trim(value); v != "" {
			out[key] = v
		}
	}
	return object(out)
}

func (b *builder) addAssets() {
	for _, a := range b.d.Assets {
		recipe, ok := b.recipes[a.RecipeID.UUID]
		source := str(a.FileName)
		if !ok || strings.TrimSpace(source) == "" {
			continue
		}
		key := assetKey{recipe: a.RecipeID.UUID, fileName: source}
		if _, twice := b.assets[key]; twice {
			continue
		}
		if !b.files.hasAsset(a.RecipeID.UUID, source) {
			b.warn("Recipe %q: the file %q is not in the backup. It was left out.", recipe.name, source)
			continue
		}
		name := trim(a.Name)
		if name == "" {
			name = media.CleanFileName(source)
		}
		id := uuid.Must(uuid.NewV7())
		b.assets[key] = id
		b.p.Assets = append(b.p.Assets, AssetJob{
			ID: id, RecipeID: a.RecipeID.UUID, RecipeName: recipe.name, Name: name, SourceName: source,
		})
	}
}

func (b *builder) addIngredients() {
	rows := append([]ingredientRow(nil), b.d.Ingredients...)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Position.Value != rows[j].Position.Value {
			return rows[i].Position.Value < rows[j].Position.Value
		}
		return rows[i].ID.Value < rows[j].ID.Value
	})
	position := map[uuid.UUID]int32{}
	type line struct {
		id, group uuid.UUID
		food      *uuid.UUID
	}
	byOld := map[int64]line{}
	for _, r := range rows {
		recipe, ok := b.recipes[r.RecipeID.UUID]
		if !ok {
			continue
		}
		id := uuid.Must(uuid.NewV7())
		var unit, food, referenced *uuid.UUID
		if r.UnitID.Valid {
			if b.units[r.UnitID.UUID] == recipe.group {
				unit = r.UnitID.Ptr()
			} else {
				b.tally("%d ingredient lines named a unit that is not in the backup. The lines are there without the unit.")
			}
		}
		if r.FoodID.Valid {
			if b.foods[r.FoodID.UUID] == recipe.group {
				food = r.FoodID.Ptr()
			} else {
				b.tally("%d ingredient lines named a food that is not in the backup. The lines are there without the food.")
			}
		}
		if to := r.ReferencedRecipeID; to.Valid {
			switch target, known := b.recipes[to.UUID]; {
			case !known || target.group != recipe.group:
				b.tally("%d ingredient lines used a recipe that is not in the backup. The lines are there without the recipe.")
			case to.UUID == r.RecipeID.UUID || reaches(b.uses, to.UUID, r.RecipeID.UUID):
				b.warn("Recipe %q used itself as an ingredient, directly or through %q. That line is there without the recipe.", recipe.name, target.name)
			default:
				referenced = to.Ptr()
				b.uses[r.RecipeID.UUID] = append(b.uses[r.RecipeID.UUID], to.UUID)
			}
		}
		// Mealie writes 0 for "no quantity".
		var quantity *float64
		if r.Quantity.Set && r.Quantity.Value > 0 {
			quantity = &r.Quantity.Value
		}
		b.p.Ingredients = append(b.p.Ingredients, store.ImportRecipeIngredientParams{
			ID: id, RecipeID: r.RecipeID.UUID, GroupID: recipe.group, Position: position[r.RecipeID.UUID],
			Title: trim(r.Title), Quantity: quantity, UnitID: unit, FoodID: food,
			Note: trim(r.Note), OriginalText: trim(r.OriginalText), ReferencedRecipeID: referenced,
		})
		position[r.RecipeID.UUID]++
		if r.ID.Set {
			byOld[int64(r.ID.Value)] = line{id: id, group: recipe.group, food: food}
		}
		if r.ReferenceID.Valid {
			b.ingredientRefs[refKey{recipe: r.RecipeID.UUID, reference: r.ReferenceID.UUID}] = id
		}
	}

	subs := append([]ingredientSubstitutionRow(nil), b.d.IngredientSubs...)
	sort.SliceStable(subs, func(i, j int) bool { return subs[i].Position.Value < subs[j].Position.Value })
	subPosition := map[uuid.UUID]int32{}
	seen := map[[2]uuid.UUID]bool{}
	for _, s := range subs {
		ing, ok := byOld[int64(s.IngredientID.Value)]
		if !ok || !s.IngredientID.Set {
			continue
		}
		substitute, note, ok := b.substitute(ing.group, ing.food, s.SubstituteFoodID, s.Note)
		pair := [2]uuid.UUID{ing.id, s.SubstituteFoodID.UUID}
		if !ok || (substitute != nil && seen[pair]) {
			b.tally("%d substitutions of ingredient lines were empty or were in the list twice. They were left out.")
			continue
		}
		seen[pair] = true
		b.p.IngredientSubstitutions = append(b.p.IngredientSubstitutions, store.ImportRecipeIngredientSubstitutionParams{
			ID: newID(s.ID), IngredientID: ing.id, GroupID: ing.group, SubstituteFoodID: substitute,
			Note: note, Position: subPosition[ing.id],
		})
		subPosition[ing.id]++
	}
}

// reaches says whether the recipe "from" uses the recipe "to", directly or
// through other recipes.
func reaches(uses map[uuid.UUID][]uuid.UUID, from, to uuid.UUID) bool {
	seen := map[uuid.UUID]bool{}
	var visit func(uuid.UUID) bool
	visit = func(at uuid.UUID) bool {
		if at == to {
			return true
		}
		if seen[at] {
			return false
		}
		seen[at] = true
		for _, next := range uses[at] {
			if visit(next) {
				return true
			}
		}
		return false
	}
	return visit(from)
}

type refKey struct{ recipe, reference uuid.UUID }

func (b *builder) addInstructions() {
	rows := append([]instructionRow(nil), b.d.Instructions...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Position.Value < rows[j].Position.Value })
	position := map[uuid.UUID]int32{}
	owner := map[uuid.UUID]uuid.UUID{} // instruction to recipe
	for _, r := range rows {
		if _, ok := b.recipes[r.RecipeID.UUID]; !ok || !r.ID.Valid {
			continue
		}
		if _, twice := owner[r.ID.UUID]; twice {
			continue
		}
		owner[r.ID.UUID] = r.RecipeID.UUID
		b.p.Instructions = append(b.p.Instructions, store.ImportRecipeInstructionParams{
			ID: r.ID.UUID, RecipeID: r.RecipeID.UUID, Position: position[r.RecipeID.UUID],
			Title: trim(r.Title), Summary: trim(r.Summary), Text: b.rewrite(str(r.Text)),
			DurationSeconds: seconds(r.DurationSeconds),
		})
		position[r.RecipeID.UUID]++
	}
	seen := map[[2]uuid.UUID]bool{}
	for _, l := range b.d.InstructionRefs {
		recipe, ok := owner[l.InstructionID.UUID]
		if !ok {
			continue
		}
		ingredient, ok := b.ingredientRefs[refKey{recipe: recipe, reference: l.ReferenceID.UUID}]
		pair := [2]uuid.UUID{l.InstructionID.UUID, ingredient}
		if !ok || seen[pair] {
			continue
		}
		seen[pair] = true
		b.p.InstructionIngredients = append(b.p.InstructionIngredients, store.ImportRecipeInstructionIngredientParams{
			InstructionID: l.InstructionID.UUID, IngredientID: ingredient,
		})
	}
}

func (b *builder) addNotes() {
	rows := append([]noteRow(nil), b.d.Notes...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID.Value < rows[j].ID.Value })
	position := map[uuid.UUID]int32{}
	for _, n := range rows {
		if _, ok := b.recipes[n.RecipeID.UUID]; !ok {
			continue
		}
		title, text := trim(n.Title), b.rewrite(str(n.Text))
		if title == "" && strings.TrimSpace(text) == "" {
			continue
		}
		b.p.Notes = append(b.p.Notes, store.ImportRecipeNoteParams{
			RecipeID: n.RecipeID.UUID, Position: position[n.RecipeID.UUID], Title: title, Text: text,
		})
		position[n.RecipeID.UUID]++
	}
}

func (b *builder) addRecipeOrganizers() {
	seen := map[[2]uuid.UUID]bool{}
	link := func(recipe, other ID, known map[uuid.UUID]uuid.UUID) (uuid.UUID, bool) {
		r, ok := b.recipes[recipe.UUID]
		pair := [2]uuid.UUID{recipe.UUID, other.UUID}
		if !ok || !other.Valid || known[other.UUID] != r.group || seen[pair] {
			return uuid.Nil, false
		}
		seen[pair] = true
		return r.group, true
	}
	for _, l := range b.d.RecipeTags {
		if group, ok := link(l.RecipeID, l.TagID, b.tags); ok {
			b.p.RecipeTags = append(b.p.RecipeTags, store.ImportRecipeTagParams{RecipeID: l.RecipeID.UUID, TagID: l.TagID.UUID, GroupID: group})
		}
	}
	for _, l := range b.d.RecipeCategories {
		if group, ok := link(l.RecipeID, l.CategoryID, b.categories); ok {
			b.p.RecipeCategories = append(b.p.RecipeCategories, store.ImportRecipeCategoryParams{RecipeID: l.RecipeID.UUID, CategoryID: l.CategoryID.UUID, GroupID: group})
		}
	}
	for _, l := range b.d.RecipeTools {
		if group, ok := link(l.RecipeID, l.ToolID, b.tools); ok {
			b.p.RecipeTools = append(b.p.RecipeTools, store.ImportRecipeToolParams{RecipeID: l.RecipeID.UUID, ToolID: l.ToolID.UUID, GroupID: group})
		}
	}
}
