package mealieimport

import (
	"encoding/json"
	"testing"
	"time"
)

func TestValues(t *testing.T) {
	var row struct {
		A, B, C ID
		T1, T2  Text
		T3      Text
		B1, B2  Bool
		B3, B4  Bool
		N1, N2  Number
		N3, N4  Number
		D1, D2  Time
		D3, D4  Time
		D5      Time
	}
	in := `{
		"A": "24014ecb284a4726ba14dc03e5b61bbe", "B": "24014ecb-284a-4726-ba14-dc03e5b61bbe", "C": null,
		"T1": "text", "T2": null, "T3": 250,
		"B1": true, "B2": 0, "B3": null, "B4": "1",
		"N1": 1.5, "N2": "2", "N3": null, "N4": "",
		"D1": "2026-12-12T23:33:47.057112", "D2": "2026-12-12T23:33:47Z", "D3": "2026-12-12",
		"D4": null, "D5": "2026-12-12 23:33:47.057112+01:00"
	}`
	if err := json.Unmarshal([]byte(in), &row); err != nil {
		t.Fatal(err)
	}
	if !row.A.Valid || row.A.UUID != row.B.UUID || row.C.Valid || row.C.Ptr() != nil {
		t.Errorf("ids: %+v %+v %+v", row.A, row.B, row.C)
	}
	if row.T1 != "text" || row.T2 != "" || row.T3 != "250" {
		t.Errorf("texts: %q %q %q", row.T1, row.T2, row.T3)
	}
	if !row.B1.Value || row.B2.Value || !row.B2.Set || row.B3.Set || !row.B3.Or(true) || !row.B4.Value {
		t.Errorf("booleans: %+v %+v %+v %+v", row.B1, row.B2, row.B3, row.B4)
	}
	if row.N1.Value != 1.5 || row.N2.Value != 2 || row.N3.Set || row.N4.Set {
		t.Errorf("numbers: %+v %+v %+v %+v", row.N1, row.N2, row.N3, row.N4)
	}
	want := time.Date(2026, 12, 12, 23, 33, 47, 57112000, time.UTC)
	if !row.D1.Equal(want) || row.D2.Unix() != want.Unix() || row.D3.Format(time.DateOnly) != "2026-12-12" || !row.D4.IsZero() {
		t.Errorf("times: %v %v %v %v", row.D1, row.D2, row.D3, row.D4)
	}
	if !row.D5.Equal(want.Add(-time.Hour)) {
		t.Errorf("time with a zone: %v", row.D5)
	}
	if got := first(want, row.D4, row.D3); !got.Equal(row.D3.Time) {
		t.Errorf("first: %v", got)
	}

	for _, bad := range []string{`{"A": "not-an-id"}`, `{"A": 5}`, `{"B1": "maybe"}`, `{"N1": "one"}`, `{"D1": "yesterday"}`, `{"T1": {"a": 1}}`} {
		if err := json.Unmarshal([]byte(bad), &row); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}
