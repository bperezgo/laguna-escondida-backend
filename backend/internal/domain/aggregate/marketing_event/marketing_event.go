// Package marketing_event builds the bodies this backend sends to marketing-app. The bytes are
// built once, stored, and signed and sent unchanged on every retry.
package marketing_event

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"laguna-escondida/backend/internal/domain/dto"

	"github.com/google/uuid"
)

// orderBody is marketing-app's existing /backend/events contract; field order is the wire order.
type orderBody struct {
	EventID        string  `json:"event_id"`
	Type           string  `json:"type"`
	OccurredAt     string  `json:"occurred_at"`
	ChannelID      string  `json:"channel_id"`
	ContactID      *string `json:"contact_id"`
	Channel        *string `json:"channel"`
	CustomerUserID *string `json:"customer_user_id"`
	OrderID        string  `json:"order_id"`
	CustomerPhone  string  `json:"customer_phone"`
	Amount         *string `json:"amount,omitempty"`
	Currency       *string `json:"currency,omitempty"`
}

type notificationBody struct {
	EventID        string          `json:"event_id"`
	Type           string          `json:"type"`
	OccurredAt     string          `json:"occurred_at"`
	ChannelID      string          `json:"channel_id"`
	ConversationID *string         `json:"conversation_id"`
	ContactID      *string         `json:"contact_id"`
	Channel        *string         `json:"channel"`
	CustomerUserID *string         `json:"customer_user_id"`
	CustomerPhone  string          `json:"customer_phone"`
	Data           json.RawMessage `json:"data"`
}

