package repository

import (
	"context"
	"fmt"
	"sync"
	"time"

	"laguna-escondida/backend/internal/domain/aggregate/product"
	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/platform/postgres"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SyncReferenceRepository is both sides of reference-data pull: the cloud reads changed
// rows (FindChanged*) and the edge upserts them (Upsert*). It reuses the per-entity GORM
// models, whose DeletedAt is a plain nullable column (not gorm.DeletedAt), so queries
// see soft-deleted rows and the explicit deleted_at filter controls visibility.
type SyncReferenceRepository struct {
	db *gorm.DB

	suppliers        schemaProbe
	availableToAgent schemaProbe
	photoKey         schemaProbe
}

// schemaProbe answers one schema question once per process: the schema only changes at boot,
// before the edge trim or after it, never while the box is serving.
type schemaProbe struct {
	mu      sync.Mutex
	known   bool
	present bool
}

func (p *schemaProbe) check(db *gorm.DB, query string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.known {
		if err := db.Raw(query).Scan(&p.present).Error; err != nil {
			return false, err
		}
		p.known = true
	}
	return p.present, nil
}

func NewSyncReferenceRepository(db *gorm.DB) *SyncReferenceRepository {
	return &SyncReferenceRepository{db: db}
}

// changedFilter matches rows whose update or soft-delete happened strictly after since.
func changedFilter(db *gorm.DB, since time.Time) *gorm.DB {
	return db.Where("updated_at > ? OR (deleted_at IS NOT NULL AND deleted_at > ?)", since, since).
		Order("updated_at ASC")
}

func (r *SyncReferenceRepository) FindChangedProducts(ctx context.Context, since time.Time) ([]dto.ProductSyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []productModel
	if err := changedFilter(db, since).Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query changed products: %w", err)
	}

	out := make([]dto.ProductSyncPayload, len(models))
	for i, m := range models {
		available := m.AvailableToAgent
		out[i] = dto.ProductSyncPayload{
			ID:                  m.ID,
			Name:                m.Name,
			Category:            m.Category,
			ProductType:         m.ProductType,
			UnitOfMeasure:       m.UnitOfMeasure,
			Version:             m.Version,
			UnitPrice:           m.UnitPrice,
			VAT:                 m.VAT,
			VATAmount:           m.VATAmount,
			ICO:                 m.ICO,
			ICOAmount:           m.ICOAmount,
			Description:         m.Description,
			SKU:                 m.SKU,
			TotalPriceWithTaxes: m.TotalPriceWithTaxes,
			CreatedAt:           m.CreatedAt,
			UpdatedAt:           m.UpdatedAt,
			DeletedAt:           m.DeletedAt,
			AvailableToAgent:    &available,
			PhotoKey:            m.PhotoKey,
		}
	}
	return out, nil
}

func (r *SyncReferenceRepository) FindChangedUsers(ctx context.Context, since time.Time) ([]dto.UserSyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []userModel
	if err = changedFilter(db, since).Where("api_key_managed = false").Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query changed users: %w", err)
	}

	userIDs := make([]string, len(models))
	for i, m := range models {
		userIDs[i] = m.ID
	}
	rolesByUser, err := r.roleIDsByUser(db, userIDs)
	if err != nil {
		return nil, err
	}

	out := make([]dto.UserSyncPayload, len(models))
	for i, m := range models {
		out[i] = dto.UserSyncPayload{
			ID:        m.ID,
			Username:  m.Username,
			Name:      m.Name,
			Password:  m.Password,
			RoleIDs:   rolesByUser[m.ID],
			CreatedAt: m.CreatedAt,
			UpdatedAt: m.UpdatedAt,
			DeletedAt: m.DeletedAt,
		}
	}
	return out, nil
}

// roleIDsByUser fetches the role assignments for the given users in one query and groups
// them by user id, so FindChangedUsers can attach each user's roles without an N+1.
func (r *SyncReferenceRepository) roleIDsByUser(db *gorm.DB, userIDs []string) (map[string][]int, error) {
	byUser := make(map[string][]int)
	if len(userIDs) == 0 {
		return byUser, nil
	}

	var rows []userRoleModel
	if err := db.Where("user_id IN ?", userIDs).
		Order("user_id, role_id").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("query user roles: %w", err)
	}
	for _, row := range rows {
		byUser[row.UserID] = append(byUser[row.UserID], row.RoleID)
	}
	return byUser, nil
}

