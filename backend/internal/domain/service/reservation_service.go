package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"laguna-escondida/backend/internal/domain/aggregate/reservation"
	"laguna-escondida/backend/internal/domain/aggregate/shared"
	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
)

type ReservationService struct {
	reservations    ports.ReservationRepository
	contacts        ports.ContactRecorder
	unitOfWork      ports.UnitOfWork
	settings        ports.OrganizationSettingsRepository
	events          ports.MarketingEventRecorder
	live            ports.ReservationNotifier
	publisher       ports.EventPublisher
	phoneHomeRegion string
	logger          *slog.Logger
	now             func() time.Time
}

type ReservationServiceOption func(*ReservationService)

// WithReservationEventPublisher stores reservation events in the reservation's own transaction; nil publishes nothing.
func WithReservationEventPublisher(publisher ports.EventPublisher) ReservationServiceOption {
	return func(s *ReservationService) { s.publisher = publisher }
}

func NewReservationService(
	reservations ports.ReservationRepository,
	contacts ports.ContactRecorder,
	unitOfWork ports.UnitOfWork,
	settings ports.OrganizationSettingsRepository,
	events ports.MarketingEventRecorder,
	live ports.ReservationNotifier,
	phoneHomeRegion string,
	logger *slog.Logger,
	now func() time.Time,
	opts ...ReservationServiceOption,
) *ReservationService {
	if now == nil {
		now = time.Now
	}
	if live == nil {
		live = noReservationNotifier{}
	}
	svc := &ReservationService{
		reservations:    reservations,
		contacts:        contacts,
		unitOfWork:      unitOfWork,
		settings:        settings,
		events:          events,
		live:            live,
		phoneHomeRegion: phoneHomeRegion,
		logger:          logger,
		now:             now,
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

func (s *ReservationService) publishCreated(ctx context.Context, r *dto.Reservation, at time.Time) error {
	if s.publisher == nil {
		return nil
	}
	if r.Status == dto.ReservationStatusConfirmed {
		by := dto.ConfirmedByAuto
		if r.Source != dto.ReservationSourceAgent {
			by = dto.ConfirmedByStaff
		}
		return s.publishConfirmed(ctx, r, by, at)
	}
	meta, err := newDomainEventMeta(ctx, dto.DomainEventReservationRequested, r.ID, at)
	if err != nil {
		return err
	}
	return s.publisher.Publish(ctx, dto.ReservationRequested{
		DomainEventMeta: meta,
		GuestName:       r.Name,
		GuestPhone:      guestPhone(r),
		PartySize:       r.PartySize,
		StartsAt:        r.StartsAt,
		Source:          r.Source,
		PendingReason:   r.PendingReason,
		Channel:         r.Origin.Channel,
	})
}

func (s *ReservationService) publishConfirmed(ctx context.Context, r *dto.Reservation, by dto.ConfirmedBy, at time.Time) error {
	if s.publisher == nil {
		return nil
	}
	meta, err := newDomainEventMeta(ctx, dto.DomainEventReservationConfirmed, r.ID, at)
	if err != nil {
		return err
	}
	return s.publisher.Publish(ctx, dto.ReservationConfirmed{
		DomainEventMeta: meta,
		GuestName:       r.Name,
		GuestPhone:      guestPhone(r),
		PartySize:       r.PartySize,
		StartsAt:        r.StartsAt,
		Source:          r.Source,
		PendingReason:   r.PendingReason,
		Channel:         r.Origin.Channel,
		ConfirmedBy:     by,
	})
}

// Create stores an agent reservation as the auto-confirm policy decides and a staff-entered one as
// confirmed, and creates or updates the guest's contact in the same transaction.
func (s *ReservationService) Create(ctx context.Context, req *dto.CreateReservationRequest) (*dto.Reservation, error) {
	now := s.now()
	req.Source = dto.NormalizeReservationSource(req.Source)
	who, err := s.customerIdentity(req.CustomerPhone, req.CustomerIdentity)
	if err != nil {
		return nil, err
	}
	if req.Source == dto.ReservationSourceAgent && who.Empty() {
		return nil, &domainError.ValidationError{Field: "customer_phone", Reason: "an agent reservation needs the guest's phone or user id"}
	}
	origin, dropped, err := shared.NewOrigin(req.Origin, now)
	if err != nil {
		return nil, err
	}
	if req.Source == dto.ReservationSourceAgent {
		var requested *string
		if req.Origin != nil {
			requested = req.Origin.Channel
		}
		channel, channelErr := shared.AgentOriginChannel(who.Identity, requested)
		if channelErr != nil {
			return nil, channelErr
		}
		origin.Channel = &channel
		if who.Identity != nil {
			origin.UserID = &who.Identity.ID
		}
	}
	if len(dropped) > 0 {
		s.logger.WarnContext(ctx, "dropped invalid attribution fields from a reservation", slog.Any("fields", dropped))
	}
	if err = reservation.ValidateRequest(req, now); err != nil {
		return nil, err
	}

	var created *dto.Reservation
	err = s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		name := req.Name
		contact, touchErr := s.contacts.Touch(ctx, dto.ContactTouch{
			Phone: who.Phone, Identity: who.Identity, Name: &name, Attribution: origin.Attribution, At: now,
		})
		if touchErr != nil {
			return fmt.Errorf("%w: %w", domainError.ErrReservationOperation, touchErr)
		}
		var decided reservation.Decision
		if req.Source == dto.ReservationSourceAgent {
			var decideErr error
			if decided, decideErr = s.decide(ctx, req, now); decideErr != nil {
				return decideErr
			}
		}
		aggregate, buildErr := reservation.NewFromCreateRequest(req, contact.ID, contact.Phone, origin, decided, now)
		if buildErr != nil {
			return buildErr
		}
		created = aggregate.ToDTO()
		if createErr := s.reservations.Create(ctx, created); createErr != nil {
			return fmt.Errorf("%w: create reservation: %w", domainError.ErrReservationOperation, createErr)
		}
		if recordErr := s.events.RecordReservationCreated(ctx, created, now); recordErr != nil {
			return recordErr
		}
		return s.publishCreated(ctx, created, now)
	})
	if err != nil {
		return nil, err
	}
	s.live.ReservationChanged(ctx, created)
	return created, nil
}

