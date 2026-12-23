package versions

import "testing"

func TestCompare(t *testing.T) {
	s := Snapshot{Date: "2026-12-22", Data: []Data{{Build: "1.60.1.71542"}}}
	for _, tc := range []struct {
		build, date, risk string
		days              int
	}{
		{"1.60.1.70000", "2026-12-18", "", 4},
		{"1.60.1", "", "", 0},
		{"1.60.0", "2026-12-21", "patch", 1},
		{"1.61.0", "2026-12-23", "branch", -1},
		{"1.59.3", "2026-10-22", "branch", 61},
		{"", "2026-12-17", "", 5},
		{"", "2026-12-08", "date", 14},
		{"1.60.1", "2027-01-05", "date", -14},
		{"7", "", "unknown", 0},
	} {
		c := s.Compare(Log{Build: tc.build, Date: tc.date})
		if c.Risk != tc.risk || c.Days != tc.days {
			t.Errorf("%+v got %+v", tc, c)
		}
	}
	s.Data = append(s.Data, Data{Build: "1.59.9.70999"})
	if s.Compare(Log{Build: "1.60.1"}).Risk != "branch" {
		t.Fatal("missed mixed snapshot")
	}
}
