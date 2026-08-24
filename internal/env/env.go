package env

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"

	"github.com/cespare/xxhash/v2"

	"idcpowercooling/internal/model"
)

var (
	ErrNoData        = errors.New("no sample data for rack")
	ErrSessionFailed = errors.New("sampling session failed")
	ErrUnknownRack   = errors.New("unknown rack")
)

type AlarmSink interface {
	ApplyReadings(samples map[string]model.EnvSample, seq uint64) error
	RackState(rackID string) (model.EnvSample, bool)
}

type Sampler struct {
	mu       sync.Mutex
	racks    []string
	readings map[string]model.EnvSample
	seq      uint64
	provider *Provider
	alarm    AlarmSink
}

func NewSampler(racks []string, provider *Provider, alarm AlarmSink) *Sampler {
	sampler := &Sampler{
		racks:    append([]string(nil), racks...),
		readings: make(map[string]model.EnvSample),
		provider: provider,
		alarm:    alarm,
	}
	for _, rackID := range racks {
		_ = sampler.RegisterRack(rackID)
	}
	return sampler
}

func (s *Sampler) RegisterRack(rackID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rackID == "" {
		return fmt.Errorf("%w: empty rack id", ErrUnknownRack)
	}
	for _, id := range s.racks {
		if id == rackID {
			return nil
		}
	}
	s.racks = append(s.racks, rackID)
	sort.Strings(s.racks)
	return nil
}

func (s *Sampler) NextSeq() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return s.seq
}

func (s *Sampler) Collect(seq uint64) (map[string]*model.EnvSample, error) {
	s.mu.Lock()
	racks := append([]string(nil), s.racks...)
	s.mu.Unlock()
	sessions := make([]*Session, 0, len(racks))
	for _, rackID := range racks {
		session, err := s.provider.Open(rackID, seq)
		if err != nil {
			s.provider.Drain(sessionIDs(sessions))
			return nil, fmt.Errorf("%w: %v", ErrSessionFailed, err)
		}
		sessions = append(sessions, session)
	}
	readings := s.readAll(sessions, seq)
	if errs := s.provider.Drain(sessionIDs(sessions)); len(errs) > 0 {
		return nil, fmt.Errorf("%w: drain %v", ErrSessionFailed, errs)
	}
	if pending := s.provider.OpenCount(); pending != 0 {
		return nil, fmt.Errorf("%w: %d sessions still open after drain", ErrSessionFailed, pending)
	}
	return readings, nil
}

func (s *Sampler) ApplyReadings(readings map[string]model.EnvSample, seq uint64) error {
	s.mu.Lock()
	// Merge by seq-wins so a stale or partial sampling round cannot clobber
	// the freshest reading already stored for a rack (e.g. a boundary rack
	// whose latest sample arrives out of order or is missing this round).
	merged := MergeReadings(s.readings, readings, seq)
	s.readings = merged
	if seq > s.seq {
		s.seq = seq
	}
	s.mu.Unlock()
	// Forward the merged freshest readings so downstream (alarm state) sees
	// the latest result rather than a stale or partial snapshot that would
	// erase a boundary rack's temperature from the state table.
	return s.alarm.ApplyReadings(merged, seq)
}

func (s *Sampler) Read(rackID string) (*model.EnvSample, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sample, ok := s.readings[rackID]
	if !ok || !sample.Collected {
		return SafeEmpty(rackID), false
	}
	copySample := sample
	return &copySample, true
}

func SafeEmpty(rackID string) *model.EnvSample {
	return &model.EnvSample{RackID: rackID}
}

func (s *Sampler) SampleFor(rackID string) (model.EnvSample, error) {
	sample, ok := s.Read(rackID)
	if !ok || !sample.Collected {
		return model.EnvSample{}, ErrNoData
	}
	return *sample, nil
}

func (s *Sampler) Snapshot() map[string]model.EnvSample {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]model.EnvSample, len(s.readings))
	for rackID, sample := range s.readings {
		out[rackID] = sample
	}
	return out
}

func (s *Sampler) Racks() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.racks...)
}

func (s *Sampler) Provider() *Provider {
	return s.provider
}

func (s *Sampler) readAll(sessions []*Session, seq uint64) map[string]*model.EnvSample {
	readings := make(map[string]*model.EnvSample, len(sessions))
	for _, session := range sessions {
		seed := session.RackID + ":" + strconv.FormatUint(seq, 10) + ":" + session.ID
		hash := xxhash.Sum64String(seed)
		tempC := 20.0 + float64(hash%80)/10.0
		humidity := 40.0 + float64((hash>>8)%50)/10.0
		sample := model.NewEnvSample(session.RackID, tempC, humidity, seq)
		readings[session.RackID] = &sample
	}
	return readings
}

func sessionIDs(sessions []*Session) []string {
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		ids = append(ids, session.ID)
	}
	return ids
}
