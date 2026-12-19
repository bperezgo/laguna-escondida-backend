package error

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrContactNotFound           = errors.New("contact not found")
	ErrContactAlreadyExists      = errors.New("a contact with this phone already exists")
	ErrReservationNotFound       = errors.New("reservation not found")
	ErrReservationTransition     = errors.New("the reservation cannot move to that status")
	ErrReservationOperation      = errors.New("reservation operation failed")
	ErrMarketingEventRecordError = errors.New("marketing event could not be recorded")
	ErrOutsideReservationHours   = errors.New("outside reservation hours")
)

// ValidationError names the rejected field, e.g. party_size or feedback.review_url.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid %s: %s", e.Field, e.Reason)
}

// ReservationTransitionError says which move was refused, so a 409 can name both states.
type ReservationTransitionError struct {
	From string
	To   string
}

func (e *ReservationTransitionError) Error() string {
	return fmt.Sprintf("a %s reservation cannot become %s", e.From, e.To)
}

func (e *ReservationTransitionError) Unwrap() error {
	return ErrReservationTransition
}

// OutsideReservationHoursError: NextOpensAt is nil when no window opens within a week of the requested time.
type OutsideReservationHoursError struct{ NextOpensAt *time.Time }

func (e *OutsideReservationHoursError) Error() string {
	return "the reservation is outside the reservation hours"
}

func (e *OutsideReservationHoursError) Unwrap() error { return ErrOutsideReservationHours }
