package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/postgres/migrations"

	migrate "github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// These boot a throwaway Postgres with testcontainers and the full cloud migration set, so
// they need Docker and no local database. Run them with DB_HOST empty: a set DB_HOST means an
// external server is configured, and they skip.

var (
	notesDBOnce sync.Once
	notesDB     *Database
	notesDBErr  error
)

func newNotesTestDB(t *testing.T) *Database {
	t.Helper()
	if os.Getenv("DB_HOST") != "" {
		t.Skip("DB_HOST is set: run with DB_HOST= to boot the testcontainers database")
	}
	notesDBOnce.Do(func() { notesDB, notesDBErr = startNotesDB(context.Background()) })
	if notesDBErr != nil {
		t.Skipf("testcontainers Postgres unavailable (is Docker running?): %v", notesDBErr)
	}
	return notesDB
}

// The acceptance suites' testsupport imports this package, so the container is booted here.
func startNotesDB(ctx context.Context) (*Database, error) {
	ctr, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(90*time.Second),
		),
	)
	if err != nil {
		return nil, err
	}
	host, err := ctr.Host(ctx)
	if err != nil {
		return nil, err
	}
	port, err := ctr.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return nil, err
	}

	source, err := iofs.New(migrations.Cloud, ".")
	if err != nil {
		return nil, err
	}
	m, err := migrate.NewWithSourceInstance("iofs", source,
		fmt.Sprintf("postgres://postgres:postgres@%s:%s/postgres?sslmode=disable", host, port.Port()))
	if err != nil {
		return nil, err
	}
	if err = m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return nil, err
	}
	_, _ = m.Close()

	return NewDatabase(fmt.Sprintf("host=%s port=%s user=postgres password=postgres dbname=postgres sslmode=disable", host, port.Port()))
}

type notesRig struct {
	db     *Database
	repo   ports.InvoiceNoteRepository
	org    string
	ctx    context.Context
	userID string
}

func newNotesRig(t *testing.T) *notesRig {
	t.Helper()
	db := newNotesTestDB(t)
	org := seedOrganization(t, db)
	ctx := tenant.WithOrg(context.Background(), org)
	user := &dto.User{ID: uuid.NewString(), Username: "notes-" + org[:8], Name: "Notes", Password: "x", Active: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	require.NoError(t, NewUserRepository(db.DB).Create(ctx, user))
	return &notesRig{db: db, repo: NewInvoiceNoteRepository(db.DB), org: org, ctx: ctx, userID: user.ID}
}

func (r *notesRig) seedBill(t *testing.T, ctx context.Context, payAmount int64, tascode string) string {
	t.Helper()
	id := uuid.NewString()
	cufe := "cufe-" + id[:8]
	model := &billModel{
		ID:          id,
		TotalAmount: decimal.NewFromInt(payAmount),
		PayAmount:   decimal.NewFromInt(payAmount),
		VAT:         decimal.NewFromInt(7),
		ICO:         decimal.NewFromInt(9),
		Tip:         decimal.Zero,
		CUFE:        &cufe,
	}
	if tascode != "" {
		model.Tascode = &tascode
	}
	require.NoError(t, r.db.DB.WithContext(ctx).Create(model).Error)
	return id
}

func (r *notesRig) newNote(billID string, kind dto.InvoiceNoteKind, code, pay int64, lines ...dto.InvoiceNoteLine) *dto.InvoiceNote {
	var discrepancy *int
	if kind != dto.InvoiceNoteKindVoid {
		c := int(code)
		discrepancy = &c
	}
	if lines == nil {
		lines = []dto.InvoiceNoteLine{}
	}
	return &dto.InvoiceNote{
		ID:              uuid.NewString(),
		BillID:          billID,
		Kind:            kind,
		DiscrepancyCode: discrepancy,
		Reason:          "motivo de prueba",
		Prefix:          "NCR",
		Status:          dto.InvoiceNoteStatusPending,
		PayAmount:       decimal.NewFromInt(pay),
		Lines:           lines,
		CreatedBy:       r.userID,
	}
}

func issued(tascode string) func(context.Context) (*dto.IssuedInvoiceNote, error) {
	return func(context.Context) (*dto.IssuedInvoiceNote, error) {
		return &dto.IssuedInvoiceNote{Tascode: tascode, DocumentNumber: "NCR-0000001", CUDE: "cude-" + tascode}, nil
	}
}

func allow(*dto.InvoiceForNotes, *dto.InvoiceNoteLedger) error { return nil }

func sourced(index, quantity int) dto.InvoiceNoteLine {
	return dto.InvoiceNoteLine{SourceLine: &index, Description: "Plato", Quantity: quantity}
}

func (r *notesRig) create(t *testing.T, note *dto.InvoiceNote) {
	t.Helper()
	require.NoError(t, r.repo.CreateLocked(r.ctx, note, allow, issued("tas-"+note.ID[:8])))
}

func TestInvoiceNoteRepository_CreateLocked_StoresIssuedNote(t *testing.T) {
	rig := newNotesRig(t)
	billID := rig.seedBill(t, rig.ctx, 100000, "tas-bill")
	note := rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 30000, sourced(0, 1))

	require.NoError(t, rig.repo.CreateLocked(rig.ctx, note, allow, issued("tas-note-1")))

	stored, err := rig.repo.FindByID(rig.ctx, note.ID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, "tas-note-1", stored.Tascode)
	assert.Equal(t, "NCR-0000001", stored.DocumentNumber)
	assert.Equal(t, "cude-tas-note-1", stored.CUDE)
	assert.Equal(t, dto.InvoiceNoteStatusPending, stored.Status)
	assert.Equal(t, dto.InvoiceNoteKindCredit, stored.Kind)
	assert.True(t, stored.PayAmount.Equal(decimal.NewFromInt(30000)))
	require.Len(t, stored.Lines, 1)
	assert.Equal(t, 0, *stored.Lines[0].SourceLine)
	assert.Equal(t, rig.userID, stored.CreatedBy)
}

