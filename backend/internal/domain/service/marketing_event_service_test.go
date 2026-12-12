package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports/mocks"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const marketingOrderID = "019a0000-0000-7000-8000-0000000000d1"

type recordFunc func(ctx context.Context, s *MarketingEventService) error

// recordInTx runs record inside the fake unit of work, as every caller does.
func recordInTx(t *testing.T, outbox *txOutbox, record recordFunc, events *MarketingEventService) []*dto.MarketingEvent {
	t.Helper()
	require.NoError(t, outbox.Do(crmContext(), func(ctx context.Context) error { return record(ctx, events) }))
	return outbox.events()
}

// requireFixture compares the stored bytes to testdata, with the generated event_id substituted.
func requireFixture(t *testing.T, name string, event *dto.MarketingEvent) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "marketing_events", name)) //nolint:gosec // G304: fixture names are in-test constants
	require.NoError(t, err)
	want := strings.ReplaceAll(strings.TrimSpace(string(raw)), "{{event_id}}", event.EventID)
	assert.Equal(t, want, string(event.Body), "the exact bytes signed and sent")
	_, err = uuid.Parse(event.EventID)
	assert.NoError(t, err, "event_id is a UUID")
}

func orderSubject(t *testing.T) dto.MarketingOrderSubject {
	return dto.MarketingOrderSubject{
		OrderID:       marketingOrderID,
		CustomerPhone: strPtr(crmPhone),
		Origin:        &dto.Origin{ChannelID: strPtr(crmChannel), ConversationID: strPtr(crmConvID)},
		Amount:        decimal.RequireFromString("45000.0000"),
		OccurredAt:    crmAt(t, 8, 20, 30).UTC(),
	}
}

const marketingContactID = "7f3a2b1c-0000-4000-8000-000000000001"

func orderSubjectWithContact(t *testing.T) dto.MarketingOrderSubject {
	subject := orderSubject(t)
	subject.Origin.MarketingContactID = strPtr(marketingContactID)
	return subject
}

func fixtureReservation(t *testing.T, status dto.ReservationStatus) *dto.Reservation {
	r := storedReservation(status, crmAt(t, 9, 20, 0).UTC())
	return r
}

func TestMarketingEventService_EventBodiesMatchTheContract(t *testing.T) {
	declined := fixtureReservation(t, dto.ReservationStatusDeclined)
	declined.DeclineReason = strPtr("Fully booked")
	cancelled := fixtureReservation(t, dto.ReservationStatusCancelled)
	by := dto.CancelledByCustomer
	cancelled.CancelledBy, cancelled.Origin.ConversationID = &by, nil
	confirmedAt := crmAt(t, 8, 15, 0)

	tests := []struct {
		fixture  string
		path     string
		wantType dto.MarketingEventType
		record   recordFunc
		// recorded is how many rows the change writes, and index the one under test; 0 means one.
		recorded, index int
	}{
		{fixture: "order_paid.json", path: "/backend/events", wantType: dto.MarketingEventOrderPaid, recorded: 2, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, orderSubjectWithContact(t))
		}},
		{fixture: "order_paid_notification.json", path: "/backend/notifications", wantType: dto.MarketingEventOrderPaidNotification, recorded: 2, index: 1, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, orderSubject(t))
		}},
		{fixture: "order_expired_notification.json", path: "/backend/notifications", wantType: dto.MarketingEventOrderExpiredNotification, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordOrder(ctx, dto.MarketingEventOrderExpired, orderSubject(t))
		}},
		{fixture: "order_cancelled.json", path: "/backend/events", wantType: dto.MarketingEventOrderCancelled, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordOrder(ctx, dto.MarketingEventOrderCancelled, orderSubject(t))
		}},
		{fixture: "reservation_confirmed.json", path: "/backend/notifications", wantType: dto.MarketingEventReservationConfirmed, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordReservation(ctx, fixtureReservation(t, dto.ReservationStatusConfirmed), confirmedAt)
		}},
		{fixture: "reservation_declined.json", path: "/backend/notifications", wantType: dto.MarketingEventReservationDeclined, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordReservation(ctx, declined, confirmedAt)
		}},
		{fixture: "reservation_cancelled.json", path: "/backend/notifications", wantType: dto.MarketingEventReservationCancelled, record: func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordReservation(ctx, cancelled, confirmedAt)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			outbox := &txOutbox{}
			events := recordInTx(t, outbox, tt.record, newRecordingEvents(t, outbox))

			require.Len(t, events, max(tt.recorded, 1))
			event := events[tt.index]
			assert.Equal(t, tt.wantType, event.Type)
			assert.Equal(t, tt.path, event.Path)
			assert.Equal(t, dto.MarketingEventPending, event.Status)
			requireFixture(t, tt.fixture, event)
		})
	}
}

