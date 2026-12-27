package repository

import (
	"context"
	"errors"
	"time"

	openBill "laguna-escondida/backend/internal/domain/aggregate/open_bill"
	"laguna-escondida/backend/internal/domain/dto"
	orderError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/platform/postgres"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type OpenBillRepository struct {
	db *gorm.DB
}

func NewOpenBillRepository(db *gorm.DB) ports.OpenBillRepository {
	return &OpenBillRepository{db: db}
}

type openBillModel struct {
	postgres.TenantOwned
	ID                 string           `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	TemporalIdentifier string           `gorm:"type:varchar(255);not null"`
	TotalAmount        decimal.Decimal  `gorm:"type:numeric(19,4);not null"`
	Status             string           `gorm:"type:varchar(50);not null;default:'created'"`
	CreatedBy          string           `gorm:"type:uuid;not null;column:created_by"`
	Descriptor         *string          `gorm:"type:text"`
	CreatedAt          time.Time        `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt          time.Time        `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	DeletedAt          *time.Time       `gorm:"type:timestamp"`
	PaidAt             *time.Time       `gorm:"type:timestamptz"`
	OrderType          string           `gorm:"type:varchar(20);not null;default:'dine_in'"`
	CustomerName       *string          `gorm:"type:varchar(255)"`
	CustomerPhone      *string          `gorm:"type:varchar(20)"`
	DeliveryAddress    *string          `gorm:"type:text"`
	DeliveryLat        *decimal.Decimal `gorm:"type:numeric(9,6)"`
	DeliveryLng        *decimal.Decimal `gorm:"type:numeric(9,6)"`
	DeliveryZoneID     *string          `gorm:"type:uuid"`
	ContactID          *string          `gorm:"column:contact_id;type:uuid"`
	DeliveryFeeColumns
	OriginColumns
}

// DeliveryFeeColumns are a delivery's fee, written on create only. Exported: gorm skips
// unexported embedded structs.
type DeliveryFeeColumns struct {
	DeliveryFee     *decimal.Decimal `gorm:"column:delivery_fee;type:numeric(19,4)"`
	DeliveryFeeBase *decimal.Decimal `gorm:"column:delivery_fee_base;type:numeric(19,4)"`
	DeliveryFeeICO  *decimal.Decimal `gorm:"column:delivery_fee_ico;type:numeric(19,4)"`

	DeliveryFeeICORate *decimal.Decimal `gorm:"column:delivery_fee_ico_rate;type:numeric(5,4)"`
}

func newDeliveryFeeColumns(f dto.OrderFulfillment) DeliveryFeeColumns {
	return DeliveryFeeColumns{
		DeliveryFee: f.DeliveryFee, DeliveryFeeBase: f.DeliveryFeeBase, DeliveryFeeICO: f.DeliveryFeeICO,
		DeliveryFeeICORate: f.DeliveryFeeICORate,
	}
}

// OriginColumns are an agent order or reservation's origin, written on create only. Exported: gorm
// skips unexported embedded structs.
type OriginColumns struct {
	ChannelID               *string    `gorm:"column:channel_id"`
	ConversationID          *string    `gorm:"column:conversation_id"`
	OriginChannel           *string    `gorm:"column:origin_channel"`
	OriginUserID            *string    `gorm:"column:origin_user_id"`
	MarketingContactID      *string    `gorm:"column:marketing_contact_id"`
	AttributionSource       *string    `gorm:"column:attribution_source"`
	AttributionAdID         *string    `gorm:"column:attribution_ad_id"`
	AttributionClickedAt    *time.Time `gorm:"column:attribution_clicked_at"`
	AttributionCampaignID   *string    `gorm:"column:attribution_campaign_id"`
	AttributionCampaignName *string    `gorm:"column:attribution_campaign_name"`
}

func newOriginColumns(origin *dto.Origin) OriginColumns {
	if origin == nil {
		return OriginColumns{}
	}
	columns := OriginColumns{
		ChannelID: origin.ChannelID, ConversationID: origin.ConversationID, MarketingContactID: origin.MarketingContactID,
		OriginChannel: origin.Channel, OriginUserID: origin.UserID,
	}
	if a := origin.Attribution; a != nil {
		columns.AttributionSource, columns.AttributionAdID, columns.AttributionClickedAt = a.Source, a.AdID, a.ClickedAt
		columns.AttributionCampaignID, columns.AttributionCampaignName = a.CampaignID, a.CampaignName
	}
	return columns
}

func (c OriginColumns) toDTO() *dto.Origin {
	attribution := &dto.Attribution{
		Source: c.AttributionSource, AdID: c.AttributionAdID, ClickedAt: c.AttributionClickedAt,
		CampaignID: c.AttributionCampaignID, CampaignName: c.AttributionCampaignName,
	}
	if attribution.Source == nil && attribution.AdID == nil && attribution.ClickedAt == nil &&
		attribution.CampaignID == nil && attribution.CampaignName == nil {
		attribution = nil
	}
	if c.ChannelID == nil && c.ConversationID == nil && c.MarketingContactID == nil && c.OriginChannel == nil &&
		c.OriginUserID == nil && attribution == nil {
		return nil
	}
	return &dto.Origin{
		ChannelID: c.ChannelID, ConversationID: c.ConversationID, MarketingContactID: c.MarketingContactID,
		Channel: c.OriginChannel, UserID: c.OriginUserID, Attribution: attribution,
	}
}

func (openBillModel) TableName() string {
	return "open_bills"
}

type openBillProductModel struct {
	postgres.TenantOwned
	ID          string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	OpenBillID  string     `gorm:"type:uuid;not null"`
	ProductID   string     `gorm:"type:uuid;not null"`
	Quantity    int        `gorm:"type:integer;not null;default:1"`
	Notes       *string    `gorm:"type:text"`
	Status      string     `gorm:"type:varchar(50);not null;default:'created'"`
	Area        *string    `gorm:"type:varchar(255)"`
	Priority    int        `gorm:"type:integer;not null;default:0"`
	CreatedBy   string     `gorm:"type:uuid;not null;column:created_by"`
	CreatedAt   time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt   time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	DeletedAt   *time.Time `gorm:"type:timestamp"`
	StartedAt   *time.Time `gorm:"type:timestamptz"`
	CompletedAt *time.Time `gorm:"type:timestamptz"`
}

// kitchenLoadableOpenBill is which orders kitchen transitions can act on: open ones, plus paid
// ones whose lines keep cooking. A voided order (closed, never paid) is out. A held order loads,
// so the aggregate can refuse it as awaiting payment and a held line can still be cancelled.
const kitchenLoadableOpenBill = "(open_bills.deleted_at IS NULL OR open_bills.paid_at IS NOT NULL)"

// kitchenVisibleOpenBill is what the boards show: an unpaid takeaway/delivery is held off them.
const kitchenVisibleOpenBill = kitchenLoadableOpenBill +
	" AND (open_bills.order_type = 'dine_in' OR open_bills.paid_at IS NOT NULL)"

// kitchenWaitingSince: a released order waits from its payment, not from when it was taken.
const kitchenWaitingSince = "CASE WHEN open_bills.order_type = 'dine_in' THEN open_bills_products.created_at ELSE open_bills.paid_at END"

const fulfillmentColumns = `
			open_bills.paid_at,
			open_bills.order_type,
			open_bills.customer_name,
			open_bills.customer_phone,
			open_bills.delivery_address,
			open_bills.delivery_lat,
			open_bills.delivery_lng,
			open_bills.delivery_zone_id,
			open_bills.contact_id,
			open_bills.delivery_fee,
			open_bills.delivery_fee_base,
			open_bills.delivery_fee_ico,
			open_bills.delivery_fee_ico_rate,
			open_bills.channel_id,
			open_bills.conversation_id,
			open_bills.origin_channel,
			open_bills.origin_user_id,
			open_bills.marketing_contact_id,
			open_bills.attribution_source,
			open_bills.attribution_ad_id,
			open_bills.attribution_clicked_at,
			open_bills.attribution_campaign_id,
			open_bills.attribution_campaign_name,
			open_bills.void_reason,
			open_bills.payment_strategy,
			open_bills.payment_expires_at,
			open_bills.payment_review_started_at,`

// fulfillmentRow is scanned into the header result structs via gorm:"embedded".
type fulfillmentRow struct {
	PaidAt                 *time.Time
	OrderType              string
	CustomerName           *string
	CustomerPhone          *string
	DeliveryAddress        *string
	DeliveryLat            *decimal.Decimal
	DeliveryLng            *decimal.Decimal
	DeliveryZoneID         *string
	ContactID              *string
	VoidReason             *string
	PaymentStrategy        *string
	PaymentExpiresAt       *time.Time
	PaymentReviewStartedAt *time.Time
	DeliveryFeeColumns     `gorm:"embedded"`
	OriginColumns          `gorm:"embedded"`
}

func (f fulfillmentRow) toDTO() dto.OrderFulfillment {
	fulfillment := openBill.RestoreFulfillment(dto.OrderFulfillment{
		OrderType:       dto.OrderType(f.OrderType),
		CustomerName:    f.CustomerName,
		CustomerPhone:   f.CustomerPhone,
		DeliveryAddress: f.DeliveryAddress,
		DeliveryLat:     f.DeliveryLat,
		DeliveryLng:     f.DeliveryLng,
		DeliveryZoneID:  f.DeliveryZoneID,
		ContactID:       f.ContactID,
		DeliveryFee:     f.DeliveryFee,
		DeliveryFeeBase: f.DeliveryFeeBase,
		DeliveryFeeICO:  f.DeliveryFeeICO,
		Origin:          f.OriginColumns.toDTO(),

		DeliveryFeeICORate: f.DeliveryFeeICORate,
	}).ToDTO()
	fulfillment.VoidReason = f.VoidReason
	if f.PaymentStrategy != nil {
		strategy := dto.PaymentStrategy(*f.PaymentStrategy)
		fulfillment.PaymentStrategy = &strategy
	}
	fulfillment.PaymentExpiresAt = f.PaymentExpiresAt
	fulfillment.PaymentReviewStartedAt = f.PaymentReviewStartedAt
	return fulfillment
}

func applyOrderListFilter(query *gorm.DB, filter dto.OrderListFilter) *gorm.DB {
	if filter.OrderType != "" {
		query = query.Where("open_bills.order_type = ?", string(filter.OrderType))
	}
	if filter.CustomerPhone != "" {
		query = query.Where("open_bills.customer_phone = ?", filter.CustomerPhone)
	}
	if filter.Identity != nil {
		query = query.Where(`EXISTS (SELECT 1 FROM contact_identities ci
			WHERE ci.contact_id = open_bills.contact_id AND ci.organization_id = open_bills.organization_id
			AND ci.channel = ? AND ci.external_id = ?)`, filter.Identity.Channel, filter.Identity.ID)
	}
	return query
}

// lineCompletedAt falls back to updated_at for lines completed before completed_at existed.
const lineCompletedAt = "COALESCE(open_bills_products.completed_at, open_bills_products.updated_at)"

func (openBillProductModel) TableName() string {
	return "open_bills_products"
}

type openBillProductSideDishModel struct {
	postgres.TenantOwned
	ID                  string    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	OpenBillProductID   string    `gorm:"type:uuid;not null;column:open_bill_product_id"`
	IngredientProductID string    `gorm:"type:uuid;not null;column:ingredient_product_id"`
	Quantity            int       `gorm:"type:integer;not null;column:quantity"`
	CreatedAt           time.Time `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt           time.Time `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
}

func (openBillProductSideDishModel) TableName() string {
	return "open_bill_product_side_dishes"
}

// replaceSideDishes rewrites the full resolved side-dish set for one order line (design D2:
// the persisted set is an immutable snapshot, so replace-on-write is the natural operation).
func replaceSideDishes(tx *gorm.DB, openBillProductID string, selections []dto.SideDishSelection) error {
	if err := tx.Where("open_bill_product_id = ?", openBillProductID).
		Delete(&openBillProductSideDishModel{}).Error; err != nil {
		return err
	}
	if len(selections) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]openBillProductSideDishModel, len(selections))
	for i, sel := range selections {
		rows[i] = openBillProductSideDishModel{
			ID:                  uuid.Must(uuid.NewV7()).String(),
			OpenBillProductID:   openBillProductID,
			IngredientProductID: sel.IngredientProductID,
			Quantity:            sel.Quantity,
			CreatedAt:           now,
			UpdatedAt:           now,
		}
	}
	return tx.Create(&rows).Error
}

// loadSideDishesByLine returns the resolved side-dish selections for each of the given order
// lines, keyed by open_bill_product_id, in one query (avoids a per-line fetch).
func loadSideDishesByLine(db *gorm.DB, openBillProductIDs []string) (map[string][]dto.SideDishSelection, error) {
	result := make(map[string][]dto.SideDishSelection)
	if len(openBillProductIDs) == 0 {
		return result, nil
	}
	var rows []openBillProductSideDishModel
	if err := db.Where("open_bill_product_id IN ?", openBillProductIDs).
		Order("ingredient_product_id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.OpenBillProductID] = append(result[row.OpenBillProductID], dto.SideDishSelection{
			IngredientProductID: row.IngredientProductID,
			Quantity:            row.Quantity,
		})
	}
	return result, nil
}

type openBillProductChoiceModel struct {
	postgres.TenantOwned
	ID                string     `gorm:"type:uuid;primaryKey"`
	OpenBillProductID string     `gorm:"type:uuid;not null;column:open_bill_product_id"`
	SlotID            string     `gorm:"type:uuid;not null;column:slot_id"`
	SlotName          string     `gorm:"not null;column:slot_name"`
	ChoiceID          string     `gorm:"type:uuid;not null;column:choice_id"`
	ChoiceName        string     `gorm:"not null;column:choice_name"`
	Position          int        `gorm:"not null;column:position"`
	IsException       bool       `gorm:"not null;column:is_exception"`
	CreatedAt         time.Time  `gorm:"type:timestamp;not null"`
	UpdatedAt         time.Time  `gorm:"type:timestamp;not null"`
	DeletedAt         *time.Time `gorm:"type:timestamp;column:deleted_at"`
}

func (openBillProductChoiceModel) TableName() string {
	return "open_bill_product_choices"
}

// replaceLineChoices rewrites a line's resolved choices; like side dishes, the set is a snapshot.
func replaceLineChoices(tx *gorm.DB, openBillProductID string, choices []dto.LineChoice) error {
	now := time.Now()
	if err := tx.Model(&openBillProductChoiceModel{}).
		Where("open_bill_product_id = ? AND deleted_at IS NULL", openBillProductID).
		Updates(map[string]any{"deleted_at": now, "updated_at": now}).Error; err != nil {
		return err
	}
	if len(choices) == 0 {
		return nil
	}
	rows := make([]openBillProductChoiceModel, len(choices))
	for i, c := range choices {
		rows[i] = openBillProductChoiceModel{
			ID:                uuid.Must(uuid.NewV7()).String(),
			OpenBillProductID: openBillProductID,
			SlotID:            c.SlotID,
			SlotName:          c.SlotName,
			ChoiceID:          c.ChoiceID,
			ChoiceName:        c.ChoiceName,
			Position:          i,
			IsException:       c.IsException,
			CreatedAt:         now,
			UpdatedAt:         now,
		}
	}
	return tx.Create(&rows).Error
}

// loadChoicesByLine returns each line's live resolved choices in slot order, in one query.
func loadChoicesByLine(db *gorm.DB, openBillProductIDs []string) (map[string][]dto.LineChoice, error) {
	result := make(map[string][]dto.LineChoice)
	if len(openBillProductIDs) == 0 {
		return result, nil
	}
	var rows []openBillProductChoiceModel
	if err := db.Where("open_bill_product_id IN ? AND deleted_at IS NULL", openBillProductIDs).
		Order("position ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.OpenBillProductID] = append(result[row.OpenBillProductID], dto.LineChoice{
			SlotID:      row.SlotID,
			SlotName:    row.SlotName,
			ChoiceID:    row.ChoiceID,
			ChoiceName:  row.ChoiceName,
			IsException: row.IsException,
		})
	}
	return result, nil
}

// loadSideDishSSEByLine returns each line's resolved side dishes (ingredient name + quantity)
// for the kitchen feed, keyed by open_bill_product_id, in two queries. Names are resolved from
// the products table at read time (design D7: names live on the product, not on the persisted
// selection row), matching what the live created/updated events carry via buildSideDishSSE.
func loadSideDishSSEByLine(db *gorm.DB, openBillProductIDs []string) (map[string][]dto.SideDishSSE, error) {
	selectionsByLine, err := loadSideDishesByLine(db, openBillProductIDs)
	if err != nil {
		return nil, err
	}
	if len(selectionsByLine) == 0 {
		return map[string][]dto.SideDishSSE{}, nil
	}

	// Collect the distinct ingredient ids referenced across all lines and resolve their
	// names in a single query.
	idSet := make(map[string]struct{})
	for _, sels := range selectionsByLine {
		for _, s := range sels {
			idSet[s.IngredientProductID] = struct{}{}
		}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}

	type nameRow struct {
		ID   string
		Name string
	}
	var nameRows []nameRow
	if err := db.Table("products").Select("id, name").Where("id IN ?", ids).Scan(&nameRows).Error; err != nil {
		return nil, err
	}
	nameByID := make(map[string]string, len(nameRows))
	for _, nr := range nameRows {
		nameByID[nr.ID] = nr.Name
	}

	result := make(map[string][]dto.SideDishSSE, len(selectionsByLine))
	for lineID, sels := range selectionsByLine {
		out := make([]dto.SideDishSSE, 0, len(sels))
		for _, s := range sels {
			out = append(out, dto.SideDishSSE{
				Name:     nameByID[s.IngredientProductID],
				Quantity: s.Quantity,
			})
		}
		result[lineID] = out
	}
	return result, nil
}

type billModel struct {
	postgres.TenantOwned
	ID             string          `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	BillOwnerID    *string         `gorm:"type:varchar(255)"`
	TotalAmount    decimal.Decimal `gorm:"type:numeric(19,4);not null;column:total_amount"`
	DiscountAmount decimal.Decimal `gorm:"type:numeric(19,4);not null;default:0;column:discount_amount"`
	PayAmount      decimal.Decimal `gorm:"type:numeric(19,4);not null;default:0;column:pay_amount"`
	PaymentMethod  string          `gorm:"type:varchar;not null;default:'';column:payment_method"`
	VAT            decimal.Decimal `gorm:"type:numeric(19,4);not null"`
	ICO            decimal.Decimal `gorm:"type:numeric(19,4);not null"`
	Tip            decimal.Decimal `gorm:"type:numeric(19,4);not null"`
	DeliveryFeeColumns
	DocumentURL    *string    `gorm:"type:text"`
	PDFStoragePath *string    `gorm:"type:text;column:pdf_storage_path"`
	XMLStoragePath *string    `gorm:"type:text;column:xml_storage_path"`
	CUFE           *string    `gorm:"type:varchar(255)"`
	Tascode        *string    `gorm:"type:varchar(255)"`
	CreatedAt      time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt      time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	DeletedAt      *time.Time `gorm:"type:timestamp"`
}

