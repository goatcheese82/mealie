package mealieimport

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// This file plans what a household sends to other services: the actions
// on the page of a recipe, the webhooks that get the meal plan of the day,
// and the notifiers.

// household gives the household and group of a row. A row without a
// household belongs to the oldest household of its group, as in Mealie
// before households.
func (b *builder) household(household, group ID) (uuid.UUID, uuid.UUID, bool) {
	if household.Valid {
		g, ok := b.households[household.UUID]
		return household.UUID, g, ok
	}
	if group.Valid {
		h, ok := b.firstHousehold[group.UUID]
		return h, group.UUID, ok
	}
	return uuid.Nil, uuid.Nil, false
}

// cleanName gives a name within the limit of the integrations, or the fallback.
func cleanName(t Text, fallback string) string {
	name := strings.Join(strings.Fields(str(t)), " ")
	if r := []rune(name); len(r) > integrations.MaxName {
		name = strings.TrimSpace(string(r[:integrations.MaxName]))
	}
	if name == "" {
		return fallback
	}
	return name
}

// webAddress gives an http or https address with a host within the limit, or false.
func webAddress(t Text) (string, bool) {
	raw := strings.TrimSpace(str(t))
	if raw == "" || len(raw) > integrations.MaxURL || strings.ContainsAny(raw, " \t\r\n") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", false
	}
	return raw, true
}

func (b *builder) addRecipeActions() {
	rows := append([]recipeActionRow(nil), b.d.RecipeActions...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].CreatedAt.Before(rows[j].CreatedAt.Time) })
	count := map[uuid.UUID]int{}
	for _, a := range rows {
		household, group, ok := b.household(a.HouseholdID, a.GroupID)
		if !ok || !a.ID.Valid {
			b.tally("%d recipe actions were not in a household of the backup. They were left out.")
			continue
		}
		kind := strings.ToLower(trim(a.Kind))
		if kind != integrations.KindLink && kind != integrations.KindPost {
			b.tally("%d recipe actions had a kind other than link and post. They were left out.")
			continue
		}
		address, ok := webAddress(a.URL)
		if !ok {
			b.warn("Recipe action %q: its address is not an http or https address. It was left out.", cleanName(a.Title, "Action"))
			continue
		}
		if count[household] >= integrations.MaxActions {
			b.tally("%d recipe actions were over the limit of 50 in a household. They were left out.")
			continue
		}
		count[household]++
		created := first(b.now, a.CreatedAt)
		b.p.RecipeActions = append(b.p.RecipeActions, store.ImportRecipeActionParams{
			ID: newID(a.ID), GroupID: group, HouseholdID: household, Kind: kind,
			Title: cleanName(a.Title, "Action"), Url: address, CreatedAt: created, UpdatedAt: first(created, a.UpdatedAt),
		})
	}
}