func TestMarketingEventService_TheSignatureCoversTheContactID(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, orderSubjectWithContact(t))
	}, newRecordingEvents(t, outbox))
	require.NotEmpty(t, events)
	body := events[0].Body
	signature := SignMarketingEvent(crmSecret, body)
	require.Contains(t, string(body), `"contact_id":"`+marketingContactID+`"`)

	tampered := []byte(strings.Replace(string(body), marketingContactID, "7f3a2b1c-0000-4000-8000-000000000002", 1))

	assert.Equal(t, signature, SignMarketingEvent(crmSecret, body))
	assert.NotEqual(t, signature, SignMarketingEvent(crmSecret, tampered))
}

func TestMarketingEventService_RecordsNothingWhen(t *testing.T) {
	noChannel := orderSubject(t)
	noChannel.Origin = &dto.Origin{ConversationID: strPtr(crmConvID)}
	noPhone := orderSubject(t)
	noPhone.CustomerPhone = nil

	tests := []struct {
		name    string
		events  func(t *testing.T, outbox *txOutbox) *MarketingEventService
		subject dto.MarketingOrderSubject
	}{
		{name: "an order taken at the till", events: newRecordingEvents, subject: dto.MarketingOrderSubject{OrderID: marketingOrderID, CustomerPhone: strPtr(crmPhone)}},
		{name: "an origin without a channel", events: newRecordingEvents, subject: noChannel},
		{name: "no phone to tell", events: newRecordingEvents, subject: noPhone},
		{name: "the events URL is unset", subject: orderSubject(t), events: func(t *testing.T, outbox *txOutbox) *MarketingEventService {
			return NewMarketingEventService(outbox, mocks.NewMockOrganizationRepository(t), staticSecrets{crmOrgID: crmSecret}, false)
		}},
		{name: "the integration was removed", subject: orderSubject(t), events: func(t *testing.T, outbox *txOutbox) *MarketingEventService {
			secrets := staticSecrets{crmOrgID: crmSecret}
			delete(secrets, crmOrgID)
			return NewMarketingEventService(outbox, crmOrganizations(t), secrets, true)
		}},
		{name: "a restaurant not yet onboarded", subject: orderSubject(t), events: func(t *testing.T, outbox *txOutbox) *MarketingEventService {
			return NewMarketingEventService(outbox, crmOrganizations(t), staticSecrets{"restaurante-x": crmSecret}, true)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outbox := &txOutbox{}
			events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
				return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, tt.subject)
			}, tt.events(t, outbox))

			assert.Empty(t, events)
		})
	}
}

func TestMarketingEventService_ReservationStatesThatAreNotReported(t *testing.T) {
	for _, status := range []dto.ReservationStatus{dto.ReservationStatusRequested, dto.ReservationStatusVisited, dto.ReservationStatusNoShow} {
		t.Run(string(status), func(t *testing.T) {
			outbox := &txOutbox{}
			events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
				return s.RecordReservation(ctx, fixtureReservation(t, status), time.Now())
			}, newRecordingEvents(t, outbox))

			assert.Empty(t, events)
		})
	}
}

