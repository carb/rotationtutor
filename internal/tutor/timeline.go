package tutor

import (
	"cmp"
	"math"
	"slices"

	"rotationtutor/internal/combatlog"
)

const TimelineInterval = 5

type TimelineCast struct {
	Resource  string  `json:"resource,omitempty"`
	Power     int     `json:"power,omitempty"`
	MaxPower  int     `json:"maxPower,omitempty"`
	Points    int     `json:"points,omitempty"`
	MaxPoints int     `json:"maxPoints,omitempty"`
	At        float64 `json:"at"`
	Name      string  `json:"name"`
	Entity    Entity  `json:"entity"`
}

// ResourceSample is an observed balance, never an estimate from gain events.
type ResourceSample struct {
	At       float64 `json:"at"`
	Resource string  `json:"resource"`
	Power    float64 `json:"power"`
	MaxPower int     `json:"maxPower"`
}
type TimelineTrack struct {
	Pool   []ResourceSample `json:"pool,omitempty"`
	Events []TraceEvent     `json:"events,omitempty"`
	DPS    float64          `json:"dps"`
	Casts  []TimelineCast   `json:"casts"`
	// Damage totals use the same five-second buckets for both sources.
	Damage []float64 `json:"damage"`
}

type Replay struct {
	Pool         []ResourceSample `json:"pool,omitempty"`
	Events       []TraceEvent     `json:"events,omitempty"`
	Spread       float64          `json:"spread"`
	Mismatch     bool             `json:"mismatch,omitempty"`
	Schedule     []TimelineCast   `json:"schedule"`
	DPS          float64          `json:"dps"`
	Iterations   int              `json:"iterations"`
	Casts        []TimelineCast   `json:"casts"`
	Alternatives []Alternative    `json:"alternatives"`
}

type Alternative struct {
	Schedule []TimelineCast `json:"schedule"`
	Gain     float64        `json:"gain"`
	Track    TimelineTrack  `json:"track"`
}

type RotationTimeline struct {
	Values   []float64     `json:"values,omitempty"`
	Replay   *Replay       `json:"replay,omitempty"`
	Interval int           `json:"interval"`
	Sim      TimelineTrack `json:"sim"`
	Raid     TimelineTrack `json:"raid"`
}

func NewTimelineTrack(seconds float64) TimelineTrack {
	return TimelineTrack{Damage: make([]float64, int(math.Ceil(seconds/TimelineInterval)))}
}

func (t *TimelineTrack) AddDamage(at, amount float64) {
	if at < 0 || len(t.Damage) == 0 {
		return
	}
	bucket := min(int(at/TimelineInterval), len(t.Damage)-1)
	t.Damage[bucket] += amount
}

func raidTimeline(pull combatlog.Pull, target string, dps float64) TimelineTrack {
	track := NewTimelineTrack(pull.Seconds)
	track.DPS = dps
	track.Events = raidEvents(pull, target)
	for _, e := range pull.Events {
		at := e.At.Seconds()
		if at < 0 || at > pull.Seconds {
			continue
		}
		if e.InfoGUID == pull.Player.GUID && e.MaxPower > 0 && e.PowerName != "CP" && e.PowerName != "" {
			track.Pool = append(track.Pool, ResourceSample{At: at, Resource: e.PowerName, Power: float64(e.Power), MaxPower: e.MaxPower})
		}
		if e.Source != pull.Player.GUID {
			continue
		}
		if e.Target == target {
			track.AddDamage(at, e.Amount)
		}
		if e.Kind == "SPELL_CAST_SUCCESS" && e.Name != "" {
			name, entity := castIdentity(e.ID, e.Name)
			cast := TimelineCast{At: at, Name: name, Entity: entity}
			if e.InfoGUID == pull.Player.GUID && e.Target == target {
				cast.Points, cast.MaxPoints = e.Points, e.MaxPoints
			}
			if e.InfoGUID == pull.Player.GUID && e.MaxPower > 0 {
				if e.PowerName == "CP" {
					if e.Target == target {
						cast.Points, cast.MaxPoints = e.Power, e.MaxPower
					}
				} else {
					cast.Resource, cast.Power, cast.MaxPower = e.PowerName, e.Power, e.MaxPower
				}
			}
			track.Casts = append(track.Casts, cast)
		}
	}
	slices.SortStableFunc(track.Casts, func(a, b TimelineCast) int { return cmp.Compare(a.At, b.At) })
	return track
}
