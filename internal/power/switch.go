package power

import (
	"sort"

	"idcpowercooling/internal/model"
)

type SwitchPlan struct {
	Seq     uint64
	UnitIDs []string
	State   string
	RackIDs []string
}

func BuildSwitchPlan(seq uint64, rackIDs []string, unitsByRack map[string][]model.ACUnit, state string) SwitchPlan {
	plan := SwitchPlan{Seq: seq, State: state}
	seen := make(map[string]bool)
	for _, rackID := range rackIDs {
		units := unitsByRack[rackID]
		for _, unit := range units {
			if !unit.Healthy || seen[unit.ID] {
				continue
			}
			plan.UnitIDs = append(plan.UnitIDs, unit.ID)
			plan.RackIDs = append(plan.RackIDs, rackID)
			seen[unit.ID] = true
			break
		}
	}
	sort.Strings(plan.UnitIDs)
	return plan
}

func UnitIDsForRacks(racks []string, unitsByRack map[string][]model.ACUnit) []string {
	ids := make([]string, 0, len(racks))
	seen := make(map[string]bool)
	for _, rackID := range racks {
		for _, unit := range unitsByRack[rackID] {
			if unit.Healthy && !seen[unit.ID] {
				ids = append(ids, unit.ID)
				seen[unit.ID] = true
				break
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func RackCoverageForPlan(plan SwitchPlan, unitsByRack map[string][]model.ACUnit) map[string]bool {
	coverage := make(map[string]bool)
	byRack := make(map[string]string)
	for _, rackID := range plan.RackIDs {
		byRack[rackID] = rackID
	}
	for _, rackID := range plan.RackIDs {
		for _, unit := range unitsByRack[rackID] {
			if unit.ID != "" && byRack[rackID] == rackID {
				coverage[rackID] = true
				break
			}
		}
	}
	return coverage
}

func MissingRacks(plan []string, covered map[string]bool) []string {
	missing := make([]string, 0)
	for _, rackID := range plan {
		if !covered[rackID] {
			missing = append(missing, rackID)
		}
	}
	sort.Strings(missing)
	return missing
}