// clock reads a time of day such as "18:30", "18:30:00" or "18:30:00.123".
var clock = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::\d{2}(?:\.\d+)?)?`)

// minuteOf gives the minute of the day of a time in UTC, in the zone.
func minuteOf(t Text, zone *time.Location) (int, bool) {
	m := clock.FindStringSubmatch(strings.TrimSpace(str(t)))
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	mm, _ := strconv.Atoi(m[2])
	if h > 23 || mm > 59 {
		return 0, false
	}
	// The minute of a fixed day, so that a change of daylight saving time
	// does not move it.
	at := time.Date(2000, 1, 1, h, mm, 0, 0, time.UTC).In(zone)
	return at.Hour()*60 + at.Minute(), true
}

func (b *builder) addWebhooks() {
	rows := append([]webhookRow(nil), b.d.Webhooks...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].CreatedAt.Before(rows[j].CreatedAt.Time) })
	zone := b.now.Location()
	today := time.Date(b.now.Year(), b.now.Month(), b.now.Day(), 0, 0, 0, 0, time.UTC)
	nowMinute := b.now.Hour()*60 + b.now.Minute()
	count := map[uuid.UUID]int{}
	for _, w := range rows {
		household, group, ok := b.household(w.HouseholdID, w.GroupID)
		if !ok || !w.ID.Valid {
			b.tally("%d webhooks were not in a household of the backup. They were left out.")
			continue
		}
		name := cleanName(w.Name, "Webhook")
		address, ok := webAddress(w.URL)
		if !ok {
			b.warn("Webhook %q: its address is not an http or https address. It was left out.", name)
			continue
		}
		minute, ok := minuteOf(w.ScheduledTime, zone)
		if !ok {
			minute, ok = minuteOf(w.Time, zone)
		}
		if !ok {
			b.warn("Webhook %q: its time of day could not be read. It runs at midnight now.", name)
		}
		if count[household] >= integrations.MaxWebhooks {
			b.tally("%d webhooks were over the limit of 20 in a household. They were left out.")
			continue
		}
		count[household]++
		// A webhook whose time of today is over waits for tomorrow, as a new one does.
		var ran *time.Time
		if minute <= nowMinute {
			ran = &today
		}
		created := first(b.now, w.CreatedAt)
		b.p.Webhooks = append(b.p.Webhooks, store.ImportWebhookParams{
			ID: newID(w.ID), GroupID: group, HouseholdID: household, Name: name, Url: address,
			Enabled: w.Enabled.Value, RunMinute: int16(minute), LastRunOn: ran,
			CreatedAt: created, UpdatedAt: first(created, w.UpdatedAt),
		})
	}
}

// notifierEvents maps the columns of Mealie's notifier options to the events here.
var notifierEvents = map[string]integrations.EventType{
	"recipe_created": integrations.RecipeCreated, "recipe_updated": integrations.RecipeUpdated, "recipe_deleted": integrations.RecipeDeleted,
	"user_signup":            integrations.UserSignup,
	"mealplan_entry_created": integrations.MealPlanCreated, "mealplan_entry_updated": integrations.MealPlanUpdated, "mealplan_entry_deleted": integrations.MealPlanDeleted,
	"shopping_list_created": integrations.ShoppingListCreated, "shopping_list_updated": integrations.ShoppingListUpdated, "shopping_list_deleted": integrations.ShoppingListDeleted,
	"cookbook_created": integrations.CookbookCreated, "cookbook_updated": integrations.CookbookUpdated, "cookbook_deleted": integrations.CookbookDeleted,
	"tag_created": integrations.TagCreated, "tag_updated": integrations.TagUpdated, "tag_deleted": integrations.TagDeleted,
	"category_created": integrations.CategoryCreated, "category_updated": integrations.CategoryUpdated, "category_deleted": integrations.CategoryDeleted,
	"label_created": integrations.LabelCreated, "label_updated": integrations.LabelUpdated, "label_deleted": integrations.LabelDeleted,
}

// dataEvents are the events of Mealie's data pages, which this server does not send.
var dataEvents = []string{"data_migrations", "data_export", "data_import"}

// scheme matches the start of an address with a scheme.
var scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+]*:`)

// addNotifiers plans the notifiers. Mealie sends with Apprise, and this
// server with Shoutrrr. Their addresses differ, so each notifier comes in
// switched off, with its Apprise address, for its owner to change.
func (b *builder) addNotifiers() {
	options := map[uuid.UUID]map[string]bool{}
	for _, o := range b.d.NotifierOptions {
		if o.NotifierID.Valid {
			options[o.NotifierID.UUID] = o.Events
		}
	}
	rows := append([]notifierRow(nil), b.d.Notifiers...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].CreatedAt.Before(rows[j].CreatedAt.Time) })
	count := map[uuid.UUID]int{}
	for _, n := range rows {
		household, group, ok := b.household(n.HouseholdID, n.GroupID)
		if !ok || !n.ID.Valid {
			b.tally("%d notifiers were not in a household of the backup. They were left out.")
			continue
		}
		name := cleanName(n.Name, "Notifier")
		address := strings.TrimSpace(str(n.URL))
		if m := scheme.FindString(address); m != "" {
			address = strings.ToLower(m) + address[len(m):]
		}
		if !scheme.MatchString(address) || len(address) > integrations.MaxURL {
			b.warn("Notifier %q: its address could not be read. It was left out.", name)
			continue
		}
		if count[household] >= integrations.MaxNotifiers {
			b.tally("%d notifiers were over the limit of 20 in a household. They were left out.")
			continue
		}
		count[household]++
		events := []string{}
		on := options[n.ID.UUID]
		for column, event := range notifierEvents {
			if on[column] {
				events = append(events, string(event))
			}
		}
		sort.Strings(events)
		for _, column := range dataEvents {
			if on[column] {
				b.tally("%d notifiers had events of the data pages (migrations, exports, imports). This server does not send those.")
				break
			}
		}
		b.tally("%d notifiers came in switched off: Mealie's Apprise addresses do not work here. Give each one a Shoutrrr address and switch it on.")
		created := first(b.now, n.CreatedAt)
		b.p.Notifiers = append(b.p.Notifiers, store.ImportNotifierParams{
			ID: newID(n.ID), GroupID: group, HouseholdID: household, Name: name, Url: address,
			Enabled: false, Events: events, CreatedAt: created, UpdatedAt: first(created, n.UpdatedAt),
		})
	}
}