func (billModel) TableName() string {
	return "bills"
}

type billProductModel struct {
	postgres.TenantOwned
	ID        string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	BillID    string     `gorm:"type:uuid;not null"`
	ProductID string     `gorm:"type:uuid;not null"`
	Quantity  int        `gorm:"type:integer;not null;default:1"`
	CreatedAt time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	UpdatedAt time.Time  `gorm:"type:timestamp;not null;default:CURRENT_TIMESTAMP"`
	DeletedAt *time.Time `gorm:"type:timestamp"`
}

func (billProductModel) TableName() string {
	return "bill_products"
}

func (r *OpenBillRepository) Create(ctx context.Context, aggregate *openBill.Aggregate) error {
	return postgres.TenantTx(ctx, r.db, func(tx *gorm.DB) error {
		var user userModel
		if err := tx.Where("id = ? AND deleted_at IS NULL", aggregate.CreatedByID()).First(&user).Error; err != nil {
			return err
		}

		fulfillment := aggregate.Fulfillment().ToDTO()
		model := &openBillModel{
			ID:                 aggregate.ID(),
			TemporalIdentifier: aggregate.TemporalIdentifier(),
			TotalAmount:        aggregate.TotalAmount(),
			Status:             string(aggregate.Status()),
			CreatedBy:          aggregate.CreatedByID(),
			Descriptor:         aggregate.Descriptor(),
			CreatedAt:          aggregate.CreatedAt(),
			UpdatedAt:          aggregate.UpdatedAt(),
			OrderType:          string(fulfillment.OrderType),
			CustomerName:       fulfillment.CustomerName,
			CustomerPhone:      fulfillment.CustomerPhone,
			DeliveryAddress:    fulfillment.DeliveryAddress,
			DeliveryLat:        fulfillment.DeliveryLat,
			DeliveryLng:        fulfillment.DeliveryLng,
			DeliveryZoneID:     fulfillment.DeliveryZoneID,
			ContactID:          fulfillment.ContactID,
			DeliveryFeeColumns: newDeliveryFeeColumns(fulfillment),
			OriginColumns:      newOriginColumns(fulfillment.Origin),
		}

		if err := tx.Create(model).Error; err != nil {
			return err
		}

		products := aggregate.Products()
		if len(products) > 0 {
			for _, item := range products {
				openBillProduct := &openBillProductModel{
					ID:         item.ID(),
					OpenBillID: aggregate.ID(),
					ProductID:  item.ProductID(),
					Quantity:   item.Quantity(),
					Notes:      item.Notes(),
					Status:     string(item.Status()),
					Area:       item.Area(),
					Priority:   item.Priority(),
					CreatedBy:  item.CreatedByID(),
					CreatedAt:  time.Now(),
					UpdatedAt:  time.Now(),
				}
				if err := tx.Create(openBillProduct).Error; err != nil {
					return err
				}
				if err := replaceSideDishes(tx, item.ID(), item.SideDishes()); err != nil {
					return err
				}
				if err := replaceLineChoices(tx, item.ID(), item.Choices()); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

// ExistsActiveByTemporalIdentifier reports whether an active open bill already
// carries this temporal identifier. An order is "active" when it is not soft-deleted
// and its status is neither completed nor cancelled, so a finalized order's
// identifier can be reused while a live one cannot be duplicated.
func (r *OpenBillRepository) ExistsActiveByTemporalIdentifier(ctx context.Context, temporalIdentifier string) (bool, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return false, err
	}
	var count int64
	err = db.
		Model(&openBillModel{}).
		Where(
			"temporal_identifier = ? AND deleted_at IS NULL AND status NOT IN ?",
			temporalIdentifier,
			[]string{string(dto.CommandStatusCompleted), string(dto.CommandStatusCancelled)},
		).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *OpenBillRepository) FindByID(ctx context.Context, id string) (*dto.OpenBillWithProducts, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	type result struct {
		// Open Bill fields
		ID                 string
		TemporalIdentifier string
		TotalAmount        decimal.Decimal
		Status             string
		CreatedBy          *string
		Descriptor         *string
		CreatedAt          time.Time
		UpdatedAt          time.Time
		Fulfillment        fulfillmentRow `gorm:"embedded"`
		// User fields
		UserID       string
		UserUsername string
		UserName     string
	}

	var res result
	err = db.
		Table("open_bills").
		Select(`
			open_bills.id,
			open_bills.temporal_identifier,
			open_bills.total_amount,
			open_bills.status,
			open_bills.created_by,
			open_bills.descriptor,
			open_bills.created_at,
			open_bills.updated_at,`+fulfillmentColumns+`
			users.id as user_id,
			users.username as user_username,
			users.name as user_name
		`).
		Joins("INNER JOIN users ON open_bills.created_by = users.id AND users.deleted_at IS NULL").
		Where("open_bills.id = ? AND open_bills.deleted_at IS NULL", id).
		Scan(&res).Error

	if err != nil {
		return nil, err
	}

	createdBy := dto.OpenBillCreator{
		ID:       res.UserID,
		Username: res.UserUsername,
		Name:     res.UserName,
	}

	// Fetch products for this open bill
	type productResult struct {
		// Open Bill Product fields
		ID          string
		OpenBillID  string
		ProductID   string
		Quantity    int
		Notes       *string
		Status      string
		Area        *string
		Priority    int
		CreatedAt   time.Time
		StartedAt   *time.Time
		CompletedAt *time.Time
		// Product creator fields
		ProductCreatedByName string
		// Product fields
		ProductName                string
		ProductCategory            string
		ProductVersion             int
		ProductUnitPrice           decimal.Decimal
		ProductVAT                 decimal.Decimal
		ProductVATAmount           decimal.Decimal
		ProductICO                 decimal.Decimal
		ProductICOAmount           decimal.Decimal
		ProductDescription         *string
		ProductType                string
		ProductUnitOfMeasure       string
		ProductSKU                 string
		ProductTotalPriceWithTaxes decimal.Decimal
		ProductCreatedAt           time.Time
		ProductUpdatedAt           time.Time
	}

	var productResults []productResult

	err = db.
		Table("open_bills_products").
		Select(`
			open_bills_products.id,
			open_bills_products.open_bill_id,
			open_bills_products.product_id,
			open_bills_products.quantity,
			open_bills_products.notes,
			open_bills_products.status,
			open_bills_products.area,
			open_bills_products.priority,
			open_bills_products.created_at,
			open_bills_products.started_at,
			open_bills_products.completed_at,
			product_creator.name as product_created_by_name,
			products.name as product_name,
			products.category as product_category,
			products.version as product_version,
			products.unit_price as product_unit_price,
			products.vat as product_vat,
			products.vat_amount as product_vat_amount,
			products.ico as product_ico,
			products.ico_amount as product_ico_amount,
			products.description as product_description,
			products.product_type as product_type,
			products.unit_of_measure as product_unit_of_measure,
			products.sku as product_sku,
			products.total_price_with_taxes as product_total_price_with_taxes,
			products.created_at as product_created_at,
			products.updated_at as product_updated_at
		`).
		Joins("INNER JOIN products ON open_bills_products.product_id = products.id AND products.deleted_at IS NULL").
		Joins("LEFT JOIN users product_creator ON open_bills_products.created_by = product_creator.id AND product_creator.deleted_at IS NULL").
		Where("open_bills_products.open_bill_id = ? AND open_bills_products.deleted_at IS NULL", id).
		Scan(&productResults).Error

	if err != nil {
		return nil, err
	}

	lineIDs := make([]string, len(productResults))
	for i, pr := range productResults {
		lineIDs[i] = pr.ID
	}
	sideDishesByLine, err := loadSideDishesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	choicesByLine, err := loadChoicesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}

	productDetails := make([]dto.OpenBillProductDetail, len(productResults))
	for i, pr := range productResults {
		productDetails[i] = dto.OpenBillProductDetail{
			OpenBillProductID: pr.ID,
			Product: dto.Product{
				ID:                  pr.ProductID,
				Name:                pr.ProductName,
				Category:            pr.ProductCategory,
				Version:             pr.ProductVersion,
				UnitPrice:           pr.ProductUnitPrice,
				VAT:                 pr.ProductVAT,
				VATAmount:           pr.ProductVATAmount,
				ICO:                 pr.ProductICO,
				ICOAmount:           pr.ProductICOAmount,
				Description:         pr.ProductDescription,
				ProductType:         dto.ProductType(pr.ProductType),
				UnitOfMeasure:       dto.UnitOfMeasure(pr.ProductUnitOfMeasure),
				SKU:                 pr.ProductSKU,
				TotalPriceWithTaxes: pr.ProductTotalPriceWithTaxes,
				CreatedAt:           pr.ProductCreatedAt,
				UpdatedAt:           pr.ProductUpdatedAt,
			},
			Quantity:      pr.Quantity,
			Notes:         pr.Notes,
			Status:        dto.CommandStatus(pr.Status),
			Area:          pr.Area,
			Priority:      pr.Priority,
			SideDishes:    sideDishesByLine[pr.ID],
			Choices:       choicesByLine[pr.ID],
			CreatedAt:     pr.CreatedAt,
			CreatedByName: pr.ProductCreatedByName,
			StartedAt:     pr.StartedAt,
			CompletedAt:   pr.CompletedAt,
		}
	}

	return &dto.OpenBillWithProducts{
		ID:                 res.ID,
		TemporalIdentifier: res.TemporalIdentifier,
		TotalAmount:        res.TotalAmount,
		Status:             dto.CommandStatus(res.Status),
		CreatedBy:          createdBy,
		Descriptor:         res.Descriptor,
		Products:           productDetails,
		CreatedAt:          res.CreatedAt,
		UpdatedAt:          res.UpdatedAt,
		PaidAt:             res.Fulfillment.PaidAt,
		OrderFulfillment:   res.Fulfillment.toDTO(),
	}, nil
}

func (r *OpenBillRepository) Delete(ctx context.Context, openBillID string) error {
	now := time.Now()
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	return db.Model(&openBillModel{}).
		Where("id = ? AND deleted_at IS NULL", openBillID).
		Update("deleted_at", now).Error
}

func (r *OpenBillRepository) DeleteWithReason(ctx context.Context, openBillID, reason string) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	// Zero rows means it was paid or voided meanwhile; the expiry must not count it as voided.
	result := db.Model(&openBillModel{}).
		Where("id = ? AND deleted_at IS NULL", openBillID).
		Updates(map[string]any{"deleted_at": time.Now(), "void_reason": reason})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return orderError.ErrOrderNotFound
	}
	return nil
}

func (r *OpenBillRepository) ClosePaid(ctx context.Context, openBillID string, paidAt time.Time) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	return db.Model(&openBillModel{}).
		Where("id = ? AND deleted_at IS NULL", openBillID).
		Updates(map[string]any{
			"deleted_at": paidAt,
			"paid_at":    paidAt,
		}).Error
}

