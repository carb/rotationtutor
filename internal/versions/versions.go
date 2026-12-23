// Package versions compares log provenance with the simulator data used
// for that analysis. Calendar distance is evidence of risk, not patch identity.
package versions

import (
	"regexp"
	"strings"
	"time"
)

type Log struct {
	Date  string `json:"date,omitempty"`
	Build string `json:"build,omitempty"`
	UTC   bool   `json:"utc,omitempty"`
}

type Data struct {
	Build  string `json:"build"`
	Hotfix int32  `json:"hotfix"`
	Groups string `json:"groups,omitempty"`
}

type Snapshot struct {
	Revision string `json:"revision"`
	Date     string `json:"date"`
	Data     []Data `json:"data"`
}

type Comparison struct {
	Snapshot
	Risk string `json:"risk,omitempty"`
	Days int    `json:"days,omitempty"` // Positive when the sim snapshot is newer.
}

var buildPattern = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}(\.[0-9]{1,9})?$`)

func Build(value string) string {
	if buildPattern.MatchString(value) {
		return value
	}
	return ""
}

const reviewAfterDays = 14

func (s Snapshot) Compare(log Log) Comparison {
	c := Comparison{Snapshot: s}
	date, e1 := time.Parse(time.DateOnly, log.Date)
	pinned, e2 := time.Parse(time.DateOnly, s.Date)
	if e1 == nil && e2 == nil {
		c.Days = int(pinned.Sub(date).Hours() / 24)
		if c.Days >= reviewAfterDays || c.Days <= -reviewAfterDays {
			c.Risk = "date"
		}
	} else if Build(log.Build) == "" {
		c.Risk = "unknown"
	}
	if Build(log.Build) == "" {
		return c
	}
	// The fourth component is a client build number. It changes even when
	// gameplay is unchanged, and it cannot identify a server-side hotfix.
	a := strings.Split(log.Build, ".")
	for _, group := range s.Data {
		if Build(group.Build) == "" {
			continue
		}
		b := strings.Split(group.Build, ".")
		if a[0] != b[0] || a[1] != b[1] {
			c.Risk = "branch"
			break
		}
		if a[2] != b[2] {
			c.Risk = "patch"
		}
	}
	return c
}
