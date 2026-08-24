package service

import (
	"errors"
	"sort"

	"idcpowercooling/internal/model"
)

func SampleValues(ptr map[string]*model.EnvSample) map[string]model.EnvSample {
	values := make(map[string]model.EnvSample, len(ptr))
	for rackID, sample := range ptr {
		if sample != nil {
			values[rackID] = *sample
		}
	}
	return values
}

func RacksForUnits(units []model.ACUnit) []string {
	seen := make(map[string]bool)
	for _, unit := range units {
		seen[unit.RackID] = true
	}
	racks := make([]string, 0, len(seen))
	for rackID := range seen {
		racks = append(racks, rackID)
	}
	sort.Strings(racks)
	return racks
}

func MergeAlarmErrors(errs []error) error {
	return errors.Join(errs...)
}

func OnlineDeviceIDs(devices []model.Device) []string {
	ids := make([]string, 0, len(devices))
	for _, dev := range devices {
		if dev.Online {
			ids = append(ids, dev.ID)
		}
	}
	sort.Strings(ids)
	return ids
}
