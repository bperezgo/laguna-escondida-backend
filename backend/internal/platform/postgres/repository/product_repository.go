package repository

import (
	"context"
	"fmt"
	"time"

	"laguna-escondida/backend/internal/domain/aggregate/product"
	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/platform/postgres"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type ProductRepository struct {
	db *gorm.DB
	// A box whose trim was blocked stays at the shared version, without plate_option_slots.
	optionSlots schemaProbe
}

func NewProductRepository(db *gorm.DB) ports.ProductRepository {
	return &ProductRepository{db: db}
}

type productModel struct {
	postgres.TenantOwned
	ID                  string          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name                string          `gorm:"type:varchar(255);not null"`
	Category            string          `gorm:"type:varchar(100);not null"`
	ProductType         string          `gorm:"type:varchar(20);not null;default:'SELLABLE';column:product_type"`
	UnitOfMeasure       string          `gorm:"type:varchar(10);not null;default:'unit';column:unit_of_measure"`
	Version             int             `gorm:"type:integer;not null"`
	UnitPrice           decimal.Decimal `gorm:"type:numeric(19,4);not null;column:unit_price"`
	VAT                 decimal.Decimal `gorm:"type:numeric(19,4);not null"`
	VATAmount           decimal.Decimal `gorm:"type:numeric(19,4);not null;column:vat_amount"`
	ICO                 decimal.Decimal `gorm:"type:numeric(19,4);not null"`
	ICOAmount           decimal.Decimal `gorm:"type:numeric(19,4);not null;column:ico_amount"`
	Description         *string         `gorm:"type:text"`
	SKU                 string          `gorm:"type:varchar(255);not null"`
	TotalPriceWithTaxes decimal.Decimal `gorm:"type:numeric(19,4);not null;column:total_price_with_taxes"`
	CreatedAt           time.Time       `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt           time.Time       `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	DeletedAt           *time.Time      `gorm:"type:timestamp"`
	// No default tag: GORM would drop a false value from the INSERT and the column default would store true.
	AvailableToAgent bool    `gorm:"not null;column:available_to_agent"`
	PhotoKey         *string `gorm:"type:varchar(64);column:photo_key"`
}

func (productModel) TableName() string {
	return "products"
}

type productResponsibilityModel struct {
	postgres.TenantOwned
	ID        string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ProductID string     `gorm:"type:uuid;not null"`
	Area      string     `gorm:"type:varchar(255);not null"`
	Priority  int        `gorm:"type:integer;not null;default:0"`
	CreatedAt time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	DeletedAt *time.Time `gorm:"type:timestamp"`
}

func (productResponsibilityModel) TableName() string {
	return "product_preparation_responsibilities"
}

func (r *ProductRepository) FindBySKUs(ctx context.Context, skus []string) ([]*dto.Product, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	if len(skus) == 0 {
		return []*dto.Product{}, nil
	}

	var models []productModel
	if err := db.Where("sku IN ? AND deleted_at IS NULL", skus).Find(&models).Error; err != nil {
		return nil, err
	}

	products := make([]*dto.Product, len(models))
	for i, model := range models {
		products[i] = r.toDTO(&model)
	}

	return products, nil
}

func (r *ProductRepository) FindByIDs(ctx context.Context, ids []string) ([]*dto.Product, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []*dto.Product{}, nil
	}

	var models []productModel
	if err := db.Where("id IN ? AND deleted_at IS NULL", ids).Find(&models).Error; err != nil {
		return nil, err
	}

	products := make([]*dto.Product, len(models))
	for i, model := range models {
		products[i] = r.toDTO(&model)
	}

	return products, nil
}

func (r *ProductRepository) FindByID(ctx context.Context, id string) (*dto.Product, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var model productModel
	if err := db.Where("id = ? AND deleted_at IS NULL", id).First(&model).Error; err != nil {
		return nil, err
	}

	return r.toDTO(&model), nil
}

func (r *ProductRepository) Create(ctx context.Context, product *product.Aggregate) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	return db.Create(newProductModel(product)).Error
}

const createBatchSize = 200

func (r *ProductRepository) CreateMany(ctx context.Context, products []*product.Aggregate) error {
	if len(products) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	models := make([]*productModel, len(products))
	for i, p := range products {
		models[i] = newProductModel(p)
	}
	return db.CreateInBatches(models, createBatchSize).Error
}

func newProductModel(product *product.Aggregate) *productModel {
	productDTO := product.ToDTO()
	return &productModel{
		ID:                  productDTO.ID,
		Name:                productDTO.Name,
		Category:            productDTO.Category,
		ProductType:         string(productDTO.ProductType),
		UnitOfMeasure:       string(productDTO.UnitOfMeasure),
		Version:             productDTO.Version,
		UnitPrice:           productDTO.UnitPrice,
		VAT:                 productDTO.VAT,
		VATAmount:           productDTO.VATAmount,
		ICO:                 productDTO.ICO,
		ICOAmount:           productDTO.ICOAmount,
		Description:         productDTO.Description,
		SKU:                 productDTO.SKU,
		TotalPriceWithTaxes: productDTO.TotalPriceWithTaxes,
		CreatedAt:           productDTO.CreatedAt,
		UpdatedAt:           productDTO.UpdatedAt,
		AvailableToAgent:    productDTO.AvailableToAgent,
	}
}

