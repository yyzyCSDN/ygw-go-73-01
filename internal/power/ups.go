package power

import (
	"fmt"
	"sort"

	"idcpowercooling/internal/model"
)

func (m *Manager) UPSState(upsID string) (model.UPSUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	unit, ok := m.ups[upsID]
	if !ok {
		return model.UPSUnit{}, fmt.Errorf("%w: %s", ErrUnknownUPS, upsID)
	}
	return unit, nil
}

func (m *Manager) RacksOnBattery() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	racks := make([]string, 0, len(m.backup))
	for rackID, covered := range m.backup {
		if covered {
			racks = append(racks, rackID)
		}
	}
	sort.Strings(racks)
	return racks
}

func (m *Manager) UPSForRack(rackID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	upsID, ok := m.rackUPS[rackID]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownRack, rackID)
	}
	return upsID, nil
}

func (m *Manager) HealthyUPSCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, unit := range m.ups {
		if unit.Healthy {
			count++
		}
	}
	return count
}
