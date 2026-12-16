package server

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAdmin(t *testing.T) {
	e := newEnv(t, true)
	ben, benMe := e.setup(t, "ben") // admin
	ann, annMe := e.join(t, ben, "ann")
	anon := newClient(t, e.url)

	type ref struct{ ID, Name string }
	type user struct {
		ID, Email, Username, FullName, AuthMethod string
		Group, Household                          ref
		Locked                                    bool
		Permissions                               struct{ Admin, ManageGroup, ManageHousehold, Invite, Organize bool }
	}
	type group struct {
		ID, Name, Slug             string
		Households, Users, Recipes int
	}
	type household struct {
		ID, Name                 string
		Group                    ref
		Users, Recipes           int
		Private, LockRecipeEdits bool
		FirstDayOfWeek           int
	}

	t.Run("only an admin", func(t *testing.T) {
		for _, path := range []string{"/api/v1/admin/users", "/api/v1/admin/groups", "/api/v1/admin/households", "/api/v1/admin/about", "/api/v1/admin/maintenance"} {
			ann.want(403, "GET", path, nil, nil)
			anon.want(401, "GET", path, nil, nil)
		}
		ann.want(403, "POST", "/api/v1/admin/groups", obj{"name": "Mine", "householdName": "Mine"}, nil)
		ann.want(403, "POST", "/api/v1/admin/maintenance/clean", nil, nil)
		ann.want(403, "DELETE", "/api/v1/admin/users/"+benMe.ID, nil, nil)
	})

	var club group
	var team, spare household
	t.Run("groups and households", func(t *testing.T) {
		var groups []group
		ben.want(200, "GET", "/api/v1/admin/groups", nil, &groups)
		if len(groups) != 1 || groups[0].Name != "Home" || groups[0].Households != 1 || groups[0].Users != 2 {
			t.Errorf("groups: %+v", groups)
		}
		ben.want(201, "POST", "/api/v1/admin/groups", obj{"name": " Club ", "householdName": "Team"}, &club)
		if club.Name != "Club" || club.Slug != "club" || club.Households != 1 || club.Users != 0 {
			t.Errorf("club: %+v", club)
		}
		ben.want(409, "POST", "/api/v1/admin/groups", obj{"name": "Club", "householdName": "Team"}, nil)
		ben.want(422, "POST", "/api/v1/admin/groups", obj{"name": "  ", "householdName": "Team"}, nil)

		// A new name keeps the slug of the public pages.
		var renamed group
		ben.want(200, "PUT", "/api/v1/admin/groups/"+club.ID, obj{"name": "Chess club"}, &renamed)
		if renamed.Name != "Chess club" || renamed.Slug != "club" {
			t.Errorf("renamed: %+v", renamed)
		}
		ben.want(409, "PUT", "/api/v1/admin/groups/"+club.ID, obj{"name": "Home"}, nil)
		ben.want(404, "PUT", "/api/v1/admin/groups/"+mustUUID(t, annMe.ID).String(), obj{"name": "X"}, nil)

		var all []household
		ben.want(200, "GET", "/api/v1/admin/households", nil, &all)
		var names []string
		for _, h := range all {
			names = append(names, h.Group.Name+"/"+h.Name)
			if h.Name == "Team" {
				team = h
			}
		}
		if fmt.Sprint(names) != "[Chess club/Team Home/Smiths]" {
			t.Errorf("households: %v", names)
		}
		ben.want(201, "POST", "/api/v1/admin/households", obj{"groupId": club.ID, "name": "Spare"}, &spare)
		if spare.Group.ID != club.ID || spare.Users != 0 || !spare.Private {
			t.Errorf("spare: %+v", spare)
		}
		ben.want(409, "POST", "/api/v1/admin/households", obj{"groupId": club.ID, "name": "Spare"}, nil)
		ben.want(404, "POST", "/api/v1/admin/households", obj{"groupId": benMe.ID, "name": "Nowhere"}, nil)

		var changed household
		ben.want(200, "PUT", "/api/v1/admin/households/"+spare.ID, obj{"name": "Spare room", "private": false, "lockRecipeEdits": false, "firstDayOfWeek": 1}, &changed)
		if changed.Name != "Spare room" || changed.Private || changed.LockRecipeEdits || changed.FirstDayOfWeek != 1 {
			t.Errorf("changed: %+v", changed)
		}
		ben.want(422, "PUT", "/api/v1/admin/households/"+spare.ID, obj{"name": "x", "private": false, "lockRecipeEdits": false, "firstDayOfWeek": 7}, nil)

		// The household of Ben and Ann has people.
		ben.want(409, "DELETE", "/api/v1/admin/households/"+benMe.Household.ID, nil, nil)
		ben.want(409, "DELETE", "/api/v1/admin/groups/"+benMe.Group.ID, nil, nil)
	})

	var carl user
	t.Run("users", func(t *testing.T) {
		var users []user
		ben.want(200, "GET", "/api/v1/admin/users", nil, &users)
		if len(users) != 2 || users[0].Username != "ann" || users[0].Group.Name != "Home" || users[0].Household.Name != "Smiths" || users[1].AuthMethod != "password" {
			t.Errorf("users: %+v", users)
		}
		body := func(email, name string, groupID, householdID string, admin bool) obj {
			return obj{"groupId": groupID, "householdId": householdID, "email": email, "username": name, "fullName": "Carl C",
				"permissions": obj{"admin": admin, "manageGroup": false, "manageHousehold": true, "invite": true, "organize": false}}
		}
		withPassword := func(b obj, password string) obj { b["password"] = password; return b }
		ben.want(422, "POST", "/api/v1/admin/users", withPassword(body("carl@example.com", "carl", club.ID, benMe.Household.ID, false), "carl password"), nil)
		ben.want(422, "POST", "/api/v1/admin/users", withPassword(body("carl@example.com", "carl", club.ID, team.ID, false), "short"), nil)
		ben.want(409, "POST", "/api/v1/admin/users", withPassword(body("ann@example.com", "carl", club.ID, team.ID, false), "carl password"), nil)
		ben.want(201, "POST", "/api/v1/admin/users", withPassword(body("carl@example.com", "carl", club.ID, team.ID, false), "carl password"), &carl)
		if carl.Group.Name != "Chess club" || carl.Household.Name != "Team" || !carl.Permissions.ManageHousehold || carl.Permissions.Admin {
			t.Errorf("carl: %+v", carl)
		}
		c := newClient(t, e.url)
		c.want(200, "POST", "/api/v1/auth/login", obj{"login": "carl", "password": "carl password"}, nil)
		var carlMe me
		c.want(200, "GET", "/api/v1/me", nil, &carlMe)
		if carlMe.Group.Name != "Chess club" {
			t.Errorf("carl's group: %+v", carlMe)
		}

		// Move Ann to the club, and make her an admin.
		var moved user
		ben.want(200, "PUT", "/api/v1/admin/users/"+annMe.ID, body("ann@example.com", "ann", club.ID, spare.ID, true), &moved)
		if moved.Household.ID != spare.ID || moved.Group.ID != club.ID || !moved.Permissions.Admin || moved.FullName != "Carl C" {
			t.Errorf("moved: %+v", moved)
		}
		ann.want(200, "GET", "/api/v1/me", nil, &annMe)
		if annMe.Group.ID != club.ID || !annMe.Permissions.Admin {
			t.Errorf("ann: %+v", annMe)
		}
		ben.want(422, "PUT", "/api/v1/admin/users/"+annMe.ID, body("ann@example.com", "ann", benMe.Group.ID, spare.ID, true), nil)
		ben.want(409, "PUT", "/api/v1/admin/users/"+annMe.ID, body("carl@example.com", "ann", club.ID, spare.ID, true), nil)

		// An admin keeps their own account and admin permission.
		ben.want(409, "PUT", "/api/v1/admin/users/"+benMe.ID, body("ben@example.com", "ben", benMe.Group.ID, benMe.Household.ID, false), nil)
		ben.want(409, "DELETE", "/api/v1/admin/users/"+benMe.ID, nil, nil)
		// Another admin can.
		ann.want(200, "GET", "/api/v1/admin/users/"+benMe.ID, nil, nil)

		ben.want(204, "DELETE", "/api/v1/admin/users/"+carl.ID, nil, nil)
		ben.want(404, "GET", "/api/v1/admin/users/"+carl.ID, nil, nil)
		ben.want(404, "DELETE", "/api/v1/admin/users/"+carl.ID, nil, nil)
		c.want(401, "GET", "/api/v1/me", nil, nil)
	})

	t.Run("delete households and groups", func(t *testing.T) {
		// Ann is in the spare room.
		ben.want(409, "DELETE", "/api/v1/admin/households/"+spare.ID, nil, nil)
		ben.want(409, "DELETE", "/api/v1/admin/groups/"+club.ID, nil, nil)
		var annNow user
		ben.want(200, "GET", "/api/v1/admin/users/"+annMe.ID, nil, &annNow)
		ben.want(200, "PUT", "/api/v1/admin/users/"+annMe.ID, obj{"groupId": benMe.Group.ID, "householdId": benMe.Household.ID, "email": "ann@example.com", "username": "ann", "fullName": "Ann",
			"permissions": obj{"admin": false, "manageGroup": false, "manageHousehold": false, "invite": false, "organize": false}}, nil)

		// The recipes of the household go, with their files.
		var soup struct{ ID string }
		ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Club soup"}, &soup)
		if _, err := e.pool.Exec(t.Context(), "UPDATE recipes SET group_id = $1, household_id = $2 WHERE id = $3", club.ID, spare.ID, soup.ID); err != nil {
			t.Fatal(err)
		}
		folder := filepath.Join(e.dataDir, "recipes", soup.ID, "assets")
		if err := os.MkdirAll(folder, 0o750); err != nil {
			t.Fatal(err)
		}
		ben.want(204, "DELETE", "/api/v1/admin/households/"+spare.ID, nil, nil)
		if _, err := os.Stat(folder); !os.IsNotExist(err) {
			t.Errorf("the files of the recipe stay: %v", err)
		}
		// The last household of a group stays.
		ben.want(409, "DELETE", "/api/v1/admin/households/"+team.ID, nil, nil)
		ben.want(204, "DELETE", "/api/v1/admin/groups/"+club.ID, nil, nil)
		ben.want(404, "GET", "/api/v1/admin/groups/"+club.ID, nil, nil)
		ben.want(404, "GET", "/api/v1/admin/households/"+team.ID, nil, nil)
	})

	t.Run("about and email", func(t *testing.T) {
		var about struct {
			Version, GoVersion, DatabaseVersion, BaseURL, DataDir, TimeZone string
			DatabaseBytes                                                   int64
			AllowSignup, EmailEnabled                                       bool
			HTTPAllowHosts, NotifierServices                                []string
			AIModels                                                        struct{ Text, Image, Audio string }
			Statistics                                                      struct{ Recipes, Users, Groups, Households int }
		}
		ben.want(200, "GET", "/api/v1/admin/about", nil, &about)
		if about.Version != "test" || about.DatabaseVersion[:2] != "18" || about.DatabaseBytes == 0 || about.BaseURL != testBaseURL ||
			about.DataDir != e.dataDir || !about.AllowSignup || !about.EmailEnabled || fmt.Sprint(about.HTTPAllowHosts) != "[127.0.0.1]" ||
			about.NotifierServices == nil || about.AIModels.Text != "" {
			t.Errorf("about: %+v", about)
		}
		if s := about.Statistics; s.Users != 2 || s.Groups != 1 || s.Households != 1 || s.Recipes != 0 {
			t.Errorf("statistics: %+v", s)
		}
		var sent struct {
			OK    bool
			Error string
		}
		ben.want(200, "POST", "/api/v1/admin/email-test", obj{"email": "me@example.com"}, &sent)
		if m := e.box.last(); !sent.OK || m.To != "me@example.com" || m.Subject != "Test email from Mealie" {
			t.Errorf("email: %+v %+v", sent, m)
		}
		ben.want(422, "POST", "/api/v1/admin/email-test", obj{"email": "nope"}, nil)

		var check struct {
			Role, Model, Problem string
			OK                   bool
		}
		ben.want(200, "POST", "/api/v1/admin/ai/check", obj{"role": "text"}, &check)
		if check.OK || check.Problem != "off" || check.Model != "" {
			t.Errorf("check: %+v", check)
		}
		ben.want(422, "POST", "/api/v1/admin/ai/check", obj{"role": "audio"}, nil)
	})

	t.Run("maintenance", func(t *testing.T) {
		var soup struct{ ID string }
		ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Tomato soup"}, &soup)
		old := time.Now().Add(-2 * time.Hour)
		mk := func(path string, data string, age time.Time) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(data), 0o640); err != nil {
				t.Fatal(err)
			}
			for p := path; p != filepath.Join(e.dataDir, "recipes"); p = filepath.Dir(p) {
				if err := os.Chtimes(p, age, age); err != nil {
					t.Fatal(err)
				}
			}
		}
		gone := "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
		young := "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5c"
		mk(filepath.Join(e.dataDir, "recipes", gone, "images", "original.webp"), "12345", old)
		mk(filepath.Join(e.dataDir, "recipes", young, "images", "original.webp"), "123", time.Now())
		mk(filepath.Join(e.dataDir, "recipes", soup.ID, "images", ".upload-123", "upload.jpg"), "1234567", old)
		mk(filepath.Join(e.dataDir, "recipes", soup.ID, "images", "original.webp"), "1", time.Now())
		mk(filepath.Join(e.dataDir, "recipes", "notes.txt", "x"), "1", old)
		// Files of backups and restores that stopped.
		put := func(path, data string, age time.Time, touch ...string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(data), 0o640); err != nil {
				t.Fatal(err)
			}
			for _, p := range append(touch, path) {
				if err := os.Chtimes(p, age, age); err != nil {
					t.Fatal(err)
				}
			}
		}
		put(filepath.Join(e.dataDir, "backups", ".new-1"), "1234", old)
		put(filepath.Join(e.dataDir, "backups", ".new-2"), "1", time.Now())
		put(filepath.Join(e.dataDir, "backups", "kept.zip"), "12", old)
		put(filepath.Join(e.dataDir, ".restore-1", "recipes", "x"), "123", time.Now().Add(-25*time.Hour), filepath.Join(e.dataDir, ".restore-1"))
		put(filepath.Join(e.dataDir, ".restore-2", "recipes", "x"), "123", old, filepath.Join(e.dataDir, ".restore-2"))

		var storage struct {
			DataBytes, RecipeBytes, BackupBytes, OrphanBytes, StaleBytes int64
			OrphanFolders, StaleUploads                                  int
		}
		ben.want(200, "GET", "/api/v1/admin/maintenance", nil, &storage)
		if storage.OrphanFolders != 1 || storage.OrphanBytes != 5 || storage.StaleUploads != 3 || storage.StaleBytes != 14 ||
			storage.RecipeBytes != 17 || storage.BackupBytes != 7 || storage.DataBytes < 30 {
			t.Errorf("storage: %+v", storage)
		}
		var cleaned struct {
			OrphanFolders, StaleUploads int
			Bytes                       int64
		}
		ben.want(200, "POST", "/api/v1/admin/maintenance/clean", nil, &cleaned)
		if cleaned.OrphanFolders != 1 || cleaned.StaleUploads != 3 || cleaned.Bytes != 19 {
			t.Errorf("cleaned: %+v", cleaned)
		}
		for path, want := range map[string]bool{
			filepath.Join(e.dataDir, "recipes", gone):                               false,
			filepath.Join(e.dataDir, "recipes", young):                              true,
			filepath.Join(e.dataDir, "recipes", soup.ID, "images", ".upload-123"):   false,
			filepath.Join(e.dataDir, "recipes", soup.ID, "images", "original.webp"): true,
			filepath.Join(e.dataDir, "recipes", "notes.txt"):                        true,
			filepath.Join(e.dataDir, "backups", ".new-1"):                           false,
			filepath.Join(e.dataDir, "backups", ".new-2"):                           true,
			filepath.Join(e.dataDir, "backups", "kept.zip"):                         true,
			filepath.Join(e.dataDir, ".restore-1"):                                  false,
			filepath.Join(e.dataDir, ".restore-2"):                                  true,
		} {
			if _, err := os.Stat(path); (err == nil) != want {
				t.Errorf("%s is there: %v, want %v", path, err == nil, want)
			}
		}
		ben.want(200, "GET", "/api/v1/admin/maintenance", nil, &storage)
		if storage.OrphanFolders != 0 || storage.StaleUploads != 0 {
			t.Errorf("after the clean-up: %+v", storage)
		}
	})
}
