package ports

import (
	"context"

	"laguna-escondida/backend/internal/domain/dto"
)

// ContactRepository stores the context's organization's contacts.
type ContactRepository interface {
	// Create stores the contact and its identities, and returns error.ErrContactAlreadyExists, storing
	// nothing, when its phone or an identity already has a contact.
	Create(ctx context.Context, contact *dto.Contact) error
	// Update writes the phone only where the stored one is missing, and adds the identities of channels
	// the stored contact has none for; a stored phone or identity never changes.
	Update(ctx context.Context, contact *dto.Contact) error
	// FindByPhone, FindByIdentity and FindByID return error.ErrContactNotFound when there is none.
	FindByPhone(ctx context.Context, phone string) (*dto.Contact, error)
	FindByIdentity(ctx context.Context, identity dto.ChannelIdentity) (*dto.Contact, error)
	FindByID(ctx context.Context, id string) (*dto.Contact, error)
	// List returns one page, most recently seen first, and the total matching.
	List(ctx context.Context, filter dto.ContactListFilter) ([]*dto.Contact, int, error)
}

// ContactRecorder keeps a contact per phone or channel user id up to date as reservations and agent orders arrive.
type ContactRecorder interface {
	Touch(ctx context.Context, touch dto.ContactTouch) (*dto.Contact, error)
}
