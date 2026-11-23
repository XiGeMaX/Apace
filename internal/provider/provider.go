package provider

import (
	"context"
	"sync"
	"time"

	"github.com/xigemax/apace/internal/domain"
)

type EventType string

const (
	EventURL    EventType = "URL"
	EventLog    EventType = "LOG"
	EventError  EventType = "ERROR"
	EventExited EventType = "EXITED"
)

type Event struct {
	Type    EventType
	URL     string
	Level   string
	Message string
	Error   string
	At      time.Time
}

type HostKeyVerifier func(host string, port int, fingerprint string) error

type StartRequest struct {
	Profile       domain.TunnelProfile
	Provider      domain.Provider
	VerifyHostKey HostKeyVerifier
}

type Session interface {
	Events() <-chan Event
	Stop(context.Context) error
}

type Runner interface {
	ID() domain.ProviderID
	Check(context.Context, domain.Provider) (domain.CoreStatus, error)
	Start(context.Context, StartRequest) (Session, error)
}

type session struct {
	ctx      context.Context
	cancel   context.CancelFunc
	events   chan Event
	done     chan struct{}
	stopOnce sync.Once

	emitMu       sync.Mutex
	eventsClosed bool

	workerMu sync.Mutex
	sealed   bool
	wg       sync.WaitGroup

	stopFunc func()
	stopFnMu sync.Mutex
}

func newSession(parent context.Context) *session {
	ctx, cancel := context.WithCancel(parent)
	return &session{
		ctx:    ctx,
		cancel: cancel,
		events: make(chan Event, 64),
		done:   make(chan struct{}),
	}
}

func (s *session) Events() <-chan Event {
	return s.events
}

func (s *session) Stop(ctx context.Context) error {
	s.finish()
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *session) finish() {
	s.workerMu.Lock()
	if s.sealed {
		s.workerMu.Unlock()
		return
	}
	s.sealed = true
	stopFunc := s.stopFunc
	s.workerMu.Unlock()

	s.stopOnce.Do(func() {
		s.cancel()
		if stopFunc != nil {
			stopFunc()
		}
	})
	go func() {
		s.wg.Wait()
		s.closeEvents()
		close(s.done)
	}()
}

func (s *session) setStopFunc(fn func()) {
	s.stopFnMu.Lock()
	s.stopFunc = fn
	s.stopFnMu.Unlock()
}

func (s *session) addWorker() bool {
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	if s.sealed {
		return false
	}
	s.wg.Add(1)
	return true
}

func (s *session) closeEvents() {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	if !s.eventsClosed {
		s.eventsClosed = true
		close(s.events)
	}
}

func (s *session) emit(event Event) {
	if event.At.IsZero() {
		event.At = time.Now().UTC()
	}
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	if s.eventsClosed {
		return
	}
	select {
	case s.events <- event:
	case <-s.ctx.Done():
	}
}

func (s *session) log(level, message string) {
	s.emit(Event{Type: EventLog, Level: level, Message: message})
}
