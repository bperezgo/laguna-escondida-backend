package reservation

import (
	"strings"
	"time"
	"unicode/utf8"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"

	"github.com/google/uuid"
)

const (
	maxNameLength          = 100
	minPartySize           = 1
	maxPartySize           = 50
	maxNotesLength         = 500
	maxDeclineReasonLength = 255
	maxDaysAhead           = 60
	// VisitableBefore is how early staff can mark a guest as arrived.
	VisitableBefore = 60 * time.Minute
)

// transitions is the whole lifecycle; requested → no_show and any → visited are further limited by MarkNoShow and MarkVisited.
var transitions = map[dto.ReservationStatus][]dto.ReservationStatus{
	dto.ReservationStatusRequested: {dto.ReservationStatusConfirmed, dto.ReservationStatusDeclined, dto.ReservationStatusCancelled, dto.ReservationStatusNoShow, dto.ReservationStatusVisited},
	dto.ReservationStatusConfirmed: {dto.ReservationStatusVisited, dto.ReservationStatusCancelled, dto.ReservationStatusNoShow},
	dto.ReservationStatusVisited:   {dto.ReservationStatusNoShow},
	dto.ReservationStatusNoShow:    {dto.ReservationStatusVisited},
}

type Aggregate struct {
	id                string
	contactID         string
	contactPhone      *string
	contactIdentities []dto.ChannelIdentity
	name              string
	partySize         int
	startsAt          time.Time
	notes             *string
	source            dto.ReservationSource
	status            dto.ReservationStatus
	pendingReason     *dto.ReservationPendingReason
	declineReason     *string
	cancelledBy       *dto.ReservationCancelledBy
	visitedAt         *time.Time
	origin            dto.Origin
	createdAt         time.Time
	updatedAt         time.Time
}

// NewFromCreateRequest validates a new reservation. A WhatsApp request is stored as decided (requested
// when decided is zero); anything staff enter is already confirmed.
// phone is the contact's, "" when it has none.
func NewFromCreateRequest(req *dto.CreateReservationRequest, contactID, phone string, origin dto.Origin, decided Decision, now time.Time) (*Aggregate, error) {
	name, err := validateName(req.Name)
	if err != nil {
		return nil, err
	}
	if req.PartySize < minPartySize || req.PartySize > maxPartySize {
		return nil, &domainError.ValidationError{Field: "party_size", Reason: "must be between 1 and 50"}
	}
	startsAt, err := validateStartsAt(req.StartsAt, now)
	if err != nil {
		return nil, err
	}
	notes, err := validateNotes(req.Notes)
	if err != nil {
		return nil, err
	}
	status, pendingReason, err := initialStatus(req.Source, decided)
	if err != nil {
		return nil, err
	}
	var contactPhone *string
	if phone != "" {
		contactPhone = &phone
	}
	return &Aggregate{
		id:            uuid.Must(uuid.NewV7()).String(),
		contactID:     contactID,
		contactPhone:  contactPhone,
		name:          name,
		partySize:     req.PartySize,
		startsAt:      startsAt,
		notes:         notes,
		source:        req.Source,
		status:        status,
		pendingReason: pendingReason,
		origin:        origin,
		createdAt:     now,
		updatedAt:     now,
	}, nil
}

// ValidateRequest checks the request's own fields before any contact is written for it.
func ValidateRequest(req *dto.CreateReservationRequest, now time.Time) error {
	_, err := NewFromCreateRequest(req, "", "", dto.Origin{}, Decision{}, now)
	return err
}

func FromDTO(r *dto.Reservation) *Aggregate {
	return &Aggregate{
		id:                r.ID,
		contactID:         r.ContactID,
		contactPhone:      r.ContactPhone,
		contactIdentities: r.ContactIdentities,
		name:              r.Name,
		partySize:         r.PartySize,
		startsAt:          r.StartsAt,
		notes:             r.Notes,
		source:            r.Source,
		status:            r.Status,
		pendingReason:     r.PendingReason,
		declineReason:     r.DeclineReason,
		cancelledBy:       r.CancelledBy,
		visitedAt:         r.VisitedAt,
		origin:            r.Origin,
		createdAt:         r.CreatedAt,
		updatedAt:         r.UpdatedAt,
	}
}

func (a *Aggregate) Confirm(now time.Time) error {
	return a.moveTo(dto.ReservationStatusConfirmed, now)
}

func (a *Aggregate) Decline(reason *string, now time.Time) error {
	cleaned := trimmedOrNil(reason)
	if cleaned != nil && utf8.RuneCountInString(*cleaned) > maxDeclineReasonLength {
		return &domainError.ValidationError{Field: "reason", Reason: "must be at most 255 characters"}
	}
	if err := a.moveTo(dto.ReservationStatusDeclined, now); err != nil {
		return err
	}
	a.declineReason = cleaned
	return nil
}

func (a *Aggregate) Cancel(by dto.ReservationCancelledBy, now time.Time) error {
	if err := a.moveTo(dto.ReservationStatusCancelled, now); err != nil {
		return err
	}
	a.cancelledBy = &by
	return nil
}

