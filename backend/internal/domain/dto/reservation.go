package dto

import "time"

type ReservationStatus string

const (
	ReservationStatusRequested ReservationStatus = "requested"
	ReservationStatusConfirmed ReservationStatus = "confirmed"
	ReservationStatusVisited   ReservationStatus = "visited"
	ReservationStatusDeclined  ReservationStatus = "declined"
	ReservationStatusCancelled ReservationStatus = "cancelled"
	ReservationStatusNoShow    ReservationStatus = "no_show"
)

type ReservationSource string

const (
	ReservationSourceAgent ReservationSource = "agent"
	// ReservationSourceLegacyWhatsApp is the pre-channel name of agent; accepted on input for one release.
	ReservationSourceLegacyWhatsApp ReservationSource = "whatsapp"
	ReservationSourcePhone          ReservationSource = "phone"
	ReservationSourceWalkIn         ReservationSource = "walk_in"
	ReservationSourceStaff          ReservationSource = "staff"
)

func NormalizeReservationSource(s ReservationSource) ReservationSource {
	if s == ReservationSourceLegacyWhatsApp {
		return ReservationSourceAgent
	}
	return s
}

type ReservationCancelledBy string

const (
	CancelledByCustomer ReservationCancelledBy = "customer"
	CancelledByStaff    ReservationCancelledBy = "staff"
)

// ReservationPendingReason names the first auto-confirm rule an agent request failed.
type ReservationPendingReason string

const (
	PendingReasonDisabled        ReservationPendingReason = "disabled"
	PendingReasonPartySize       ReservationPendingReason = "party_size"
	PendingReasonNotice          ReservationPendingReason = "notice"
	PendingReasonOutsideSchedule ReservationPendingReason = "outside_schedule" // set only before reservation-hours; kept so old rows read back
	PendingReasonDailyCap        ReservationPendingReason = "daily_cap"
)

// ReservationSettings is the auto-confirm policy for the agent's requests. An empty schedule means any time.
type ReservationSettings struct {
	AutoConfirmEnabled bool            `json:"auto_confirm_enabled"`
	MaxPartySize       int             `json:"max_party_size"`
	MinNoticeMinutes   int             `json:"min_notice_minutes"`
	DailyGuestCap      *int            `json:"daily_guest_cap"`
	Schedule           []OpeningWindow `json:"schedule"`
}

// ReservationSettingsPatch: a nil field is left unchanged; Schedule replaces the whole schedule.
type ReservationSettingsPatch struct {
	AutoConfirmEnabled *bool            `json:"auto_confirm_enabled"`
	MaxPartySize       *int             `json:"max_party_size"`
	MinNoticeMinutes   *int             `json:"min_notice_minutes"`
	DailyGuestCap      *int             `json:"daily_guest_cap"`
	Schedule           *[]OpeningWindow `json:"schedule"`
}

// ReservationHours is what the agent and the staff form read: the schedule in the organization's timezone.
type ReservationHours struct {
	Timezone string          `json:"timezone"`
	Schedule []OpeningWindow `json:"schedule"`
}

type Reservation struct {
	ID        string `json:"id"`
	ContactID string `json:"contact_id"`
	// ContactPhone is nil for a guest without a phone.
	ContactPhone *string `json:"contact_phone"`
	// ContactIdentities are read for ownership checks and never sent to clients.
	ContactIdentities []ChannelIdentity `json:"-"`
	Name              string            `json:"name"`
	PartySize         int               `json:"party_size"`
	StartsAt          time.Time         `json:"starts_at"`
	Notes             *string           `json:"notes,omitempty"`
	Source            ReservationSource `json:"source"`
	Status            ReservationStatus `json:"status"`
	// PendingReason is set once, when a WhatsApp request is stored requested.
	PendingReason *ReservationPendingReason `json:"pending_reason,omitempty"`
	DeclineReason *string                   `json:"decline_reason,omitempty"`
	CancelledBy   *ReservationCancelledBy   `json:"cancelled_by,omitempty"`
	VisitedAt     *time.Time                `json:"visited_at,omitempty"`
	Origin        Origin                    `json:"origin"`
	CreatedAt     time.Time                 `json:"created_at"`
	UpdatedAt     time.Time                 `json:"updated_at"`
}

// CreateReservationRequest: StartsAt is RFC 3339 with an offset, kept a string so a bad value
// is a validation error naming starts_at rather than an unreadable body.
// CustomerPhone is optional; a WhatsApp reservation needs it or a WhatsApp CustomerIdentity.
type CreateReservationRequest struct {
	CustomerPhone    string            `json:"customer_phone,omitempty"`
	CustomerIdentity *ChannelIdentity  `json:"customer_identity,omitempty"`
	Name             string            `json:"name"`
	PartySize        int               `json:"party_size"`
	StartsAt         string            `json:"starts_at"`
	Notes            *string           `json:"notes,omitempty"`
	Source           ReservationSource `json:"source"`
	Origin           *OriginRequest    `json:"origin,omitempty"`
}

type DeclineReservationRequest struct {
	Reason *string `json:"reason,omitempty"`
}

// CancelReservationRequest: CustomerPhone or CustomerIdentity is required when the caller cancels for a guest.
type CancelReservationRequest struct {
	CustomerPhone    *string          `json:"customer_phone,omitempty"`
	CustomerIdentity *ChannelIdentity `json:"customer_identity,omitempty"`
}

// ReservationListFilter: zero values mean no filter; From is inclusive and To exclusive on starts_at.
type ReservationListFilter struct {
	From      *time.Time
	To        *time.Time
	Statuses  []ReservationStatus
	Phone     string
	Identity  *ChannelIdentity
	ContactID string
}

// ReservationListQuery is the list endpoint's query: Date (YYYY-MM-DD, organization-local),
// or Phone (or IdentityChannel with IdentityID) with an optional From (RFC 3339), or From alone for
// every day from then on. None means today. Phone wins over the identity.
type ReservationListQuery struct {
	Date            string
	Status          string
	Phone           string
	IdentityChannel string
	IdentityID      string
	From            string
}

type ReservationListResponse struct {
	Reservations []*Reservation `json:"reservations"`
	Total        int            `json:"total"`
}
