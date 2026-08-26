package service

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"idcpowercooling/internal/alarm"
	"idcpowercooling/internal/cap"
	"idcpowercooling/internal/cooling"
	"idcpowercooling/internal/dedup"
	"idcpowercooling/internal/device"
	"idcpowercooling/internal/env"
	"idcpowercooling/internal/model"
	"idcpowercooling/internal/power"
)

var (
	ErrCycleFailed = errors.New("sampling cycle failed")
)

type Options struct {
	Racks        []string
	RackCapacity map[string]float64
	Units        []model.ACUnit
	UPSes        []model.UPSUnit
	MaxOpen      int
}

type Service struct {
	mu     sync.Mutex
	Power  *power.Manager
	Cool   *cooling.Manager
	Env    *env.Sampler
	Alarm  *alarm.Manager
	Cap    *cap.Manager
	Device *device.Registry
	Dedup  *dedup.Store
	Notes  *alarm.NotifyLog
}

func New(opts Options) (*Service, error) {
	if opts.MaxOpen < 1 {
		opts.MaxOpen = 8
	}
	store := dedup.NewStore(512)
	notes := alarm.NewNotifyLog(1024)
	alarmMgr := alarm.NewManager(store, notes)
	capMgr := cap.NewManager()
	for _, rackID := range opts.Racks {
		capacity := opts.RackCapacity[rackID]
		if capacity <= 0 {
			capacity = 6
		}
		if err := capMgr.RegisterRack(rackID, capacity); err != nil {
			return nil, err
		}
	}
	coolMgr := cooling.NewManager(alarmMgr)
	for _, unit := range opts.Units {
		if err := coolMgr.RegisterUnit(unit); err != nil {
			return nil, err
		}
	}
	powerMgr := power.NewManager(coolMgr, alarmMgr)
	for _, ups := range opts.UPSes {
		if err := powerMgr.RegisterUPS(ups); err != nil {
			return nil, err
		}
	}
	provider := env.NewProvider(opts.MaxOpen)
	envSampler := env.NewSampler(opts.Racks, provider, alarmMgr)
	devReg := device.NewRegistry(capMgr, alarmMgr)
	for _, rackID := range opts.Racks {
		if err := devReg.RegisterRack(rackID); err != nil {
			return nil, err
		}
	}
	alarmMgr.SetEnvReader(envSampler)
	alarmMgr.SetDeviceReader(devReg)
	return &Service{
		Power:  powerMgr,
		Cool:   coolMgr,
		Env:    envSampler,
		Alarm:  alarmMgr,
		Cap:    capMgr,
		Device: devReg,
		Dedup:  store,
		Notes:  notes,
	}, nil
}

func (s *Service) RackCapacityChange(rackID string, capacityKW float64) error {
	return s.Cap.ApplyCapacityChange(rackID, capacityKW)
}

func (s *Service) RegisterDevice(dev model.Device) error {
	return s.Device.Register(dev)
}

func (s *Service) MoveDevice(deviceID string, rackID string, seq uint64) error {
	return s.Device.Move(deviceID, rackID, seq)
}

func (s *Service) RecoverDevice(deviceID string, seq uint64) error {
	return s.Device.Recover(deviceID, seq)
}

func (s *Service) UtilityLost(seq uint64) error {
	return s.Power.OnUtilityLost(seq)
}

func (s *Service) UtilityRestored(seq uint64) error {
	if err := s.Power.OnUtilityRestored(seq); err != nil {
		return err
	}
	for _, rackID := range s.Power.RacksOnBattery() {
		if err := s.Cool.Recovery(rackID, seq); err != nil {
			return err
		}
	}
	return s.Power.CompleteRestore(seq)
}

func (s *Service) RunSamplingCycle(seq uint64) error {
	errs := make([]error, 0)
	ptrSamples, err := s.Env.Collect(seq)
	if err != nil {
		errs = append(errs, fmt.Errorf("%w: collect: %v", ErrCycleFailed, err))
	} else {
		samples := SampleValues(ptrSamples)
		if err := s.Env.ApplyReadings(samples, seq); err != nil {
			errs = append(errs, fmt.Errorf("%w: writeback: %v", ErrCycleFailed, err))
		}
		errs = append(errs, s.Cool.Evaluate(samples, seq)...)
		for _, rackID := range alarm.RackIDsNeedingAlarm(samples, 26.0) {
			if err := s.Alarm.EvaluateRack(rackID); err != nil {
				errs = append(errs, fmt.Errorf("%w: alarm: %v", ErrCycleFailed, err))
			}
		}
		onlineIDs := OnlineDeviceIDs(s.Device.Devices())
		pollSeq := s.Device.NextSeq()
		if err := s.Device.PollStates(onlineIDs, pollSeq); err != nil {
			errs = append(errs, fmt.Errorf("%w: poll: %v", ErrCycleFailed, err))
		}
		unhealthySeq := s.Device.NextSeq()
		for _, dev := range s.Device.Devices() {
			if !dev.Online {
				if err := s.Device.MarkUnhealthy(dev.ID, unhealthySeq); err != nil {
					errs = append(errs, fmt.Errorf("%w: unhealthy: %v", ErrCycleFailed, err))
				}
			}
		}
	}
	return MergeAlarmErrors(errs)
}