type orderPaidData struct {
	OrderID  string `json:"order_id"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type orderExpiredData struct {
	OrderID string `json:"order_id"`
}

type orderDeliveryData struct {
	OrderID     string  `json:"order_id"`
	OrderType   string  `json:"order_type"`
	CourierName *string `json:"courier_name,omitempty"`
	Reason      *string `json:"reason,omitempty"`
}

type reservationData struct {
	ReservationID string  `json:"reservation_id"`
	Name          string  `json:"name"`
	PartySize     int     `json:"party_size"`
	StartsAt      string  `json:"starts_at"`
	Status        string  `json:"status"`
	Reason        *string `json:"reason,omitempty"`
	CancelledBy   *string `json:"cancelled_by,omitempty"`
}

type attendanceData struct {
	reservationData
	PreviousStatus string `json:"previous_status"`
}

// NewOrderEvent: amount and currency go only on order.paid.
func NewOrderEvent(eventType dto.MarketingEventType, subject dto.MarketingOrderSubject, currency string, loc *time.Location) (*dto.MarketingEvent, error) {
	if subject.Origin == nil || subject.Origin.ChannelID == nil {
		return nil, fmt.Errorf("order %s has no channel to report", subject.OrderID)
	}
	eventID := uuid.Must(uuid.NewV7()).String()
	body := orderBody{
		EventID:        eventID,
		Type:           string(eventType),
		OccurredAt:     formatTime(subject.OccurredAt, loc),
		ChannelID:      *subject.Origin.ChannelID,
		ContactID:      subject.Origin.MarketingContactID,
		Channel:        subject.Origin.Channel,
		CustomerUserID: subject.Origin.UserID,
		OrderID:        subject.OrderID,
		CustomerPhone:  guestPhoneDigits(subject.CustomerPhone),
	}
	// A cancellation carries the order's total: Meta refuses an OrderCanceled conversion without a currency.
	if eventType == dto.MarketingEventOrderPaid || eventType == dto.MarketingEventOrderCancelled {
		amount := subject.Amount.String()
		body.Amount, body.Currency = &amount, &currency
	}
	return newEvent(eventID, eventType, dto.MarketingEventsPathOrders, body, subject.OccurredAt)
}

// NewOrderNotification is the customer-facing order.paid or order.expired, for /backend/notifications.
func NewOrderNotification(eventType dto.MarketingEventType, subject dto.MarketingOrderSubject, currency string, loc *time.Location) (*dto.MarketingEvent, error) {
	if subject.Origin == nil || subject.Origin.ChannelID == nil {
		return nil, fmt.Errorf("order %s has no channel to notify", subject.OrderID)
	}
	var (
		rawData    []byte
		err        error
		outboxType dto.MarketingEventType
	)
	switch eventType {
	case dto.MarketingEventOrderPaid:
		outboxType = dto.MarketingEventOrderPaidNotification
		rawData, err = json.Marshal(orderPaidData{OrderID: subject.OrderID, Amount: subject.Amount.String(), Currency: currency})
	case dto.MarketingEventOrderExpired:
		outboxType = dto.MarketingEventOrderExpiredNotification
		rawData, err = json.Marshal(orderExpiredData{OrderID: subject.OrderID})
	default:
		return nil, fmt.Errorf("%s is not an order notification", eventType)
	}
	if err != nil {
		return nil, fmt.Errorf("encode %s data: %w", eventType, err)
	}
	eventID := uuid.Must(uuid.NewV7()).String()
	body := notificationBody{
		EventID:        eventID,
		Type:           string(eventType),
		OccurredAt:     formatTime(subject.OccurredAt, loc),
		ChannelID:      *subject.Origin.ChannelID,
		ConversationID: subject.Origin.ConversationID,
		ContactID:      subject.Origin.MarketingContactID,
		Channel:        subject.Origin.Channel,
		CustomerUserID: subject.Origin.UserID,
		CustomerPhone:  guestPhoneDigits(subject.CustomerPhone),
		Data:           rawData,
	}
	return newEvent(eventID, outboxType, dto.MarketingEventsPathNotifications, body, subject.OccurredAt)
}

// NewDeliveryNotification is order.ready, order.out_for_delivery, order.delivered or
// order.delivery_failed; only out_for_delivery names the courier and only delivery_failed the reason.
func NewDeliveryNotification(eventType dto.MarketingEventType, subject dto.MarketingOrderSubject, progress dto.MarketingDeliveryProgress, loc *time.Location) (*dto.MarketingEvent, error) {
	if subject.Origin == nil || subject.Origin.ChannelID == nil {
		return nil, fmt.Errorf("order %s has no channel to notify", subject.OrderID)
	}
	data := orderDeliveryData{OrderID: subject.OrderID, OrderType: string(progress.OrderType)}
	switch eventType {
	case dto.MarketingEventOrderReady, dto.MarketingEventOrderDelivered:
	case dto.MarketingEventOrderOutForDelivery:
		if progress.CourierName == nil {
			return nil, fmt.Errorf("%s needs the courier's name", eventType)
		}
		data.CourierName = progress.CourierName
	case dto.MarketingEventOrderDeliveryFailed:
		if progress.Reason == nil {
			return nil, fmt.Errorf("%s needs the reason", eventType)
		}
		reason := string(*progress.Reason)
		data.Reason = &reason
	default:
		return nil, fmt.Errorf("%s is not a delivery notification", eventType)
	}
	rawData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode %s data: %w", eventType, err)
	}
	eventID := uuid.Must(uuid.NewV7()).String()
	body := notificationBody{
		EventID:        eventID,
		Type:           string(eventType),
		OccurredAt:     formatTime(subject.OccurredAt, loc),
		ChannelID:      *subject.Origin.ChannelID,
		ConversationID: subject.Origin.ConversationID,
		ContactID:      subject.Origin.MarketingContactID,
		Channel:        subject.Origin.Channel,
		CustomerUserID: subject.Origin.UserID,
		CustomerPhone:  guestPhoneDigits(subject.CustomerPhone),
		Data:           rawData,
	}
	return newEvent(eventID, eventType+".notification", dto.MarketingEventsPathNotifications, body, subject.OccurredAt)
}

// NewReservationEvent reports the status the reservation just entered.
func NewReservationEvent(eventType dto.MarketingEventType, r *dto.Reservation, occurredAt time.Time, loc *time.Location) (*dto.MarketingEvent, error) {
	data := reservationData{
		ReservationID: r.ID,
		Name:          r.Name,
		PartySize:     r.PartySize,
		StartsAt:      formatTime(r.StartsAt, loc),
		Status:        string(r.Status),
		Reason:        r.DeclineReason,
	}
	if r.CancelledBy != nil {
		by := string(*r.CancelledBy)
		data.CancelledBy = &by
	}
	return newNotification(eventType, r, data, occurredAt, loc)
}

// NewAttendanceEvent is reservation.visited or reservation.no_show, with the status the reservation left.
func NewAttendanceEvent(eventType dto.MarketingEventType, r *dto.Reservation, previous dto.ReservationStatus, occurredAt time.Time, loc *time.Location) (*dto.MarketingEvent, error) {
	data := attendanceData{
		reservationData: reservationData{
			ReservationID: r.ID,
			Name:          r.Name,
			PartySize:     r.PartySize,
			StartsAt:      formatTime(r.StartsAt, loc),
			Status:        string(r.Status),
		},
		PreviousStatus: string(previous),
	}
	return newNotification(eventType, r, data, occurredAt, loc)
}

func newNotification[T reservationData | attendanceData](eventType dto.MarketingEventType, r *dto.Reservation, data T, occurredAt time.Time, loc *time.Location) (*dto.MarketingEvent, error) {
	if r.Origin.ChannelID == nil {
		return nil, fmt.Errorf("reservation %s has no channel to report", r.ID)
	}
	rawData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode %s data: %w", eventType, err)
	}
	eventID := uuid.Must(uuid.NewV7()).String()
	body := notificationBody{
		EventID:        eventID,
		Type:           string(eventType),
		OccurredAt:     formatTime(occurredAt, loc),
		ChannelID:      *r.Origin.ChannelID,
		ConversationID: r.Origin.ConversationID,
		ContactID:      r.Origin.MarketingContactID,
		Channel:        r.Origin.Channel,
		CustomerUserID: ReservationUserID(r),
		CustomerPhone:  guestPhoneDigits(r.ContactPhone),
		Data:           rawData,
	}
	return newEvent(eventID, eventType, dto.MarketingEventsPathNotifications, body, occurredAt)
}

func newEvent[T orderBody | notificationBody](eventID string, eventType dto.MarketingEventType, path string, body T, at time.Time) (*dto.MarketingEvent, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", eventType, err)
	}
	return &dto.MarketingEvent{
		EventID:       eventID,
		Type:          eventType,
		Path:          path,
		Body:          raw,
		Status:        dto.MarketingEventPending,
		NextAttemptAt: at,
		CreatedAt:     at,
	}, nil
}

// formatTime is RFC 3339 with the organization's offset, to the second.
func formatTime(t time.Time, loc *time.Location) string {
	return t.In(loc).Format(time.RFC3339)
}

// phoneDigits is E.164 without "+", the form marketing-app keys conversations by.
func phoneDigits(phone string) string {
	return strings.TrimPrefix(phone, "+")
}

// ReservationUserID is the guest's id on the channel they wrote from: the origin's, else the contact's
// identity on that channel, which covers rows from before the origin stored it.
func ReservationUserID(r *dto.Reservation) *string {
	if r.Origin.UserID != nil {
		return r.Origin.UserID
	}
	if r.Origin.Channel == nil {
		return nil
	}
	for _, identity := range r.ContactIdentities {
		if identity.Channel == *r.Origin.Channel {
			id := identity.ID
			return &id
		}
	}
	return nil
}

// guestPhoneDigits is "" for a guest without a phone; the envelope then relies on contact_id.
func guestPhoneDigits(phone *string) string {
	if phone == nil {
		return ""
	}
	return phoneDigits(*phone)
}

// ReservationEventType is the event a reservation's new status produces, if any.
func ReservationEventType(status dto.ReservationStatus) (dto.MarketingEventType, bool) {
	switch status {
	case dto.ReservationStatusConfirmed:
		return dto.MarketingEventReservationConfirmed, true
	case dto.ReservationStatusDeclined:
		return dto.MarketingEventReservationDeclined, true
	case dto.ReservationStatusCancelled:
		return dto.MarketingEventReservationCancelled, true
	}
	return "", false
}

// AttendanceEventType is the event a reservation entering status produces; ok=false for any other status.
func AttendanceEventType(status dto.ReservationStatus) (dto.MarketingEventType, bool) {
	switch status {
	case dto.ReservationStatusVisited:
		return dto.MarketingEventReservationVisited, true
	case dto.ReservationStatusNoShow:
		return dto.MarketingEventReservationNoShow, true
	}
	return "", false
}