// GuestIsNotified: a change made once the reservation's time has come is not messaged; it would
// tell the guest about a booking already over.
func (a *Aggregate) GuestIsNotified(now time.Time) bool {
	return a.startsAt.After(now)
}

// CustomerMayCancel: only a pending or confirmed reservation that has not started yet.
func (a *Aggregate) CustomerMayCancel(now time.Time) bool {
	return (a.status == dto.ReservationStatusRequested || a.status == dto.ReservationStatusConfirmed) && a.startsAt.After(now)
}

// MarkNoShow also corrects a mistaken visit. A request nobody answered can be closed as a no-show
// once its time has come.
func (a *Aggregate) MarkNoShow(now time.Time) error {
	if a.status == dto.ReservationStatusRequested && a.startsAt.After(now) {
		return &domainError.ReservationTransitionError{From: string(a.status), To: string(dto.ReservationStatusNoShow)}
	}
	return a.moveTo(dto.ReservationStatusNoShow, now)
}

// MarkVisited is staff saying the guest came: from VisitableBefore its start, and to correct a no-show.
func (a *Aggregate) MarkVisited(now time.Time) error {
	if now.Before(a.startsAt.Add(-VisitableBefore)) {
		return &domainError.ReservationTransitionError{From: string(a.status), To: string(dto.ReservationStatusVisited)}
	}
	if err := a.moveTo(dto.ReservationStatusVisited, now); err != nil {
		return err
	}
	a.visitedAt = &now
	return nil
}

func (a *Aggregate) moveTo(to dto.ReservationStatus, now time.Time) error {
	for _, allowed := range transitions[a.status] {
		if allowed == to {
			a.status = to
			a.updatedAt = now
			return nil
		}
	}
	return &domainError.ReservationTransitionError{From: string(a.status), To: string(to)}
}

func (a *Aggregate) ID() string {
	return a.id
}

func (a *Aggregate) Status() dto.ReservationStatus {
	return a.status
}

// BelongsTo never matches an empty identity; the phone, when given, is the only key compared, and
// a user id matches only together with its channel.
func (a *Aggregate) BelongsTo(who dto.CustomerIdentity) bool {
	if who.Phone != "" {
		return a.contactPhone != nil && *a.contactPhone == who.Phone
	}
	if who.Identity == nil || who.Identity.ID == "" {
		return false
	}
	for _, identity := range a.contactIdentities {
		if identity == *who.Identity {
			return true
		}
	}
	return false
}

func (a *Aggregate) ToDTO() *dto.Reservation {
	return &dto.Reservation{
		ID:                a.id,
		ContactID:         a.contactID,
		ContactPhone:      a.contactPhone,
		ContactIdentities: a.contactIdentities,
		Name:              a.name,
		PartySize:         a.partySize,
		StartsAt:          a.startsAt,
		Notes:             a.notes,
		Source:            a.source,
		Status:            a.status,
		PendingReason:     a.pendingReason,
		DeclineReason:     a.declineReason,
		CancelledBy:       a.cancelledBy,
		VisitedAt:         a.visitedAt,
		Origin:            a.origin,
		CreatedAt:         a.createdAt,
		UpdatedAt:         a.updatedAt,
	}
}

func initialStatus(source dto.ReservationSource, decided Decision) (dto.ReservationStatus, *dto.ReservationPendingReason, error) {
	switch source {
	case dto.ReservationSourceWhatsApp:
		if decided.Status == dto.ReservationStatusConfirmed {
			return dto.ReservationStatusConfirmed, nil, nil
		}
		return dto.ReservationStatusRequested, decided.PendingReason, nil
	case dto.ReservationSourcePhone, dto.ReservationSourceWalkIn, dto.ReservationSourceStaff:
		return dto.ReservationStatusConfirmed, nil, nil
	}
	return "", nil, &domainError.ValidationError{Field: "source", Reason: "must be whatsapp, phone, walk_in or staff"}
}

func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return "", &domainError.ValidationError{Field: "name", Reason: "is required and must be at most 100 characters"}
	}
	return name, nil
}

func validateStartsAt(raw string, now time.Time) (time.Time, error) {
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, &domainError.ValidationError{Field: "starts_at", Reason: "must be a date and time with offset (RFC 3339)"}
	}
	if !startsAt.After(now) {
		return time.Time{}, &domainError.ValidationError{Field: "starts_at", Reason: "must be in the future"}
	}
	if startsAt.After(now.AddDate(0, 0, maxDaysAhead)) {
		return time.Time{}, &domainError.ValidationError{Field: "starts_at", Reason: "must be at most 60 days ahead"}
	}
	return startsAt, nil
}

func validateNotes(raw *string) (*string, error) {
	notes := trimmedOrNil(raw)
	if notes != nil && utf8.RuneCountInString(*notes) > maxNotesLength {
		return nil, &domainError.ValidationError{Field: "notes", Reason: "must be at most 500 characters"}
	}
	return notes, nil
}

func trimmedOrNil(value *string) *string {
	if value == nil {
		return nil
	}
	t := strings.TrimSpace(*value)
	if t == "" {
		return nil
	}
	return &t
}