func (r *SyncReferenceRepository) FindChangedSuppliers(ctx context.Context, since time.Time) ([]dto.SupplierSyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []supplierModel
	if err := changedFilter(db, since).Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query changed suppliers: %w", err)
	}

	out := make([]dto.SupplierSyncPayload, len(models))
	for i, m := range models {
		out[i] = dto.SupplierSyncPayload{
			ID:                   m.ID,
			Name:                 m.Name,
			IdentificationType:   m.IdentificationType,
			IdentificationNumber: m.IdentificationNumber,
			ContactName:          m.ContactName,
			Phone:                m.Phone,
			Email:                m.Email,
			Notes:                m.Notes,
			CreatedAt:            m.CreatedAt,
			UpdatedAt:            m.UpdatedAt,
			DeletedAt:            m.DeletedAt,
		}
	}
	return out, nil
}

func (r *SyncReferenceRepository) FindChangedProductResponsibilities(ctx context.Context, since time.Time) ([]dto.ProductResponsibilitySyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []productResponsibilityModel
	if err := changedFilter(db, since).Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query changed product responsibilities: %w", err)
	}

	out := make([]dto.ProductResponsibilitySyncPayload, len(models))
	for i, m := range models {
		out[i] = dto.ProductResponsibilitySyncPayload{
			ID:        m.ID,
			ProductID: m.ProductID,
			Area:      m.Area,
			Priority:  m.Priority,
			CreatedAt: m.CreatedAt,
			UpdatedAt: m.UpdatedAt,
			DeletedAt: m.DeletedAt,
		}
	}
	return out, nil
}

// FindChangedProductIngredients returns recipe rows updated after since. product_ingredients is
// hard-deleted (no deleted_at column), so the filter is updated_at only and deletions do not
// propagate via pull.
func (r *SyncReferenceRepository) FindChangedProductIngredients(ctx context.Context, since time.Time) ([]dto.ProductIngredientSyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []productIngredientModel
	if err := db.Where("updated_at > ?", since).Order("updated_at ASC").Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query changed product ingredients: %w", err)
	}

	out := make([]dto.ProductIngredientSyncPayload, len(models))
	for i, m := range models {
		out[i] = dto.ProductIngredientSyncPayload{
			ID:                  m.ID,
			CompositeProductID:  m.CompositeProductID,
			IngredientProductID: m.IngredientProductID,
			DefaultQuantity:     m.DefaultQuantity,
			CreatedAt:           m.CreatedAt,
			UpdatedAt:           m.UpdatedAt,
		}
	}
	return out, nil
}

func (r *SyncReferenceRepository) UpsertProductIngredients(ctx context.Context, ingredients []dto.ProductIngredientSyncPayload) error {
	if len(ingredients) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	models := make([]productIngredientModel, len(ingredients))
	for i, ing := range ingredients {
		models[i] = productIngredientModel{
			ID:                  ing.ID,
			CompositeProductID:  ing.CompositeProductID,
			IngredientProductID: ing.IngredientProductID,
			DefaultQuantity:     ing.DefaultQuantity,
			CreatedAt:           ing.CreatedAt,
			UpdatedAt:           ing.UpdatedAt,
		}
	}

	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		Where:   postgres.SameOrganization("product_ingredients"),
		DoUpdates: clause.AssignmentColumns([]string{
			"composite_product_id", "ingredient_product_id", "default_quantity", "updated_at",
		}),
	}).Create(&models).Error; err != nil {
		return fmt.Errorf("upsert product ingredients: %w", err)
	}
	return nil
}

