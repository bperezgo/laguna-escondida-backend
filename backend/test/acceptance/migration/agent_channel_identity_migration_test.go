package migration

import (
	"context"
	"testing"

	"laguna-escondida/backend/internal/platform/postgres/migrations"
	"laguna-escondida/backend/test/acceptance/testsupport"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// Migration 000104 (agent-channel-identity): reservations and orders gain the origin channel and
// user id, the `whatsapp` source becomes `agent`, and the down refuses data it cannot represent.
//
//	DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/migration/ -run AgentChannelIdentity

const (
	preAgentChannelVersion = 103
	agentChannelVersion    = 104
)

type agentChannelEnv struct {
	m      *migrate.Migrate
	db     *gorm.DB
	orgID  string
	userID string
	close  func()
}

func newAgentChannelEnv(t *testing.T, dbName string) *agentChannelEnv {
	t.Helper()
	if !gateEnabled() {
		t.Skip("Skipping acceptance test. Set RUN_ACCEPTANCE_TESTS=true to run (needs Docker or DB_HOST).")
	}
	ctx := context.Background()
	base, container := resolveConn(t, ctx)
	recreateDatabase(t, base, dbName)
	m, err := testsupport.NewMigrator(migrations.Cloud, base.migrateURL(dbName))
	require.NoError(t, err, "open migrator")
	require.NoError(t, m.Migrate(preAgentChannelVersion))

	db := openGorm(t, base.gormDSN(dbName))
	env := &agentChannelEnv{m: m, db: db, orgID: uuid.NewString(), userID: uuid.NewString()}
	env.close = func() {
		closeGorm(db)
		_, _ = m.Close()
		if container != nil {
			_ = container.Terminate(ctx)
		}
	}
	require.NoError(t, db.Exec(`INSERT INTO organizations (id, name, slug, status, plan) VALUES (?, 'Org', ?, 'active', 'starter')`,
		env.orgID, "org-"+env.orgID).Error)
	require.NoError(t, db.Exec(`INSERT INTO users (id, organization_id, username, password, name) VALUES (?, ?, ?, 'x', 'Acceptance')`,
		env.userID, env.orgID, "u-"+env.userID).Error)
	return env
}

func (e *agentChannelEnv) contact(t *testing.T, phone *string, whatsappID string) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, e.db.Exec(`INSERT INTO contacts (id, organization_id, phone, first_seen_at, last_seen_at) VALUES (?, ?, ?, now(), now())`,
		id, e.orgID, phone).Error)
	if whatsappID != "" {
		require.NoError(t, e.db.Exec(`INSERT INTO contact_identities (id, organization_id, contact_id, channel, external_id) VALUES (?, ?, ?, 'whatsapp', ?)`,
			uuid.NewString(), e.orgID, id, whatsappID).Error)
	}
	return id
}

func (e *agentChannelEnv) reservation(t *testing.T, contactID, source string) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, e.db.Exec(
		`INSERT INTO reservations (id, organization_id, contact_id, name, party_size, starts_at, source, status) VALUES (?, ?, ?, 'Ana', 2, now(), ?, 'requested')`,
		id, e.orgID, contactID, source).Error)
	return id
}

func (e *agentChannelEnv) order(t *testing.T, orderType string, phone *string, channelID *string) string {
	t.Helper()
	id := uuid.NewString()
	require.NoError(t, e.db.Exec(
		`INSERT INTO open_bills (id, organization_id, temporal_identifier, total_amount, status, created_by, order_type, customer_phone, channel_id) VALUES (?, ?, ?, 0, 'created', ?, ?, ?, ?)`,
		id, e.orgID, uuid.NewString(), e.userID, orderType, phone, channelID).Error)
	return id
}

func strp(s string) *string { return &s }

func TestAgentChannelIdentityMigration_ReservationsBackfill(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_backfill")
	defer env.close()

	contactID := env.contact(t, strp("573001112233"), "573001112233")
	whatsapp := env.reservation(t, contactID, "whatsapp")
	phone := env.reservation(t, contactID, "phone")

	require.NoError(t, env.m.Migrate(agentChannelVersion))

	var row struct {
		Source        string
		OriginChannel *string
		OriginUserID  *string
	}
	require.NoError(t, env.db.Raw(`SELECT source, origin_channel, origin_user_id FROM reservations WHERE id = ?`, whatsapp).Scan(&row).Error)
	require.Equal(t, "agent", row.Source)
	require.NotNil(t, row.OriginChannel)
	require.Equal(t, "whatsapp", *row.OriginChannel)
	require.NotNil(t, row.OriginUserID)
	require.Equal(t, "573001112233", *row.OriginUserID)

	row.OriginChannel, row.OriginUserID = nil, nil
	require.NoError(t, env.db.Raw(`SELECT source, origin_channel, origin_user_id FROM reservations WHERE id = ?`, phone).Scan(&row).Error)
	require.Equal(t, "phone", row.Source)
	require.Nil(t, row.OriginChannel, "a non-agent reservation keeps no channel")
	require.Nil(t, row.OriginUserID)

	require.Error(t, env.db.Exec(`UPDATE reservations SET source = 'whatsapp' WHERE id = ?`, phone).Error, "the old source is gone")
}