func (r *ProductRepository) Update(ctx context.Context, id string, product *product.Aggregate) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	productDTO := product.ToDTO()
	updateData := map[string]interface{}{
		"name":                   productDTO.Name,
		"category":               productDTO.Category,
		"product_type":           string(productDTO.ProductType),
		"unit_of_measure":        string(productDTO.UnitOfMeasure),
		"version":                productDTO.Version,
		"unit_price":             productDTO.UnitPrice,
		"vat":                    productDTO.VAT,
		"vat_amount":             productDTO.VATAmount,
		"ico":                    productDTO.ICO,
		"ico_amount":             productDTO.ICOAmount,
		"description":            productDTO.Description,
		"sku":                    productDTO.SKU,
		"total_price_with_taxes": productDTO.TotalPriceWithTaxes,
		"updated_at":             productDTO.UpdatedAt,
		"available_to_agent":     productDTO.AvailableToAgent,
	}

	return db.
		Model(&productModel{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(updateData).Error
}

func (r *ProductRepository) Delete(ctx context.Context, id string) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	now := time.Now()
	return db.
		Model(&productModel{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]interface{}{
			"deleted_at": &now,
			"updated_at": now,
		}).Error
}

func (r *ProductRepository) FindAll(ctx context.Context, filter dto.ListProductsRequest) ([]*dto.Product, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	query := db.Where("deleted_at IS NULL")

	if len(filter.ProductTypes) > 0 {
		productTypes := make([]string, len(filter.ProductTypes))
		for i, productType := range filter.ProductTypes {
			productTypes[i] = string(productType)
		}
		query = query.Where("product_type IN ?", productTypes)
	}
	if filter.OnlyAvailableToAgent {
		query = query.Where("available_to_agent = ?", true)
	}

	var models []productModel
	if err := query.Find(&models).Error; err != nil {
		return nil, err
	}

	products := make([]*dto.Product, len(models))
	for i, model := range models {
		products[i] = r.toDTO(&model)
	}

	return products, nil
}

func (r *ProductRepository) FindIDsWithOptionSlots(ctx context.Context, productIDs []string) (map[string]bool, error) {
	result := make(map[string]bool, len(productIDs))
	if len(productIDs) == 0 {
		return result, nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	present, err := r.optionSlots.check(db, "SELECT to_regclass('public.plate_option_slots') IS NOT NULL")
	if err != nil {
		return nil, fmt.Errorf("check plate_option_slots table: %w", err)
	}
	if !present {
		return result, nil
	}
	var ids []string
	if err := db.Table("plate_option_slots").
		Distinct("composite_product_id").
		Where("composite_product_id IN ? AND deleted_at IS NULL", productIDs).
		Pluck("composite_product_id", &ids).Error; err != nil {
		return nil, err
	}
	for _, id := range ids {
		result[id] = true
	}
	return result, nil
}

func (r *ProductRepository) toDTO(model *productModel) *dto.Product {
	return &dto.Product{
		ID:                  model.ID,
		Name:                model.Name,
		Category:            model.Category,
		ProductType:         dto.ProductType(model.ProductType),
		UnitOfMeasure:       dto.UnitOfMeasure(model.UnitOfMeasure),
		Version:             model.Version,
		UnitPrice:           model.UnitPrice,
		VAT:                 model.VAT,
		VATAmount:           model.VATAmount,
		ICO:                 model.ICO,
		ICOAmount:           model.ICOAmount,
		Description:         model.Description,
		SKU:                 model.SKU,
		TotalPriceWithTaxes: model.TotalPriceWithTaxes,
		CreatedAt:           model.CreatedAt,
		UpdatedAt:           model.UpdatedAt,
		AvailableToAgent:    model.AvailableToAgent,
		PhotoKey:            model.PhotoKey,
	}
}

func (r *ProductRepository) SetPhotoKey(ctx context.Context, id string, photoKey *string, updatedAt time.Time) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	res := db.Model(&productModel{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]interface{}{"photo_key": photoKey, "updated_at": updatedAt})
	if res.Error != nil {
		return fmt.Errorf("set product photo key: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return domainError.ErrProductNotFound
	}
	return nil
}

func (r *ProductRepository) HasLivePhotoKey(ctx context.Context, photoKey string) (bool, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return false, err
	}
	var n int64
	if err := db.Model(&productModel{}).
		Where("photo_key = ? AND deleted_at IS NULL", photoKey).
		Limit(1).Count(&n).Error; err != nil {
		return false, fmt.Errorf("find product photo key: %w", err)
	}
	return n > 0, nil
}