func TestMarketingEventService_RecordReservationAttendance(t *testing.T) {
	at := crmAt(t, 9, 22, 30)
	withContact := func(r *dto.Reservation) *dto.Reservation {
		r.Origin.MarketingContactID = strPtr(marketingContactID)
		return r
	}
	tests := []struct {
		fixture  string
		status   dto.ReservationStatus
		previous dto.ReservationStatus
		wantType dto.MarketingEventType
	}{
		{fixture: "reservation_visited.json", status: dto.ReservationStatusVisited, previous: dto.ReservationStatusConfirmed, wantType: dto.MarketingEventReservationVisited},
		{fixture: "reservation_no_show.json", status: dto.ReservationStatusNoShow, previous: dto.ReservationStatusVisited, wantType: dto.MarketingEventReservationNoShow},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			outbox := &txOutbox{}
			events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
				r := fixtureReservation(t, tt.status)
				if tt.status == dto.ReservationStatusVisited {
					r = withContact(r)
				}
				return s.RecordReservationAttendance(ctx, r, tt.previous, at)
			}, newRecordingEvents(t, outbox))

			require.Len(t, events, 1)
			assert.Equal(t, tt.wantType, events[0].Type)
			assert.Equal(t, "/backend/notifications", events[0].Path)
			requireFixture(t, tt.fixture, events[0])
		})
	}
}

func TestMarketingEventService_RecordReservationAttendance_RecordsNothingWhen(t *testing.T) {
	noChannel := fixtureReservation(t, dto.ReservationStatusVisited)
	noChannel.Origin = dto.Origin{}
	tests := []struct {
		name        string
		reservation *dto.Reservation
		events      func(t *testing.T, outbox *txOutbox) *MarketingEventService
	}{
		{name: "no channel", reservation: noChannel, events: newRecordingEvents},
		{name: "a status that is not attendance", reservation: fixtureReservation(t, dto.ReservationStatusConfirmed), events: newRecordingEvents},
		{name: "the events URL is unset", reservation: fixtureReservation(t, dto.ReservationStatusVisited), events: func(t *testing.T, outbox *txOutbox) *MarketingEventService {
			return NewMarketingEventService(outbox, mocks.NewMockOrganizationRepository(t), staticSecrets{crmOrgID: crmSecret}, false)
		}},
		{name: "no signing secret", reservation: fixtureReservation(t, dto.ReservationStatusNoShow), events: func(t *testing.T, outbox *txOutbox) *MarketingEventService {
			return NewMarketingEventService(outbox, crmOrganizations(t), staticSecrets{}, true)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outbox := &txOutbox{}
			events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
				return s.RecordReservationAttendance(ctx, tt.reservation, dto.ReservationStatusConfirmed, time.Now())
			}, tt.events(t, outbox))

			assert.Empty(t, events)
		})
	}
}

func TestMarketingEventService_NoFeedbackRequestedEvent(t *testing.T) {
	outbox := &txOutbox{}
	visited := fixtureReservation(t, dto.ReservationStatusVisited)

	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordReservationAttendance(ctx, visited, dto.ReservationStatusConfirmed, crmAt(t, 9, 11, 5))
	}, newRecordingEvents(t, outbox))

	var types []string
	for _, event := range events {
		types = append(types, string(event.Type))
	}
	assert.Equal(t, []string{"reservation.visited"}, types, "the morning after, nothing more is recorded")
}

