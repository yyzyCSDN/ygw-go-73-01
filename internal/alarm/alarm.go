package alarm

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/model"
)

var (
	ErrUnknownAlarm = errors.New("unknown alarm")
	ErrNotifier     = errors.New("notification delivery failed")
)

// notifyMaxAttempts bounds the synchronous retry count when a notification
// delivery fails. A failed delivery is never marked as dedup-handled, so the
// next sampling cycle reattempts until it succeeds — a linked alarm (e.g. a
// cooling stop raising room temperature) must never be silently lost.
const notifyMaxAttempts = 3

type Manager struct {
	mu            sync.Mutex
	alarms        map[string]model.Alarm
	rackState     map[string]model.EnvSample
	rackSeq       map[string]uint64
	rackHistory   map[string][]uint64
	deviceRack    map[string]string
	deviceSeq     map[string]uint64
	deviceData    map[string]model.Device
	deviceHistory map[string][]uint64
	lastSnapshot  *model.DeviceSnapshot
	store         *dedup.Store
	notifier      Notifier
	env           EnvReader
	devices       DeviceReader
	seq           uint64
}

func NewManager(store *dedup.Store, notifier Notifier) *Manager {
	return &Manager{
		alarms:        make(map[string]model.Alarm),
		rackState:     make(map[string]model.EnvSample),
		rackSeq:       make(map[string]uint64),
		rackHistory:   make(map[string][]uint64),
		deviceRack:    make(map[string]string),
		deviceSeq:     make(map[string]uint64),
		deviceData:    make(map[string]model.Device),
		deviceHistory: make(map[string][]uint64),
		store:         store,
		notifier:      notifier,
	}
}

func (m *Manager) SetEnvReader(reader EnvReader) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.env = reader
}

func (m *Manager) SetDeviceReader(reader DeviceReader) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices = reader
}

func (m *Manager) NextSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	return m.seq
}

func (m *Manager) Notify(kind string, rackID string, deviceID string, level string, message string, seq uint64) error {
	key := AlarmKey(kind, rackID, deviceID)
	if m.store.Seen(key, seq) {
		return nil
	}
	alarmID := AlarmID(kind, rackID, deviceID, seq)
	alarm := model.NewAlarm(alarmID, rackID, deviceID, kind, level, message, seq)
	m.mu.Lock()
	existing, ok := m.alarms[alarmID]
	if ok && existing.Active() {
		m.mu.Unlock()
		m.store.Mark(key, seq)
		return nil
	}
	m.alarms[alarmID] = alarm
	m.mu.Unlock()
	// The alarm is now persisted in m.alarms, so it is visible via AlarmList()
	// even if every delivery attempt fails. Delivery errors are reported
	// truthfully and retried; on failure the dedup entry is NOT marked, so the
	// next sampling cycle reattempts until someone is guaranteed to be notified.
	if err := m.sendWithRetry(kind, rackID, deviceID, level, message); err != nil {
		return fmt.Errorf("%w: %v", ErrNotifier, err)
	}
	m.store.Mark(key, seq)
	return nil
}

// sendWithRetry delivers the notification with a bounded number of synchronous
// retries using an exponential backoff. The error from the final attempt is
// returned so the caller can surface it; it is never silently swallowed.
func (m *Manager) sendWithRetry(kind string, rackID string, deviceID string, level string, message string) error {
	var lastErr error
	for attempt := 1; attempt <= notifyMaxAttempts; attempt++ {
		err := m.notifier.Send(kind, rackID, deviceID, level, message)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt < notifyMaxAttempts {
			time.Sleep(time.Duration(attempt) * 50 * time.Millisecond)
		}
	}
	return lastErr
}

func (m *Manager) NotifyPower(kind string, rackID string, level string, message string, seq uint64) error {
	return m.Notify(kind, rackID, "", level, message, seq)
}

func (m *Manager) NotifyCooling(kind string, rackID string, level string, message string, seq uint64) error {
	return m.Notify(kind, rackID, "", level, message, seq)
}

func (m *Manager) NotifyDevice(kind string, rackID string, deviceID string, level string, message string, seq uint64) error {
	return m.Notify(kind, rackID, deviceID, level, message, seq)
}

func (m *Manager) AlarmList() []model.Alarm {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.alarms))
	for id := range m.alarms {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	alarms := make([]model.Alarm, 0, len(ids))
	for _, id := range ids {
		alarms = append(alarms, m.alarms[id])
	}
	return alarms
}

func (m *Manager) AlarmByID(id string) (model.Alarm, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	alarm, ok := m.alarms[id]
	if !ok {
		return model.Alarm{}, fmt.Errorf("%w: %s", ErrUnknownAlarm, id)
	}
	return alarm, nil
}

func (m *Manager) Ack(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	alarm, ok := m.alarms[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownAlarm, id)
	}
	alarm.State = model.AlarmStateAcked
	m.alarms[id] = alarm
	m.store.Clear(alarm.Key())
	return nil
}

