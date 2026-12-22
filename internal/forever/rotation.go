package forever

import (
	"slices"

	"rotationtutor/internal/tutor"

	pb "github.com/wowsims/forever/sim/core/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// walk visits only the populated fields of an APL and its nested actions.
func walk(message protoreflect.Message, visit func(protoreflect.Message) bool) {
	if !visit(message) {
		return
	}
	message.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Message() == nil || field.IsMap() {
			return true
		}
		if field.IsList() {
			list := value.List()
			for i := 0; i < list.Len(); i++ {
				walk(list.Get(i).Message(), visit)
			}
		} else {
			walk(value.Message(), visit)
		}
		return true
	})
}

func replaceSpellIDs(rotation protoreflect.Message, ranks map[int32][2]int32) {
	walk(rotation, func(message protoreflect.Message) bool {
		if action, ok := message.Interface().(*pb.ActionID); ok {
			if rank, ok := ranks[action.GetSpellId()]; ok {
				action.RawId = &pb.ActionID_SpellId{SpellId: rank[0]}
				action.Rank = rank[1]
			}
		}
		return true
	})
}

func disable(rotation *pb.APLRotation, spell tutor.Spell) bool {
	changed := false
	walk(rotation.ProtoReflect(), func(message protoreflect.Message) bool {
		action, ok := message.Interface().(*pb.APLAction)
		if !ok {
			return true
		}
		// Disable a whole strict sequence if it includes the removed ability.
		// Disabling a child could leave the sequence waiting forever.
		ids := []int32{
			action.GetCastSpell().GetSpellId().GetSpellId(),
			action.GetCastFriendlySpell().GetSpellId().GetSpellId(),
			action.GetMultidot().GetSpellId().GetSpellId(),
			action.GetStrictMultidot().GetSpellId().GetSpellId(),
			action.GetChannelSpell().GetSpellId().GetSpellId(),
		}
		for _, inner := range action.GetStrictSequence().GetActions() {
			ids = append(ids, inner.GetCastSpell().GetSpellId().GetSpellId())
		}
		for _, inner := range action.GetSequence().GetActions() {
			ids = append(ids, inner.GetCastSpell().GetSpellId().GetSpellId())
		}
		ids = append(ids, action.GetSchedule().GetInnerAction().GetCastSpell().GetSpellId().GetSpellId())
		if !slices.ContainsFunc(ids, func(id int32) bool { return slices.Contains(spell.IDs, id) }) {
			return true
		}
		action.Condition = &pb.APLValue{Value: &pb.APLValue_Const{Const: &pb.APLValueConst{Val: "false"}}}
		changed = true
		return false
	})
	return changed
}
