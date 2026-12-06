package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"laguna-escondida/backend/internal/domain/aggregate/contact"
	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
)

const (
	defaultContactPageSize = 50
	maxContactPageSize     = 200
)

type ContactService struct {
	contacts     ports.ContactRepository
	reservations ports.ReservationRepository
}

func NewContactService(contacts ports.ContactRepository, reservations ports.ReservationRepository) *ContactService {
	return &ContactService{contacts: contacts, reservations: reservations}
}

// Touch creates the guest's contact or brings it up to date, matching the phone first, then the
// channel user id. A guest with neither always gets a new contact, so strangers never merge. Run it
// inside the caller's unit of work so the contact commits with the reservation or order that touched it.
func (s *ContactService) Touch(ctx context.Context, touch dto.ContactTouch) (*dto.Contact, error) {
	if touch.Phone == "" && touch.Identity == nil {
		created := contact.New(touch).ToDTO()
		if err := s.contacts.Create(ctx, created); err != nil {
			return nil, fmt.Errorf("create contact: %w", err)
		}
		return created, nil
	}
	existing, byPhone, err := s.find(ctx, touch)
	if errors.Is(err, domainError.ErrContactNotFound) {
		created := contact.New(touch).ToDTO()
		err = s.contacts.Create(ctx, created)
		if err == nil {
			return created, nil
		}
		if !errors.Is(err, domainError.ErrContactAlreadyExists) {
			return nil, fmt.Errorf("create contact: %w", err)
		}
		// Another request created it first: update that one instead.
		existing, byPhone, err = s.find(ctx, touch)
	}
	if err != nil {
		return nil, fmt.Errorf("find contact: %w", err)
	}
	aggregate := contact.FromDTO(existing)
	if byPhone && touch.Identity != nil && !aggregate.HasChannel(touch.Identity.Channel) {
		held, err := s.heldByOther(ctx, existing.ID, *touch.Identity)
		if err != nil {
			return nil, fmt.Errorf("find contact: %w", err)
		}
		if held {
			touch.Identity = nil
		}
	}
	aggregate.Touch(touch)
	updated := aggregate.ToDTO()
	if err := s.contacts.Update(ctx, updated); err != nil {
		return nil, fmt.Errorf("update contact: %w", err)
	}
	return updated, nil
}

// find reports whether the phone matched; a match by identity means the phone, if any, has no contact.
func (s *ContactService) find(ctx context.Context, touch dto.ContactTouch) (*dto.Contact, bool, error) {
	if touch.Phone != "" {
		found, err := s.contacts.FindByPhone(ctx, touch.Phone)
		if !errors.Is(err, domainError.ErrContactNotFound) {
			return found, true, err
		}
	}
	if touch.Identity != nil {
		found, err := s.contacts.FindByIdentity(ctx, *touch.Identity)
		return found, false, err
	}
	return nil, false, domainError.ErrContactNotFound
}

func (s *ContactService) heldByOther(ctx context.Context, contactID string, identity dto.ChannelIdentity) (bool, error) {
	holder, err := s.contacts.FindByIdentity(ctx, identity)
	if errors.Is(err, domainError.ErrContactNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return holder.ID != contactID, nil
}

func (s *ContactService) List(ctx context.Context, filter dto.ContactListFilter) (*dto.ContactListResponse, error) {
	filter.Search = strings.TrimSpace(filter.Search)
	if filter.Limit <= 0 {
		filter.Limit = defaultContactPageSize
	}
	if filter.Limit > maxContactPageSize {
		filter.Limit = maxContactPageSize
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	contacts, total, err := s.contacts.List(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("%w: list contacts: %w", domainError.ErrReservationOperation, err)
	}
	return &dto.ContactListResponse{Contacts: contacts, Total: total, Limit: filter.Limit, Offset: filter.Offset}, nil
}

// Get returns the contact with its reservations, newest first.
func (s *ContactService) Get(ctx context.Context, id string) (*dto.ContactDetail, error) {
	found, err := s.contacts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	reservations, err := s.reservations.List(ctx, dto.ReservationListFilter{ContactID: id})
	if err != nil {
		return nil, fmt.Errorf("%w: list contact reservations: %w", domainError.ErrReservationOperation, err)
	}
	for i, j := 0, len(reservations)-1; i < j; i, j = i+1, j-1 {
		reservations[i], reservations[j] = reservations[j], reservations[i]
	}
	if reservations == nil {
		reservations = []*dto.Reservation{}
	}
	return &dto.ContactDetail{Contact: *found, Reservations: reservations}, nil
}
