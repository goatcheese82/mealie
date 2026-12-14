package mealieimport

import (
	"strings"
	"testing"
)

func TestTranslateFilter(t *testing.T) {
	const a, b = "0198c1d2-0000-7000-8000-000000000001", "0198c1d2-0000-7000-8000-000000000002"
	for _, c := range []struct{ in, want string }{
		{``, ``},
		{`   `, ``},
		// The fields of Mealie's filter form.
		{`recipe_category.id IN ["` + a + `","` + b + `"]`, `categories.id IN [` + a + `, ` + b + `]`},
		{`tags.id CONTAINS ALL ["` + a + `"]`, `tags.id CONTAINS ALL [` + a + `]`},
		{`recipe_ingredient.food.id NOT IN ["` + a + `"]`, `foods.id NOT IN [` + a + `]`},
		{`recipe_ingredient.food.label_id IN ["` + a + `"]`, `foods.labelId IN [` + a + `]`},
		{`tools.id IN ["` + a + `"]`, `tools.id IN [` + a + `]`},
		{`household_id IN ["` + a + `"]`, `householdId IN [` + a + `]`},
		{`user_id = "` + a + `"`, `ownerId = ` + a},
		{`favorited_by.id IN ["` + a + `"]`, `favoritedBy.id IN [` + a + `]`},
		{`rating >= "4"`, `rating >= 4`},
		{`total_time_seconds <= "1800"`, `totalSeconds <= 1800`},
		{`created_at >= "2024-05-01"`, `createdAt >= 2024-05-01`},
		{`updated_at < "2024-05-01T10:30:00"`, `updatedAt < 2024-05-01T10:30:00Z`},
		// An id without hyphens, as SQLite has it.
		{`tags.id IN ["0198c1d200007000800000000000000a"]`, `tags.id IN [0198c1d2-0000-7000-8000-00000000000a]`},
		// Both forms of a name.
		{`recipeCategory.id IN ["` + a + `"] AND totalTimeSeconds < 600`, `categories.id IN [` + a + `] AND totalSeconds < 600`},
		// The units of $NOW: m is a month in Mealie and a minute here.
		{`created_at >= "$NOW-6m"`, `createdAt >= $NOW-6M`},
		{`created_at >= $NOW-90M`, `createdAt >= $NOW-90m`},
		{`created_at >= $NOW-12H`, `createdAt >= $NOW-12h`},
		{`created_at >= $NOW-30S`, `createdAt >= $NOW-30s`},
		{`created_at >= $NOW-1y`, `createdAt >= $NOW-1y`},
		{`created_at <= $NOW`, `createdAt <= $NOW`},
		// A recipe that nobody made is "not made lately" in Mealie.
		{`last_made <= "$NOW-30d"`, `lastMade <= $NOW-30d OR lastMade IS NULL`},
		{`last_made > "$NOW-7d"`, `lastMade > $NOW-7d`},
		{`tags.id IN ["` + a + `"] AND last_made < "$NOW-14d"`, `tags.id IN [` + a + `] AND (lastMade < $NOW-14d OR lastMade IS NULL)`},
		// Mealie has no order between AND and OR.
		{`name LIKE "%soup%" AND rating > 3 OR rating IS NONE`, `name LIKE "%soup%" AND (rating > 3 OR rating IS NULL)`},
		{`(name = "a b" OR slug = "a-b") AND settings.public = "true"`, `(name = "a b" OR slug = "a-b") AND public = true`},
	} {
		got, err := translateFilter(c.in)
		if err != nil {
			t.Errorf("translateFilter(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("translateFilter(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	for in, part := range map[string]string{
		`group_id = "` + a + `"`:                     `no field for "group_id"`,
		`tags.id IN ["dinner"]`:                      `not an id`,
		`rating > "good"`:                            `not a number`,
		`created_at > "last tuesday"`:                `not a date`,
		`created_at > "$NOW-3w"`:                     `not a date`,
		`settings.locked = "perhaps"`:                `not true or false`,
		`tags.id IN "` + a + `"`:                     `expected "["`,
		`rating > 3 AND`:                             `expected a field name`,
		`name = "` + strings.Repeat("x", 2100) + `"`: `longer than`,
	} {
		got, err := translateFilter(in)
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("translateFilter(%.60q) = %q, %v: want an error with %q", in, got, err, part)
		}
	}
}