func TestMarketingEventService_Failures(t *testing.T) {
	t.Run("organization", func(t *testing.T) {
		orgs := mocks.NewMockOrganizationRepository(t)
		orgs.EXPECT().Get(mock.Anything, crmOrgID).Return(nil, errors.New("db down")).Once()
		svc := NewMarketingEventService(&txOutbox{}, orgs, staticSecrets{}, true)
		err := svc.RecordOrder(crmContext(), dto.MarketingEventOrderPaid, orderSubject(t))
		require.ErrorIs(t, err, domainError.ErrMarketingEventRecordError)
	})
	t.Run("signing secret", func(t *testing.T) {
		svc := NewMarketingEventService(&txOutbox{}, crmOrganizations(t), failingSecrets{}, true)
		err := svc.RecordOrder(crmContext(), dto.MarketingEventOrderPaid, orderSubject(t))
		require.ErrorIs(t, err, domainError.ErrMarketingEventRecordError)
	})
	t.Run("no organization in context", func(t *testing.T) {
		svc := NewMarketingEventService(&txOutbox{}, mocks.NewMockOrganizationRepository(t), staticSecrets{}, true)
		err := svc.RecordOrder(t.Context(), dto.MarketingEventOrderPaid, orderSubject(t))
		require.ErrorIs(t, err, domainError.ErrNoOrganization)
	})
	t.Run("outbox", func(t *testing.T) {
		outbox := &txOutbox{appendErr: errors.New("outbox down")}
		err := outbox.Do(crmContext(), func(ctx context.Context) error {
			return newRecordingEvents(t, outbox).RecordOrder(ctx, dto.MarketingEventOrderPaid, orderSubject(t))
		})
		require.ErrorIs(t, err, domainError.ErrMarketingEventRecordError)
		assert.Empty(t, outbox.events())
	})
}

func TestMarketingEventService_OrganizationFailuresFailEveryRecord(t *testing.T) {
	records := map[string]recordFunc{
		"reservation": func(ctx context.Context, s *MarketingEventService) error {
			return s.RecordReservation(ctx, fixtureReservation(t, dto.ReservationStatusConfirmed), time.Now())
		},
	}
	for name, record := range records {
		t.Run(name, func(t *testing.T) {
			orgs := mocks.NewMockOrganizationRepository(t)
			orgs.EXPECT().Get(mock.Anything, crmOrgID).Return(nil, errors.New("db down")).Once()
			outbox := &txOutbox{}

			err := outbox.Do(crmContext(), func(ctx context.Context) error {
				return record(ctx, NewMarketingEventService(outbox, orgs, staticSecrets{crmOrgID: crmSecret}, true))
			})

			require.ErrorIs(t, err, domainError.ErrMarketingEventRecordError)
			assert.Empty(t, outbox.events())
		})
	}
}

func TestMarketingEventService_AnUnknownTimezoneFallsBackToUTC(t *testing.T) {
	orgs := mocks.NewMockOrganizationRepository(t)
	orgs.EXPECT().Get(mock.Anything, crmOrgID).Return(&dto.Organization{ID: crmOrgID, Slug: crmOrgSlug, Timezone: "Mars/Olympus", Currency: "COP"}, nil).Once()
	outbox := &txOutbox{}

	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, orderSubject(t))
	}, NewMarketingEventService(outbox, orgs, staticSecrets{crmOrgID: crmSecret}, true))

	require.Len(t, events, 2, "order.paid and its notification")
	for _, event := range events {
		assert.Contains(t, string(event.Body), `"occurred_at":"2026-11-09T01:30:00Z"`)
	}
}

func TestMarketingEventService_RecordReservationCreated(t *testing.T) {
	staffConfirmed := fixtureReservation(t, dto.ReservationStatusConfirmed)
	staffConfirmed.Source = dto.ReservationSourcePhone

	tests := []struct {
		name        string
		reservation *dto.Reservation
		wantEvents  int
	}{
		{name: "the policy confirms a WhatsApp reservation", reservation: fixtureReservation(t, dto.ReservationStatusConfirmed)},
		{name: "a WhatsApp request waits for staff", reservation: fixtureReservation(t, dto.ReservationStatusRequested)},
		{name: "staff enter a confirmed reservation on a channel", reservation: staffConfirmed, wantEvents: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outbox := &txOutbox{}

			events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
				return s.RecordReservationCreated(ctx, tt.reservation, crmAt(t, 8, 15, 0))
			}, newRecordingEvents(t, outbox))

			assert.Len(t, events, tt.wantEvents)
		})
	}
}

func TestMarketingEventService_StaffConfirmAWhatsAppReservation(t *testing.T) {
	outbox := &txOutbox{}

	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordReservation(ctx, fixtureReservation(t, dto.ReservationStatusConfirmed), crmAt(t, 8, 15, 0))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	assert.Equal(t, dto.MarketingEventReservationConfirmed, events[0].Type)
}

