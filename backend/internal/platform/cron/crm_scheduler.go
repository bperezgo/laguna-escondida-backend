package cron

import (
	"context"
	"log/slog"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/go-co-op/gocron/v2"
)

// marketingDeliveryInterval is how often due events are looked for; the first retry waits 10s.
const marketingDeliveryInterval = 5 * time.Second

// CRMJobs are the cloud's CRM jobs; Delivery is nil while marketing events are off.
type CRMJobs struct {
	Delivery *service.MarketingEventDeliveryService
}

// CRMScheduler sends marketing events, once per organization.
type CRMScheduler struct {
	scheduler     gocron.Scheduler
	runner        *service.OrganizationRunner
	organizations ports.OrganizationRepository
	secrets       ports.MarketingEventSecrets
	jobs          CRMJobs
	logger        *slog.Logger
}

func NewCRMScheduler(
	runner *service.OrganizationRunner,
	organizations ports.OrganizationRepository,
	secrets ports.MarketingEventSecrets,
	jobs CRMJobs,
	logger *slog.Logger,
) (*CRMScheduler, error) {
	scheduler, err := gocron.NewScheduler()
	if err != nil {
		return nil, err
	}
	return &CRMScheduler{
		scheduler: scheduler, runner: runner, organizations: organizations, secrets: secrets, jobs: jobs,
		logger: logger,
	}, nil
}

func (s *CRMScheduler) Start() error {
	if err := s.registerJobs(); err != nil {
		return err
	}
	s.warnOrganizationsWithoutSecret(context.Background())
	s.scheduler.Start()
	s.logger.Info("CRM scheduler started")
	return nil
}

// Stop waits for running jobs, so a send in flight settles its row before the process exits.
func (s *CRMScheduler) Stop() error {
	s.logger.Info("Stopping CRM scheduler...")
	return s.scheduler.Shutdown()
}

func (s *CRMScheduler) registerJobs() error {
	if s.jobs.Delivery == nil {
		s.logger.Info("Marketing events disabled: set MARKETING_APP_EVENTS_URL to send them to marketing-app")
		return nil
	}
	if _, err := s.scheduler.NewJob(gocron.DurationJob(marketingDeliveryInterval), gocron.NewTask(s.deliverMarketingEventsJob),
		gocron.WithSingletonMode(gocron.LimitModeReschedule)); err != nil {
		s.logger.Error("Failed to register deliverMarketingEvents job", slog.Any("error", err))
		return err
	}
	s.logger.Info("Registered job: deliverMarketingEvents", slog.Duration("every", marketingDeliveryInterval))
	return nil
}

// warnOrganizationsWithoutSecret names each active organization whose events would be dropped.
func (s *CRMScheduler) warnOrganizationsWithoutSecret(ctx context.Context) {
	if s.jobs.Delivery == nil {
		return
	}
	orgs, err := s.organizations.List(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "Could not list organizations to check marketing event secrets", slog.Any("error", err))
		return
	}
	for _, org := range orgs {
		if org.Status != dto.OrganizationStatusActive {
			continue
		}
		_, configured, err := s.secrets.SecretFor(tenant.WithOrg(ctx, org.ID), org.ID)
		if err != nil {
			s.logger.ErrorContext(ctx, "Could not read an organization's marketing event signing secret",
				slog.String("organization_id", org.ID), slog.String("slug", org.Slug), slog.Any("error", err))
			continue
		}
		if !configured {
			s.logger.WarnContext(ctx, "Organization has no marketing event signing secret; its agent orders and reservations record no events until its admin generates one",
				slog.String("organization_id", org.ID), slog.String("slug", org.Slug))
		}
	}
}

func (s *CRMScheduler) deliverMarketingEventsJob() {
	s.forEachOrganization("deliverMarketingEvents", func(ctx context.Context) error {
		_, err := s.jobs.Delivery.DeliverDue(ctx)
		return err
	})
}

func (s *CRMScheduler) forEachOrganization(job string, fn func(ctx context.Context) error) {
	ctx := context.Background()
	failures, err := s.runner.ForEach(ctx, service.AllActiveOrganizations, fn)
	if err != nil {
		s.logger.ErrorContext(ctx, "Cron job "+job+" could not list organizations", slog.Any("error", err))
		return
	}
	for _, failure := range failures {
		s.logger.ErrorContext(ctx, "Cron job "+job+" failed",
			slog.String("organization_id", failure.OrganizationID), slog.Any("error", failure.Err))
	}
}