// decide runs inside the create's unit of work, so the day's lock is held until the reservation is stored.
func (s *ReservationService) decide(ctx context.Context, req *dto.CreateReservationRequest, now time.Time) (reservation.Decision, error) {
	view, err := s.settings.Get(ctx)
	if err != nil {
		return reservation.Decision{}, fmt.Errorf("%w: read reservation settings: %w", domainError.ErrReservationOperation, err)
	}
	loc, err := time.LoadLocation(view.Timezone)
	if err != nil {
		return reservation.Decision{}, fmt.Errorf("%w: load organization timezone %q: %w", domainError.ErrReservationOperation, view.Timezone, err)
	}
	if err := reservation.CheckSchedule(view.Reservations.Schedule, req, now, loc); err != nil {
		return reservation.Decision{}, err
	}
	return reservation.Decide(view.Reservations, req, now, loc, func(dayStart, dayEnd time.Time) (int, error) {
		guests, countErr := s.reservations.LockDayAndCountGuests(ctx, dayStart, dayEnd)
		if countErr != nil {
			return 0, fmt.Errorf("%w: count confirmed guests: %w", domainError.ErrReservationOperation, countErr)
		}
		return guests, nil
	})
}

func (s *ReservationService) Get(ctx context.Context, id string) (*dto.Reservation, error) {
	return s.reservations.FindByID(ctx, id)
}

func (s *ReservationService) Confirm(ctx context.Context, id string) (*dto.Reservation, error) {
	return s.transition(ctx, id, func(a *reservation.Aggregate, now time.Time) error { return a.Confirm(now) })
}

func (s *ReservationService) Decline(ctx context.Context, id string, reason *string) (*dto.Reservation, error) {
	return s.transition(ctx, id, func(a *reservation.Aggregate, now time.Time) error { return a.Decline(reason, now) })
}

func (s *ReservationService) CancelByStaff(ctx context.Context, id string) (*dto.Reservation, error) {
	return s.transition(ctx, id, func(a *reservation.Aggregate, now time.Time) error { return a.Cancel(dto.CancelledByStaff, now) })
}

func (s *ReservationService) MarkNoShow(ctx context.Context, id string) (*dto.Reservation, error) {
	return s.transition(ctx, id, func(a *reservation.Aggregate, now time.Time) error { return a.MarkNoShow(now) })
}