func (r *SyncReferenceRepository) UpsertProducts(ctx context.Context, products []dto.ProductSyncPayload) error {
	if len(products) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	models := make([]productModel, len(products))
	for i, p := range products {
		models[i] = productModel{
			ID:                  p.ID,
			Name:                p.Name,
			Category:            p.Category,
			ProductType:         p.ProductType,
			UnitOfMeasure:       p.UnitOfMeasure,
			Version:             p.Version,
			UnitPrice:           p.UnitPrice,
			VAT:                 p.VAT,
			VATAmount:           p.VATAmount,
			ICO:                 p.ICO,
			ICOAmount:           p.ICOAmount,
			Description:         p.Description,
			SKU:                 p.SKU,
			TotalPriceWithTaxes: p.TotalPriceWithTaxes,
			CreatedAt:           p.CreatedAt,
			UpdatedAt:           p.UpdatedAt,
			DeletedAt:           p.DeletedAt,
			AvailableToAgent:    p.AvailableToAgent == nil || *p.AvailableToAgent,
			PhotoKey:            validPhotoKeyOrNil(p.PhotoKey),
		}
	}

	columns := []string{
		"name", "category", "product_type", "unit_of_measure", "version", "unit_price",
		"vat", "vat_amount", "ico", "ico_amount", "description", "sku",
		"total_price_with_taxes", "updated_at", "deleted_at",
	}
	hasFlag, err := r.availableToAgentColumnPresent(db)
	if err != nil {
		return err
	}
	// One Omit call: GORM replaces the omit list on each call instead of adding to it.
	var omit []string
	if hasFlag {
		columns = append(columns, "available_to_agent")
	} else {
		omit = append(omit, "available_to_agent")
	}
	hasPhotoKey, err := r.photoKeyColumnPresent(db)
	if err != nil {
		return err
	}
	if hasPhotoKey {
		columns = append(columns, "photo_key")
	} else {
		omit = append(omit, "photo_key")
	}
	query := db
	if len(omit) > 0 {
		query = query.Omit(omit...)
	}

	if err := query.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		Where:     postgres.SameOrganization("products"),
		DoUpdates: clause.AssignmentColumns(columns),
	}).Create(&models).Error; err != nil {
		return fmt.Errorf("upsert products: %w", err)
	}
	return nil
}

func (r *SyncReferenceRepository) UpsertUsers(ctx context.Context, users []dto.UserSyncPayload) error {
	if len(users) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	models := make([]userModel, len(users))
	for i, u := range users {
		models[i] = userModel{
			ID:        u.ID,
			Username:  u.Username,
			Name:      u.Name,
			Password:  u.Password,
			CreatedAt: u.CreatedAt,
			UpdatedAt: u.UpdatedAt,
			DeletedAt: u.DeletedAt,
		}
	}

	// Emails and the API-key marker never sync, and a box whose trim is blocked stays below the
	// migrations that add those columns.
	if err := db.Omit("email", "api_key_managed").Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		Where:   postgres.SameOrganization("users"),
		DoUpdates: clause.AssignmentColumns([]string{
			"username", "name", "password", "updated_at", "deleted_at",
		}),
	}).Create(&models).Error; err != nil {
		return fmt.Errorf("upsert users: %w", err)
	}

	return r.replaceUserRoles(db, users)
}

// replaceUserRoles rewrites the user_roles of every user in the batch to match the cloud
// snapshot: it clears the existing assignments for those users and reinserts the payload's
// RoleIDs. Replace (not insert-only) means a role removed in the cloud disappears on the
// edge too. Runs in the caller's pull transaction, so it commits with the user upsert.
func (r *SyncReferenceRepository) replaceUserRoles(db *gorm.DB, users []dto.UserSyncPayload) error {
	userIDs := make([]string, len(users))
	for i, u := range users {
		userIDs[i] = u.ID
	}

	if err := db.Where("user_id IN ?", userIDs).Delete(&userRoleModel{}).Error; err != nil {
		return fmt.Errorf("clear user roles: %w", err)
	}

	var assignments []userRoleModel
	for _, u := range users {
		for _, roleID := range u.RoleIDs {
			assignments = append(assignments, userRoleModel{UserID: u.ID, RoleID: roleID})
		}
	}
	if len(assignments) == 0 {
		return nil
	}
	if err := db.Create(&assignments).Error; err != nil {
		return fmt.Errorf("insert user roles: %w", err)
	}
	return nil
}

