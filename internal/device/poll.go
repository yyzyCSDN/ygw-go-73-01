package device

import (
	"fmt"

	"idcpowercooling/internal/model"
)

func (r *Registry) Poll(states map[string]bool, seq uint64) error {
	r.mu.Lock()
	if seq < r.seq {
		current := r.seq
		r.mu.Unlock()
		return fmt.Errorf("%w: seq %d below current %d", ErrStalePoll, seq, current)
	}
	r.seq = seq
	updates := make(map[string]model.Device)
	for id, online := range states {
		dev, ok := r.devices[id]
		if !ok {
			continue
		}
		dev = dev.WithOnline(online, seq)
		r.devices[id] = dev
		updates[id] = dev
	}
	r.snapshot = r.buildSnapshotLocked(seq)
	r.mu.Unlock()
	if len(updates) == 0 {
		return nil
	}
	return r.alarm.ApplyDeviceStates(updates, seq)
}

func (r *Registry) PollStates(onlineIDs []string, seq uint64) error {
	states := make(map[string]bool)
	for _, id := range onlineIDs {
		states[id] = true
	}
	return r.Poll(states, seq)
}