func TestInvoiceNoteRepository_CreateLocked_IssueErrorStoresNothing(t *testing.T) {
	rig := newNotesRig(t)
	billID := rig.seedBill(t, rig.ctx, 100000, "tas-bill")
	note := rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 30000)
	providerErr := &domainError.ProviderError{Text: "rango no activo"}

	err := rig.repo.CreateLocked(rig.ctx, note, allow, func(context.Context) (*dto.IssuedInvoiceNote, error) {
		return nil, providerErr
	})

	require.ErrorIs(t, err, providerErr)
	stored, findErr := rig.repo.FindByID(rig.ctx, note.ID)
	require.NoError(t, findErr)
	assert.Nil(t, stored)
}

func TestInvoiceNoteRepository_CreateLocked_GuardErrorStoresNothing(t *testing.T) {
	rig := newNotesRig(t)
	billID := rig.seedBill(t, rig.ctx, 100000, "tas-bill")
	note := rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 30000)
	called := false

	err := rig.repo.CreateLocked(rig.ctx, note,
		func(*dto.InvoiceForNotes, *dto.InvoiceNoteLedger) error { return domainError.ErrCreditExceedsInvoice },
		func(context.Context) (*dto.IssuedInvoiceNote, error) {
			called = true
			return &dto.IssuedInvoiceNote{}, nil
		})

	require.ErrorIs(t, err, domainError.ErrCreditExceedsInvoice)
	assert.False(t, called, "the provider is never called after a refusing guard")
	stored, findErr := rig.repo.FindByID(rig.ctx, note.ID)
	require.NoError(t, findErr)
	assert.Nil(t, stored)
}