// UpsertSuppliers is a no-op on a trimmed box, which has no suppliers table: the cloud keeps
// sending them for boxes that haven't updated, and the rest of the pull must still apply.
func (r *SyncReferenceRepository) UpsertSuppliers(ctx context.Context, suppliers []dto.SupplierSyncPayload) error {
	if len(suppliers) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	present, err := r.suppliersTablePresent(db)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}

	models := make([]supplierModel, len(suppliers))
	for i, s := range suppliers {
		models[i] = supplierModel{
			ID:                   s.ID,
			Name:                 s.Name,
			IdentificationType:   s.IdentificationType,
			IdentificationNumber: s.IdentificationNumber,
			ContactName:          s.ContactName,
			Phone:                s.Phone,
			Email:                s.Email,
			Notes:                s.Notes,
			CreatedAt:            s.CreatedAt,
			UpdatedAt:            s.UpdatedAt,
			DeletedAt:            s.DeletedAt,
		}
	}

	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		Where:   postgres.SameOrganization("suppliers"),
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "identification_type", "identification_number", "contact_name",
			"phone", "email", "notes", "updated_at", "deleted_at",
		}),
	}).Create(&models).Error; err != nil {
		return fmt.Errorf("upsert suppliers: %w", err)
	}
	return nil
}

func (r *SyncReferenceRepository) suppliersTablePresent(db *gorm.DB) (bool, error) {
	present, err := r.suppliers.check(db, "SELECT to_regclass('public.suppliers') IS NOT NULL")
	if err != nil {
		return false, fmt.Errorf("check suppliers table: %w", err)
	}
	return present, nil
}

// A box whose trim was blocked stays at the shared version and never gets the column.
func (r *SyncReferenceRepository) availableToAgentColumnPresent(db *gorm.DB) (bool, error) {
	present, err := r.availableToAgent.check(db, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'products' AND column_name = 'available_to_agent')`)
	if err != nil {
		return false, fmt.Errorf("check products.available_to_agent column: %w", err)
	}
	return present, nil
}

func (r *SyncReferenceRepository) photoKeyColumnPresent(db *gorm.DB) (bool, error) {
	present, err := r.photoKey.check(db, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'products' AND column_name = 'photo_key')`)
	if err != nil {
		return false, fmt.Errorf("check products.photo_key column: %w", err)
	}
	return present, nil
}

func validPhotoKeyOrNil(key *string) *string {
	if key == nil || !product.ValidPhotoKey(*key) {
		return nil
	}
	return key
}

// ListLivePhotoKeys returns the photo keys of the organization's live products, for the box's thumbnail cache.
func (r *SyncReferenceRepository) ListLivePhotoKeys(ctx context.Context) ([]string, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	present, err := r.photoKeyColumnPresent(db)
	if err != nil || !present {
		return []string{}, err
	}
	keys := []string{}
	if err := db.Model(&productModel{}).
		Where("photo_key IS NOT NULL AND deleted_at IS NULL").
		Distinct().Pluck("photo_key", &keys).Error; err != nil {
		return nil, fmt.Errorf("list live photo keys: %w", err)
	}
	return keys, nil
}

func (r *SyncReferenceRepository) UpsertProductResponsibilities(ctx context.Context, responsibilities []dto.ProductResponsibilitySyncPayload) error {
	if len(responsibilities) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	models := make([]productResponsibilityModel, len(responsibilities))
	for i, resp := range responsibilities {
		models[i] = productResponsibilityModel{
			ID:        resp.ID,
			ProductID: resp.ProductID,
			Area:      resp.Area,
			Priority:  resp.Priority,
			CreatedAt: resp.CreatedAt,
			UpdatedAt: resp.UpdatedAt,
			DeletedAt: resp.DeletedAt,
		}
	}

	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		Where:   postgres.SameOrganization("product_preparation_responsibilities"),
		DoUpdates: clause.AssignmentColumns([]string{
			"product_id", "area", "priority", "updated_at", "deleted_at",
		}),
	}).Create(&models).Error; err != nil {
		return fmt.Errorf("upsert product responsibilities: %w", err)
	}
	return nil
}

