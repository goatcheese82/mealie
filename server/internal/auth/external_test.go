package auth

import "testing"

func TestUsernameFrom(t *testing.T) {
	for _, tc := range []struct{ wish, email, want string }{
		{"ann", "", "ann"},
		{"Ann Smith", "", "Ann-Smith"},
		{"ä", "zoe.k@example.org", "zoe.k"},
		{"", "x@example.org", "user"},
		{"..ann..", "", "ann"},
	} {
		if got := usernameFrom(tc.wish, tc.email); got != tc.want {
			t.Errorf("usernameFrom(%q, %q) = %q, want %q", tc.wish, tc.email, got, tc.want)
		}
	}
}
