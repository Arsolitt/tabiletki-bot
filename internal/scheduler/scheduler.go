package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
	"github.com/Arsolitt/tabiletki_bot/internal/tz"
)

const (
	defaultTickInterval = 30 * time.Second
	defaultHorizon      = time.Hour
	pruneGrace          = time.Hour
)

type Options struct {
	Clock        func() time.Time
	TickInterval time.Duration
	Horizon      time.Duration
}

type Scheduler struct {
	lastTick     time.Time
	store        *storage.Store
	sender       *sender.Sender
	logger       *slog.Logger
	clock        func() time.Time
	trigger      chan struct{}
	texts        messages.ReminderTexts
	tickInterval time.Duration
	horizon      time.Duration
	mu           sync.Mutex
}

func New(store *storage.Store, snd *sender.Sender, opts Options, logger *slog.Logger) *Scheduler {
	if logger == nil {
		logger = slog.Default()
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	return &Scheduler{
		store:        store,
		sender:       snd,
		logger:       logger,
		clock:        clock,
		texts:        messages.ReminderRU(),
		trigger:      make(chan struct{}, 1),
		tickInterval: durationOr(opts.TickInterval, defaultTickInterval),
		horizon:      durationOr(opts.Horizon, defaultHorizon),
	}
}

func (s *Scheduler) Run(ctx context.Context) error {
	s.tickSafely(ctx, true)

	ticker := time.NewTicker(s.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.trigger:
			s.tickSafely(ctx, true)
		case <-ticker.C:
			s.tickSafely(ctx, false)
		}
	}
}

func (s *Scheduler) RunOnce(ctx context.Context) error {
	return s.tick(ctx, false)
}

func (s *Scheduler) RunFull(ctx context.Context) error {
	return s.tick(ctx, true)
}

func (s *Scheduler) Trigger() {
	select {
	case s.trigger <- struct{}{}:
	default:
	}
}

func (s *Scheduler) LastTickAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.lastTick
}

func (s *Scheduler) tick(ctx context.Context, full bool) error {
	now := s.clock()

	from, err := s.window(ctx, now)
	if err != nil {
		return err
	}

	users, err := s.userMap(ctx)
	if err != nil {
		return err
	}

	meds, err := s.store.ListAllMedications(ctx, domain.MedStatusActive)
	if err != nil {
		return err
	}

	if err := s.materialize(ctx, now, from, full, users, meds); err != nil {
		return err
	}

	if _, err := s.store.MarkOverdueIntakesMissed(ctx, now); err != nil {
		return err
	}

	if err := s.deliver(ctx, now, medicationIndex(meds)); err != nil {
		return err
	}

	if err := s.finishCourses(ctx, now, users); err != nil {
		return err
	}

	if _, err := s.store.PruneUnsentReminderMessages(ctx, now.Add(-pruneGrace)); err != nil {
		return err
	}

	if err := s.store.SaveLastTick(ctx, now); err != nil {
		return err
	}

	s.setLastTick(now)

	return nil
}

func (s *Scheduler) tickSafely(ctx context.Context, full bool) {
	if err := s.tick(ctx, full); err != nil {
		s.logger.ErrorContext(ctx, "scheduler tick failed", "error", err)
	}
}

func (s *Scheduler) window(ctx context.Context, now time.Time) (time.Time, error) {
	since, err := s.store.LastTickAt(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if !since.Before(now) {
		return now, nil
	}

	floor := now.Add(-domain.OverdueWindow)
	if since.Before(floor) {
		return floor, nil
	}

	return since, nil
}

func (s *Scheduler) userMap(ctx context.Context) (map[int64]domain.User, error) {
	list, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	users := make(map[int64]domain.User, len(list))
	for _, user := range list {
		users[user.ChatID] = user
	}

	return users, nil
}

func (s *Scheduler) finishCourses(ctx context.Context, now time.Time, users map[int64]domain.User) error {
	meds, err := s.store.ListAllMedications(ctx, domain.MedStatusActive, domain.MedStatusPaused)
	if err != nil {
		return err
	}

	for _, med := range meds {
		if med.EndDate == nil {
			continue
		}

		user, ok := users[med.ChatID]
		if !ok {
			continue
		}

		loc, ok := s.location(ctx, user.Timezone)
		if !ok {
			continue
		}

		if domain.LocalDateIn(now, loc).Compare(*med.EndDate) <= 0 {
			continue
		}

		open, err := s.store.HasOpenOrFutureIntakes(ctx, med.ID, now)
		if err != nil {
			return err
		}
		if open {
			continue
		}

		if _, err := s.store.TransitionMedicationStatus(ctx, med.ChatID, med.ID,
			domain.MedStatusFinished, now); err != nil {
			return err
		}
	}

	return nil
}

func (s *Scheduler) location(ctx context.Context, zoneID string) (*time.Location, bool) {
	loc, err := tz.LoadLocation(zoneID)
	if err != nil {
		s.logger.WarnContext(ctx, "skip unknown user time zone", "timezone", zoneID, "error", err)
		return nil, false
	}

	return loc, true
}

func (s *Scheduler) setLastTick(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.lastTick = at
}

func medicationIndex(meds []domain.Medication) map[int64]domain.Medication {
	index := make(map[int64]domain.Medication, len(meds))
	for _, med := range meds {
		index[med.ID] = med
	}

	return index
}

func durationOr(value, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}

	return value
}