func (m *Manager) ApplyReadings(samples map[string]model.EnvSample, seq uint64) error {
	m.mu.Lock()
	for rackID, sample := range samples {
		current, ok := m.rackSeq[rackID]
		if ok && sample.Seq < current {
			continue
		}
		m.rackSeq[rackID] = sample.Seq
		m.rackState[rackID] = sample
		m.rackHistory[rackID] = append(m.rackHistory[rackID], sample.Seq)
		if len(m.rackHistory[rackID]) > 8 {
			m.rackHistory[rackID] = m.rackHistory[rackID][len(m.rackHistory[rackID])-8:]
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) RackHistory(rackID string) []uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	history := append([]uint64(nil), m.rackHistory[rackID]...)
	return history
}

func (m *Manager) RackState(rackID string) (model.EnvSample, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sample, ok := m.rackState[rackID]
	return sample, ok
}

func (m *Manager) ApplyDeviceStates(states map[string]model.Device, seq uint64) error {
	m.mu.Lock()
	for deviceID, dev := range states {
		current, ok := m.deviceSeq[deviceID]
		if ok && seq < current {
			continue
		}
		m.deviceSeq[deviceID] = seq
		m.deviceData[deviceID] = dev
		m.deviceRack[deviceID] = dev.RackID
		m.deviceHistory[deviceID] = append(m.deviceHistory[deviceID], seq)
		if len(m.deviceHistory[deviceID]) > 8 {
			m.deviceHistory[deviceID] = m.deviceHistory[deviceID][len(m.deviceHistory[deviceID])-8:]
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) DeviceHistory(deviceID string) []uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	history := append([]uint64(nil), m.deviceHistory[deviceID]...)
	return history
}

func (m *Manager) DeviceState(deviceID string) (model.Device, bool) {
	m.mu.Lock()
	dev, ok := m.deviceData[deviceID]
	reader := m.devices
	m.mu.Unlock()
	if ok {
		return dev, true
	}
	if reader != nil {
		dev, err := reader.State(deviceID)
		if err == nil {
			return dev, true
		}
	}
	return dev, ok
}

func (m *Manager) ApplyDeviceRack(deviceID string, rackID string, seq uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.deviceSeq[deviceID]
	if ok && seq < current {
		return nil
	}
	m.deviceSeq[deviceID] = seq
	m.deviceRack[deviceID] = rackID
	m.deviceHistory[deviceID] = append(m.deviceHistory[deviceID], seq)
	if len(m.deviceHistory[deviceID]) > 8 {
		m.deviceHistory[deviceID] = m.deviceHistory[deviceID][len(m.deviceHistory[deviceID])-8:]
	}
	if dev, ok := m.deviceData[deviceID]; ok {
		dev.RackID = rackID
		dev.Seq = seq
		m.deviceData[deviceID] = dev
	}
	return nil
}

func (m *Manager) DeviceRack(deviceID string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rackID, ok := m.deviceRack[deviceID]
	return rackID, ok
}

func (m *Manager) DeviceRecovered(deviceID string, seq uint64) error {
	m.mu.Lock()
	dev, ok := m.deviceData[deviceID]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: no device state for %s", ErrUnknownAlarm, deviceID)
	}
	dev.Healthy = true
	dev.Seq = seq
	m.deviceData[deviceID] = dev
	m.deviceSeq[deviceID] = seq
	m.mu.Unlock()
	key := AlarmKey(model.AlarmKindDevice, "", deviceID)
	m.store.Clear(key)
	for _, alarm := range m.AlarmList() {
		if alarm.DeviceID == deviceID && alarm.Active() {
			alarm.State = model.AlarmStateRecovered
			m.mu.Lock()
			m.alarms[alarm.ID] = alarm
			m.mu.Unlock()
		}
	}
	return nil
}

func (m *Manager) RecoverAfterRestart(snapshot *model.DeviceSnapshot) error {
	if snapshot == nil {
		return nil
	}
	m.mu.Lock()
	current := m.lastSnapshot
	m.mu.Unlock()
	if StaleSnapshot(current, snapshot) {
		return nil
	}
	m.mu.Lock()
	m.lastSnapshot = snapshot
	m.mu.Unlock()
	for _, deviceID := range ActiveDeviceIDs(snapshot) {
		message := fmt.Sprintf("device %s still unhealthy after restart", deviceID)
		if err := m.NotifyDevice(model.AlarmKindDevice, "", deviceID, model.AlarmLevelCritical, message, m.NextSeq()); err != nil {
			return err
		}
	}
	for _, deviceID := range RecoveredDeviceIDs(snapshot) {
		m.store.Clear(AlarmKey(model.AlarmKindDevice, "", deviceID))
	}
	return nil
}

func (m *Manager) EvaluateRack(rackID string) error {
	m.mu.Lock()
	reader := m.env
	m.mu.Unlock()
	if reader == nil {
		return nil
	}
	sample, ok := reader.Read(rackID)
	if !ok || sample == nil {
		return nil
	}
	if sample.RackID != "" && sample.RackID != rackID {
		return nil
	}
	return m.evaluateSample(rackID, *sample)
}

func (m *Manager) evaluateSample(rackID string, sample model.EnvSample) error {
	if sample.HighTemp(26.0) {
		level := TempLevel(sample.TempC, 26.0)
		message := fmt.Sprintf("rack %s temperature %.1f exceeds threshold", rackID, sample.TempC)
		if err := m.Notify(model.AlarmKindTemp, rackID, "", level, message, m.NextSeq()); err != nil {
			return err
		}
	}
	if level := humidityLevel(sample); level != "" {
		message := fmt.Sprintf("rack %s humidity %.1f exceeds threshold", rackID, sample.Humidity)
		return m.Notify(model.AlarmKindHumidity, rackID, "", level, message, m.NextSeq())
	}
	return nil
}

func humidityLevel(sample model.EnvSample) string {
	if sample.HighHumidity(90) {
		return model.AlarmLevelWarning
	}
	return ""
}
