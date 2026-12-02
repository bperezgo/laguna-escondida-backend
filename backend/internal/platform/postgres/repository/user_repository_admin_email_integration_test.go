package repository

import (
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserRepository_FirstAdminEmail_Integration(t *testing.T) {
	db := newApplierTestDB(t)
	repo := NewUserRepository(db.DB)
	orgID := seedIntegrationOrg(t, db)
	otherOrg := seedIntegrationOrg(t, db)
	t.Cleanup(func() {
		db.DB.Exec("DELETE FROM user_roles WHERE organization_id IN (?, ?)", orgID, otherOrg)
		db.DB.Exec("DELETE FROM users WHERE organization_id IN (?, ?)", orgID, otherOrg)
	})
	base := time.Now().UTC().Add(-time.Hour)
	seed := func(org, email string, role int, active bool, createdAt time.Time) {
		id := uuid.Must(uuid.NewV7()).String()
		require.NoError(t, db.DB.Exec(`INSERT INTO users (organization_id, id, username, password, name, email, active, created_at)
			VALUES (?, ?, ?, 'x', 'X', NULLIF(?, ''), ?, ?)`, org, id, "u-"+id[24:], email, active, createdAt).Error)
		require.NoError(t, db.DB.Exec(`INSERT INTO user_roles (user_id, role_id, organization_id, created_at) VALUES (?, ?, ?, ?)`,
			id, role, org, createdAt).Error)
	}
	ctx := tenant.WithOrg(t.Context(), orgID)

	_, found, err := repo.FirstAdminEmail(ctx)
	require.NoError(t, err)
	assert.False(t, found, "an organization with no admins has no email")

	seed(otherOrg, "other@example.com", permissions.RoleAdmin, true, base)
	seed(orgID, "", permissions.RoleAdmin, true, base.Add(time.Minute))
	seed(orgID, "inactive@example.com", permissions.RoleAdmin, false, base.Add(2*time.Minute))
	seed(orgID, "manager@example.com", permissions.RoleManager, true, base.Add(3*time.Minute))
	seed(orgID, "admin@example.com", permissions.RoleAdmin, true, base.Add(4*time.Minute))
	seed(orgID, "later-admin@example.com", permissions.RoleAdmin, true, base.Add(5*time.Minute))

	email, found, err := repo.FirstAdminEmail(ctx)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "admin@example.com", email, "the earliest active admin of the caller's org that has an email")

	_, _, err = repo.FirstAdminEmail(t.Context())
	assert.Error(t, err, "no organization in the context")
}