func (s *ReservationService) MarkVisited(ctx context.Context, id string) (*dto.Reservation, error) {
	return s.transition(ctx, id, func(a *reservation.Aggregate, now time.Time) error { return a.MarkVisited(now) })
}

// CancelByCustomer answers "not found" for another guest's reservation, for an empty identity and for
// one the guest can no longer cancel, so the agent learns nothing about ids that aren't the caller's.
func (s *ReservationService) CancelByCustomer(ctx context.Context, id string, raw dto.CustomerIdentity) (*dto.Reservation, error) {
	who, err := s.customerIdentity(raw.Phone, raw.Identity)
	if err != nil {
		return nil, err
	}
	if who.Empty() {
		return nil, domainError.ErrReservationNotFound
	}
	result, err := s.transition(ctx, id, func(a *reservation.Aggregate, now time.Time) error {
		if !a.BelongsTo(who) || !a.CustomerMayCancel(now) {
			return domainError.ErrReservationNotFound
		}
		return a.Cancel(dto.CancelledByCustomer, now)
	})
	if errors.Is(err, domainError.ErrReservationTransition) {
		return nil, domainError.ErrReservationNotFound
	}
	return result, err
}

// customerIdentity normalizes the phone and checks the channel identity; blank values stay absent.
func (s *ReservationService) customerIdentity(rawPhone string, rawIdentity *dto.ChannelIdentity) (dto.CustomerIdentity, error) {
	var who dto.CustomerIdentity
	if raw := strings.TrimSpace(rawPhone); raw != "" {
		phone, err := shared.NewPhone(raw, s.phoneHomeRegion)
		if err != nil {
			return who, &domainError.ValidationError{Field: "customer_phone", Reason: "must be a valid phone number"}
		}
		who.Phone = phone.Value()
	}
	if rawIdentity != nil && (strings.TrimSpace(rawIdentity.Channel) != "" || strings.TrimSpace(rawIdentity.ID) != "") {
		identity, err := shared.NewChannelIdentity(strings.TrimSpace(rawIdentity.Channel), strings.TrimSpace(rawIdentity.ID))
		if err != nil {
			return who, err
		}
		who.Identity = &identity
	}
	return who, nil
}

func (s *ReservationService) transition(ctx context.Context, id string, apply func(*reservation.Aggregate, time.Time) error) (*dto.Reservation, error) {
	now := s.now()
	var updated *dto.Reservation
	err := s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		current, err := s.reservations.FindByID(ctx, id)
		if err != nil {
			return err
		}
		aggregate := reservation.FromDTO(current)
		if err := apply(aggregate, now); err != nil {
			return err
		}
		updated = aggregate.ToDTO()
		if err := s.reservations.Update(ctx, updated, current.Status); err != nil {
			if errors.Is(err, domainError.ErrReservationTransition) {
				return &domainError.ReservationTransitionError{From: string(current.Status), To: string(updated.Status)}
			}
			return fmt.Errorf("%w: update reservation: %w", domainError.ErrReservationOperation, err)
		}
		if current.Status != dto.ReservationStatusConfirmed && updated.Status == dto.ReservationStatusConfirmed {
			if err := s.publishConfirmed(ctx, updated, dto.ConfirmedByStaff, now); err != nil {
				return err
			}
		}
		if updated.Status == dto.ReservationStatusVisited || updated.Status == dto.ReservationStatusNoShow {
			return s.events.RecordReservationAttendance(ctx, updated, current.Status, now)
		}
		if !aggregate.GuestIsNotified(now) {
			return nil
		}
		return s.events.RecordReservation(ctx, updated, now)
	})
	if err != nil {
		return nil, err
	}
	s.live.ReservationChanged(ctx, updated)
	return updated, nil
}

// List reads a local day (default today), or a phone's or channel identity's reservations from an optional time on.
func (s *ReservationService) List(ctx context.Context, query dto.ReservationListQuery) (*dto.ReservationListResponse, error) {
	filter, err := s.listFilter(ctx, query)
	if err != nil {
		return nil, err
	}
	reservations, err := s.reservations.List(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("%w: list reservations: %w", domainError.ErrReservationOperation, err)
	}
	if reservations == nil {
		reservations = []*dto.Reservation{}
	}
	return &dto.ReservationListResponse{Reservations: reservations, Total: len(reservations)}, nil
}

