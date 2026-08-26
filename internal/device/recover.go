package device

import (
	"fmt"
)

func (r *Registry) Recover(deviceID string, seq uint64) error {
	r.mu.Lock()
	dev, ok := r.devices[deviceID]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrUnknownDevice, deviceID)
	}
	dev = dev.WithHealthy(true, seq)
	r.devices[deviceID] = dev
	r.seq = seq
	r.snapshot = r.buildSnapshotLocked(seq)
	r.mu.Unlock()
	_ = r.alarm.DeviceRecovered(deviceID, seq)
	return nil
}

func (r *Registry) HealthyCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, dev := range r.devices {
		if dev.Healthy {
			count++
		}
	}
	return count
}