func TestMarketingEventService_RecordOrder_PaidNotificationHasItsOwnEventID(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, orderSubject(t))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 2)
	assert.NotEqual(t, events[0].EventID, events[1].EventID)
	assert.Contains(t, string(events[1].Body), `"event_id":"`+events[1].EventID+`"`)
}

func TestMarketingEventService_RecordOrder_ExpiredIsOnlyANotification(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderExpired, orderSubject(t))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	assert.Equal(t, dto.MarketingEventsPathNotifications, events[0].Path)
}

func TestMarketingEventService_RecordOrder_CancelledHasNoNotification(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderCancelled, orderSubject(t))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	assert.Equal(t, dto.MarketingEventsPathOrders, events[0].Path)
}

func TestMarketingEventService_RecordDelivery_BodiesMatchTheContract(t *testing.T) {
	reason := dto.DeliveryFailureWrongAddress
	tests := []struct {
		fixture   string
		eventType dto.MarketingEventType
		progress  dto.MarketingDeliveryProgress
	}{
		{"order_ready_notification.json", dto.MarketingEventOrderReady, dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeTakeaway}},
		{"order_out_for_delivery_notification.json", dto.MarketingEventOrderOutForDelivery, dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeDelivery, CourierName: strPtr("Juan")}},
		{"order_delivered_notification.json", dto.MarketingEventOrderDelivered, dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeTakeaway}},
		{"order_delivery_failed_notification.json", dto.MarketingEventOrderDeliveryFailed, dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeDelivery, Reason: &reason}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			outbox := &txOutbox{}
			events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
				return s.RecordDelivery(ctx, tt.eventType, orderSubject(t), tt.progress)
			}, newRecordingEvents(t, outbox))

			require.Len(t, events, 1, "a notification only, nothing on /backend/events")
			assert.Equal(t, tt.eventType+".notification", events[0].Type)
			assert.Equal(t, dto.MarketingEventsPathNotifications, events[0].Path)
			requireFixture(t, tt.fixture, events[0])
		})
	}
}

func TestMarketingEventService_RecordDelivery_FailedCarriesNoNote(t *testing.T) {
	reason := dto.DeliveryFailureCustomerUnreachable
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordDelivery(ctx, dto.MarketingEventOrderDeliveryFailed, orderSubject(t),
			dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeDelivery, Reason: &reason, CourierName: strPtr("Juan")})
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	var body struct {
		Data map[string]string `json:"data"`
	}
	require.NoError(t, json.Unmarshal(events[0].Body, &body))
	assert.Equal(t, map[string]string{"order_id": marketingOrderID, "order_type": "delivery", "reason": "customer_unreachable"}, body.Data)
}

func TestMarketingEventService_RecordDelivery_RecordsNothingForATillOrder(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordDelivery(ctx, dto.MarketingEventOrderDelivered,
			dto.MarketingOrderSubject{OrderID: marketingOrderID, CustomerPhone: strPtr(crmPhone)},
			dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeDelivery})
	}, newRecordingEvents(t, outbox))

	assert.Empty(t, events)
}

func TestMarketingEventService_RecordDelivery_RefusesIncompleteProgress(t *testing.T) {
	for _, tc := range []struct {
		name      string
		eventType dto.MarketingEventType
	}{
		{"out for delivery without a courier", dto.MarketingEventOrderOutForDelivery},
		{"failed without a reason", dto.MarketingEventOrderDeliveryFailed},
		{"not a delivery type", dto.MarketingEventOrderPaid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outbox := &txOutbox{}
			err := outbox.Do(crmContext(), func(ctx context.Context) error {
				return newRecordingEvents(t, outbox).RecordDelivery(ctx, tc.eventType, orderSubject(t), dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeDelivery})
			})
			require.ErrorIs(t, err, domainError.ErrMarketingEventRecordError)
		})
	}
}

