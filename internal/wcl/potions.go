package wcl

import (
	"context"
	"time"

	"rotationtutor/internal/combatlog"
)

// CombatantInfo can omit an active potion. Keep adjacent encounters out of
// the pull itself, including their casts, duration and damage.
const potionWindow = `query PotionWindow($code:String!, $start:Float!, $end:Float!){
 reportData {report(code:$code){
  events(startTime:$start,endTime:$end,filterExpression:"ability.id in (1252559,11406) OR type = 'death'",limit:1000,useAbilityIDs:true){
   data nextPageTimestamp
  }
 }}
}`

func (b *builder) loadPotionEvents(ctx context.Context, c *Client, token, code string) {
	const window = 300000 // Potion of Beast Slaying duration in ms
	r, err := c.query(ctx, token, potionWindow, map[string]any{"code": code, "start": max(0, b.start-window), "end": b.start + window})
	// Optional evidence. Never infer an expiry from a truncated window.
	if err != nil || r.Events == nil || r.Events.NextPageTimestamp != nil {
		return
	}
	b.result.PotionEvents = make(map[string][]combatlog.Event)
	for _, e := range r.Events.Data {
		id := e.SourceID
		if e.Type == "death" {
			id = e.TargetID
		} else if (e.AbilityGameID != 1252559 && e.AbilityGameID != 11406) || (e.Type != "cast" && e.TargetID != id) {
			continue
		}
		if !b.rogues[id] {
			continue
		}
		player := playerID(id)
		b.result.PotionEvents[player] = append(b.result.PotionEvents[player], combatlog.Event{
			At: time.Duration((e.Timestamp - b.start) * float64(time.Millisecond)), Kind: e.Type, ID: e.AbilityGameID,
		})
	}
}
