package device

import (
	"idcpowercooling/internal/model"
)

func (r *Registry) Poll(states map[string]bool, seq uint64) error {
	r.mu.Lock()
	updates := make(map[string]model.Device, len(r.devices))
	if r.snapshot != nil {
		for id, dev := range r.snapshot.Devices {
			updates[id] = dev
		}
	} else {
		for id, dev := range r.devices {
			updates[id] = dev
		}
	}
	for id, online := range states {
		dev, ok := r.devices[id]
		if !ok {
			continue
		}
		dev = dev.WithOnline(online, seq)
		r.devices[id] = dev
		updates[id] = dev
	}
	r.seq = seq
	r.mu.Unlock()
	return r.alarm.ApplyDeviceStates(updates, seq)
}

func (r *Registry) PollStates(onlineIDs []string, seq uint64) error {
	states := make(map[string]bool)
	for _, id := range onlineIDs {
		states[id] = true
	}
	return r.Poll(states, seq)
}
