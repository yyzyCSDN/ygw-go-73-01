package device

import (
	"fmt"
)

type MoveRecord struct {
	DeviceID string
	FromRack string
	ToRack   string
	Seq      uint64
}

func (r *Registry) Move(deviceID string, rackID string, seq uint64) error {
	r.mu.Lock()
	dev, ok := r.devices[deviceID]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrUnknownDevice, deviceID)
	}
	if !r.racks[rackID] {
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrUnknownRack, rackID)
	}
	fromRack := dev.RackID
	dev = dev.WithRack(rackID, seq)
	r.devices[deviceID] = dev
	r.seq = seq
	r.snapshot = r.buildSnapshotLocked(seq)
	r.moveJournal = append(r.moveJournal, MoveRecord{DeviceID: deviceID, FromRack: fromRack, ToRack: rackID, Seq: seq})
	r.mu.Unlock()
	return r.alarm.ApplyDeviceRack(deviceID, rackID, seq)
}

func (r *Registry) MoveJournal() []MoveRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	records := append([]MoveRecord(nil), r.moveJournal...)
	return records
}

func (r *Registry) RackOf(deviceID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	dev, ok := r.devices[deviceID]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownDevice, deviceID)
	}
	return dev.RackID, nil
}