// FindChangedStock returns stock rows whose amount, unit or tombstone changed after since.
// It travels cloud → edge on the daily stock pull: what the edge receives is the cloud's own
// on-hand, which the edge caches for display rather than treating as its own truth.
func (r *SyncReferenceRepository) FindChangedStock(ctx context.Context, since time.Time) ([]dto.StockSyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []stockModel
	if err := changedFilter(db, since).Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query changed stock: %w", err)
	}

	out := make([]dto.StockSyncPayload, len(models))
	for i, m := range models {
		out[i] = dto.StockSyncPayload{
			ProductID:     m.ProductID,
			Version:       m.Version,
			Amount:        m.Amount,
			UnitOfMeasure: m.UnitOfMeasure,
			CreatedAt:     m.CreatedAt,
			UpdatedAt:     m.UpdatedAt,
			DeletedAt:     m.DeletedAt,
		}
	}
	return out, nil
}

// ReplaceStockAmounts overwrites the edge's on-hand from the cloud's rows. It assigns rather
// than accumulates — the opposite of the cloud's fold — because here the number *is* the
// cloud's answer and the edge is only caching it. deleted_at rides along so a stock row
// removed in the office disappears at the next refresh.
func (r *SyncReferenceRepository) ReplaceStockAmounts(ctx context.Context, stocks []dto.StockSyncPayload) error {
	if len(stocks) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	models := make([]stockModel, len(stocks))
	for i, stock := range stocks {
		models[i] = stockModel{
			ProductID:     stock.ProductID,
			Version:       stock.Version,
			Amount:        stock.Amount,
			UnitOfMeasure: stock.UnitOfMeasure,
			CreatedAt:     stock.CreatedAt,
			UpdatedAt:     stock.UpdatedAt,
			DeletedAt:     stock.DeletedAt,
		}
	}

	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "product_id"}, {Name: "version"}},
		Where:   postgres.SameOrganization("stock"),
		DoUpdates: clause.AssignmentColumns([]string{
			"amount", "unit_of_measure", "updated_at", "deleted_at",
		}),
	}).Create(&models).Error; err != nil {
		return fmt.Errorf("replace stock amounts: %w", err)
	}
	return nil
}

// FindChangedPlateOptionSlots returns each plate whose slots changed after since with its whole
// live list. Every replace bumps all of the plate's slot rows, removed ones included, so the
// slot table alone tells which plates changed.
func (r *SyncReferenceRepository) FindChangedPlateOptionSlots(ctx context.Context, since time.Time) ([]dto.PlateOptionSlotsSyncPayload, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var changed []struct {
		CompositeProductID string
		UpdatedAt          time.Time
	}
	if err = db.Model(&plateOptionSlotModel{}).
		Select("composite_product_id, MAX(updated_at) AS updated_at").
		Where("updated_at > ?", since).
		Group("composite_product_id").
		Order("updated_at ASC").
		Scan(&changed).Error; err != nil {
		return nil, fmt.Errorf("query changed plate option slots: %w", err)
	}
	if len(changed) == 0 {
		return nil, nil
	}

	ids := make([]string, len(changed))
	for i, c := range changed {
		ids[i] = c.CompositeProductID
	}
	byPlate, err := loadPlateOptionSlots(db, ids)
	if err != nil {
		return nil, err
	}

	out := make([]dto.PlateOptionSlotsSyncPayload, len(changed))
	for i, c := range changed {
		slots := byPlate[c.CompositeProductID]
		if slots == nil {
			slots = []dto.PlateOptionSlot{}
		}
		out[i] = dto.PlateOptionSlotsSyncPayload{CompositeProductID: c.CompositeProductID, Slots: slots, UpdatedAt: c.UpdatedAt}
	}
	return out, nil
}

// ReplacePlateOptionSlots applies each plate's pulled slot list as the box's whole copy.
func (r *SyncReferenceRepository) ReplacePlateOptionSlots(ctx context.Context, plates []dto.PlateOptionSlotsSyncPayload) error {
	if len(plates) == 0 {
		return nil
	}
	return postgres.TenantTx(ctx, r.db, func(tx *gorm.DB) error {
		for _, plate := range plates {
			if err := replacePlateOptionSlots(tx, plate.CompositeProductID, plate.Slots, plate.UpdatedAt); err != nil {
				return fmt.Errorf("replace plate option slots of %s: %w", plate.CompositeProductID, err)
			}
		}
		return nil
	})
}