func TestReservationEvent_NoPhoneWithContactID(t *testing.T) {
	r := fixtureReservation(t, dto.ReservationStatusConfirmed)
	r.ContactPhone, r.ContactIdentities = nil, []dto.ChannelIdentity{{Channel: dto.ChannelWhatsApp, ID: "CO.1708865504238704"}}
	r.Origin.MarketingContactID, r.Origin.Channel = strPtr(marketingContactID), strPtr(dto.ChannelWhatsApp)
	outbox := &txOutbox{}

	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordReservation(ctx, r, crmAt(t, 8, 15, 0))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	requireFixture(t, "reservation_confirmed_no_phone.json", events[0])
}

func TestReservationEvent_NeitherSkippedAndLogged(t *testing.T) {
	now := crmAt(t, 8, 15, 0)
	logs := &bytes.Buffer{}
	f := newReservationFixture(t, now)
	f.service.events = NewMarketingEventService(f.outbox, crmOrganizations(t), staticSecrets{crmOrgID: crmSecret}, true,
		WithMarketingEventLogger(slog.New(slog.NewTextHandler(logs, nil))))
	stored := storedReservation(dto.ReservationStatusRequested, now.Add(24*time.Hour))
	stored.ContactPhone = nil
	f.holds(stored)

	result, err := f.service.Confirm(crmContext(), "r1")

	require.NoError(t, err)
	assert.Equal(t, dto.ReservationStatusConfirmed, result.Status)
	assert.Empty(t, f.outbox.events(), "no event without a phone or contact id")
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "skipped a reservation event: the guest has no phone, contact id or user id")
	assert.Contains(t, logs.String(), "reservation_id=r1")
	assert.Contains(t, logs.String(), "type=reservation.confirmed")
}

func TestReservationEvent_AttendanceNeitherSkipped(t *testing.T) {
	r := fixtureReservation(t, dto.ReservationStatusVisited)
	r.ContactPhone = nil
	outbox := &txOutbox{}

	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordReservationAttendance(ctx, r, dto.ReservationStatusConfirmed, crmAt(t, 9, 20, 30))
	}, newRecordingEvents(t, outbox))

	assert.Empty(t, events)
}

const mktUserID = "CO.1708865504238704"

func agentNoPhoneSubject(t *testing.T, channel, userID string) dto.MarketingOrderSubject {
	subject := orderSubject(t)
	subject.CustomerPhone = nil
	subject.Origin = &dto.Origin{ChannelID: strPtr(crmChannel), ConversationID: strPtr(crmConvID), Channel: strPtr(channel), UserID: strPtr(userID)}
	return subject
}

func decodeBody(t *testing.T, event *dto.MarketingEvent) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(event.Body, &body))
	return body
}

func TestMarketingEventService_RecordOrder_PaidWithoutPhone(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, agentNoPhoneSubject(t, dto.ChannelWhatsApp, mktUserID))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 2)
	for _, event := range events {
		body := decodeBody(t, event)
		assert.Equal(t, "", body["customer_phone"])
		assert.Equal(t, mktUserID, body["customer_user_id"])
		assert.Equal(t, "whatsapp", body["channel"])
	}
}

func TestMarketingEventService_RecordOrder_Unreachable(t *testing.T) {
	logs := &bytes.Buffer{}
	outbox := &txOutbox{}
	s := NewMarketingEventService(outbox, crmOrganizations(t), staticSecrets{crmOrgID: crmSecret}, true,
		WithMarketingEventLogger(slog.New(slog.NewTextHandler(logs, nil))))
	subject := orderSubject(t)
	subject.CustomerPhone = nil

	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, subject)
	}, s)

	assert.Empty(t, events)
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "skipped an order event: the guest has no phone, contact id or user id")
	assert.Contains(t, logs.String(), "order_id="+marketingOrderID)
}

