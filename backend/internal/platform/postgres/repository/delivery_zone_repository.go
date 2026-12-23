package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/platform/postgres"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type DeliveryZoneRepository struct {
	db *gorm.DB
}

func NewDeliveryZoneRepository(db *gorm.DB) ports.DeliveryZoneRepository {
	return &DeliveryZoneRepository{db: db}
}

type deliveryZoneModel struct {
	postgres.TenantOwned
	ID       string          `gorm:"type:uuid;primaryKey"`
	Name     string          `gorm:"type:varchar(100);not null"`
	Boundary json.RawMessage `gorm:"type:jsonb;not null"`
	Active   bool            `gorm:"type:boolean;not null;default:true"`

	DeliveryFee     decimal.Decimal `gorm:"type:numeric(19,4);not null;default:0"`
	DeliveryFeeBase decimal.Decimal `gorm:"type:numeric(19,4);not null;default:0"`
	DeliveryFeeICO  decimal.Decimal `gorm:"column:delivery_fee_ico;type:numeric(19,4);not null;default:0"`

	DeliveryFeeICORate decimal.Decimal `gorm:"column:delivery_fee_ico_rate;type:numeric(5,4);not null;default:0.08"`

	CreatedAt time.Time  `gorm:"type:timestamp;not null"`
	UpdatedAt time.Time  `gorm:"type:timestamp;not null"`
	DeletedAt *time.Time `gorm:"type:timestamp"`
}

func (deliveryZoneModel) TableName() string {
	return "delivery_zones"
}

func (r *DeliveryZoneRepository) Create(ctx context.Context, zone *dto.DeliveryZone) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	return db.Create(&deliveryZoneModel{
		ID:        zone.ID,
		Name:      zone.Name,
		Boundary:  zone.Boundary,
		Active:    zone.Active,
		CreatedAt: zone.CreatedAt,
		UpdatedAt: zone.UpdatedAt,

		DeliveryFee:     zone.DeliveryFee,
		DeliveryFeeBase: zone.DeliveryFeeBase,
		DeliveryFeeICO:  zone.DeliveryFeeICO,

		DeliveryFeeICORate: zone.DeliveryFeeICORate,
	}).Error
}

func (r *DeliveryZoneRepository) Update(ctx context.Context, zone *dto.DeliveryZone) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	return db.
		Model(&deliveryZoneModel{}).
		Where("id = ? AND deleted_at IS NULL", zone.ID).
		Updates(map[string]any{
			"name":                  zone.Name,
			"boundary":              zone.Boundary,
			"active":                zone.Active,
			"delivery_fee":          zone.DeliveryFee,
			"delivery_fee_base":     zone.DeliveryFeeBase,
			"delivery_fee_ico":      zone.DeliveryFeeICO,
			"delivery_fee_ico_rate": zone.DeliveryFeeICORate,
			"updated_at":            zone.UpdatedAt,
		}).Error
}

func (r *DeliveryZoneRepository) Delete(ctx context.Context, id string) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	now := time.Now()
	return db.
		Model(&deliveryZoneModel{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error
}

func (r *DeliveryZoneRepository) FindByID(ctx context.Context, id string) (*dto.DeliveryZone, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var model deliveryZoneModel
	err = db.Where("id = ? AND deleted_at IS NULL", id).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainError.ErrDeliveryZoneNotFound
	}
	if err != nil {
		return nil, err
	}
	return model.toDTO(), nil
}

func (r *DeliveryZoneRepository) FindAll(ctx context.Context) ([]*dto.DeliveryZone, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	return r.find(ctx, db.Where("deleted_at IS NULL"))
}

func (r *DeliveryZoneRepository) ListActive(ctx context.Context) ([]*dto.DeliveryZone, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	return r.find(ctx, db.Where("deleted_at IS NULL AND active = true"))
}

func (r *DeliveryZoneRepository) LockAndListActive(ctx context.Context) ([]*dto.DeliveryZone, error) {
	orgID, err := postgres.OrgID(ctx)
	if err != nil {
		return nil, err
	}
	lockKey := "delivery_zones:" + orgID
	if err = postgres.GetTxOrDB(ctx, r.db).Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockKey).Error; err != nil {
		return nil, fmt.Errorf("lock delivery zones: %w", err)
	}
	return r.ListActive(ctx)
}

func (r *DeliveryZoneRepository) find(_ context.Context, query *gorm.DB) ([]*dto.DeliveryZone, error) {
	var models []deliveryZoneModel
	if err := query.Order("created_at ASC, id ASC").Find(&models).Error; err != nil {
		return nil, err
	}
	zones := make([]*dto.DeliveryZone, len(models))
	for i := range models {
		zones[i] = models[i].toDTO()
	}
	return zones, nil
}

func (m *deliveryZoneModel) toDTO() *dto.DeliveryZone {
	return &dto.DeliveryZone{
		ID:        m.ID,
		Name:      m.Name,
		Boundary:  m.Boundary,
		Active:    m.Active,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
		DeliveryFeeAmounts: dto.DeliveryFeeAmounts{
			DeliveryFee:        m.DeliveryFee,
			DeliveryFeeBase:    m.DeliveryFeeBase,
			DeliveryFeeICO:     m.DeliveryFeeICO,
			DeliveryFeeICORate: m.DeliveryFeeICORate,
		},
	}
}