func (r *OpenBillRepository) FindAggregateByID(ctx context.Context, id string) (*openBill.Aggregate, error) {
	return r.findAggregate(ctx, "open_bills.id = ? AND open_bills.deleted_at IS NULL", id)
}

func (r *OpenBillRepository) FindAggregateForKitchen(ctx context.Context, id string) (*openBill.Aggregate, error) {
	return r.findAggregate(ctx, "open_bills.id = ? AND "+kitchenLoadableOpenBill, id)
}

func (r *OpenBillRepository) findAggregate(ctx context.Context, where string, id string) (*openBill.Aggregate, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var model openBillModel
	err = db.Where(where, id).First(&model).Error
	if err != nil {
		return nil, err
	}

	var productModels []openBillProductModel
	err = db.Where("open_bill_id = ? AND deleted_at IS NULL", id).Find(&productModels).Error
	if err != nil {
		return nil, err
	}

	lineIDs := make([]string, 0, len(productModels))
	for _, pm := range productModels {
		lineIDs = append(lineIDs, pm.ID)
	}
	sideDishesByLine, err := loadSideDishesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	choicesByLine, err := loadChoicesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}

	products := make([]*openBill.OpenBillProduct, 0, len(productModels))
	for _, pm := range productModels {
		product, err := openBill.NewOpenBillProductFromRepository(
			pm.ID,
			pm.ProductID,
			pm.Quantity,
			pm.Notes,
			dto.CommandStatus(pm.Status),
			pm.Area,
			pm.Priority,
			pm.CreatedBy,
		)
		if err != nil {
			return nil, err
		}
		product.SetSideDishes(sideDishesByLine[pm.ID])
		product.SetChoices(choicesByLine[pm.ID])
		product.RestoreTiming(pm.StartedAt, pm.CompletedAt)
		products = append(products, product)
	}

	aggregate, buildErr := openBill.NewAggregateFromRepository(
		model.ID,
		model.TemporalIdentifier,
		model.TotalAmount,
		model.Descriptor,
		products,
		model.CreatedBy,
		model.CreatedAt,
		model.UpdatedAt,
		model.DeletedAt,
		model.PaidAt,
	)
	if buildErr != nil {
		return nil, buildErr
	}
	aggregate.RestoreFulfillment(openBill.RestoreFulfillment(dto.OrderFulfillment{
		OrderType:       dto.OrderType(model.OrderType),
		CustomerName:    model.CustomerName,
		CustomerPhone:   model.CustomerPhone,
		DeliveryAddress: model.DeliveryAddress,
		DeliveryLat:     model.DeliveryLat,
		DeliveryLng:     model.DeliveryLng,
		DeliveryZoneID:  model.DeliveryZoneID,
		DeliveryFee:     model.DeliveryFee,
		DeliveryFeeBase: model.DeliveryFeeBase,
		DeliveryFeeICO:  model.DeliveryFeeICO,
		Origin:          model.toDTO(),

		DeliveryFeeICORate: model.DeliveryFeeICORate,
	}))
	return aggregate, nil
}

