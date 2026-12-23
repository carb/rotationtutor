package wcl

import (
	"context"
	"time"

	"rotationtutor/internal/effects"
)

// In the WCL Buffs view sourceID selects the recipient, including external
// buffs. Check targetID as well. Keep adjacent fights out of damage and casts.
const buffWindow = `query BuffWindow($code:String!, $player:Int!, $start:Float!, $end:Float!){
 reportData {report(code:$code){
  events(startTime:$start,endTime:$end,dataType:Buffs,sourceID:$player,limit:10000,useAbilityIDs:true){
   data nextPageTimestamp
  }
  deaths:events(startTime:$start,endTime:$end,dataType:Deaths,sourceID:$player,limit:10000,useAbilityIDs:true){
   data nextPageTimestamp
  }
 }}
}`

func (c *Client) loadBuffs(ctx context.Context, token, code string, b *builder) {
	var radius time.Duration
	for id := range b.spells {
		radius = max(radius, c.durations.Duration(id))
	}
	if radius == 0 {
		return
	}
	b.result.Prepull = map[string][]effects.Window{}
	for id := range b.rogues {
		windows := c.windows(ctx, token, code, id, b.start, float64(radius.Milliseconds()))
		for i := range windows {
			windows[i].Name = rankSuffix.ReplaceAllString(b.spells[windows[i].Spell], "")
		}
		b.result.Prepull[playerID(id)] = windows
	}
}

func (c *Client) windows(ctx context.Context, token, code string, id int, pull, radius float64) []effects.Window {
	start, end := max(0, pull-radius), pull+radius
	var events []effects.Event
	for page := 0; page < 100; page++ {
		r, err := c.query(ctx, token, buffWindow, map[string]any{"code": code, "player": id, "start": start, "end": end})
		// Never infer from an incomplete history.
		if err != nil || r.Events == nil || r.Deaths == nil {
			return nil
		}
		next := end + 1
		for _, stream := range []*eventPage{r.Events, r.Deaths} {
			if t := stream.NextPageTimestamp; t != nil {
				next = min(next, *t)
			}
		}
		if next <= start {
			return nil
		}
		for _, stream := range []*eventPage{r.Events, r.Deaths} {
			for _, e := range stream.Data {
				if e.TargetID != id || e.Timestamp >= next {
					continue
				}
				ev := effects.Event{At: time.Duration(e.Timestamp-pull) * time.Millisecond, Source: playerID(e.SourceID), Spell: e.AbilityGameID}
				switch e.Type {
				case "applybuff", "refreshbuff":
					ev.Kind = effects.Gain
				case "removebuff":
					ev.Kind = effects.Fade
				case "death":
					ev.Kind = effects.Death
				default:
					continue
				}
				events = append(events, ev)
			}
		}
		if next > end {
			return effects.AtPull(events, c.durations)
		}
		start = next
	}
	return nil
}
