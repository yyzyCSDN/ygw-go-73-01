package alarm

import (
	"sort"

	"idcpowercooling/internal/model"
)

func RecoveredDeviceIDs(snapshot *model.DeviceSnapshot) []string {
	ids := make([]string, 0)
	if snapshot == nil {
		return ids
	}
	for id, dev := range snapshot.Devices {
		if dev.Healthy {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func ActiveDeviceIDs(snapshot *model.DeviceSnapshot) []string {
	ids := make([]string, 0)
	if snapshot == nil {
		return ids
	}
	for id, dev := range snapshot.Devices {
		if !dev.Healthy {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func StaleSnapshot(current *model.DeviceSnapshot, incoming *model.DeviceSnapshot) bool {
	if current == nil || incoming == nil {
		return false
	}
	return incoming.Seq < current.Seq
}