func TestInvoiceNoteRepository_OtherOrganizationBill(t *testing.T) {
	rig := newNotesRig(t)
	orgB := seedOrganization(t, rig.db)
	billB := rig.seedBill(t, tenant.WithOrg(context.Background(), orgB), 100000, "tas-b")
	note := rig.newNote(billB, dto.InvoiceNoteKindCredit, 1, 1000)
	called := false

	_, _, err := rig.repo.GetInvoiceForNotes(rig.ctx, billB)
	assert.ErrorIs(t, err, domainError.ErrInvoiceNotFound)

	err = rig.repo.CreateLocked(rig.ctx, note,
		func(*dto.InvoiceForNotes, *dto.InvoiceNoteLedger) error { called = true; return nil },
		func(context.Context) (*dto.IssuedInvoiceNote, error) {
			called = true
			return &dto.IssuedInvoiceNote{}, nil
		})
	assert.ErrorIs(t, err, domainError.ErrInvoiceNotFound)
	assert.False(t, called)

	stored, findErr := rig.repo.FindByID(rig.ctx, note.ID)
	require.NoError(t, findErr)
	assert.Nil(t, stored)
}

func TestInvoiceNoteRepository_Ledger(t *testing.T) {
	rig := newNotesRig(t)

	t.Run("credits, rejected excluded and credited quantity per line", func(t *testing.T) {
		billID := rig.seedBill(t, rig.ctx, 100000, "tas-1")
		rig.create(t, rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 30000, sourced(0, 1)))
		rig.create(t, rig.newNote(billID, dto.InvoiceNoteKindCredit, 3, 20000, sourced(0, 2), sourced(1, 1)))
		rejected := rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 10000, sourced(1, 5))
		rig.create(t, rejected)
		require.NoError(t, rig.repo.MarkRejected(rig.ctx, rejected.ID, "rechazada"))

		bill, ledger, err := rig.repo.GetInvoiceForNotes(rig.ctx, billID)
		require.NoError(t, err)
		assert.Equal(t, "tas-1", bill.Tascode)
		assert.True(t, bill.PayAmount.Equal(decimal.NewFromInt(100000)))
		assert.True(t, ledger.CreditedAmount.Equal(decimal.NewFromInt(50000)), "got %s", ledger.CreditedAmount)
		assert.False(t, ledger.Voided)
		assert.Equal(t, map[int]int{0: 3, 1: 1}, ledger.CreditedQuantity)
		assert.True(t, bill.CreditedAmount.Equal(decimal.NewFromInt(50000)))
		assert.True(t, bill.RemainingCredit.Equal(decimal.NewFromInt(50000)))
	})

	t.Run("a void counts and voids the invoice", func(t *testing.T) {
		billID := rig.seedBill(t, rig.ctx, 80000, "tas-2")
		rig.create(t, rig.newNote(billID, dto.InvoiceNoteKindVoid, 0, 80000))

		_, ledger, err := rig.repo.GetInvoiceForNotes(rig.ctx, billID)
		require.NoError(t, err)
		assert.True(t, ledger.CreditedAmount.Equal(decimal.NewFromInt(80000)))
		assert.True(t, ledger.Voided)
	})

	t.Run("a credit with concept 2 voids the invoice", func(t *testing.T) {
		billID := rig.seedBill(t, rig.ctx, 60000, "tas-3")
		rig.create(t, rig.newNote(billID, dto.InvoiceNoteKindCredit, 2, 60000))

		_, ledger, err := rig.repo.GetInvoiceForNotes(rig.ctx, billID)
		require.NoError(t, err)
		assert.True(t, ledger.Voided)
	})

	t.Run("debit notes are not credits", func(t *testing.T) {
		billID := rig.seedBill(t, rig.ctx, 60000, "tas-4")
		rig.create(t, rig.newNote(billID, dto.InvoiceNoteKindDebit, 1, 5000))

		_, ledger, err := rig.repo.GetInvoiceForNotes(rig.ctx, billID)
		require.NoError(t, err)
		assert.True(t, ledger.CreditedAmount.IsZero())
	})

	t.Run("a bill without tascode has an empty one", func(t *testing.T) {
		billID := rig.seedBill(t, rig.ctx, 1000, "")

		bill, _, err := rig.repo.GetInvoiceForNotes(rig.ctx, billID)
		require.NoError(t, err)
		assert.Equal(t, "", bill.Tascode)
	})
}

