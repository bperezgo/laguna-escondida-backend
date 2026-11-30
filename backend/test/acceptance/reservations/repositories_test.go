package reservations

import (
	"context"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/postgres"
	"laguna-escondida/backend/internal/platform/postgres/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReservationRepository_AStaleStatusChangesNothing(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	ctx := tenant.WithOrg(context.Background(), r.orgID)
	repo := repository.NewReservationRepository(cloudDB)
	reservation := c.staffReservation(r, "3005559876", "Luis", at(localDay(t, 1), 20, 0))

	current, err := repo.FindByID(ctx, reservation.ID)
	require.NoError(t, err)
	visitedAt := time.Now()
	current.Status, current.VisitedAt = dto.ReservationStatusVisited, &visitedAt
	require.NoError(t, repo.Update(ctx, current, dto.ReservationStatusConfirmed))

	assert.ErrorIs(t, repo.Update(ctx, current, dto.ReservationStatusConfirmed), domainError.ErrReservationTransition)
}

func TestMarketingEventOutbox_ClaimSettleAndOrgScope(t *testing.T) {
	newCloud(t)
	orgA, orgB := seedOrganization(t), seedOrganization(t)
	ctxA, ctxB := tenant.WithOrg(context.Background(), orgA), tenant.WithOrg(context.Background(), orgB)
	outbox := repository.NewMarketingEventOutboxRepository(cloudDB)
	uow := postgres.NewUnitOfWork(cloudDB)
	now := time.Now().UTC().Truncate(time.Microsecond)
	event := func() *dto.MarketingEvent {
		return &dto.MarketingEvent{EventID: uuid.NewString(), Type: dto.MarketingEventOrderPaid, Path: dto.MarketingEventsPathOrders,
			Body: []byte(`{"a":1}`), NextAttemptAt: now, CreatedAt: now}
	}

	kept, rolledBack := event(), event()
	require.NoError(t, uow.Do(ctxA, func(ctx context.Context) error { return outbox.Append(ctx, kept) }))
	_ = uow.Do(ctxA, func(ctx context.Context) error {
		require.NoError(t, outbox.Append(ctx, rolledBack))
		return assert.AnError
	})
	require.NoError(t, uow.Do(ctxB, func(ctx context.Context) error { return outbox.Append(ctx, event()) }))

	claimed, err := outbox.ClaimDue(ctxA, now, now.Add(2*time.Minute), 10)
	require.NoError(t, err)
	require.Len(t, claimed, 1, "the rolled-back row does not exist and org B's is not A's")
	assert.Equal(t, kept.EventID, claimed[0].EventID)
	assert.Equal(t, 1, claimed[0].Attempts)
	assert.Equal(t, `{"a":1}`, string(claimed[0].Body))

	again, err := outbox.ClaimDue(ctxA, now, now.Add(2*time.Minute), 10)
	require.NoError(t, err)
	assert.Empty(t, again, "leased until its next attempt")

	require.NoError(t, outbox.MarkFailed(ctxA, kept.EventID, dto.MarketingEventPending, now, "HTTP 503"))
	retried, err := outbox.ClaimDue(ctxA, now, now.Add(2*time.Minute), 10)
	require.NoError(t, err)
	require.Len(t, retried, 1)
	assert.Equal(t, 2, retried[0].Attempts)
	require.NoError(t, outbox.MarkSent(ctxA, kept.EventID, now))
	done, err := outbox.ClaimDue(ctxA, now.Add(time.Hour), now.Add(2*time.Hour), 10)
	require.NoError(t, err)
	assert.Empty(t, done, "sent is never sent again")
}

func TestMarketingEventOutbox_ConcurrentSendersSkipEachOthersRows(t *testing.T) {
	newCloud(t)
	org := seedOrganization(t)
	ctx := tenant.WithOrg(context.Background(), org)
	outbox := repository.NewMarketingEventOutboxRepository(cloudDB)
	now := time.Now().UTC()
	require.NoError(t, outbox.Append(ctx, &dto.MarketingEvent{EventID: uuid.NewString(), Type: dto.MarketingEventOrderPaid,
		Path: dto.MarketingEventsPathOrders, Body: []byte(`{}`), NextAttemptAt: now, CreatedAt: now}))

	holder := cloudDB.Begin()
	t.Cleanup(func() { holder.Rollback() })
	require.NoError(t, holder.Exec(`SELECT event_id FROM marketing_event_outbox WHERE organization_id = ? FOR UPDATE`, org).Error)

	claimed, err := outbox.ClaimDue(ctx, now, now.Add(time.Minute), 10)

	require.NoError(t, err)
	assert.Empty(t, claimed, "a row another sender holds is skipped, not waited on")
}