func (s *Service) RecoverAfterRestart(seq uint64) error {
	return s.Alarm.RecoverAfterRestart(s.Device.LatestSnapshot())
}

func (s *Service) CapacityPlan(rackID string, requestKW float64) (cap.Plan, error) {
	return cap.BuildPlan(s.Cap, rackID, requestKW)
}

func (s *Service) RackStats() []model.Rack {
	racks := s.Cap.Racks()
	for index := range racks {
		if sample, err := s.Env.SampleFor(racks[index].ID); err == nil {
			racks[index].TempC = sample.TempC
			racks[index].Humidity = sample.Humidity
			racks[index].Sampled = true
		}
	}
	return racks
}

func (s *Service) CoolingHealth() []model.ACUnit {
	return cooling.UnitsNeedingAttention(s.Cool.Units())
}

func (s *Service) Notifications() []alarm.Notification {
	return s.Notes.Entries()
}

func (s *Service) DedupStats() map[string]int {
	return s.Dedup.BucketSizes()
}

func (s *Service) OpenSessions() int {
	return s.Env.Provider().OpenCount()
}

func (s *Service) PowerStatus() (string, int) {
	return s.Power.State(), s.Power.HealthyUPSCount()
}

func (s *Service) PruneDedup(before uint64) int {
	return s.Dedup.Prune(before)
}

func (s *Service) ApplySwitchResult(seq uint64, unitIDs []string, state string) error {
	return s.Power.ReportSwitchResult(seq, unitIDs, state)
}

func (s *Service) SampleWriteback(seq uint64) env.Writeback {
	return env.WritebackFor(s.Env.Snapshot(), seq)
}

func (s *Service) SortedDedupKeys() []string {
	return s.Dedup.SortedKeys()
}

func (s *Service) DedupBuckets() map[string][]string {
	return dedup.BucketOf(s.Dedup.SortedKeys())
}

func (s *Service) DedupSize() int {
	return s.Dedup.Size()
}

func (s *Service) NormalizedDedupKey(key string) string {
	return dedup.Normalize(key)
}

func (s *Service) RackIDs() []string {
	ids := s.Env.Racks()
	sort.Strings(ids)
	return ids
}

func (s *Service) HealthyDevices() int {
	return s.Device.HealthyCount()
}

func (s *Service) CoolingSeq() uint64 {
	return s.Cool.CurrentSeq()
}

func (s *Service) NextCoolingSeq() uint64 {
	return s.Cool.NextSeq()
}

func (s *Service) UnitState(unitID string) (model.ACUnit, error) {
	return s.Cool.UnitState(unitID)
}

func (s *Service) SetCoolingSetPoint(rackID string, tempC float64) error {
	return s.Cool.SetPoint(rackID, tempC)
}

func (s *Service) ActivateCoolingBackup(seq uint64, unitIDs []string) error {
	return s.Cool.ActivateBackup(seq, unitIDs)
}

func (s *Service) UPSList() []model.UPSUnit {
	return s.Power.UPSList()
}

func (s *Service) UPSState(upsID string) (model.UPSUnit, error) {
	return s.Power.UPSState(upsID)
}

func (s *Service) SetUPSHealth(upsID string, healthy bool) error {
	return s.Power.SetUPSHealth(upsID, healthy)
}

func (s *Service) RackUPSMap() map[string]string {
	out := make(map[string]string)
	for _, rackID := range s.RackIDs() {
		upsID, err := s.Power.UPSForRack(rackID)
		if err == nil {
			out[rackID] = upsID
		}
	}
	return out
}

func (s *Service) DeviceMoves() []device.MoveRecord {
	return s.Device.MoveJournal()
}

func (s *Service) SessionCounts() (uint64, uint64) {
	return s.Env.Provider().OpenedCount(), s.Env.Provider().ClosedCount()
}

func (s *Service) PendingRacks() []string {
	pending := make([]string, 0)
	for _, rackID := range s.RackIDs() {
		if s.Env.Provider().Pending(rackID) {
			pending = append(pending, rackID)
		}
	}
	sort.Strings(pending)
	return pending
}

func (s *Service) CoolingAlarmRacks() []string {
	readings := cooling.Summarize(s.Env.Snapshot())
	return cooling.RacksWithAlarm(readings, 26.0)
}