func TestInvoiceNoteRepository_ConcurrentCredits(t *testing.T) {
	rig := newNotesRig(t)
	billID := rig.seedBill(t, rig.ctx, 100000, "tas-race")

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			note := rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 60000)
			results[i] = rig.repo.CreateLocked(rig.ctx, note,
				func(bill *dto.InvoiceForNotes, ledger *dto.InvoiceNoteLedger) error {
					if ledger.CreditedAmount.Add(note.PayAmount).GreaterThan(bill.PayAmount) {
						return domainError.ErrCreditExceedsInvoice
					}
					return nil
				},
				func(context.Context) (*dto.IssuedInvoiceNote, error) {
					time.Sleep(300 * time.Millisecond)
					return &dto.IssuedInvoiceNote{Tascode: "tas-" + note.ID[:8]}, nil
				})
		}()
	}
	wg.Wait()

	succeeded, refused := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, domainError.ErrCreditExceedsInvoice):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, succeeded)
	assert.Equal(t, 1, refused)
}

func TestInvoiceNoteRepository_BillUnchanged(t *testing.T) {
	rig := newNotesRig(t)
	billID := rig.seedBill(t, rig.ctx, 100000, "tas-same")
	type amounts struct {
		PayAmount, VAT, ICO, TotalAmount decimal.Decimal
		UpdatedAt                        time.Time
	}
	read := func() amounts {
		var got amounts
		require.NoError(t, rig.db.DB.Raw("SELECT pay_amount, vat, ico, total_amount, updated_at FROM bills WHERE id = ?", billID).Scan(&got).Error)
		return got
	}
	before := read()

	rig.create(t, rig.newNote(billID, dto.InvoiceNoteKindCredit, 1, 30000))

	after := read()
	assert.True(t, before.PayAmount.Equal(after.PayAmount))
	assert.True(t, before.VAT.Equal(after.VAT))
	assert.True(t, before.ICO.Equal(after.ICO))
	assert.True(t, before.TotalAmount.Equal(after.TotalAmount))
	assert.True(t, before.UpdatedAt.Equal(after.UpdatedAt))
}

func TestInvoiceNoteRepository_ListPendingAndMark(t *testing.T) {
	rig := newNotesRig(t)
	billID := rig.seedBill(t, rig.ctx, 100000, "tas-list")
	base := time.Now().Add(-time.Hour)
	var notes []*dto.InvoiceNote
	for i := range 3 {
		note := rig.newNote(billID, dto.InvoiceNoteKindDebit, 1, int64(1000*(i+1)))
		note.CreatedAt = base.Add(time.Duration(i) * time.Minute)
		rig.create(t, note)
		notes = append(notes, note)
	}

	pending, err := rig.repo.ListPending(rig.ctx, 2)
	require.NoError(t, err)
	require.Len(t, pending, 2)
	assert.Equal(t, notes[0].ID, pending[0].ID, "oldest first")
	assert.Equal(t, notes[1].ID, pending[1].ID)

	require.NoError(t, rig.repo.MarkAccepted(rig.ctx, notes[0].ID, "https://example.com/n.pdf"))
	accepted, err := rig.repo.FindByID(rig.ctx, notes[0].ID)
	require.NoError(t, err)
	assert.Equal(t, dto.InvoiceNoteStatusAccepted, accepted.Status)
	require.NotNil(t, accepted.DocumentURL)
	assert.Equal(t, "https://example.com/n.pdf", *accepted.DocumentURL)

	require.NoError(t, rig.repo.MarkRejected(rig.ctx, notes[1].ID, "Rechazado por la DIAN"))
	rejected, err := rig.repo.FindByID(rig.ctx, notes[1].ID)
	require.NoError(t, err)
	assert.Equal(t, dto.InvoiceNoteStatusRejected, rejected.Status)
	require.NotNil(t, rejected.ProviderMessage)
	assert.Equal(t, "Rechazado por la DIAN", *rejected.ProviderMessage)

	require.NoError(t, rig.repo.UpdateStoragePaths(rig.ctx, notes[0].ID, "org/invoice_notes/a.pdf", "org/invoice_notes/a.xml"))
	withPaths, err := rig.repo.FindByID(rig.ctx, notes[0].ID)
	require.NoError(t, err)
	require.NotNil(t, withPaths.PDFStoragePath)
	require.NotNil(t, withPaths.XMLStoragePath)
	assert.Equal(t, "org/invoice_notes/a.pdf", *withPaths.PDFStoragePath)
	assert.Equal(t, "org/invoice_notes/a.xml", *withPaths.XMLStoragePath)

	left, err := rig.repo.ListPending(rig.ctx, 10)
	require.NoError(t, err)
	require.Len(t, left, 1)
	assert.Equal(t, notes[2].ID, left[0].ID)
}

