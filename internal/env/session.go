package env

import (
	"errors"
	"fmt"
	"sync"
)

var (
	ErrSessionLimit   = errors.New("sampling session limit reached")
	ErrUnknownSession = errors.New("unknown sampling session")
)

type Session struct {
	ID     string
	RackID string
	Seq    uint64
	Open   bool
}

type Provider struct {
	mu      sync.Mutex
	open    map[string]*Session
	maxOpen int
	opened  uint64
	closed  uint64
	serial  uint64
}

func NewProvider(maxOpen int) *Provider {
	if maxOpen < 1 {
		maxOpen = 1
	}
	return &Provider{
		open:    make(map[string]*Session),
		maxOpen: maxOpen,
	}
}

func (p *Provider) Open(rackID string, seq uint64) (*Session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.open) >= p.maxOpen {
		return nil, fmt.Errorf("%w: %d open", ErrSessionLimit, len(p.open))
	}
	p.serial++
	session := &Session{ID: fmt.Sprintf("sess-%d", p.serial), RackID: rackID, Seq: seq, Open: true}
	p.open[session.ID] = session
	p.opened++
	return session, nil
}

func (p *Provider) Close(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	session, ok := p.open[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownSession, id)
	}
	session.Open = false
	delete(p.open, id)
	p.closed++
	return nil
}

func (p *Provider) Drain(ids []string) []error {
	errs := make([]error, 0)
	closed := 0
	for _, id := range ids {
		if err := p.Close(id); err != nil {
			errs = append(errs, err)
			continue
		}
		closed++
	}
	if closed == 0 && len(errs) == 0 {
		return nil
	}
	return errs
}

func (p *Provider) OpenCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.open)
}

func (p *Provider) OpenedCount() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.opened
}

func (p *Provider) ClosedCount() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

func (p *Provider) Pending(rackID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, session := range p.open {
		if session.RackID == rackID {
			return true
		}
	}
	return false
}