func TestAgentChannelIdentityMigration_RulesRewritten(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_rules")
	defer env.close()

	channelID, ruleID := uuid.NewString(), uuid.NewString()
	require.NoError(t, env.db.Exec(`INSERT INTO notification_channels (id, organization_id, name, type, secret, secret_hint) VALUES (?, ?, 'Discord', 'discord', '\x00', 'x')`,
		channelID, env.orgID).Error)
	require.NoError(t, env.db.Exec(`INSERT INTO notification_rules (id, organization_id, channel_id, event, conditions, expires_after_minutes) VALUES (?, ?, ?, 'reservation.requested', '{"sources":["whatsapp","phone"]}', 10)`,
		ruleID, env.orgID, channelID).Error)

	require.NoError(t, env.m.Migrate(agentChannelVersion))

	var sources string
	require.NoError(t, env.db.Raw(`SELECT (conditions->'sources')::text FROM notification_rules WHERE id = ?`, ruleID).Scan(&sources).Error)
	require.JSONEq(t, `["agent","phone"]`, sources)
}

func TestAgentChannelIdentityMigration_AgentOrdersGetChannel(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_orders")
	defer env.close()

	agent := env.order(t, "takeaway", strp("573001112233"), strp("573001112233"))
	staff := env.order(t, "dine_in", nil, nil)

	require.NoError(t, env.m.Migrate(agentChannelVersion))

	var channel *string
	require.NoError(t, env.db.Raw(`SELECT origin_channel FROM open_bills WHERE id = ?`, agent).Scan(&channel).Error)
	require.NotNil(t, channel)
	require.Equal(t, "whatsapp", *channel)

	channel = nil
	require.NoError(t, env.db.Raw(`SELECT origin_channel FROM open_bills WHERE id = ?`, staff).Scan(&channel).Error)
	require.Nil(t, channel, "a staff order has no channel")
}

func TestAgentChannelIdentityMigration_DownRefusesPhonelessOrders(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_down_orders")
	defer env.close()

	require.NoError(t, env.m.Migrate(agentChannelVersion))
	contactID := env.contact(t, nil, "")
	id := uuid.NewString()
	require.NoError(t, env.db.Exec(
		`INSERT INTO open_bills (id, organization_id, temporal_identifier, total_amount, status, created_by, order_type, contact_id) VALUES (?, ?, ?, 0, 'created', ?, 'takeaway', ?)`,
		id, env.orgID, uuid.NewString(), env.userID, contactID).Error)

	err := env.m.Migrate(preAgentChannelVersion)
	require.Error(t, err)
	require.Contains(t, err.Error(), "orders without a phone exist")
}

func TestAgentChannelIdentityMigration_DownRefusesNonWhatsAppAgentReservations(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_down_resv")
	defer env.close()

	require.NoError(t, env.m.Migrate(agentChannelVersion))
	contactID := env.contact(t, nil, "")
	id := env.reservation(t, contactID, "agent")
	require.NoError(t, env.db.Exec(`UPDATE reservations SET origin_channel = 'instagram' WHERE id = ?`, id).Error)

	err := env.m.Migrate(preAgentChannelVersion)
	require.Error(t, err)
	require.Contains(t, err.Error(), "agent reservations from other channels exist")
}

func TestAgentChannelIdentityMigration_ReachableConstraint(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_reachable")
	defer env.close()

	require.NoError(t, env.m.Migrate(agentChannelVersion))

	err := env.db.Exec(
		`INSERT INTO open_bills (id, organization_id, temporal_identifier, total_amount, status, created_by, order_type) VALUES (?, ?, ?, 0, 'created', ?, 'takeaway')`,
		uuid.NewString(), env.orgID, uuid.NewString(), env.userID).Error
	require.Error(t, err)
	require.Contains(t, err.Error(), "chk_open_bills_reachable")
}

func TestAgentChannelIdentityMigration_DownReverses(t *testing.T) {
	env := newAgentChannelEnv(t, "laguna_accept_agent_channel_down_ok")
	defer env.close()

	contactID := env.contact(t, strp("573001112233"), "573001112233")
	id := env.reservation(t, contactID, "whatsapp")
	require.NoError(t, env.m.Migrate(agentChannelVersion))
	require.NoError(t, env.m.Migrate(preAgentChannelVersion))

	var source string
	require.NoError(t, env.db.Raw(`SELECT source FROM reservations WHERE id = ?`, id).Scan(&source).Error)
	require.Equal(t, "whatsapp", source)
	require.NoError(t, env.m.Migrate(agentChannelVersion), "and up again")
}
