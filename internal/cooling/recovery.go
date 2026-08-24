package cooling

import (
	"sort"

	"idcpowercooling/internal/model"
)

type RecoveryPlan struct {
	RackID  string
	UnitIDs []string
	Seq     uint64
}

func BuildRecoveryPlan(units []model.ACUnit, seq uint64) RecoveryPlan {
	plan := RecoveryPlan{Seq: seq}
	for _, unit := range units {
		if unit.Mode == model.UnitModeBackup || unit.State == model.UnitStateDegraded || unit.State == model.UnitStateHighTemp {
			plan.UnitIDs = append(plan.UnitIDs, unit.ID)
			if plan.RackID == "" {
				plan.RackID = unit.RackID
			}
		}
	}
	sort.Strings(plan.UnitIDs)
	return plan
}

func MergePlans(current RecoveryPlan, incoming RecoveryPlan) RecoveryPlan {
	if incoming.Seq < current.Seq {
		return current
	}
	seen := make(map[string]bool)
	merged := RecoveryPlan{RackID: current.RackID, Seq: incoming.Seq}
	for _, id := range current.UnitIDs {
		seen[id] = true
		merged.UnitIDs = append(merged.UnitIDs, id)
	}
	for _, id := range incoming.UnitIDs {
		if !seen[id] {
			merged.UnitIDs = append(merged.UnitIDs, id)
			seen[id] = true
		}
	}
	sort.Strings(merged.UnitIDs)
	return merged
}

func UnitsNeedingAttention(units []model.ACUnit) []model.ACUnit {
	bad := make([]model.ACUnit, 0)
	for _, unit := range units {
		if unit.State != model.UnitStateNormal || !unit.Healthy || unit.OnBackup() {
			bad = append(bad, unit)
		}
	}
	sort.Slice(bad, func(i, j int) bool { return bad[i].ID < bad[j].ID })
	return bad
}