func TestMarketingEventService_RecordOrder_InstagramEnvelope(t *testing.T) {
	subject := agentNoPhoneSubject(t, dto.ChannelInstagram, "17841400000000000")
	subject.Origin.MarketingContactID = strPtr(marketingContactID)
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderPaid, subject)
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 2)
	body := decodeBody(t, events[0])
	assert.Equal(t, "instagram", body["channel"])
	assert.Equal(t, "17841400000000000", body["customer_user_id"])
	assert.Equal(t, marketingContactID, body["contact_id"])
	assert.Equal(t, "", body["customer_phone"])
}

func TestMarketingEventService_RecordOrder_ExpiredWithoutPhone(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordOrder(ctx, dto.MarketingEventOrderExpired, agentNoPhoneSubject(t, dto.ChannelWhatsApp, mktUserID))
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	body := decodeBody(t, events[0])
	assert.Equal(t, mktUserID, body["customer_user_id"])
	assert.Equal(t, "", body["customer_phone"])
}

func TestMarketingEventService_RecordDelivery_OutForDeliveryWithoutPhone(t *testing.T) {
	outbox := &txOutbox{}
	events := recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		return s.RecordDelivery(ctx, dto.MarketingEventOrderOutForDelivery, agentNoPhoneSubject(t, dto.ChannelWhatsApp, mktUserID),
			dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeDelivery, CourierName: strPtr("Juan")})
	}, newRecordingEvents(t, outbox))

	require.Len(t, events, 1)
	body := decodeBody(t, events[0])
	assert.Equal(t, mktUserID, body["customer_user_id"])
	assert.Equal(t, "whatsapp", body["channel"])
	assert.Equal(t, "", body["customer_phone"])
}

func recordReservationFor(t *testing.T, r *dto.Reservation, attendance bool) []*dto.MarketingEvent {
	outbox := &txOutbox{}
	return recordInTx(t, outbox, func(ctx context.Context, s *MarketingEventService) error {
		if attendance {
			return s.RecordReservationAttendance(ctx, r, dto.ReservationStatusConfirmed, crmAt(t, 9, 20, 30))
		}
		return s.RecordReservation(ctx, r, crmAt(t, 8, 15, 0))
	}, newRecordingEvents(t, outbox))
}

func TestMarketingEventService_RecordReservation_UserIDOnly(t *testing.T) {
	r := fixtureReservation(t, dto.ReservationStatusConfirmed)
	r.ContactPhone = nil
	r.Origin.Channel, r.Origin.UserID = strPtr(dto.ChannelWhatsApp), strPtr(mktUserID)

	events := recordReservationFor(t, r, false)

	require.Len(t, events, 1)
	body := decodeBody(t, events[0])
	assert.Equal(t, "whatsapp", body["channel"])
	assert.Equal(t, mktUserID, body["customer_user_id"])
	assert.Equal(t, "", body["customer_phone"])
}

func TestMarketingEventService_RecordReservation_VisitedMessenger(t *testing.T) {
	r := fixtureReservation(t, dto.ReservationStatusVisited)
	r.ContactPhone = nil
	r.Origin.Channel, r.Origin.UserID = strPtr(dto.ChannelMessenger), strPtr("7788990011")

	events := recordReservationFor(t, r, true)

	require.Len(t, events, 1)
	assert.Equal(t, dto.MarketingEventReservationVisited, events[0].Type)
	body := decodeBody(t, events[0])
	assert.Equal(t, "messenger", body["channel"])
	assert.Equal(t, "7788990011", body["customer_user_id"])
}

func TestMarketingEventService_RecordReservation_UserIDFromContactIdentities(t *testing.T) {
	r := fixtureReservation(t, dto.ReservationStatusConfirmed)
	r.ContactPhone = nil
	r.Origin.Channel = strPtr(dto.ChannelWhatsApp)
	r.ContactIdentities = []dto.ChannelIdentity{{Channel: dto.ChannelInstagram, ID: "ig-1"}, {Channel: dto.ChannelWhatsApp, ID: mktUserID}}

	events := recordReservationFor(t, r, false)

	require.Len(t, events, 1)
	assert.Equal(t, mktUserID, decodeBody(t, events[0])["customer_user_id"])
}
