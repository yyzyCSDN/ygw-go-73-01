package device

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"idcpowercooling/internal/model"
)

var (
	ErrUnknownDevice = errors.New("unknown device")
	ErrUnknownRack   = errors.New("unknown rack")
	ErrCapacity      = errors.New("capacity exceeded")
	ErrStalePoll     = errors.New("stale poll sequence")
)

type CapSink interface {
	Reserve(rackID string, powerKW float64) error
	Release(rackID string, powerKW float64) error
	CapacityFor(rackID string) float64
}

type AlarmSink interface {
	ApplyDeviceStates(states map[string]model.Device, seq uint64) error
	ApplyDeviceRack(deviceID string, rackID string, seq uint64) error
	DeviceRecovered(deviceID string, seq uint64) error
	DeviceState(deviceID string) (model.Device, bool)
}

type Registry struct {
	mu          sync.Mutex
	devices     map[string]model.Device
	racks       map[string]bool
	seq         uint64
	capSink     CapSink
	alarm       AlarmSink
	snapshot    *model.DeviceSnapshot
	moveJournal []MoveRecord
	cached      map[string]float64
}

func NewRegistry(capSink CapSink, alarm AlarmSink) *Registry {
	return &Registry{
		devices: make(map[string]model.Device),
		racks:   make(map[string]bool),
		capSink: capSink,
		alarm:   alarm,
		cached:  make(map[string]float64),
	}
}

func (r *Registry) RegisterRack(rackID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rackID == "" {
		return fmt.Errorf("%w: empty rack id", ErrUnknownRack)
	}
	r.racks[rackID] = true
	return nil
}

func (r *Registry) MarkUnhealthy(deviceID string, seq uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	dev, ok := r.devices[deviceID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownDevice, deviceID)
	}
	dev = dev.WithHealthy(false, seq)
	r.devices[deviceID] = dev
	r.seq = seq
	r.snapshot = r.buildSnapshotLocked(seq)
	return nil
}

func (r *Registry) Register(dev model.Device) error {
	r.mu.Lock()
	if !r.racks[dev.RackID] {
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrUnknownRack, dev.RackID)
	}
	capacity := r.cached[dev.RackID]
	if capacity <= 0 {
		capacity = r.capSink.CapacityFor(dev.RackID)
		r.cached[dev.RackID] = capacity
	}
	r.mu.Unlock()
	if dev.PowerKW > capacity {
		return fmt.Errorf("%w: rack %s needs %.1f but cached capacity is %.1f", ErrCapacity, dev.RackID, dev.PowerKW, capacity)
	}
	if err := r.capSink.Reserve(dev.RackID, dev.PowerKW); err != nil {
		return err
	}
	r.mu.Lock()
	r.seq++
	dev.Seq = r.seq
	r.devices[dev.ID] = dev
	r.snapshot = r.buildSnapshotLocked(r.seq)
	r.mu.Unlock()
	return r.alarm.ApplyDeviceStates(map[string]model.Device{dev.ID: dev}, dev.Seq)
}

func (r *Registry) State(deviceID string) (model.Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	dev, ok := r.devices[deviceID]
	if !ok {
		return model.Device{}, fmt.Errorf("%w: %s", ErrUnknownDevice, deviceID)
	}
	return dev, nil
}

func (r *Registry) Devices() []model.Device {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.devices))
	for id := range r.devices {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	devices := make([]model.Device, 0, len(ids))
	for _, id := range ids {
		devices = append(devices, r.devices[id])
	}
	return devices
}

func (r *Registry) NextSeq() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	return r.seq
}

func (r *Registry) LatestSnapshot() *model.DeviceSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buildSnapshotLocked(r.seq)
}

func (r *Registry) buildSnapshotLocked(seq uint64) *model.DeviceSnapshot {
	devices := make(map[string]model.Device, len(r.devices))
	for id, dev := range r.devices {
		devices[id] = dev
	}
	return &model.DeviceSnapshot{Seq: seq, Devices: devices}
}
