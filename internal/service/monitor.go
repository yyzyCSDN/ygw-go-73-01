package service

import (
	"context"
	"time"
)

type Monitor struct {
	svc *Service
	seq uint64
}

func NewMonitor(svc *Service) *Monitor {
	return &Monitor{svc: svc}
}

func (m *Monitor) Tick() error {
	m.seq++
	return m.svc.RunSamplingCycle(m.seq)
}

func (m *Monitor) Seq() uint64 {
	return m.seq
}

func (m *Monitor) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = m.Tick()
		}
	}
}
