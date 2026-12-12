package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	marketingEvent "laguna-escondida/backend/internal/domain/aggregate/marketing_event"
	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/tenant"
)

// MarketingEventService records the events marketing-app acts on. It writes nothing for a subject
// without a channel (marketing-app never saw it), while the events URL is unset, or for an
// organization without a signing secret; the change it reports goes ahead either way.
type MarketingEventService struct {
	outbox        ports.MarketingEventOutbox
	organizations ports.OrganizationRepository
	secrets       ports.MarketingEventSecrets
	enabled       bool
	logger        *slog.Logger
}

type MarketingEventServiceOption func(*MarketingEventService)

func WithMarketingEventLogger(logger *slog.Logger) MarketingEventServiceOption {
	return func(s *MarketingEventService) { s.logger = logger }
}

func NewMarketingEventService(outbox ports.MarketingEventOutbox, organizations ports.OrganizationRepository, secrets ports.MarketingEventSecrets, enabled bool, opts ...MarketingEventServiceOption) *MarketingEventService {
	s := &MarketingEventService{outbox: outbox, organizations: organizations, secrets: secrets, enabled: enabled,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *MarketingEventService) RecordOrder(ctx context.Context, eventType dto.MarketingEventType, subject dto.MarketingOrderSubject) error {
	if !s.reachable(ctx, eventType, subject) {
		return nil
	}
	org, loc, ok, err := s.organization(ctx)
	if err != nil || !ok {
		return err
	}
	// order.expired is only a notification; order.paid goes to both, as each has its own consumer.
	if eventType != dto.MarketingEventOrderExpired {
		event, eventErr := marketingEvent.NewOrderEvent(eventType, subject, org.Currency, loc)
		if eventErr != nil {
			return fmt.Errorf("%w: %w", domainError.ErrMarketingEventRecordError, eventErr)
		}
		if eventErr = s.append(ctx, event); eventErr != nil {
			return eventErr
		}
	}
	if eventType != dto.MarketingEventOrderPaid && eventType != dto.MarketingEventOrderExpired {
		return nil
	}
	notification, err := marketingEvent.NewOrderNotification(eventType, subject, org.Currency, loc)
	if err != nil {
		return fmt.Errorf("%w: %w", domainError.ErrMarketingEventRecordError, err)
	}
	return s.append(ctx, notification)
}

// RecordDelivery records one delivery-progress notification; nothing goes to /backend/events.
func (s *MarketingEventService) RecordDelivery(ctx context.Context, eventType dto.MarketingEventType, subject dto.MarketingOrderSubject, progress dto.MarketingDeliveryProgress) error {
	if !s.reachable(ctx, eventType, subject) {
		return nil
	}
	_, loc, ok, err := s.organization(ctx)
	if err != nil || !ok {
		return err
	}
	notification, err := marketingEvent.NewDeliveryNotification(eventType, subject, progress, loc)
	if err != nil {
		return fmt.Errorf("%w: %w", domainError.ErrMarketingEventRecordError, err)
	}
	return s.append(ctx, notification)
}

// reachable is false for an order marketing-app never saw (no channel, silently) or whose guest it
// could not find by phone, contact id or user id (logged).
func (s *MarketingEventService) reachable(ctx context.Context, eventType dto.MarketingEventType, subject dto.MarketingOrderSubject) bool {
	if subject.Origin == nil || subject.Origin.ChannelID == nil {
		return false
	}
	if (subject.CustomerPhone != nil && *subject.CustomerPhone != "") || subject.Origin.MarketingContactID != nil || subject.Origin.UserID != nil {
		return true
	}
	s.logger.WarnContext(ctx, "skipped an order event: the guest has no phone, contact id or user id",
		slog.String("order_id", subject.OrderID), slog.String("type", string(eventType)))
	return false
}

func (s *MarketingEventService) RecordReservation(ctx context.Context, reservation *dto.Reservation, at time.Time) error {
	eventType, reported := marketingEvent.ReservationEventType(reservation.Status)
	if !reported || reservation.Origin.ChannelID == nil || s.unreachableGuest(ctx, reservation, eventType) {
		return nil
	}
	_, loc, ok, err := s.organization(ctx)
	if err != nil || !ok {
		return err
	}
	event, err := marketingEvent.NewReservationEvent(eventType, reservation, at, loc)
	if err != nil {
		return fmt.Errorf("%w: %w", domainError.ErrMarketingEventRecordError, err)
	}
	return s.append(ctx, event)
}

func (s *MarketingEventService) RecordReservationAttendance(ctx context.Context, reservation *dto.Reservation, previous dto.ReservationStatus, at time.Time) error {
	eventType, reported := marketingEvent.AttendanceEventType(reservation.Status)
	if !reported || reservation.Origin.ChannelID == nil || s.unreachableGuest(ctx, reservation, eventType) {
		return nil
	}
	_, loc, ok, err := s.organization(ctx)
	if err != nil || !ok {
		return err
	}
	event, err := marketingEvent.NewAttendanceEvent(eventType, reservation, previous, at, loc)
	if err != nil {
		return fmt.Errorf("%w: %w", domainError.ErrMarketingEventRecordError, err)
	}
	return s.append(ctx, event)
}

// unreachableGuest: marketing-app finds the guest by phone or by its own contact id; with neither the
// event could not be delivered, so it is skipped and the reservation change goes ahead.
func (s *MarketingEventService) unreachableGuest(ctx context.Context, reservation *dto.Reservation, eventType dto.MarketingEventType) bool {
	if (reservation.ContactPhone != nil && *reservation.ContactPhone != "") || reservation.Origin.MarketingContactID != nil ||
		marketingEvent.ReservationUserID(reservation) != nil {
		return false
	}
	s.logger.WarnContext(ctx, "skipped a reservation event: the guest has no phone, contact id or user id",
		slog.String("reservation_id", reservation.ID), slog.String("type", string(eventType)))
	return true
}

func (s *MarketingEventService) RecordReservationCreated(ctx context.Context, reservation *dto.Reservation, at time.Time) error {
	if reservation.Source == dto.ReservationSourceAgent && reservation.Status == dto.ReservationStatusConfirmed {
		return nil
	}
	return s.RecordReservation(ctx, reservation, at)
}

// organization reports ok=false when events are off for the context's organization.
func (s *MarketingEventService) organization(ctx context.Context) (*dto.Organization, *time.Location, bool, error) {
	if !s.enabled {
		return nil, nil, false, nil
	}
	orgID, err := tenant.RequireOrg(ctx)
	if err != nil {
		return nil, nil, false, err
	}
	org, err := s.organizations.Get(ctx, orgID)
	if err != nil {
		return nil, nil, false, fmt.Errorf("%w: read organization: %w", domainError.ErrMarketingEventRecordError, err)
	}
	_, configured, err := s.secrets.SecretFor(ctx, orgID)
	if err != nil {
		return nil, nil, false, fmt.Errorf("%w: read signing secret: %w", domainError.ErrMarketingEventRecordError, err)
	}
	if !configured {
		return nil, nil, false, nil
	}
	loc, err := time.LoadLocation(org.Timezone)
	if err != nil {
		loc = time.UTC
	}
	return org, loc, true, nil
}

func (s *MarketingEventService) append(ctx context.Context, event *dto.MarketingEvent) error {
	if err := s.outbox.Append(ctx, event); err != nil {
		return fmt.Errorf("%w: %w", domainError.ErrMarketingEventRecordError, err)
	}
	return nil
}
