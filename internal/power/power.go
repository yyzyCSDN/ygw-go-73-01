package power

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"idcpowercooling/internal/model"
)

var (
	ErrInvalidTransition = errors.New("invalid power state transition")
	ErrUnknownRack       = errors.New("unknown rack")
	ErrUnknownUPS        = errors.New("unknown ups unit")
	ErrStaleSwitchResult = errors.New("stale switch result rejected")
	ErrSwitchIncomplete  = errors.New("switch result does not cover the switch plan")
)

type CoolingSink interface {
	ApplySwitch(seq uint64, unitIDs []string, state string) error
	UnitsForRack(rackID string) []model.ACUnit
}

type AlarmSink interface {
	NotifyPower(kind string, rackID string, level string, message string, seq uint64) error
}

type Manager struct {
	mu      sync.Mutex
	state   string
	seq     uint64
	ups     map[string]model.UPSUnit
	rackUPS map[string]string
	backup  map[string]bool
	cooling CoolingSink
	alarm   AlarmSink
}

func NewManager(cooling CoolingSink, alarm AlarmSink) *Manager {
	return &Manager{
		state:   model.PowerStateUtility,
		seq:     0,
		ups:     make(map[string]model.UPSUnit),
		rackUPS: make(map[string]string),
		backup:  make(map[string]bool),
		cooling: cooling,
		alarm:   alarm,
	}
}

func (m *Manager) RegisterUPS(unit model.UPSUnit) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if unit.ID == "" || unit.RackID == "" {
		return fmt.Errorf("%w: ups %q rack %q", ErrUnknownUPS, unit.ID, unit.RackID)
	}
	m.ups[unit.ID] = unit
	m.rackUPS[unit.RackID] = unit.ID
	return nil
}

func (m *Manager) SetUPSHealth(upsID string, healthy bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	unit, ok := m.ups[upsID]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownUPS, upsID)
	}
	unit = unit.WithHealth(healthy)
	m.ups[upsID] = unit
	return nil
}

func (m *Manager) NextSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	return m.seq
}

func (m *Manager) SwitchSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq
}

func (m *Manager) State() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *Manager) UPSList() []model.UPSUnit {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.ups))
	for id := range m.ups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	units := make([]model.UPSUnit, 0, len(ids))
	for _, id := range ids {
		units = append(units, m.ups[id])
	}
	return units
}

func (m *Manager) BackupCoverage() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]bool, len(m.backup))
	for rackID, covered := range m.backup {
		out[rackID] = covered
	}
	return out
}

func (m *Manager) OnUtilityLost(seq uint64) error {
	m.mu.Lock()
	if m.state != model.PowerStateUtility {
		state := m.state
		m.mu.Unlock()
		return fmt.Errorf("%w: current state is %s", ErrInvalidTransition, state)
	}
	next := model.PowerStateOnBattery
	rackIDs := make([]string, 0, len(m.rackUPS))
	for rackID := range m.rackUPS {
		rackIDs = append(rackIDs, rackID)
	}
	sort.Strings(rackIDs)
	m.mu.Unlock()
	unitsByRack := m.unitsByRack(rackIDs)
	plan := BuildSwitchPlan(seq, rackIDs, unitsByRack, model.UnitModeBackup)
	unitIDs := plan.UnitIDs
	if len(unitIDs) == 0 {
		return fmt.Errorf("%w: no cooling units available for backup", ErrSwitchIncomplete)
	}
	coverage := RackCoverageForPlan(plan, unitsByRack)
	missing := MissingRacks(rackIDs, coverage)
	if len(missing) > 0 {
		return fmt.Errorf("%w: racks without backup unit %v", ErrSwitchIncomplete, missing)
	}
	m.mu.Lock()
	m.state = next
	m.seq = seq
	for id, unit := range m.ups {
		unit.State = model.PowerStateOnBattery
		m.ups[id] = unit
	}
	m.backup = make(map[string]bool, len(rackIDs))
	for _, rackID := range rackIDs {
		m.backup[rackID] = true
	}
	m.mu.Unlock()
	if err := m.cooling.ApplySwitch(seq, unitIDs, model.UnitModeBackup); err != nil {
		return err
	}
	if m.alarm != nil {
		message := fmt.Sprintf("utility lost at seq %d, %d racks on battery", seq, len(rackIDs))
		return m.alarm.NotifyPower(model.AlarmKindPower, "", model.AlarmLevelCritical, message, seq)
	}
	return nil
}

func (m *Manager) OnUtilityRestored(seq uint64) error {
	m.mu.Lock()
	if m.state != model.PowerStateOnBattery {
		state := m.state
		m.mu.Unlock()
		return fmt.Errorf("%w: current state is %s", ErrInvalidTransition, state)
	}
	rackIDs := make([]string, 0, len(m.backup))
	for rackID := range m.backup {
		rackIDs = append(rackIDs, rackID)
	}
	sort.Strings(rackIDs)
	unitsByRack := m.unitsByRack(rackIDs)
	unitIDs := UnitIDsForRacks(rackIDs, unitsByRack)
	m.state = model.PowerStateRestoring
	m.seq = seq
	for id, unit := range m.ups {
		unit.State = model.PowerStateRestoring
		m.ups[id] = unit
	}
	m.mu.Unlock()
	if err := m.cooling.ApplySwitch(seq, unitIDs, model.UnitModeAuto); err != nil {
		return err
	}
	if m.alarm != nil {
		message := fmt.Sprintf("utility restored at seq %d, returning %d units to auto", seq, len(unitIDs))
		return m.alarm.NotifyPower(model.AlarmKindPower, "", model.AlarmLevelInfo, message, seq)
	}
	return nil
}

func (m *Manager) CompleteRestore(seq uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != model.PowerStateRestoring {
		return fmt.Errorf("%w: current state is %s", ErrInvalidTransition, m.state)
	}
	m.state = model.PowerStateUtility
	m.seq = seq
	m.backup = make(map[string]bool)
	for id, unit := range m.ups {
		unit.State = model.PowerStateUtility
		m.ups[id] = unit
	}
	return nil
}

func (m *Manager) ReportSwitchResult(seq uint64, unitIDs []string, state string) error {
	current := m.SwitchSeq()
	if seq < current {
		return fmt.Errorf("%w: seq %d below current %d", ErrStaleSwitchResult, seq, current)
	}
	if len(unitIDs) == 0 {
		return fmt.Errorf("%w: empty switch result", ErrSwitchIncomplete)
	}
	if state != model.UnitModeBackup && state != model.UnitModeAuto {
		return fmt.Errorf("%w: unknown switch state %s", ErrInvalidTransition, state)
	}
	m.mu.Lock()
	racks := make([]string, 0, len(m.backup))
	for rackID := range m.backup {
		racks = append(racks, rackID)
	}
	sort.Strings(racks)
	m.mu.Unlock()
	covered := make(map[string]bool)
	for _, unitID := range unitIDs {
		covered[unitID] = true
	}
	for _, rackID := range racks {
		units := m.cooling.UnitsForRack(rackID)
		found := false
		for _, unit := range units {
			if covered[unit.ID] {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: rack %s missing from switch result", ErrSwitchIncomplete, rackID)
		}
	}
	if err := m.cooling.ApplySwitch(seq, unitIDs, state); err != nil {
		return err
	}
	return nil
}

func (m *Manager) unitsByRack(rackIDs []string) map[string][]model.ACUnit {
	unitsByRack := make(map[string][]model.ACUnit, len(rackIDs))
	for _, rackID := range rackIDs {
		unitsByRack[rackID] = m.cooling.UnitsForRack(rackID)
	}
	return unitsByRack
}
