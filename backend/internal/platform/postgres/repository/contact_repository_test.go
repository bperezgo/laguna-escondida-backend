package repository

import (
	"context"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedContactOrg(t *testing.T, db *Database) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, db.DB.Exec("INSERT INTO organizations (id, name, slug) VALUES (?, ?, ?)", id, "Test org "+id, "org-"+id).Error)
	t.Cleanup(func() {
		db.DB.Exec("DELETE FROM contact_identities WHERE organization_id = ?", id)
		db.DB.Exec("DELETE FROM contacts WHERE organization_id = ?", id)
		db.DB.Exec("DELETE FROM organizations WHERE id = ?", id)
	})
	return id
}

func newTestContact(phone string, identities ...dto.ChannelIdentity) *dto.Contact {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return &dto.Contact{
		ID: uuid.Must(uuid.NewV7()).String(), Phone: phone, Identities: identities,
		FirstSeenAt: now, LastSeenAt: now, CreatedAt: now, UpdatedAt: now,
	}
}

// The previous release reads phone into a plain string; a rollback relies on NULL scanning as "".
func TestContactRepository_NullPhoneScansEmpty(t *testing.T) {
	db := newApplierTestDB(t)
	orgID := seedContactOrg(t, db)
	id := uuid.NewString()
	require.NoError(t, db.DB.Exec(
		"INSERT INTO contacts (id, organization_id, phone, first_seen_at, last_seen_at) VALUES (?, ?, NULL, now(), now())", id, orgID,
	).Error)

	var legacy struct {
		ID    string `gorm:"column:id"`
		Phone string `gorm:"column:phone"`
	}
	require.NoError(t, db.DB.Table("contacts").Where("id = ?", id).Take(&legacy).Error)
	assert.Equal(t, "", legacy.Phone)

	got, err := NewContactRepository(db.DB).FindByID(tenant.WithOrg(context.Background(), orgID), id)
	require.NoError(t, err)
	assert.Equal(t, "", got.Phone)
	assert.Empty(t, got.Identities)
}

func TestContactRepository_Identities_Integration(t *testing.T) {
	db := newApplierTestDB(t)
	repo := NewContactRepository(db.DB)
	orgA := tenant.WithOrg(context.Background(), seedContactOrg(t, db))
	orgB := tenant.WithOrg(context.Background(), seedContactOrg(t, db))
	wa := dto.ChannelIdentity{Channel: dto.ChannelWhatsApp, ID: "CO.1708865504238704"}

	created := newTestContact("", wa)
	require.NoError(t, repo.Create(orgA, created))

	t.Run("found by identity", func(t *testing.T) {
		got, err := repo.FindByIdentity(orgA, wa)
		require.NoError(t, err)
		assert.Equal(t, created.ID, got.ID)
		assert.Equal(t, "", got.Phone)
		assert.Equal(t, []dto.ChannelIdentity{wa}, got.Identities)
	})
	t.Run("a conflicting create leaves no orphan contact", func(t *testing.T) {
		loser := newTestContact("", wa)
		assert.ErrorIs(t, repo.Create(orgA, loser), domainError.ErrContactAlreadyExists)
		_, err := repo.FindByID(orgA, loser.ID)
		assert.ErrorIs(t, err, domainError.ErrContactNotFound)
	})
	t.Run("other org cannot see it and may hold the same identity", func(t *testing.T) {
		_, err := repo.FindByIdentity(orgB, wa)
		require.ErrorIs(t, err, domainError.ErrContactNotFound)
		require.NoError(t, repo.Create(orgB, newTestContact("", wa)))
	})
	t.Run("the same id on another channel is another contact", func(t *testing.T) {
		messenger := dto.ChannelIdentity{Channel: dto.ChannelMessenger, ID: "6123456789012345"}
		instagram := dto.ChannelIdentity{Channel: dto.ChannelInstagram, ID: "6123456789012345"}
		require.NoError(t, repo.Create(orgA, newTestContact("", messenger)))
		_, err := repo.FindByIdentity(orgA, instagram)
		assert.ErrorIs(t, err, domainError.ErrContactNotFound)
		require.NoError(t, repo.Create(orgA, newTestContact("", instagram)))
	})
	t.Run("two phoneless contacts coexist", func(t *testing.T) {
		require.NoError(t, repo.Create(orgA, newTestContact("")))
		require.NoError(t, repo.Create(orgA, newTestContact("")))
	})
	t.Run("update fills a missing phone and never replaces a stored identity", func(t *testing.T) {
		filled := *created
		filled.Phone = "+573005551234"
		filled.Identities = []dto.ChannelIdentity{wa, {Channel: dto.ChannelTikTok, ID: "tt_1"}}
		require.NoError(t, repo.Update(orgA, &filled))
		got, err := repo.FindByIdentity(orgA, wa)
		require.NoError(t, err)
		assert.Equal(t, "+573005551234", got.Phone)
		assert.ElementsMatch(t, filled.Identities, got.Identities)

		changed := *created
		changed.Phone = "+573009999999"
		changed.Identities = []dto.ChannelIdentity{{Channel: dto.ChannelWhatsApp, ID: "CO.1869986527527817"}}
		require.NoError(t, repo.Update(orgA, &changed))
		got, err = repo.FindByID(orgA, created.ID)
		require.NoError(t, err)
		assert.Equal(t, "+573005551234", got.Phone)
		assert.ElementsMatch(t, filled.Identities, got.Identities)
	})
	t.Run("phone conflict still reported", func(t *testing.T) {
		assert.ErrorIs(t, repo.Create(orgA, newTestContact("+573005551234")), domainError.ErrContactAlreadyExists)
	})
	t.Run("list carries identities", func(t *testing.T) {
		contacts, _, err := repo.List(orgA, dto.ContactListFilter{Limit: 50})
		require.NoError(t, err)
		var found bool
		for _, c := range contacts {
			if c.ID == created.ID {
				found = true
				assert.Len(t, c.Identities, 2)
			}
		}
		assert.True(t, found)
	})
}