func TestInvoiceNoteRepository_List(t *testing.T) {
	rig := newNotesRig(t)
	billA := rig.seedBill(t, rig.ctx, 100000, "tas-a")
	billB := rig.seedBill(t, rig.ctx, 100000, "tas-b")
	base := time.Now().Add(-time.Hour)
	for i, bill := range []string{billA, billA, billB} {
		note := rig.newNote(bill, dto.InvoiceNoteKindDebit, 1, 1000)
		note.CreatedAt = base.Add(time.Duration(i) * time.Minute)
		rig.create(t, note)
	}

	all, err := rig.repo.List(rig.ctx, dto.InvoiceNoteFilter{Page: 1, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, int64(3), all.TotalCount)
	assert.Len(t, all.Items, 2)
	assert.Equal(t, 1, all.Page)
	assert.Equal(t, 2, all.PageSize)

	forBill, err := rig.repo.List(rig.ctx, dto.InvoiceNoteFilter{BillID: billA, Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(2), forBill.TotalCount)
	assert.True(t, forBill.Items[0].CreatedAt.After(forBill.Items[1].CreatedAt), "newest first")

	other := seedOrganization(t, rig.db)
	empty, err := rig.repo.List(tenant.WithOrg(context.Background(), other), dto.InvoiceNoteFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Zero(t, empty.TotalCount)
}

func TestPendingInvoiceRepository_FindSubmittedPayloadByBillID(t *testing.T) {
	rig := newNotesRig(t)
	repo := NewPendingInvoiceRepository(rig.db.DB)
	billID := rig.seedBill(t, rig.ctx, 1000, "tas-p")
	seed := func(bill, status, payload string) {
		t.Helper()
		require.NoError(t, rig.db.DB.Exec(
			"INSERT INTO pending_invoices (id, organization_id, bill_id, payment_code, prefix, consecutive, request_payload, status) VALUES (?, ?, ?, 'cash', 'LAG', 1, ?::jsonb, ?)",
			uuid.NewString(), rig.org, bill, payload, status).Error)
	}

	got, err := repo.FindSubmittedPayloadByBillID(rig.ctx, billID)
	require.NoError(t, err)
	assert.Nil(t, got, "no row")

	seed(billID, string(dto.PendingInvoiceStatusPending), `{"Prefix":"pending"}`)
	got, err = repo.FindSubmittedPayloadByBillID(rig.ctx, billID)
	require.NoError(t, err)
	assert.Nil(t, got, "a row that was not submitted")

	seed(billID, string(dto.PendingInvoiceStatusSubmitted), `{"Prefix":"LAG"}`)
	got, err = repo.FindSubmittedPayloadByBillID(rig.ctx, billID)
	require.NoError(t, err)
	var decoded map[string]string
	require.NoError(t, json.Unmarshal(got, &decoded))
	assert.Equal(t, "LAG", decoded["Prefix"])

	other := seedOrganization(t, rig.db)
	got, err = repo.FindSubmittedPayloadByBillID(tenant.WithOrg(context.Background(), other), billID)
	require.NoError(t, err)
	assert.Nil(t, got, "another organization")
}