func (r *OpenBillRepository) Update(ctx context.Context, aggregate *openBill.Aggregate) error {
	return postgres.TenantTx(ctx, r.db, func(tx *gorm.DB) error {
		updateData := map[string]any{
			"total_amount":        aggregate.TotalAmount(),
			"temporal_identifier": aggregate.TemporalIdentifier(),
			"status":              string(aggregate.Status()),
			"updated_at":          aggregate.UpdatedAt(),
		}
		if aggregate.Descriptor() != nil {
			updateData["descriptor"] = aggregate.Descriptor()
		}
		if err := tx.Model(&openBillModel{}).Where("id = ? AND deleted_at IS NULL", aggregate.ID()).Updates(updateData).Error; err != nil {
			return err
		}

		var existingProducts []openBillProductModel
		if err := tx.Where("open_bill_id = ?", aggregate.ID()).Find(&existingProducts).Error; err != nil {
			return err
		}

		existingProductMap := make(map[string]*openBillProductModel)
		for i := range existingProducts {
			existingProductMap[existingProducts[i].ID] = &existingProducts[i]
		}

		requestedProductMap := make(map[string]*openBill.OpenBillProduct)
		for _, item := range aggregate.Products() {
			requestedProductMap[item.ID()] = item
		}

		for _, item := range aggregate.Products() {
			existing, exists := existingProductMap[item.ID()]
			now := time.Now()

			if exists {
				if existing.DeletedAt != nil {
					if err := tx.Model(existing).Updates(map[string]any{
						"quantity":   item.Quantity(),
						"notes":      item.Notes(),
						"status":     string(item.Status()),
						"area":       item.Area(),
						"priority":   item.Priority(),
						"updated_at": now,
						"deleted_at": nil,
					}).Error; err != nil {
						return err
					}
				} else {
					updateFields := map[string]any{"updated_at": now}
					if existing.Quantity != item.Quantity() {
						updateFields["quantity"] = item.Quantity()
					}
					notesChanged := (existing.Notes == nil && item.Notes() != nil) ||
						(existing.Notes != nil && item.Notes() == nil) ||
						(existing.Notes != nil && item.Notes() != nil && *existing.Notes != *item.Notes())
					if notesChanged {
						updateFields["notes"] = item.Notes()
					}
					if existing.Status != string(item.Status()) {
						updateFields["status"] = string(item.Status())
					}
					areaChanged := (existing.Area == nil && item.Area() != nil) ||
						(existing.Area != nil && item.Area() == nil) ||
						(existing.Area != nil && item.Area() != nil && *existing.Area != *item.Area())
					if areaChanged {
						updateFields["area"] = item.Area()
					}
					if existing.Priority != item.Priority() {
						updateFields["priority"] = item.Priority()
					}
					if len(updateFields) > 1 {
						if err := tx.Model(existing).Updates(updateFields).Error; err != nil {
							return err
						}
					}
				}
			} else {
				newProduct := &openBillProductModel{
					ID:         item.ID(),
					OpenBillID: aggregate.ID(),
					ProductID:  item.ProductID(),
					Quantity:   item.Quantity(),
					Notes:      item.Notes(),
					Status:     string(item.Status()),
					Area:       item.Area(),
					Priority:   item.Priority(),
					CreatedBy:  item.CreatedByID(),
					CreatedAt:  now,
					UpdatedAt:  now,
				}
				if err := tx.Create(newProduct).Error; err != nil {
					return err
				}
			}

			if err := replaceSideDishes(tx, item.ID(), item.SideDishes()); err != nil {
				return err
			}
			if err := replaceLineChoices(tx, item.ID(), item.Choices()); err != nil {
				return err
			}
		}

		for openBillProductID, existing := range existingProductMap {
			if _, inRequest := requestedProductMap[openBillProductID]; !inRequest && existing.DeletedAt == nil {
				now := time.Now()
				if err := tx.Model(existing).Updates(map[string]any{
					"deleted_at": &now,
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
				if err := tx.Where("open_bill_product_id = ?", openBillProductID).
					Delete(&openBillProductSideDishModel{}).Error; err != nil {
					return err
				}
				if err := replaceLineChoices(tx, openBillProductID, nil); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

func (r *OpenBillRepository) PayOrder(ctx context.Context, openBillID string) (*dto.Bill, error) {
	var bill *dto.Bill
	err := postgres.TenantTx(ctx, r.db, func(tx *gorm.DB) error {
		// Fetch the open bill
		var openBillModelInstance openBillModel
		if err := tx.Where("id = ? AND deleted_at IS NULL", openBillID).First(&openBillModelInstance).Error; err != nil {
			return err
		}

		// Fetch all non-deleted open_bill_products
		var openBillProducts []openBillProductModel
		if err := tx.Where("open_bill_id = ? AND deleted_at IS NULL", openBillID).Find(&openBillProducts).Error; err != nil {
			return err
		}

		now := time.Now()
		billModel := &billModel{
			TotalAmount:    openBillModelInstance.TotalAmount,
			DiscountAmount: decimal.Zero,
			VAT:            decimal.Zero,
			ICO:            decimal.Zero,
			Tip:            decimal.Zero,
			DocumentURL:    nil,
			CreatedAt:      now,
			UpdatedAt:      now,
		}

		if err := tx.Create(billModel).Error; err != nil {
			return err
		}

		// Create bill_products from non-deleted open_bill_products
		for _, openBillProduct := range openBillProducts {
			billProduct := &billProductModel{
				BillID:    billModel.ID,
				ProductID: openBillProduct.ProductID,
				Quantity:  openBillProduct.Quantity,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := tx.Create(billProduct).Error; err != nil {
				return err
			}
		}

		// Convert to DTO
		bill = &dto.Bill{
			ID:             billModel.ID,
			TotalAmount:    billModel.TotalAmount,
			DiscountAmount: billModel.DiscountAmount,
			VAT:            billModel.VAT,
			ICO:            billModel.ICO,
			Tip:            billModel.Tip,
			DocumentURL:    billModel.DocumentURL,
			CreatedAt:      billModel.CreatedAt,
			UpdatedAt:      billModel.UpdatedAt,
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return bill, nil
}

func (r *OpenBillRepository) FindAll(ctx context.Context, filter dto.OrderListFilter) ([]*dto.OpenBillWithCreator, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	type result struct {
		// Open Bill fields
		ID                 string
		TemporalIdentifier string
		TotalAmount        decimal.Decimal
		Status             string
		CreatedBy          *string
		Descriptor         *string
		CreatedAt          time.Time
		UpdatedAt          time.Time
		Fulfillment        fulfillmentRow `gorm:"embedded"`
		// User fields
		UserID       string
		UserUsername string
		UserName     string
	}

	var results []result
	query := db.
		Table("open_bills").
		Select(`
			open_bills.id,
			open_bills.temporal_identifier,
			open_bills.total_amount,
			open_bills.status,
			open_bills.created_by,
			open_bills.descriptor,
			open_bills.created_at,
			open_bills.updated_at,` + fulfillmentColumns + `
			users.id as user_id,
			users.username as user_username,
			users.name as user_name
		`).
		Joins("INNER JOIN users ON open_bills.created_by = users.id AND users.deleted_at IS NULL").
		Where("open_bills.deleted_at IS NULL")
	err = applyOrderListFilter(query, filter).
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	openBills := make([]*dto.OpenBillWithCreator, len(results))
	for i, r := range results {
		openBills[i] = &dto.OpenBillWithCreator{
			ID:                 r.ID,
			TemporalIdentifier: r.TemporalIdentifier,
			TotalAmount:        r.TotalAmount,
			Status:             dto.CommandStatus(r.Status),
			CreatedBy: dto.OpenBillCreator{
				ID:       r.UserID,
				Username: r.UserUsername,
				Name:     r.UserName,
			},
			Descriptor:       r.Descriptor,
			CreatedAt:        r.CreatedAt,
			UpdatedAt:        r.UpdatedAt,
			PaidAt:           r.Fulfillment.PaidAt,
			OrderFulfillment: r.Fulfillment.toDTO(),
		}
	}

	return openBills, nil
}

func (r *OpenBillRepository) FindByIDWithProducts(ctx context.Context, id string) (*dto.OpenBillWithProducts, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	type billResult struct {
		// Open Bill fields
		ID                 string
		TemporalIdentifier string
		TotalAmount        decimal.Decimal
		Status             string
		CreatedBy          *string
		Descriptor         *string
		CreatedAt          time.Time
		UpdatedAt          time.Time
		Fulfillment        fulfillmentRow `gorm:"embedded"`
		// User fields
		UserID       string
		UserUsername string
		UserName     string
	}

	var result billResult
	err = db.
		Table("open_bills").
		Select(`
			open_bills.id,
			open_bills.temporal_identifier,
			open_bills.total_amount,
			open_bills.status,
			open_bills.created_by,
			open_bills.descriptor,
			open_bills.created_at,
			open_bills.updated_at,`+fulfillmentColumns+`
			users.id as user_id,
			users.username as user_username,
			users.name as user_name
		`).
		Joins("LEFT JOIN users ON open_bills.created_by = users.id AND users.deleted_at IS NULL").
		Where("open_bills.id = ? AND open_bills.deleted_at IS NULL", id).
		Scan(&result).Error

	if err != nil {
		return nil, err
	}
	// Scan reports no error for zero rows; without this an unknown id reads as an empty order.
	if result.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}

	type productResult struct {
		// Open Bill Product fields
		ID          string
		OpenBillID  string
		ProductID   string
		Quantity    int
		Notes       *string
		Status      string
		Area        *string
		Priority    int
		CreatedAt   time.Time
		StartedAt   *time.Time
		CompletedAt *time.Time
		// Product creator fields
		ProductCreatedByName string
		// Product fields
		ProductName                string
		ProductCategory            string
		ProductVersion             int
		ProductUnitPrice           decimal.Decimal
		ProductVAT                 decimal.Decimal
		ProductVATAmount           decimal.Decimal
		ProductICO                 decimal.Decimal
		ProductICOAmount           decimal.Decimal
		ProductDescription         *string
		ProductSKU                 string
		ProductTotalPriceWithTaxes decimal.Decimal
		ProductCreatedAt           time.Time
		ProductUpdatedAt           time.Time
	}

	var productResults []productResult

	err = db.
		Table("open_bills_products").
		Select(`
			open_bills_products.id,
			open_bills_products.open_bill_id,
			open_bills_products.product_id,
			open_bills_products.quantity,
			open_bills_products.notes,
			open_bills_products.status,
			open_bills_products.area,
			open_bills_products.priority,
			open_bills_products.created_at,
			open_bills_products.started_at,
			open_bills_products.completed_at,
			product_creator.name as product_created_by_name,
			products.name as product_name,
			products.category as product_category,
			products.version as product_version,
			products.unit_price as product_unit_price,
			products.vat as product_vat,
			products.vat_amount as product_vat_amount,
			products.ico as product_ico,
			products.ico_amount as product_ico_amount,
			products.description as product_description,
			products.sku as product_sku,
			products.total_price_with_taxes as product_total_price_with_taxes,
			products.created_at as product_created_at,
			products.updated_at as product_updated_at
		`).
		Joins("INNER JOIN products ON open_bills_products.product_id = products.id AND products.deleted_at IS NULL").
		Joins("LEFT JOIN users product_creator ON open_bills_products.created_by = product_creator.id AND product_creator.deleted_at IS NULL").
		Where("open_bills_products.open_bill_id = ? AND open_bills_products.deleted_at IS NULL", id).
		Order("open_bills_products.created_at ASC, open_bills_products.id ASC").
		Scan(&productResults).Error

	if err != nil {
		return nil, err
	}

	lineIDs := make([]string, len(productResults))
	for i, pr := range productResults {
		lineIDs[i] = pr.ID
	}
	sideDishesByLine, err := loadSideDishesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	choicesByLine, err := loadChoicesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}

	productDetails := make([]dto.OpenBillProductDetail, len(productResults))
	for i, pr := range productResults {
		productDetails[i] = dto.OpenBillProductDetail{
			OpenBillProductID: pr.ID,
			Product: dto.Product{
				ID:                  pr.ProductID,
				Name:                pr.ProductName,
				Category:            pr.ProductCategory,
				Version:             pr.ProductVersion,
				UnitPrice:           pr.ProductUnitPrice,
				VAT:                 pr.ProductVAT,
				VATAmount:           pr.ProductVATAmount,
				ICO:                 pr.ProductICO,
				ICOAmount:           pr.ProductICOAmount,
				Description:         pr.ProductDescription,
				SKU:                 pr.ProductSKU,
				TotalPriceWithTaxes: pr.ProductTotalPriceWithTaxes,
				CreatedAt:           pr.ProductCreatedAt,
				UpdatedAt:           pr.ProductUpdatedAt,
			},
			Quantity:      pr.Quantity,
			Notes:         pr.Notes,
			Status:        dto.CommandStatus(pr.Status),
			Area:          pr.Area,
			Priority:      pr.Priority,
			SideDishes:    sideDishesByLine[pr.ID],
			Choices:       choicesByLine[pr.ID],
			CreatedAt:     pr.CreatedAt,
			CreatedByName: pr.ProductCreatedByName,
			StartedAt:     pr.StartedAt,
			CompletedAt:   pr.CompletedAt,
		}
	}

	createdBy := dto.OpenBillCreator{
		ID:       result.UserID,
		Username: result.UserUsername,
		Name:     result.UserName,
	}

	return &dto.OpenBillWithProducts{
		ID:                 result.ID,
		TemporalIdentifier: result.TemporalIdentifier,
		TotalAmount:        result.TotalAmount,
		Status:             dto.CommandStatus(result.Status),
		CreatedBy:          createdBy,
		Descriptor:         result.Descriptor,
		Products:           productDetails,
		CreatedAt:          result.CreatedAt,
		UpdatedAt:          result.UpdatedAt,
		PaidAt:             result.Fulfillment.PaidAt,
		OrderFulfillment:   result.Fulfillment.toDTO(),
	}, nil
}

// FindDeletedByCreatedAtBetween returns the soft-deleted (closed) open bills whose
// created_at falls within [from, to). These are the orders finalized during the
// window — paid, or discarded — and power the read-only "Órdenes cerradas hoy" list.
// Mirrors FindAll but selects the deleted rows instead of the active ones and orders
// by deleted_at (close time) so the most recently closed order shows first.
func (r *OpenBillRepository) FindDeletedByCreatedAtBetween(ctx context.Context, from, to time.Time, filter dto.OrderListFilter) ([]*dto.OpenBillWithCreator, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	type result struct {
		// Open Bill fields
		ID                 string
		TemporalIdentifier string
		TotalAmount        decimal.Decimal
		Status             string
		CreatedBy          *string
		Descriptor         *string
		CreatedAt          time.Time
		UpdatedAt          time.Time
		Fulfillment        fulfillmentRow `gorm:"embedded"`
		// User fields
		UserID       string
		UserUsername string
		UserName     string
	}

	var results []result
	query := db.
		Table("open_bills").
		Select(`
			open_bills.id,
			open_bills.temporal_identifier,
			open_bills.total_amount,
			open_bills.status,
			open_bills.created_by,
			open_bills.descriptor,
			open_bills.created_at,
			open_bills.updated_at,`+fulfillmentColumns+`
			users.id as user_id,
			users.username as user_username,
			users.name as user_name
		`).
		Joins("LEFT JOIN users ON open_bills.created_by = users.id AND users.deleted_at IS NULL").
		Where("open_bills.deleted_at IS NOT NULL AND open_bills.created_at >= ? AND open_bills.created_at < ?", from, to).
		Order("open_bills.deleted_at DESC")
	err = applyOrderListFilter(query, filter).
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	openBills := make([]*dto.OpenBillWithCreator, len(results))
	for i, res := range results {
		openBills[i] = &dto.OpenBillWithCreator{
			ID:                 res.ID,
			TemporalIdentifier: res.TemporalIdentifier,
			TotalAmount:        res.TotalAmount,
			Status:             dto.CommandStatus(res.Status),
			CreatedBy: dto.OpenBillCreator{
				ID:       res.UserID,
				Username: res.UserUsername,
				Name:     res.UserName,
			},
			Descriptor:       res.Descriptor,
			CreatedAt:        res.CreatedAt,
			UpdatedAt:        res.UpdatedAt,
			PaidAt:           res.Fulfillment.PaidAt,
			OrderFulfillment: res.Fulfillment.toDTO(),
		}
	}

	return openBills, nil
}

// FindByIDIncludingDeletedWithProducts is FindByIDWithProducts without the
// "open_bills.deleted_at IS NULL" guard, so a closed (paid/discarded) open bill can be
// loaded for the closed-order detail view and cuenta reprint. Its line items are still
// selected with deleted_at IS NULL — paying does not soft-delete the individual
// open_bills_products, so the bill reprints exactly the lines it was charged with.
func (r *OpenBillRepository) FindByIDIncludingDeletedWithProducts(ctx context.Context, id string) (*dto.OpenBillWithProducts, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	type billResult struct {
		// Open Bill fields
		ID                 string
		TemporalIdentifier string
		TotalAmount        decimal.Decimal
		Status             string
		CreatedBy          *string
		Descriptor         *string
		CreatedAt          time.Time
		UpdatedAt          time.Time
		Fulfillment        fulfillmentRow `gorm:"embedded"`
		// User fields
		UserID       string
		UserUsername string
		UserName     string
	}

	var result billResult
	err = db.
		Table("open_bills").
		Select(`
			open_bills.id,
			open_bills.temporal_identifier,
			open_bills.total_amount,
			open_bills.status,
			open_bills.created_by,
			open_bills.descriptor,
			open_bills.created_at,
			open_bills.updated_at,`+fulfillmentColumns+`
			users.id as user_id,
			users.username as user_username,
			users.name as user_name
		`).
		Joins("LEFT JOIN users ON open_bills.created_by = users.id AND users.deleted_at IS NULL").
		Where("open_bills.id = ?", id).
		Scan(&result).Error

	if err != nil {
		return nil, err
	}
	// Scan reports no error for zero rows; without this an unknown id reads as an empty order.
	if result.ID == "" {
		return nil, gorm.ErrRecordNotFound
	}

	type productResult struct {
		// Open Bill Product fields
		ID          string
		OpenBillID  string
		ProductID   string
		Quantity    int
		Notes       *string
		Status      string
		Area        *string
		Priority    int
		CreatedAt   time.Time
		StartedAt   *time.Time
		CompletedAt *time.Time
		// Product creator fields
		ProductCreatedByName string
		// Product fields
		ProductName                string
		ProductCategory            string
		ProductVersion             int
		ProductUnitPrice           decimal.Decimal
		ProductVAT                 decimal.Decimal
		ProductVATAmount           decimal.Decimal
		ProductICO                 decimal.Decimal
		ProductICOAmount           decimal.Decimal
		ProductDescription         *string
		ProductSKU                 string
		ProductTotalPriceWithTaxes decimal.Decimal
		ProductCreatedAt           time.Time
		ProductUpdatedAt           time.Time
	}

	var productResults []productResult

	err = db.
		Table("open_bills_products").
		Select(`
			open_bills_products.id,
			open_bills_products.open_bill_id,
			open_bills_products.product_id,
			open_bills_products.quantity,
			open_bills_products.notes,
			open_bills_products.status,
			open_bills_products.area,
			open_bills_products.priority,
			open_bills_products.created_at,
			open_bills_products.started_at,
			open_bills_products.completed_at,
			product_creator.name as product_created_by_name,
			products.name as product_name,
			products.category as product_category,
			products.version as product_version,
			products.unit_price as product_unit_price,
			products.vat as product_vat,
			products.vat_amount as product_vat_amount,
			products.ico as product_ico,
			products.ico_amount as product_ico_amount,
			products.description as product_description,
			products.sku as product_sku,
			products.total_price_with_taxes as product_total_price_with_taxes,
			products.created_at as product_created_at,
			products.updated_at as product_updated_at
		`).
		Joins("INNER JOIN products ON open_bills_products.product_id = products.id AND products.deleted_at IS NULL").
		Joins("LEFT JOIN users product_creator ON open_bills_products.created_by = product_creator.id AND product_creator.deleted_at IS NULL").
		Where("open_bills_products.open_bill_id = ? AND open_bills_products.deleted_at IS NULL", id).
		Order("open_bills_products.created_at ASC, open_bills_products.id ASC").
		Scan(&productResults).Error

	if err != nil {
		return nil, err
	}

	lineIDs := make([]string, len(productResults))
	for i, pr := range productResults {
		lineIDs[i] = pr.ID
	}
	sideDishesByLine, err := loadSideDishesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	choicesByLine, err := loadChoicesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}

	productDetails := make([]dto.OpenBillProductDetail, len(productResults))
	for i, pr := range productResults {
		productDetails[i] = dto.OpenBillProductDetail{
			OpenBillProductID: pr.ID,
			Product: dto.Product{
				ID:                  pr.ProductID,
				Name:                pr.ProductName,
				Category:            pr.ProductCategory,
				Version:             pr.ProductVersion,
				UnitPrice:           pr.ProductUnitPrice,
				VAT:                 pr.ProductVAT,
				VATAmount:           pr.ProductVATAmount,
				ICO:                 pr.ProductICO,
				ICOAmount:           pr.ProductICOAmount,
				Description:         pr.ProductDescription,
				SKU:                 pr.ProductSKU,
				TotalPriceWithTaxes: pr.ProductTotalPriceWithTaxes,
				CreatedAt:           pr.ProductCreatedAt,
				UpdatedAt:           pr.ProductUpdatedAt,
			},
			Quantity:      pr.Quantity,
			Notes:         pr.Notes,
			Status:        dto.CommandStatus(pr.Status),
			Area:          pr.Area,
			Priority:      pr.Priority,
			SideDishes:    sideDishesByLine[pr.ID],
			Choices:       choicesByLine[pr.ID],
			CreatedAt:     pr.CreatedAt,
			CreatedByName: pr.ProductCreatedByName,
			StartedAt:     pr.StartedAt,
			CompletedAt:   pr.CompletedAt,
		}
	}

	createdBy := dto.OpenBillCreator{
		ID:       result.UserID,
		Username: result.UserUsername,
		Name:     result.UserName,
	}

	return &dto.OpenBillWithProducts{
		ID:                 result.ID,
		TemporalIdentifier: result.TemporalIdentifier,
		TotalAmount:        result.TotalAmount,
		Status:             dto.CommandStatus(result.Status),
		CreatedBy:          createdBy,
		Descriptor:         result.Descriptor,
		Products:           productDetails,
		CreatedAt:          result.CreatedAt,
		UpdatedAt:          result.UpdatedAt,
		PaidAt:             result.Fulfillment.PaidAt,
		OrderFulfillment:   result.Fulfillment.toDTO(),
	}, nil
}

func (r *OpenBillRepository) GetProductPreparationResponsibilities(ctx context.Context, productIDs []string) ([]dto.ProductPreparationResponsibilityWithProduct, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	type result struct {
		ProductID   string
		ProductName string
		Area        string
		Priority    int
	}

	var results []result
	err = db.Table("product_preparation_responsibilities").
		Select(`
			product_preparation_responsibilities.product_id,
			products.name as product_name,
			product_preparation_responsibilities.area,
			product_preparation_responsibilities.priority
		`).
		Joins("INNER JOIN products ON product_preparation_responsibilities.product_id = products.id").
		Where("product_preparation_responsibilities.product_id IN ? AND product_preparation_responsibilities.deleted_at IS NULL", productIDs).
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	responsibilities := make([]dto.ProductPreparationResponsibilityWithProduct, len(results))
	for i, r := range results {
		responsibilities[i] = dto.ProductPreparationResponsibilityWithProduct{
			ProductID:   r.ProductID,
			ProductName: r.ProductName,
			Area:        r.Area,
			Priority:    r.Priority,
		}
	}

	return responsibilities, nil
}

func (r *OpenBillRepository) UpdateProductStatus(ctx context.Context, aggregate *openBill.Aggregate) error {
	return postgres.TenantTx(ctx, r.db, func(tx *gorm.DB) error {
		if err := tx.Model(&openBillModel{}).
			Where("id = ? AND deleted_at IS NULL", aggregate.ID()).
			Updates(map[string]any{
				"status":     string(aggregate.Status()),
				"updated_at": aggregate.UpdatedAt(),
			}).Error; err != nil {
			return err
		}

		for _, product := range aggregate.Products() {
			if err := tx.Model(&openBillProductModel{}).
				Where("id = ? AND deleted_at IS NULL", product.ID()).
				Updates(map[string]any{
					"status":       string(product.Status()),
					"started_at":   product.StartedAt(),
					"completed_at": product.CompletedAt(),
					"updated_at":   time.Now(),
				}).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (r *OpenBillRepository) FindPendingByArea(ctx context.Context, area string) ([]*dto.OpenBillProductSSE, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	type result struct {
		OpenBillProductID  string
		OpenBillID         string
		ProductName        string
		Quantity           int
		Notes              *string
		Area               string
		Status             string
		TemporalIdentifier string
		OrderType          dto.OrderType
		Priority           int
		CreatedAt          time.Time
		CompletedAt        *time.Time
		CreatedByName      string
	}

	var results []result
	err = db.Table("open_bills_products").
		Select(`
			open_bills_products.id as open_bill_product_id,
			open_bills_products.open_bill_id,
			products.name as product_name,
			open_bills_products.quantity,
			open_bills_products.notes,
			open_bills_products.area,
			open_bills_products.status,
			open_bills.temporal_identifier,
			open_bills.order_type,
			open_bills_products.priority,
			`+kitchenWaitingSince+` as created_at,
			CASE WHEN open_bills_products.status = 'completed' THEN `+lineCompletedAt+` END as completed_at,
			users.name as created_by_name
		`).
		Joins("INNER JOIN open_bills ON open_bills_products.open_bill_id = open_bills.id AND "+kitchenVisibleOpenBill).
		Joins("INNER JOIN products ON open_bills_products.product_id = products.id AND products.deleted_at IS NULL").
		Joins("LEFT JOIN users ON open_bills_products.created_by = users.id AND users.deleted_at IS NULL").
		// Stream every non-cancelled line of any comanda that still has >=1
		// unfinished line in this area. This keeps completed lines on the kitchen
		// board (rendered struck-through) until the whole comanda is done, so
		// strike-through state survives reload / reconnect. When the last pending
		// line is completed, the EXISTS fails for all the comanda's lines at once
		// and the whole card drops from the feed.
		Where(`open_bills_products.area = ?
			AND open_bills_products.status IN ('created', 'in_progress', 'completed')
			AND open_bills_products.deleted_at IS NULL
			AND EXISTS (
				SELECT 1 FROM open_bills_products p2
				WHERE p2.open_bill_id = open_bills_products.open_bill_id
					AND p2.area = open_bills_products.area
					AND p2.status IN ('created', 'in_progress')
					AND p2.deleted_at IS NULL
			)`, area).
		Order("open_bills_products.priority DESC, open_bills_products.created_at ASC").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	sseProducts := make([]*dto.OpenBillProductSSE, len(results))
	lineIDs := make([]string, len(results))
	for i, r := range results {
		sseProducts[i] = &dto.OpenBillProductSSE{
			OpenBillProductID:  r.OpenBillProductID,
			OpenBillID:         r.OpenBillID,
			ProductName:        r.ProductName,
			Quantity:           r.Quantity,
			Notes:              r.Notes,
			Area:               r.Area,
			Status:             r.Status,
			TemporalIdentifier: r.TemporalIdentifier,
			OrderType:          r.OrderType,
			Priority:           r.Priority,
			CreatedAt:          r.CreatedAt,
			CreatedByName:      r.CreatedByName,
			CompletedAt:        r.CompletedAt,
		}
		lineIDs[i] = r.OpenBillProductID
	}

	// Resolve each line's side dishes so the snapshot sent on (re)connect matches the
	// live created/updated events — otherwise the kitchen board loses side dishes on reload.
	sideDishesByLine, err := loadSideDishSSEByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	choicesByLine, err := loadChoicesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	for _, p := range sseProducts {
		p.SideDishes = sideDishesByLine[p.OpenBillProductID]
		p.Choices = choicesByLine[p.OpenBillProductID]
	}

	return sseProducts, nil
}

// FindCompletedByAreaBetween returns the completed lines of comandas that are fully
// done for the given area (no pending line left) and whose completion
// falls within [from, to). Powers the read-only "Comandas Listas" review view.
func (r *OpenBillRepository) FindCompletedByAreaBetween(ctx context.Context, area string, from, to time.Time) ([]*dto.OpenBillProductSSE, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	type result struct {
		OpenBillProductID  string
		OpenBillID         string
		ProductName        string
		Quantity           int
		Notes              *string
		Area               string
		Status             string
		TemporalIdentifier string
		OrderType          dto.OrderType
		Priority           int
		CreatedAt          time.Time
		CompletedAt        time.Time
		CreatedByName      string
	}

	var results []result
	err = db.Table("open_bills_products").
		Select(`
			open_bills_products.id as open_bill_product_id,
			open_bills_products.open_bill_id,
			products.name as product_name,
			open_bills_products.quantity,
			open_bills_products.notes,
			open_bills_products.area,
			open_bills_products.status,
			open_bills.temporal_identifier,
			open_bills.order_type,
			open_bills_products.priority,
			open_bills_products.created_at,
			`+lineCompletedAt+` as completed_at,
			users.name as created_by_name
		`).
		Joins("INNER JOIN open_bills ON open_bills_products.open_bill_id = open_bills.id AND "+kitchenVisibleOpenBill).
		Joins("INNER JOIN products ON open_bills_products.product_id = products.id AND products.deleted_at IS NULL").
		Joins("LEFT JOIN users ON open_bills_products.created_by = users.id AND users.deleted_at IS NULL").
		// Completed lines of comandas that no longer have any pending line in this
		// area (the inverse of the live board's EXISTS), completed within the window.
		Where(`open_bills_products.area = ?
			AND open_bills_products.status = 'completed'
			AND open_bills_products.deleted_at IS NULL
			AND `+lineCompletedAt+` >= ?
			AND `+lineCompletedAt+` < ?
			AND NOT EXISTS (
				SELECT 1 FROM open_bills_products p2
				WHERE p2.open_bill_id = open_bills_products.open_bill_id
					AND p2.area = open_bills_products.area
					AND p2.status IN ('created', 'in_progress')
					AND p2.deleted_at IS NULL
			)`, area, from, to).
		Order(lineCompletedAt + " DESC, open_bills_products.created_at ASC").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	sseProducts := make([]*dto.OpenBillProductSSE, len(results))
	lineIDs := make([]string, len(results))
	for i, res := range results {
		completedAt := res.CompletedAt
		sseProducts[i] = &dto.OpenBillProductSSE{
			OpenBillProductID:  res.OpenBillProductID,
			OpenBillID:         res.OpenBillID,
			ProductName:        res.ProductName,
			Quantity:           res.Quantity,
			Notes:              res.Notes,
			Area:               res.Area,
			Status:             res.Status,
			TemporalIdentifier: res.TemporalIdentifier,
			OrderType:          res.OrderType,
			Priority:           res.Priority,
			CreatedAt:          res.CreatedAt,
			CompletedAt:        &completedAt,
			CreatedByName:      res.CreatedByName,
		}
		lineIDs[i] = res.OpenBillProductID
	}

	// Resolve side dishes so the "Comandas Listas" review feed shows them too.
	sideDishesByLine, err := loadSideDishSSEByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	choicesByLine, err := loadChoicesByLine(db, lineIDs)
	if err != nil {
		return nil, err
	}
	for _, p := range sseProducts {
		p.SideDishes = sideDishesByLine[p.OpenBillProductID]
		p.Choices = choicesByLine[p.OpenBillProductID]
	}

	return sseProducts, nil
}

// FindOrderOrigin reads an order whether open, paid or voided.
func (r *OpenBillRepository) FindOrderOrigin(ctx context.Context, orderID string) (*dto.OrderOriginState, bool, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, false, err
	}
	var model openBillModel
	err = db.Where("id = ?", orderID).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &dto.OrderOriginState{PaidAt: model.PaidAt, CustomerPhone: model.CustomerPhone, Origin: model.toDTO()}, true, nil
}

// NewOrderOriginReader is the slice of the open bill repository the cloud's sync push reads.
func NewOrderOriginReader(db *gorm.DB) ports.OrderOriginReader {
	return &OpenBillRepository{db: db}
}

func (r *OpenBillRepository) SetPayment(ctx context.Context, openBillID string, strategy dto.PaymentStrategy, expiresAt *time.Time) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	return db.Model(&openBillModel{}).Where("id = ?", openBillID).
		Updates(map[string]any{"payment_strategy": string(strategy), "payment_expires_at": expiresAt}).Error
}

func (r *OpenBillRepository) SetPaymentReview(ctx context.Context, openBillID string, startedAt *time.Time) (bool, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return false, err
	}
	result := db.Model(&openBillModel{}).
		Where("id = ? AND deleted_at IS NULL AND paid_at IS NULL AND payment_strategy = ?", openBillID, string(dto.PaymentStrategyManual)).
		Update("payment_review_started_at", startedAt)
	return result.RowsAffected > 0, result.Error
}

func (r *OpenBillRepository) ListManualDue(ctx context.Context, now time.Time) ([]string, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var ids []string
	err = db.Model(&openBillModel{}).
		Where(`payment_strategy = ? AND deleted_at IS NULL AND paid_at IS NULL
			AND payment_review_started_at IS NULL AND payment_expires_at <= ?`, string(dto.PaymentStrategyManual), now).
		Order("payment_expires_at ASC").Pluck("id", &ids).Error
	return ids, err
}

func (r *OpenBillRepository) FindPaymentState(ctx context.Context, openBillID string) (*dto.OrderPaymentState, bool, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, false, err
	}
	var row struct {
		PaymentStrategy *string
		Paid            bool
		Voided          bool
	}
	result := db.Table("open_bills").
		Select("payment_strategy, (paid_at IS NOT NULL) AS paid, (deleted_at IS NOT NULL) AS voided").
		Where("id = ?", openBillID).Limit(1).Scan(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, false, result.Error
	}
	state := &dto.OrderPaymentState{Paid: row.Paid, Voided: row.Voided}
	if row.PaymentStrategy != nil {
		strategy := dto.PaymentStrategy(*row.PaymentStrategy)
		state.Strategy = &strategy
	}
	return state, true, nil
}
