package cap

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"idcpowercooling/internal/model"
)

var (
	ErrUnknownRack = errors.New("unknown rack")
	ErrCapacity    = errors.New("capacity exceeded")
)

type Manager struct {
	mu         sync.Mutex
	capacity   map[string]float64
	snapshot   map[string]float64
	used       map[string]float64
	generation uint64
}

func NewManager() *Manager {
	return &Manager{
		capacity: make(map[string]float64),
		snapshot: make(map[string]float64),
		used:     make(map[string]float64),
	}
}

func (m *Manager) RegisterRack(rackID string, capacityKW float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rackID == "" || capacityKW < 0 {
		return fmt.Errorf("%w: %s %.1f", ErrUnknownRack, rackID, capacityKW)
	}
	m.capacity[rackID] = capacityKW
	m.snapshot[rackID] = capacityKW
	return nil
}

func (m *Manager) ApplyCapacityChange(rackID string, capacityKW float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.capacity[rackID]; !ok {
		return fmt.Errorf("%w: %s", ErrUnknownRack, rackID)
	}
	if capacityKW < 0 {
		return fmt.Errorf("%w: negative capacity %s", ErrCapacity, rackID)
	}
	m.capacity[rackID] = capacityKW
	m.generation++
	if err := m.refreshSnapshotLocked(); err != nil {
		m.generation--
		return err
	}
	return nil
}

func (m *Manager) refreshSnapshotLocked() error {
	next := make(map[string]float64, len(m.capacity))
	for rackID, capacity := range m.capacity {
		if capacity < 0 {
			return fmt.Errorf("%w: negative capacity %s", ErrCapacity, rackID)
		}
		next[rackID] = capacity
	}
	m.snapshot = next
	return nil
}

func (m *Manager) CapacityFor(rackID string) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshot[rackID]
}

func (m *Manager) Reserve(rackID string, powerKW float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	capacity, ok := m.snapshot[rackID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownRack, rackID)
	}
	if powerKW < 0 {
		return fmt.Errorf("%w: negative request %s", ErrCapacity, rackID)
	}
	if m.used[rackID]+powerKW > capacity {
		return fmt.Errorf("%w: rack %s used %.1f plus %.1f above %.1f", ErrCapacity, rackID, m.used[rackID], powerKW, capacity)
	}
	m.used[rackID] += powerKW
	return nil
}

func (m *Manager) Release(rackID string, powerKW float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.used[rackID]; !ok {
		return fmt.Errorf("%w: %s", ErrUnknownRack, rackID)
	}
	if powerKW < 0 {
		return fmt.Errorf("%w: negative release %s", ErrCapacity, rackID)
	}
	remaining := m.used[rackID] - powerKW
	if remaining < 0 {
		remaining = 0
	}
	m.used[rackID] = remaining
	return nil
}

func (m *Manager) Usage(rackID string) (float64, float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	capacity, ok := m.capacity[rackID]
	if !ok {
		return 0, 0, fmt.Errorf("%w: %s", ErrUnknownRack, rackID)
	}
	return m.used[rackID], capacity, nil
}

func (m *Manager) Racks() []model.Rack {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.capacity))
	for id := range m.capacity {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	racks := make([]model.Rack, 0, len(ids))
	for _, id := range ids {
		rack := model.NewRack(id, "", "", m.capacity[id])
		rack.UsedKW = m.used[id]
		racks = append(racks, rack)
	}
	return racks
}

func (m *Manager) Generation() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.generation
}
