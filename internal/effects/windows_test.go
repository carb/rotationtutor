package effects

import (
	"slices"
	"testing"
	"time"
)

type durations map[int32]time.Duration

func (d durations) Duration(id int32) time.Duration { return d[id] }

func TestAtPull(t *testing.T) {
	const s = time.Second
	d := durations{1: 15 * s, 2: time.Hour}
	for _, tc := range []struct {
		name   string
		events []Event
		want   []Window
	}{
		{"refresh", []Event{{1, "5", -12 * s, Gain}, {1, "5", -3 * s, Gain}}, []Window{{Spell: 1, Start: -3 * s, End: 12 * s}}},
		{"early removal", []Event{{1, "5", -3 * s, Gain}, {1, "5", 6 * s, Fade}}, []Window{{Spell: 1, Start: -3 * s, End: 6 * s}}},
		{"separate sources", []Event{{1, "5", -2 * s, Gain}, {1, "9", 5 * s, Fade}}, []Window{{Spell: 1, Start: -2 * s, End: 13 * s}, {Spell: 1, Start: -10 * s, End: 5 * s, Estimated: true}}},
		{"long duration", []Event{{2, "5", 35 * time.Minute, Fade}}, []Window{{Spell: 2, Start: -25 * time.Minute, End: 35 * time.Minute, Estimated: true}}},
		{"post-pull gain", []Event{{1, "5", s, Gain}, {1, "5", 3 * s, Fade}}, nil},
		{"death", []Event{{2, "5", 9 * s, Fade}, {0, "0", 9*s + 30*time.Millisecond, Death}}, nil},
		{"pre-pull death", []Event{{1, "5", -3 * s, Gain}, {0, "0", -s, Death}}, nil},
		{"expired", []Event{{1, "5", -15 * s, Gain}, {2, "5", -10 * s, Gain}, {2, "5", -s, Fade}}, nil},
		{"unknown or too late", []Event{{3, "5", s, Fade}, {1, "5", 16 * s, Fade}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AtPull(tc.events, d); !slices.Equal(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