func (r *ProductRepository) FindByName(ctx context.Context, name string) (*dto.Product, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var model productModel
	if err := db.Where("name = ? AND deleted_at IS NULL", name).First(&model).Error; err != nil {
		return nil, err
	}

	return r.toDTO(&model), nil
}

func (r *ProductRepository) FindAllCategories(ctx context.Context) ([]string, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var categories []string
	if err := db.
		Model(&productModel{}).
		Where("deleted_at IS NULL").
		Distinct("category").
		Order("category").
		Pluck("category", &categories).Error; err != nil {
		return nil, err
	}

	return categories, nil
}

func (r *ProductRepository) CreatePreparationResponsibility(ctx context.Context, productID, area string, priority int) (*dto.ProductPreparationResponsibility, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	model := &productResponsibilityModel{
		ProductID: productID,
		Area:      area,
		Priority:  priority,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := db.Create(model).Error; err != nil {
		return nil, err
	}

	return &dto.ProductPreparationResponsibility{
		ID:        model.ID,
		ProductID: model.ProductID,
		Area:      model.Area,
		Priority:  model.Priority,
		CreatedAt: model.CreatedAt,
		UpdatedAt: model.UpdatedAt,
	}, nil
}

func (r *ProductRepository) CreatePreparationResponsibilities(ctx context.Context, responsibilities []*dto.ProductPreparationResponsibility) error {
	if len(responsibilities) == 0 {
		return nil
	}
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	models := make([]*productResponsibilityModel, len(responsibilities))
	for i, resp := range responsibilities {
		models[i] = &productResponsibilityModel{
			ID:        resp.ID,
			ProductID: resp.ProductID,
			Area:      resp.Area,
			Priority:  resp.Priority,
			CreatedAt: resp.CreatedAt,
			UpdatedAt: resp.UpdatedAt,
		}
	}
	return db.CreateInBatches(models, createBatchSize).Error
}

func (r *ProductRepository) UpdatePreparationResponsibility(ctx context.Context, id string, area string, priority int) (*dto.ProductPreparationResponsibility, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	updateData := map[string]any{
		"area":       area,
		"priority":   priority,
		"updated_at": now,
	}

	result := db.
		Model(&productResponsibilityModel{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(updateData)

	if result.Error != nil {
		return nil, result.Error
	}

	if result.RowsAffected == 0 {
		return nil, nil
	}

	var model productResponsibilityModel
	if err := db.Where("id = ? AND deleted_at IS NULL", id).First(&model).Error; err != nil {
		return nil, err
	}

	return &dto.ProductPreparationResponsibility{
		ID:        model.ID,
		ProductID: model.ProductID,
		Area:      model.Area,
		Priority:  model.Priority,
		CreatedAt: model.CreatedAt,
		UpdatedAt: model.UpdatedAt,
	}, nil
}

func (r *ProductRepository) DeletePreparationResponsibility(ctx context.Context, id string) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	now := time.Now()
	result := db.
		Model(&productResponsibilityModel{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]interface{}{
			"deleted_at": &now,
			"updated_at": now,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return nil
	}

	return nil
}

func (r *ProductRepository) FindPreparationResponsibilityByID(ctx context.Context, id string) (*dto.ProductPreparationResponsibility, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var model productResponsibilityModel
	if err := db.Where("id = ? AND deleted_at IS NULL", id).First(&model).Error; err != nil {
		return nil, err
	}

	return &dto.ProductPreparationResponsibility{
		ID:        model.ID,
		ProductID: model.ProductID,
		Area:      model.Area,
		Priority:  model.Priority,
		CreatedAt: model.CreatedAt,
		UpdatedAt: model.UpdatedAt,
	}, nil
}

func (r *ProductRepository) FindPreparationResponsibilitiesByProductIDs(ctx context.Context, productIDs []string) (map[string]*dto.ProductPreparationResponsibility, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	result := make(map[string]*dto.ProductPreparationResponsibility)
	if len(productIDs) == 0 {
		return result, nil
	}

	var models []productResponsibilityModel
	if err := db.
		Where("product_id IN ? AND deleted_at IS NULL", productIDs).
		Order("priority DESC, updated_at DESC").
		Find(&models).Error; err != nil {
		return nil, err
	}

	// The table permits one row per (product, area). We model a single responsibility
	// per product, so when several exist the ordering above makes the first row seen
	// the winner (highest priority, then most recently updated).
	for i := range models {
		m := models[i]
		if _, exists := result[m.ProductID]; exists {
			continue
		}
		result[m.ProductID] = &dto.ProductPreparationResponsibility{
			ID:        m.ID,
			ProductID: m.ProductID,
			Area:      m.Area,
			Priority:  m.Priority,
			CreatedAt: m.CreatedAt,
			UpdatedAt: m.UpdatedAt,
		}
	}

	return result, nil
}
