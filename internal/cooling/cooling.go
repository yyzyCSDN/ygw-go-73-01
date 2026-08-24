package cooling

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"idcpowercooling/internal/model"
)

var (
	ErrUnknownUnit = errors.New("unknown cooling unit")
	ErrStaleSwitch = errors.New("stale switch sequence")
	ErrNoUnits     = errors.New("rack has no cooling unit")
)

type AlarmSink interface {
	NotifyCooling(kind string, rackID string, level string, message string, seq uint64) error
}

type Manager struct {
	mu       sync.Mutex
	units    map[string]model.ACUnit
	rackUnit map[string][]string
	lastPlan map[string]RecoveryPlan
	seq      uint64
	alarm    AlarmSink
}

func NewManager(alarm AlarmSink) *Manager {
	return &Manager{
		units:    make(map[string]model.ACUnit),
		rackUnit: make(map[string][]string),
		lastPlan: make(map[string]RecoveryPlan),
		alarm:    alarm,
	}
}

func (m *Manager) RegisterUnit(unit model.ACUnit) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if unit.ID == "" || unit.RackID == "" {
		return fmt.Errorf("%w: empty id or rack", ErrUnknownUnit)
	}
	m.units[unit.ID] = unit
	m.rackUnit[unit.RackID] = append(m.rackUnit[unit.RackID], unit.ID)
	return nil
}

func (m *Manager) Units() []model.ACUnit {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.units))
	for id := range m.units {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	units := make([]model.ACUnit, 0, len(ids))
	for _, id := range ids {
		units = append(units, m.units[id])
	}
	return units
}

func (m *Manager) UnitsForRack(rackID string) []model.ACUnit {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := m.rackUnit[rackID]
	units := make([]model.ACUnit, 0, len(ids))
	for _, id := range ids {
		if unit, ok := m.units[id]; ok {
			units = append(units, unit)
		}
	}
	sort.Slice(units, func(i, j int) bool { return units[i].ID < units[j].ID })
	return units
}

func (m *Manager) UnitState(id string) (model.ACUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	unit, ok := m.units[id]
	if !ok {
		return model.ACUnit{}, fmt.Errorf("%w: %s", ErrUnknownUnit, id)
	}
	return unit, nil
}

func (m *Manager) NextSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	return m.seq
}

func (m *Manager) CurrentSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq
}

func (m *Manager) Evaluate(samples map[string]model.EnvSample, seq uint64) []error {
	readings := Summarize(samples)
	errs := make([]error, 0)
	for _, reading := range readings {
		units := m.UnitsForRack(reading.RackID)
		if len(units) == 0 {
			continue
		}
		state := classifyTemp(reading.TempC, units[0].SetPointC)
		m.applyUnitState(reading.RackID, units, state, reading.TempC, seq)
		if err := m.raiseUnitAlarm(state, reading, seq); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (m *Manager) raiseUnitAlarm(state string, reading RackReading, seq uint64) error {
	if m.alarm == nil {
		return nil
	}
	switch state {
	case model.UnitStateDegraded:
		message := fmt.Sprintf("rack %s temperature %.1f exceeds degraded threshold", reading.RackID, reading.TempC)
		return m.alarm.NotifyCooling(model.AlarmKindCooling, reading.RackID, model.AlarmLevelCritical, message, seq)
	case model.UnitStateHighTemp:
		message := fmt.Sprintf("rack %s temperature %.1f above setpoint", reading.RackID, reading.TempC)
		return m.alarm.NotifyCooling(model.AlarmKindCooling, reading.RackID, model.AlarmLevelWarning, message, seq)
	default:
		return nil
	}
}

func (m *Manager) ApplySwitch(seq uint64, unitIDs []string, state string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Merge against the latest switch sequence: a redundant/late-arriving switch
	// result whose seq predates the current sequence must not overwrite the
	// newest state. Otherwise boundary units whose backup switch already took
	// effect get reverted to the stale sequence, leaving them stalled without
	// backup and short on cooling capacity.
	if seq < m.seq {
		return fmt.Errorf("%w: current %d incoming %d", ErrStaleSwitch, m.seq, seq)
	}
	m.seq = seq
	for _, id := range unitIDs {
		unit, ok := m.units[id]
		if !ok {
			continue
		}
		unit = unit.WithMode(state, seq)
		if state == model.UnitModeBackup {
			unit = unit.WithState(model.UnitStateNormal, seq)
		}
		m.units[id] = unit
	}
	return nil
}

func (m *Manager) ActivateBackup(seq uint64, unitIDs []string) error {
	return m.ApplySwitch(seq, unitIDs, model.UnitModeBackup)
}

func (m *Manager) Recovery(rackID string, seq uint64) error {
	units := m.UnitsForRack(rackID)
	if len(units) == 0 {
		return fmt.Errorf("%w: %s", ErrNoUnits, rackID)
	}
	plan := BuildRecoveryPlan(units, seq)
	m.mu.Lock()
	merged := MergePlans(m.lastPlan[rackID], plan)
	m.lastPlan[rackID] = merged
	m.seq = seq
	for _, unitID := range merged.UnitIDs {
		if unit, ok := m.units[unitID]; ok {
			unit = unit.WithState(model.UnitStateRecovery, seq)
			unit = unit.WithMode(model.UnitModeAuto, seq)
			m.units[unitID] = unit
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) SetPoint(rackID string, tempC float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := m.rackUnit[rackID]
	if len(ids) == 0 {
		return fmt.Errorf("%w: %s", ErrNoUnits, rackID)
	}
	for _, id := range ids {
		if unit, ok := m.units[id]; ok {
			unit.SetPointC = tempC
			m.units[id] = unit
		}
	}
	return nil
}

func (m *Manager) applyUnitState(rackID string, units []model.ACUnit, state string, tempC float64, seq uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, unit := range units {
		stored, ok := m.units[unit.ID]
		if !ok {
			continue
		}
		stored = stored.WithState(state, seq)
		stored = stored.WithTemp(tempC, seq)
		m.units[unit.ID] = stored
	}
}
