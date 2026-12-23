package supportdocuments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/handler"
	"laguna-escondida/backend/internal/platform/postgres/migrations"
	"laguna-escondida/backend/internal/platform/postgres/repository"
	"laguna-escondida/backend/test/acceptance/testsupport"

	"github.com/gin-gonic/gin"
	migrate "github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Previous providers end to end against a migrated cloud database, over the same HTTP chain the
// cloud serves (JWT auth, support-documents:create, DB session). Opt-in like the other suites:
//
//	DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/supportdocuments/...

const cloudDBName = "laguna_accept_support_documents"

var (
	cloudGDB    *gorm.DB
	pgContainer *testsupport.PostgresContainer
)

func gateEnabled() bool { return os.Getenv("RUN_ACCEPTANCE_TESTS") == "true" }

func TestMain(m *testing.M) {
	if !gateEnabled() {
		os.Exit(m.Run())
	}
	if err := provision(); err != nil {
		fmt.Fprintln(os.Stderr, "acceptance DB provisioning failed:", err)
		fmt.Fprintln(os.Stderr, "start Docker (testcontainers boots Postgres automatically), or set DB_HOST to point at an external Postgres.")
		os.Exit(1)
	}
	code := m.Run()
	if pgContainer != nil {
		_ = pgContainer.Terminate(context.Background())
	}
	os.Exit(code)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func provision() error {
	host, port := envOr("DB_HOST", ""), envOr("DB_PORT", "5432")
	user, password, sslmode := envOr("DB_USER", "postgres"), envOr("DB_PASSWORD", "postgres"), envOr("DB_SSLMODE", "disable")
	if host == "" {
		ctr, err := testsupport.StartPostgres(context.Background())
		if err != nil {
			return fmt.Errorf("boot postgres testcontainer: %w", err)
		}
		pgContainer = ctr
		host, port, user, password, sslmode = ctr.Host, ctr.Port, ctr.User, ctr.Password, ctr.SSLMode
	}
	dsn := func(db string) string {
		return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s", host, port, user, password, db, sslmode)
	}
	admin, err := gorm.Open(gormpg.Open(dsn("postgres")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		return err
	}
	if err = admin.Exec("DROP DATABASE IF EXISTS " + cloudDBName + " WITH (FORCE)").Error; err != nil {
		return err
	}
	if err = admin.Exec("CREATE DATABASE " + cloudDBName).Error; err != nil {
		return err
	}
	if sqlDB, dbErr := admin.DB(); dbErr == nil {
		_ = sqlDB.Close()
	}
	m, err := testsupport.NewMigrator(migrations.Cloud, fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s", user, password, host, port, cloudDBName, sslmode))
	if err != nil {
		return err
	}
	if err = m.Up(); err != nil && err != migrate.ErrNoChange {
		return err
	}
	_, _ = m.Close()
	cloudGDB, err = gorm.Open(gormpg.Open(dsn(cloudDBName)), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	return err
}

type rig struct {
	t      *testing.T
	router *gin.Engine
	jwt    *service.JWTService
	orgA   string
	orgB   string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	if !gateEnabled() {
		t.Skip("Skipping acceptance test. Set RUN_ACCEPTANCE_TESTS=true to run (needs Docker or DB_HOST).")
	}
	r := &rig{t: t, jwt: service.NewJWTService("test-secret", tenant.AnyOrganization()), orgA: uuid.NewString(), orgB: uuid.NewString()}
	for _, org := range []string{r.orgA, r.orgB} {
		require.NoError(t, cloudGDB.Exec(`INSERT INTO organizations (id, name, slug) VALUES (?, ?, ?)`, org, "Org "+org[:8], "org-"+org[:8]).Error)
	}

	repo := repository.NewSupportDocumentRepository(cloudGDB, nil)
	h := handler.NewSupportDocumentHandler(service.NewSupportDocumentService(nil, repo, nil), nil)
	gin.SetMode(gin.TestMode)
	r.router = gin.New()
	r.router.Use(handler.DBSessionMiddleware(cloudGDB))
	r.router.GET("/api/support-documents/providers", handler.JWTAuthMiddleware(r.jwt), handler.RequirePermission(permissions.SupportDocumentsCreate), h.ListSupportDocumentProvidersHandler)
	return r
}

func (r *rig) get(orgID string) *httptest.ResponseRecorder {
	r.t.Helper()
	token, err := r.jwt.GenerateToken(uuid.NewString(), orgID, "admin", []int{permissions.RoleAdmin})
	require.NoError(r.t, err)
	req := httptest.NewRequest(http.MethodGet, "/api/support-documents/providers", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.router.ServeHTTP(rec, req)
	return rec
}

func (r *rig) providers(orgID string) []dto.Provider {
	r.t.Helper()
	rec := r.get(orgID)
	require.Equal(r.t, http.StatusOK, rec.Code, rec.Body.String())
	var res dto.SupportDocumentProvidersResponse
	require.NoError(r.t, json.Unmarshal(rec.Body.Bytes(), &res))
	return res.Providers
}

func (r *rig) seed(orgID string, provider dto.Provider, createdAt time.Time, deletedAt *time.Time) {
	r.t.Helper()
	require.NoError(r.t, cloudGDB.Exec(`INSERT INTO support_documents
		(organization_id, provider_document_number, provider_document_type, provider_name, provider_email,
		 total_amount, vat, ico, tip, created_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, 0, 0, 0, 0, ?, ?)`,
		orgID, provider.DocumentNumber, string(provider.DocumentType), provider.Name, provider.Email, createdAt, deletedAt).Error)
}

var (
	october  = time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	november = time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)

	ana  = dto.Provider{DocumentNumber: "1020304", DocumentType: dto.DocumentTypeNationalIdentificationNumber, Name: "Ana Ruiz", Email: "ana@example.com"}
	luis = dto.Provider{DocumentNumber: "79555111", DocumentType: dto.DocumentTypeNationalIdentificationNumber, Name: "Luis Gómez", Email: "luis@example.com"}
)

func TestProviders_OrderedByLastUse(t *testing.T) {
	r := newRig(t)
	r.seed(r.orgA, ana, october, nil)
	r.seed(r.orgA, luis, november, nil)

	assert.Equal(t, []dto.Provider{luis, ana}, r.providers(r.orgA))
}

func TestProviders_Empty(t *testing.T) {
	r := newRig(t)

	rec := r.get(r.orgA)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"providers":[]}`, rec.Body.String())
}

func TestProviders_DeletedDocumentExcluded(t *testing.T) {
	r := newRig(t)
	r.seed(r.orgA, ana, october, &november)
	r.seed(r.orgA, luis, october, nil)

	assert.Equal(t, []dto.Provider{luis}, r.providers(r.orgA))
}

func TestProviders_LatestDataWins(t *testing.T) {
	r := newRig(t)
	updated := ana
	updated.Email = "ana.nueva@example.com"
	r.seed(r.orgA, updated, november, nil)
	r.seed(r.orgA, ana, october, nil)

	assert.Equal(t, []dto.Provider{updated}, r.providers(r.orgA))
}

func TestProviders_NumberPunctuationIgnored(t *testing.T) {
	r := newRig(t)
	for i, number := range []string{"1.020.304", "1 020 304", "1020-304"} {
		dotted := ana
		dotted.DocumentNumber = number
		r.seed(r.orgA, dotted, october.AddDate(0, 0, i), nil)
	}
	r.seed(r.orgA, ana, november, nil)

	assert.Equal(t, []dto.Provider{ana}, r.providers(r.orgA))
}

func TestProviders_TypeSeparates(t *testing.T) {
	r := newRig(t)
	nit := ana
	nit.DocumentType = dto.DocumentTypeNIT
	r.seed(r.orgA, ana, october, nil)
	r.seed(r.orgA, nit, november, nil)

	assert.Equal(t, []dto.Provider{nit, ana}, r.providers(r.orgA))
}

func TestProviders_CheckDigitSeparates(t *testing.T) {
	r := newRig(t)
	with := dto.Provider{DocumentNumber: "900123456-7", DocumentType: dto.DocumentTypeNIT, Name: "Leña S.A.S", Email: "lena@example.com"}
	without := with
	without.DocumentNumber = "900123456"
	r.seed(r.orgA, with, october, nil)
	r.seed(r.orgA, without, november, nil)

	assert.Equal(t, []dto.Provider{without, with}, r.providers(r.orgA))
}

func TestProviders_OtherOrganizationExcluded(t *testing.T) {
	r := newRig(t)
	r.seed(r.orgA, ana, october, nil)
	r.seed(r.orgB, luis, november, nil)

	assert.Equal(t, []dto.Provider{ana}, r.providers(r.orgA))
	assert.Equal(t, []dto.Provider{luis}, r.providers(r.orgB))
}