func (s *ReservationService) listFilter(ctx context.Context, query dto.ReservationListQuery) (dto.ReservationListFilter, error) {
	var filter dto.ReservationListFilter
	if status := strings.TrimSpace(query.Status); status != "" {
		for _, part := range strings.Split(status, ",") {
			value := dto.ReservationStatus(strings.TrimSpace(part))
			if !isReservationStatus(value) {
				return filter, &domainError.ValidationError{Field: "status", Reason: "must be requested, confirmed, visited, declined, cancelled or no_show"}
			}
			filter.Statuses = append(filter.Statuses, value)
		}
	}

	hasDate := strings.TrimSpace(query.Date) != ""
	if rawFrom := strings.TrimSpace(query.From); rawFrom != "" {
		from, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			return filter, &domainError.ValidationError{Field: "from", Reason: "must be a date and time with offset (RFC 3339)"}
		}
		filter.From = &from
	}

	if raw := strings.TrimSpace(query.Phone); raw != "" {
		phone, err := shared.NewPhone(raw, s.phoneHomeRegion)
		if err != nil {
			return filter, &domainError.ValidationError{Field: "phone", Reason: "must be a valid phone number"}
		}
		filter.Phone = phone.Value()
		if !hasDate {
			return filter, nil
		}
	} else if channel, id := strings.TrimSpace(query.IdentityChannel), strings.TrimSpace(query.IdentityID); channel != "" || id != "" {
		if channel == "" || id == "" {
			return filter, &domainError.ValidationError{Field: "identity_channel", Reason: "identity_channel and identity_id go together"}
		}
		identity, err := shared.NewChannelIdentity(channel, id)
		if err != nil {
			var validation *domainError.ValidationError
			if errors.As(err, &validation) {
				return filter, &domainError.ValidationError{Field: strings.Replace(validation.Field, "customer_identity.", "identity_", 1), Reason: validation.Reason}
			}
			return filter, err
		}
		filter.Identity = &identity
		if !hasDate {
			return filter, nil
		}
	} else if filter.From != nil {
		if hasDate {
			return filter, &domainError.ValidationError{Field: "from", Reason: "cannot be combined with date"}
		}
		return filter, nil
	}

	loc, err := s.location(ctx)
	if err != nil {
		return filter, err
	}
	day := s.now().In(loc)
	if raw := strings.TrimSpace(query.Date); raw != "" {
		if day, err = time.ParseInLocation(time.DateOnly, raw, loc); err != nil {
			return filter, &domainError.ValidationError{Field: "date", Reason: "must be a date as YYYY-MM-DD"}
		}
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	filter.From, filter.To = &start, &end
	return filter, nil
}

func (s *ReservationService) location(ctx context.Context) (*time.Location, error) {
	view, err := s.settings.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: read organization timezone: %w", domainError.ErrReservationOperation, err)
	}
	loc, err := time.LoadLocation(view.Timezone)
	if err != nil {
		return nil, fmt.Errorf("%w: load organization timezone %q: %w", domainError.ErrReservationOperation, view.Timezone, err)
	}
	return loc, nil
}

// Hours is the schedule the agent may book into, in the organization's timezone.
func (s *ReservationService) Hours(ctx context.Context) (*dto.ReservationHours, error) {
	view, err := s.settings.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: read reservation hours: %w", domainError.ErrReservationOperation, err)
	}
	return &dto.ReservationHours{Timezone: view.Timezone, Schedule: reservation.NormalizeSettings(view.Reservations).Schedule}, nil
}

func guestPhone(r *dto.Reservation) string {
	if r.ContactPhone == nil {
		return ""
	}
	return *r.ContactPhone
}

type noReservationNotifier struct{}

func (noReservationNotifier) ReservationChanged(context.Context, *dto.Reservation) {}

func isReservationStatus(status dto.ReservationStatus) bool {
	switch status {
	case dto.ReservationStatusRequested, dto.ReservationStatusConfirmed, dto.ReservationStatusVisited,
		dto.ReservationStatusDeclined, dto.ReservationStatusCancelled, dto.ReservationStatusNoShow:
		return true
	}
	return false
}
