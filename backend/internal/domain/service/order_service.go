package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"time"

	"laguna-escondida/backend/internal/domain/aggregate/bill"
	"laguna-escondida/backend/internal/domain/aggregate/customer"
	openBill "laguna-escondida/backend/internal/domain/aggregate/open_bill"
	openBillError "laguna-escondida/backend/internal/domain/aggregate/open_bill/error"
	"laguna-escondida/backend/internal/domain/aggregate/product"
	"laguna-escondida/backend/internal/domain/aggregate/shared"
	"laguna-escondida/backend/internal/domain/command"
	"laguna-escondida/backend/internal/domain/dto"
	orderError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/tenant"
	pkgports "laguna-escondida/backend/pkg/domain/ports"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
)

const OpenBillProductCreatedEventType = "open_bill_product.created"
const OpenBillProductCancelledEventType = "open_bill_product.cancelled"
const OpenBillProductUpdatedEventType = "open_bill_product.updated"

type OrderService struct {
	logger                      *slog.Logger
	openBillRepo                ports.OpenBillRepository
	productRepo                 ports.ProductRepository
	billRepo                    ports.BillRepository
	pendingInvoiceRepo          ports.PendingInvoiceRepository
	pendingInvoiceInitialStatus dto.PendingInvoiceStatus
	billOwnerRepo               ports.BillOwnerRepository
	unitOfWork                  ports.UnitOfWork
	eventBus                    pkgports.EventBus
	userRepo                    ports.UserRepository
	openBillProductSSENotifier  ports.OpenBillProductSSENotifier
	outboxRepo                  ports.SyncOutboxRepository
	syncIdentity                dto.SyncIdentity
	taxConfig                   dto.TaxConfig
	productIngredientRepo       ports.ProductIngredientRepository
	plateOptionSlotRepo         ports.PlateOptionSlotRepository
	deliveryZoneFinder          ports.DeliveryZoneFinder
	deliveryEnabled             bool
	phoneHomeRegion             string
	orderingSettings            ports.OrganizationSettingsRepository
	contacts                    ports.ContactRecorder
	marketingEvents             ports.MarketingEventRecorder
	publisher                   ports.EventPublisher
	paymentLinks                *PaymentLinkService
	paymentSettings             *PaymentSettingsService
	paymentQR                   *PaymentQRService
	deliveries                  ports.DeliveryRepository
	now                         func() time.Time
}

// OrderServiceOption adjusts an OrderService to the binary it runs in.
type OrderServiceOption func(*OrderService)

// WithDeliveryEnabled false refuses every delivery: the box has no zones, and a delivery
// taken there would never be dispatched.
func WithDeliveryEnabled(enabled bool) OrderServiceOption {
	return func(s *OrderService) { s.deliveryEnabled = enabled }
}

// WithOrderingSettings gates takeaway and delivery creation on the organization's pause and hours.
func WithOrderingSettings(repo ports.OrganizationSettingsRepository) OrderServiceOption {
	return func(s *OrderService) { s.orderingSettings = repo }
}

// WithContactRecorder keeps a contact per phone for the orders the customer agent takes.
func WithContactRecorder(contacts ports.ContactRecorder) OrderServiceOption {
	return func(s *OrderService) { s.contacts = contacts }
}

// WithMarketingEvents records order.paid and order.cancelled for agent orders, in their transactions.
func WithMarketingEvents(events ports.MarketingEventRecorder) OrderServiceOption {
	return func(s *OrderService) { s.marketingEvents = events }
}

// WithEventPublisher stores order.created and order.paid in the order's own transaction; nil publishes nothing.
func WithEventPublisher(publisher ports.EventPublisher) OrderServiceOption {
	return func(s *OrderService) { s.publisher = publisher }
}

// WithPaymentLinks gives agent orders a Wompi link, and refuses them where Wompi isn't configured.
func WithPaymentLinks(links *PaymentLinkService) OrderServiceOption {
	return func(s *OrderService) { s.paymentLinks = links }
}

// WithPaymentSettings lets each organization choose how its agent orders are paid (cloud only).
func WithPaymentSettings(settings *PaymentSettingsService) OrderServiceOption {
	return func(s *OrderService) { s.paymentSettings = settings }
}

// WithPaymentQR gives wompi agent orders a Bancolombia QR beside their link (cloud only).
func WithPaymentQR(qr *PaymentQRService) OrderServiceOption {
	return func(s *OrderService) { s.paymentQR = qr }
}

// WithOrderPlateOptionSlots resolves lines of plates with option slots from their choices.
func WithOrderPlateOptionSlots(repo ports.PlateOptionSlotRepository) OrderServiceOption {
	return func(s *OrderService) { s.plateOptionSlotRepo = repo }
}

// WithDeliveryTracking stamps when a paid takeaway or delivery order becomes ready (cloud only).
func WithDeliveryTracking(repo ports.DeliveryRepository) OrderServiceOption {
	return func(s *OrderService) { s.deliveries = repo }
}

func WithClock(now func() time.Time) OrderServiceOption {
	return func(s *OrderService) { s.now = now }
}

func (s *OrderService) apply(opts []OrderServiceOption) *OrderService {
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func NewOrderService(
	openBillRepo ports.OpenBillRepository,
	productRepo ports.ProductRepository,
	billRepo ports.BillRepository,
	pendingInvoiceRepo ports.PendingInvoiceRepository,
	pendingInvoiceInitialStatus dto.PendingInvoiceStatus,
	billOwnerRepo ports.BillOwnerRepository,
	unitOfWork ports.UnitOfWork,
	eventBus pkgports.EventBus,
	outboxRepo ports.SyncOutboxRepository,
	syncIdentity dto.SyncIdentity,
	productIngredientRepo ports.ProductIngredientRepository,
	deliveryZoneFinder ports.DeliveryZoneFinder,
	phoneHomeRegion string,
	opts ...OrderServiceOption,
) *OrderService {
	return (&OrderService{
		openBillRepo:                openBillRepo,
		productRepo:                 productRepo,
		taxConfig:                   dto.GetDefaultTaxConfig(),
		billRepo:                    billRepo,
		pendingInvoiceRepo:          pendingInvoiceRepo,
		pendingInvoiceInitialStatus: pendingInvoiceInitialStatus,
		billOwnerRepo:               billOwnerRepo,
		unitOfWork:                  unitOfWork,
		eventBus:                    eventBus,
		outboxRepo:                  outboxRepo,
		syncIdentity:                syncIdentity,
		productIngredientRepo:       productIngredientRepo,
		deliveryZoneFinder:          deliveryZoneFinder,
		deliveryEnabled:             true,
		phoneHomeRegion:             phoneHomeRegion,
		now:                         time.Now,
	}).apply(opts)
}

func NewOrderServiceWithSSE(
	logger *slog.Logger,
	openBillRepo ports.OpenBillRepository,
	productRepo ports.ProductRepository,
	billRepo ports.BillRepository,
	pendingInvoiceRepo ports.PendingInvoiceRepository,
	pendingInvoiceInitialStatus dto.PendingInvoiceStatus,
	billOwnerRepo ports.BillOwnerRepository,
	unitOfWork ports.UnitOfWork,
	eventBus pkgports.EventBus,
	userRepo ports.UserRepository,
	openBillProductSSENotifier ports.OpenBillProductSSENotifier,
	outboxRepo ports.SyncOutboxRepository,
	syncIdentity dto.SyncIdentity,
	productIngredientRepo ports.ProductIngredientRepository,
	deliveryZoneFinder ports.DeliveryZoneFinder,
	phoneHomeRegion string,
	opts ...OrderServiceOption,
) *OrderService {
	return (&OrderService{
		logger:                      logger,
		openBillRepo:                openBillRepo,
		productRepo:                 productRepo,
		taxConfig:                   dto.GetDefaultTaxConfig(),
		billRepo:                    billRepo,
		pendingInvoiceRepo:          pendingInvoiceRepo,
		pendingInvoiceInitialStatus: pendingInvoiceInitialStatus,
		billOwnerRepo:               billOwnerRepo,
		unitOfWork:                  unitOfWork,
		eventBus:                    eventBus,
		userRepo:                    userRepo,
		openBillProductSSENotifier:  openBillProductSSENotifier,
		outboxRepo:                  outboxRepo,
		syncIdentity:                syncIdentity,
		productIngredientRepo:       productIngredientRepo,
		deliveryZoneFinder:          deliveryZoneFinder,
		deliveryEnabled:             true,
		phoneHomeRegion:             phoneHomeRegion,
		now:                         time.Now,
	}).apply(opts)
}

// CreateOrder creates a new open order with the specified products
// If productIDs is empty, creates an empty order
func (s *OrderService) CreateOrder(
	ctx context.Context,
	req *dto.CreateOrderRequest,
	user dto.UserDomain,
) (*dto.OpenBill, error) {
	agent := permissions.IsAgentOnly(user.RoleIDs)
	var settings *dto.PaymentSettings
	if agent && s.paymentSettings != nil {
		var settingsErr error
		if settings, settingsErr = s.paymentSettings.Get(ctx); settingsErr != nil {
			return nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, settingsErr)
		}
	}
	manual := settings != nil && settings.Strategy == dto.PaymentStrategyManual
	fulfillment, resolveErr := s.resolveFulfillment(ctx, req.OrderContactRequest, agent, agent && !manual)
	if resolveErr != nil {
		return nil, resolveErr
	}
	if agent && !fulfillment.OrderType().IsHeldUntilPaid() {
		return nil, orderError.ErrAgentOrderTypeNotAllowed
	}
	origin, droppedOrigin, originErr := shared.NewOrigin(req.Origin, s.now())
	if originErr != nil {
		return nil, originErr
	}
	if len(droppedOrigin) > 0 && s.logger != nil {
		s.logger.WarnContext(ctx, "dropped invalid attribution fields from an order", slog.Any("fields", droppedOrigin))
	}
	if agent {
		var requested *string
		if req.Origin != nil {
			requested = req.Origin.Channel
		}
		channel, channelErr := shared.AgentOriginChannel(fulfillment.CustomerIdentity(), requested)
		if channelErr != nil {
			return nil, channelErr
		}
		origin.Channel = &channel
		if identity := fulfillment.CustomerIdentity(); identity != nil {
			origin.UserID = &identity.ID
		}
	}
	fulfillment = fulfillment.WithOrigin(origin)

	// Reject a duplicate before doing any work: two active orders must never share a
	// temporal identifier. "Active" excludes completed/cancelled/deleted orders, so a
	// finalized order's identifier can be reused.
	duplicateActive, checkErr := s.openBillRepo.ExistsActiveByTemporalIdentifier(ctx, req.TemporalIdentifier)
	if checkErr != nil {
		return nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, checkErr)
	}
	if duplicateActive {
		return nil, orderError.ErrDuplicateTemporalIdentifier
	}

	var products []*dto.Product
	totalAmount := decimal.Zero
	var openBillProducts []*openBill.OpenBillProduct

	if len(req.Products) > 0 {
		var err error
		uniqueProductIDs := lo.Uniq(lo.Map(req.Products, func(item dto.OrderProductItem, _ int) string {
			return item.ProductID
		}))

		products, err = s.productRepo.FindByIDs(ctx, uniqueProductIDs)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}

		if len(products) != len(uniqueProductIDs) {
			return nil, orderError.ErrProductNotFound
		}
		if agent && anyHiddenFromAgent(products) {
			return nil, orderError.ErrProductNotAvailableToAgent
		}

		responsibilities, err := s.openBillRepo.GetProductPreparationResponsibilities(ctx, uniqueProductIDs)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}

		responsibilityMap := make(map[string]*dto.ProductPreparationResponsibilityWithProduct)
		for i := range responsibilities {
			responsibilityMap[responsibilities[i].ProductID] = &responsibilities[i]
		}

		productPriceMap := make(map[string]*dto.Product)
		for _, product := range products {
			productPriceMap[product.ID] = product
		}

		resolvedProducts := make([]dto.OrderProductItem, 0, len(req.Products))
		for _, item := range req.Products {
			product, productExists := productPriceMap[item.ProductID]
			if productExists {
				totalAmount = totalAmount.Add(product.TotalPriceWithTaxes.Mul(decimal.NewFromInt(int64(item.Quantity))))
			}

			var area *string
			priority := 0
			if resp, exists := responsibilityMap[item.ProductID]; exists {
				area = &resp.Area
				priority = resp.Priority
			}

			var resolvedSideDishes []dto.SideDishSelection
			var resolvedChoices []dto.LineChoice
			if productExists {
				resolvedSideDishes, resolvedChoices, err = s.resolveLineSelections(ctx, product, item)
				if err != nil {
					return nil, err
				}
			}

			openBillProduct, err := openBill.NewOpenBillProduct(
				item.OpenBillProductID,
				item.ProductID,
				item.Quantity,
				item.Notes,
				area,
				priority,
				user.ID,
			)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
			}
			openBillProduct.SetSideDishes(resolvedSideDishes)
			openBillProduct.SetChoices(resolvedChoices)
			openBillProducts = append(openBillProducts, openBillProduct)

			resolvedItem := item
			resolvedItem.SideDishes = resolvedSideDishes
			resolvedItem.ResolvedChoices = resolvedChoices
			resolvedProducts = append(resolvedProducts, resolvedItem)
		}
		req.Products = resolvedProducts
	}

	openBillAggregate, err := openBill.NewAggregateWithFulfillment(
		req.OpenBillID,
		req.TemporalIdentifier,
		req.Descriptor,
		totalAmount,
		openBillProducts,
		user.ID,
		fulfillment,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
	}

	openBillDTO := openBillAggregate.ToDTO()
	openBillDTO.CreatedByID = user.ID
	if settings != nil {
		strategy := settings.Strategy
		openBillDTO.PaymentStrategy = &strategy
		if manual {
			// Postgres keeps microseconds; truncate so the create response matches what later reads return.
			expiresAt := s.now().Add(time.Duration(settings.ManualWindowMinutes) * time.Minute).Truncate(time.Microsecond)
			openBillDTO.PaymentExpiresAt = &expiresAt
			s.showManualPayment(&openBillDTO.OrderFulfillment, settings)
		}
	}

	if len(products) > 0 {
		productDTOs := make([]dto.Product, len(products))
		for i, p := range products {
			productDTOs[i] = *p
		}
		openBillDTO.Products = productDTOs
	}

	// Persist the order and its sync-outbox row in one transaction (Option A): the
	// business change and the row that replicates it to peers commit or roll back
	// together, so a created order can never be lost from the sync log.
	if err := s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		contact, err := s.touchAgentContact(ctx, user, openBillAggregate.Fulfillment())
		if err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}
		if contact != nil {
			openBillAggregate.LinkContact(contact.ID)
			openBillDTO.ContactID = &contact.ID
		}
		if err := s.openBillRepo.Create(ctx, openBillAggregate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}
		if openBillDTO.PaymentStrategy != nil {
			if err := s.openBillRepo.SetPayment(ctx, req.OpenBillID, *openBillDTO.PaymentStrategy, openBillDTO.PaymentExpiresAt); err != nil {
				return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
			}
		}
		if err := s.appendOpenBillOutbox(ctx, openBillDTO, user.ID, openBillSyncProducts(openBillAggregate), dto.SyncOperationCreate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}
		if err := s.publishOrderCreated(ctx, openBillDTO); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// Publish event for SSE notifications after the commit, so subscribers only ever
	// react to an order that is durably persisted.
	if len(req.Products) > 0 {
		event := dto.NewOrderCreatedEvent(
			req.OpenBillID,
			req.TemporalIdentifier,
			user.ID,
			openBillDTO.CreatedAt,
			req.Products,
		)
		event.OrderType = openBillAggregate.OrderType()
		event.OrganizationID, _ = tenant.OrgFrom(ctx)
		if err := s.eventBus.Publish(ctx, event); err != nil {
			s.logger.ErrorContext(ctx, "failed to publish order created event", slog.Any("error", err))
		}
	}

	if agent && !manual && s.paymentLinks != nil {
		link := s.paymentLinks.CreateForOrder(ctx, openBillDTO)
		openBillDTO.PaymentURL = s.paymentLinks.URL(link)
		// The link comes first and is never held back by the QR: any QR failure leaves the order with the link only.
		if link != nil && s.paymentQR != nil {
			openBillDTO.PaymentQRURL = s.paymentQR.CreateForOrder(ctx, openBillDTO, req.PaymentTermsAccepted, link.ExpiresAt)
		}
	}

	return openBillDTO, nil
}

func originChannel(origin *dto.Origin) *string {
	if origin == nil {
		return nil
	}
	return origin.Channel
}

func (s *OrderService) publishOrderCreated(ctx context.Context, order *dto.OpenBill) error {
	if s.publisher == nil {
		return nil
	}
	meta, err := newDomainEventMeta(ctx, dto.DomainEventOrderCreated, order.ID, order.CreatedAt)
	if err != nil {
		return err
	}
	return s.publisher.Publish(ctx, dto.OrderCreated{
		DomainEventMeta: meta,
		OrderType:       order.OrderType,
		Total:           order.TotalAmount,
		CustomerName:    order.CustomerName,
		CustomerPhone:   order.CustomerPhone,
		DeliveryZoneID:  order.DeliveryZoneID,
		Channel:         originChannel(order.Origin),
	})
}

func (s *OrderService) publishOrderPaid(ctx context.Context, order *dto.OpenBill, amountPaid decimal.Decimal, paidAt time.Time) error {
	if s.publisher == nil {
		return nil
	}
	meta, err := newDomainEventMeta(ctx, dto.DomainEventOrderPaid, order.ID, paidAt)
	if err != nil {
		return err
	}
	return s.publisher.Publish(ctx, dto.OrderPaid{
		DomainEventMeta: meta,
		OrderType:       order.OrderType,
		Total:           order.TotalAmount,
		AmountPaid:      amountPaid,
		CustomerName:    order.CustomerName,
		CustomerPhone:   order.CustomerPhone,
		DeliveryZoneID:  order.DeliveryZoneID,
		Channel:         originChannel(order.Origin),
	})
}

// touchAgentContact keeps the guest's contact for an order the customer agent took and returns it;
// nil means the order is not linked (a staff order, or one with neither phone nor identity).
func (s *OrderService) touchAgentContact(ctx context.Context, user dto.UserDomain, fulfillment openBill.Fulfillment) (*dto.Contact, error) {
	order := fulfillment.ToDTO()
	identity := fulfillment.CustomerIdentity()
	if !permissions.IsAgentOnly(user.RoleIDs) || (order.CustomerPhone == nil && identity == nil) {
		return nil, nil
	}
	if s.contacts == nil {
		return nil, fmt.Errorf("%w: no contact recorder for an agent order", orderError.ErrOrderCreationFailed)
	}
	var phone string
	if order.CustomerPhone != nil {
		phone = *order.CustomerPhone
	}
	var attribution *dto.Attribution
	if order.Origin != nil {
		attribution = order.Origin.Attribution
	}
	return s.contacts.Touch(ctx, dto.ContactTouch{
		Phone: phone, Identity: identity, Name: order.CustomerName, Attribution: attribution, At: s.now(),
	})
}

// recordOrderEvent is a no-op unless marketing events are wired; the recorder skips orders without a channel.
func (s *OrderService) recordOrderEvent(ctx context.Context, eventType dto.MarketingEventType, orderID string, fulfillment dto.OrderFulfillment, amount decimal.Decimal, at time.Time) error {
	if s.marketingEvents == nil || fulfillment.Origin == nil {
		return nil
	}
	return s.marketingEvents.RecordOrder(ctx, eventType, dto.MarketingOrderSubject{
		OrderID: orderID, CustomerPhone: fulfillment.CustomerPhone, Origin: fulfillment.Origin, Amount: amount, OccurredAt: at,
	})
}

// resolveFulfillment validates type, contact and location, and places a delivery in the oldest
// active zone containing its pin. No active zone means no delivery (fail closed).
func (s *OrderService) resolveFulfillment(ctx context.Context, req dto.OrderContactRequest, agentCaller, needsPaymentLinks bool) (openBill.Fulfillment, error) {
	fulfillment, err := openBill.NewFulfillment(req, s.phoneHomeRegion, agentCaller)
	if err != nil {
		return openBill.Fulfillment{}, err
	}
	if fulfillment.IsDelivery() && !s.deliveryEnabled {
		return openBill.Fulfillment{}, orderError.ErrDeliveryCloudOnly
	}
	// Before the zone check, so a paused delivery says paused rather than outside the zone.
	if err = s.requireOrderingAvailable(ctx, fulfillment.OrderType()); err != nil {
		return openBill.Fulfillment{}, err
	}
	if needsPaymentLinks {
		if err = s.requirePaymentLinks(ctx); err != nil {
			return openBill.Fulfillment{}, err
		}
	}
	if !fulfillment.IsDelivery() {
		return fulfillment, nil
	}

	zones, err := s.deliveryZoneFinder.ListActive(ctx)
	if err != nil {
		return openBill.Fulfillment{}, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
	}
	lat, lng := fulfillment.DeliveryLocation()
	zone, ok := findContainingZone(zones, lat.InexactFloat64(), lng.InexactFloat64())
	if !ok {
		return openBill.Fulfillment{}, orderError.ErrOutsideDeliveryZone
	}
	return fulfillment.InZone(zone.ID, zone.DeliveryFeeAmounts), nil
}

// requirePaymentLinks: an agent order is paid only through its link, so none is taken without Wompi.
func (s *OrderService) requirePaymentLinks(ctx context.Context) error {
	if s.paymentLinks == nil {
		return nil
	}
	configured, err := s.paymentLinks.Configured(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
	}
	if !configured {
		return orderError.ErrPaymentLinksNotConfigured
	}
	return nil
}

// requireOrderingAvailable applies to staff orders too: a pause means the kitchen can't take more.
func (s *OrderService) requireOrderingAvailable(ctx context.Context, orderType dto.OrderType) error {
	if s.orderingSettings == nil || !orderType.IsHeldUntilPaid() {
		return nil
	}
	view, err := s.orderingSettings.Get(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
	}
	availability, err := EvaluateOrderingAvailability(view.Ordering, view.Timezone, s.now())
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
	}
	result := availability.Takeaway
	if orderType == dto.OrderTypeDelivery {
		result = availability.Delivery
	}
	switch {
	case result.Available:
		return nil
	case result.Reason != nil && *result.Reason == dto.AvailabilityReasonPaused:
		return &orderError.OrderingPausedError{OrderType: string(orderType), PausedReason: result.PausedReason}
	default:
		return &orderError.OutsideOrderingHoursError{OrderType: string(orderType), NextOpensAt: result.NextOpensAt}
	}
}

// resolveLineSelections resolves a line against its plate's option slots. Side-dish quantities
// are refused: slots replaced them, and a line naming them is from a client that predates that.
func (s *OrderService) resolveLineSelections(ctx context.Context, product *dto.Product, item dto.OrderProductItem) ([]dto.SideDishSelection, []dto.LineChoice, error) {
	if len(item.SideDishes) > 0 {
		return nil, nil, orderError.ErrSideDishesNotSupported
	}

	var slots []dto.PlateOptionSlot
	if product.ProductType == dto.ProductTypeComposite && s.plateOptionSlotRepo != nil {
		var err error
		slots, err = s.plateOptionSlotRepo.FindByCompositeProductID(ctx, product.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %w", orderError.ErrOrderCreationFailed, err)
		}
	}

	if len(slots) == 0 {
		if len(item.Choices) > 0 {
			return nil, nil, fmt.Errorf("%w: %s has no option slots", orderError.ErrInvalidLineChoice, product.Name)
		}
		return nil, nil, nil
	}
	return resolveChoices(product, slots, item.Choices)
}

// resolveChoices picks one choice per slot, the given one or the slot's default, and sums the
// chosen bundles per ingredient into the line's side-dish selections.
func resolveChoices(product *dto.Product, slots []dto.PlateOptionSlot, choiceIDs []string) ([]dto.SideDishSelection, []dto.LineChoice, error) {
	type slotChoice struct {
		slot   *dto.PlateOptionSlot
		choice *dto.PlateOptionChoice
	}
	byChoiceID := make(map[string]slotChoice)
	for i := range slots {
		for j := range slots[i].Choices {
			byChoiceID[slots[i].Choices[j].ID] = slotChoice{slot: &slots[i], choice: &slots[i].Choices[j]}
		}
	}

	picked := make(map[string]*dto.PlateOptionChoice, len(slots))
	for _, id := range choiceIDs {
		sc, ok := byChoiceID[id]
		if !ok {
			return nil, nil, fmt.Errorf("%w: choice %s is not an option of %s", orderError.ErrInvalidLineChoice, id, product.Name)
		}
		if _, taken := picked[sc.slot.ID]; taken {
			return nil, nil, fmt.Errorf("%w: the %q slot of %s takes one choice", orderError.ErrInvalidLineChoice, sc.slot.Name, product.Name)
		}
		picked[sc.slot.ID] = sc.choice
	}

	qtyByIngredient := make(map[string]int)
	choices := make([]dto.LineChoice, 0, len(slots))
	for i := range slots {
		slot := &slots[i]
		choice, ok := picked[slot.ID]
		if !ok {
			choice = defaultChoice(slot)
		}
		if choice == nil {
			return nil, nil, fmt.Errorf("%w: the %q slot of %s has no default", orderError.ErrInvalidLineChoice, slot.Name, product.Name)
		}
		choices = append(choices, dto.LineChoice{
			SlotID: slot.ID, SlotName: slot.Name, ChoiceID: choice.ID, ChoiceName: choice.Name,
			IsException: !choice.IsDefault,
		})
		for _, it := range choice.Items {
			qtyByIngredient[it.IngredientProductID] += it.Quantity
		}
	}

	var selections []dto.SideDishSelection
	for ingredientID, qty := range qtyByIngredient {
		selections = append(selections, dto.SideDishSelection{IngredientProductID: ingredientID, Quantity: qty})
	}
	sort.Slice(selections, func(i, j int) bool {
		return selections[i].IngredientProductID < selections[j].IngredientProductID
	})
	return selections, choices, nil
}

func defaultChoice(slot *dto.PlateOptionSlot) *dto.PlateOptionChoice {
	for i := range slot.Choices {
		if slot.Choices[i].IsDefault {
			return &slot.Choices[i]
		}
	}
	return nil
}

// openBillSyncProducts snapshots an aggregate's line items — including each product's
// kitchen status/area/priority — for an open_bill sync payload, so status transitions
// (complete/cancel/in_progress) replicate to peers, not just header/quantity changes.
func openBillSyncProducts(aggregate *openBill.Aggregate) []dto.OpenBillSyncProduct {
	products := aggregate.Products()
	items := make([]dto.OpenBillSyncProduct, 0, len(products))
	for _, p := range products {
		items = append(items, dto.OpenBillSyncProduct{
			OpenBillProductID: p.ID(),
			ProductID:         p.ProductID(),
			Quantity:          p.Quantity(),
			Notes:             p.Notes(),
			Status:            p.Status(),
			Area:              p.Area(),
			Priority:          p.Priority(),
			CreatedBy:         p.CreatedByID(),
			SideDishes:        p.SideDishes(),
			Choices:           p.Choices(),
			StartedAt:         p.StartedAt(),
			CompletedAt:       p.CompletedAt(),
		})
	}
	return items
}

// appendOpenBillOutbox writes one sync_outbox row describing an open_bill change.
// It must be called inside a UnitOfWork transaction so the row commits atomically
// with the business change (Option A). The payload is a full snapshot of the order.
func (s *OrderService) appendOpenBillOutbox(
	ctx context.Context,
	openBillDTO *dto.OpenBill,
	createdByID string,
	products []dto.OpenBillSyncProduct,
	operation dto.SyncOperation,
) error {
	opID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate open_bill outbox op_id: %w", err)
	}

	payload := dto.OpenBillSyncPayload{
		ID:                 openBillDTO.ID,
		TemporalIdentifier: openBillDTO.TemporalIdentifier,
		Descriptor:         openBillDTO.Descriptor,
		TotalAmount:        openBillDTO.TotalAmount,
		Status:             openBillDTO.Status,
		CreatedByID:        createdByID,
		Products:           products,
		CreatedAt:          openBillDTO.CreatedAt,
		UpdatedAt:          openBillDTO.UpdatedAt,
		ClosedAt:           openBillDTO.ClosedAt,
		PaidAt:             openBillDTO.PaidAt,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal open_bill sync payload: %w", err)
	}

	return s.outboxRepo.Append(ctx, &dto.SyncOutboxEntry{
		OpID:         opID.String(),
		OriginNodeID: s.syncIdentity.NodeID,
		EntityType:   dto.SyncEntityOpenBill,
		EntityID:     openBillDTO.ID,
		Operation:    operation,
		Payload:      payloadBytes,
	})
}

// appendOpenBillDeleteOutbox writes a delete (tombstone) sync_outbox row for an
// open_bill. It must be called inside a UnitOfWork transaction (Option A).
func (s *OrderService) appendOpenBillDeleteOutbox(ctx context.Context, openBillID string) error {
	opID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate open_bill outbox op_id: %w", err)
	}

	payloadBytes, err := json.Marshal(dto.SyncTombstone{ID: openBillID})
	if err != nil {
		return fmt.Errorf("marshal open_bill tombstone: %w", err)
	}

	return s.outboxRepo.Append(ctx, &dto.SyncOutboxEntry{
		OpID:         opID.String(),
		OriginNodeID: s.syncIdentity.NodeID,
		EntityType:   dto.SyncEntityOpenBill,
		EntityID:     openBillID,
		Operation:    dto.SyncOperationDelete,
		Payload:      payloadBytes,
	})
}

func anyHiddenFromAgent(products []*dto.Product) bool {
	return lo.SomeBy(products, func(p *dto.Product) bool { return !p.AvailableToAgent })
}

// UpdateOrder updates an existing open order with new products and quantities
// If product is new, creates it with quantity
// If product exists with different quantity, updates the quantity
// If product is removed, soft deletes it (sets deleted_at)
func (s *OrderService) UpdateOrder(ctx context.Context, openBillID string, req *dto.UpdateOrderRequest, user dto.UserDomain) (*dto.OpenBill, error) {
	existingOpenBill, err := s.openBillRepo.FindByIDWithProducts(ctx, openBillID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}

	existingBillAggregate, err := s.openBillRepo.FindAggregateByID(ctx, openBillID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}
	if err = ensureAgentMayChange(user, existingBillAggregate.CreatedByID(), existingBillAggregate.OrderType()); err != nil {
		return nil, err
	}

	var products []*dto.Product
	totalAmount := decimal.Zero
	var openBillProducts []*openBill.OpenBillProduct

	if len(req.Products) > 0 {
		uniqueProductIDs := lo.Uniq(lo.Map(req.Products, func(item dto.OrderProductItem, _ int) string {
			return item.ProductID
		}))

		products, err = s.productRepo.FindByIDs(ctx, uniqueProductIDs)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
		}

		if len(products) != len(uniqueProductIDs) {
			return nil, orderError.ErrProductNotFound
		}
		if permissions.IsAgentOnly(user.RoleIDs) && anyHiddenFromAgent(products) {
			return nil, orderError.ErrProductNotAvailableToAgent
		}

		responsibilities, err := s.openBillRepo.GetProductPreparationResponsibilities(ctx, uniqueProductIDs)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
		}

		responsibilityMap := make(map[string]*dto.ProductPreparationResponsibilityWithProduct)
		for i := range responsibilities {
			responsibilityMap[responsibilities[i].ProductID] = &responsibilities[i]
		}

		productPriceMap := make(map[string]*dto.Product)
		for _, p := range products {
			productPriceMap[p.ID] = p
		}

		existingProductsByID := make(map[string]*openBill.OpenBillProduct)
		for _, p := range existingBillAggregate.Products() {
			existingProductsByID[p.ID()] = p
		}

		resolvedProducts := make([]dto.OrderProductItem, 0, len(req.Products))
		for _, item := range req.Products {
			product, productExists := productPriceMap[item.ProductID]
			if productExists {
				totalAmount = totalAmount.Add(product.TotalPriceWithTaxes.Mul(decimal.NewFromInt(int64(item.Quantity))))
			}

			var area *string
			priority := 0
			if resp, exists := responsibilityMap[item.ProductID]; exists {
				area = &resp.Area
				priority = resp.Priority
			}

			var resolvedSideDishes []dto.SideDishSelection
			var resolvedChoices []dto.LineChoice
			if productExists {
				resolvedSideDishes, resolvedChoices, err = s.resolveLineSelections(ctx, product, item)
				if err != nil {
					return nil, err
				}
			}

			var openBillProduct *openBill.OpenBillProduct
			if existing, exists := existingProductsByID[item.OpenBillProductID]; exists {
				openBillProduct, err = openBill.NewOpenBillProductFromRepository(
					item.OpenBillProductID,
					item.ProductID,
					item.Quantity,
					item.Notes,
					existing.Status(),
					area,
					priority,
					existing.CreatedByID(),
				)
				if err == nil {
					openBillProduct.RestoreTiming(existing.StartedAt(), existing.CompletedAt())
				}
			} else {
				openBillProduct, err = openBill.NewOpenBillProduct(
					item.OpenBillProductID,
					item.ProductID,
					item.Quantity,
					item.Notes,
					area,
					priority,
					user.ID,
				)
			}
			if err != nil {
				return nil, fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
			}
			openBillProduct.SetSideDishes(resolvedSideDishes)
			openBillProduct.SetChoices(resolvedChoices)
			openBillProducts = append(openBillProducts, openBillProduct)

			resolvedItem := item
			resolvedItem.SideDishes = resolvedSideDishes
			resolvedItem.ResolvedChoices = resolvedChoices
			resolvedProducts = append(resolvedProducts, resolvedItem)
		}
		req.Products = resolvedProducts
	}

	existingBillAggregate.UpdateProducts(openBillProducts, totalAmount)
	existingBillAggregate.UpdateInfo(req.TemporalIdentifier, req.Descriptor)

	updatedBill := existingBillAggregate.ToDTO()
	updatedBill.CreatedByID = existingOpenBill.CreatedBy.ID
	if len(products) > 0 {
		productDTOs := make([]dto.Product, len(products))
		for i, p := range products {
			productDTOs[i] = *p
		}
		updatedBill.Products = productDTOs
	}

	// Persist the update and its sync-outbox row in one transaction (Option A).
	if err := s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := s.openBillRepo.Update(ctx, existingBillAggregate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
		}
		if err := s.appendOpenBillOutbox(ctx, updatedBill, existingOpenBill.CreatedBy.ID, openBillSyncProducts(existingBillAggregate), dto.SyncOperationUpdate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	event := dto.NewOrderUpdatedEvent(
		openBillID,
		existingBillAggregate.TemporalIdentifier(),
		existingOpenBill.CreatedBy.ID,
		existingOpenBill.Products,
		req.Products,
	)
	event.OrderType = existingBillAggregate.OrderType()
	event.OrganizationID, _ = tenant.OrgFrom(ctx)
	if err := s.eventBus.Publish(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "failed to publish order updated event", slog.Any("error", err))
	}

	updatedBill.PaymentStrategy = existingOpenBill.PaymentStrategy
	updatedBill.PaymentExpiresAt = existingOpenBill.PaymentExpiresAt
	updatedBill.PaymentReviewStartedAt = existingOpenBill.PaymentReviewStartedAt
	if isManualPayment(existingOpenBill.OrderFulfillment) {
		s.showCurrentManualPayment(ctx, &updatedBill.OrderFulfillment)
	} else if s.paymentLinks != nil && existingBillAggregate.OrderType().IsHeldUntilPaid() {
		link := s.paymentLinks.ReplaceForOrder(ctx, updatedBill)
		updatedBill.PaymentURL = s.paymentLinks.URL(link)
		if s.paymentQR != nil {
			if link != nil {
				updatedBill.PaymentQRURL = s.paymentQR.ReplaceForOrder(ctx, updatedBill, link.ExpiresAt)
			} else {
				s.paymentQR.Retire(ctx, openBillID)
			}
		}
	}

	return updatedBill, nil
}

// PayOrder consolidates an open_bill into a bill
// Moves all information from open_bill to bill (except temporal_identifier)
// Only moves open_bill_products where deleted_at IS NULL to bill_products
func (s *OrderService) PayOrder(ctx context.Context, payOrderCommand command.PayOrderCommand) error {
	var released *dto.OrderReleasedToKitchenEvent
	err := s.unitOfWork.Do(ctx, func(txCtx context.Context) error {
		openBillWithProducts, err := s.openBillRepo.FindByID(txCtx, payOrderCommand.OpenBillID)
		if err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
		}
		openBillAggregate, err := s.openBillRepo.FindAggregateByID(txCtx, payOrderCommand.OpenBillID)
		if err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
		}

		if payOrderCommand.Customer != nil {
			if err = s.createOrUpdateBillOwner(txCtx, payOrderCommand.Customer); err != nil {
				return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
			}
		}

		products, err := product.NewFromOpenBillProducts(openBillWithProducts.Products)
		if err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}

		productDTOs := lo.Map(products, func(product *product.Aggregate, _ int) *dto.Product {
			return product.ToDTO()
		})

		billAggregate, err := bill.NewBillFromOpenBillWithProducts(openBillWithProducts, payOrderCommand.PaymentCode, payOrderCommand.Customer)
		if err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}

		paidAt := time.Now()
		openBillAggregate.MarkPaid(paidAt)
		if err = s.openBillRepo.ClosePaid(txCtx, payOrderCommand.OpenBillID, paidAt); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}

		if err = s.billRepo.Create(txCtx, billAggregate, productDTOs); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}

		paidOpenBillDTO := openBillAggregate.ToDTO()
		paidOpenBillDTO.CreatedByID = openBillAggregate.CreatedByID()
		if err := s.appendOpenBillOutbox(txCtx, paidOpenBillDTO, openBillAggregate.CreatedByID(), openBillSyncProducts(openBillAggregate), dto.SyncOperationUpdate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}
		billDTO := billAggregate.ToDTO()
		if err := s.appendBillCreateOutbox(txCtx, billDTO); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}
		if err := s.recordOrderEvent(txCtx, dto.MarketingEventOrderPaid, openBillAggregate.ID(), paidOpenBillDTO.OrderFulfillment, billDTO.PayAmount, paidAt); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}

		if err := s.publishOrderPaid(txCtx, paidOpenBillDTO, billDTO.PayAmount, paidAt); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
		}

		if requiresElectronicInvoice(payOrderCommand.PaymentCode, payOrderCommand.Customer) {
			pendingInvoiceID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("%w: generate pending invoice id: %w", orderError.ErrOrderPaymentFailed, err)
			}
			pendingInvoice := &dto.PendingInvoice{
				ID:          pendingInvoiceID.String(),
				BillID:      billDTO.ID,
				PaymentCode: payOrderCommand.PaymentCode,
				Status:      s.pendingInvoiceInitialStatus,
			}
			if err = s.pendingInvoiceRepo.Create(txCtx, pendingInvoice); err != nil {
				return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
			}
			if err := s.appendPendingInvoiceCreateOutbox(txCtx, pendingInvoice); err != nil {
				return fmt.Errorf("%w: %w", orderError.ErrOrderPaymentFailed, err)
			}
		}

		if openBillAggregate.OrderType().IsHeldUntilPaid() {
			event := dto.NewOrderReleasedToKitchenEvent(
				openBillAggregate.ID(),
				openBillAggregate.TemporalIdentifier(),
				openBillAggregate.CreatedByID(),
				openBillAggregate.OrderType(),
				paidAt,
				openBillWithProducts.Products,
			)
			released = &event
		}

		return nil
	})
	if err != nil {
		return err
	}

	if s.paymentQR != nil {
		s.paymentQR.Retire(ctx, payOrderCommand.OpenBillID)
	}
	// After the commit, so the kitchen never shows lines of a payment that rolled back.
	if released != nil {
		released.OrganizationID, _ = tenant.OrgFrom(ctx)
		if err := s.eventBus.Publish(ctx, *released); err != nil {
			s.logger.ErrorContext(ctx, "failed to publish order released to kitchen event", slog.Any("error", err))
		}
	}
	return nil
}

// requiresElectronicInvoice reports whether a paid order must be queued for the fiscal
// provider. Every non-cash payment is invoiced. A cash sale is invoiced only when the
// customer identified themselves with a document number — anonymous cash sales
// ("consumidor final") are not reported.
func requiresElectronicInvoice(paymentCode dto.ElectronicInvoicePaymentCode, customer *dto.Customer) bool {
	if paymentCode != dto.ElectronicInvoicePaymentCodeCash {
		return true
	}
	return customer != nil && customer.DocumentNumber != ""
}

// appendPendingInvoiceCreateOutbox writes one sync_outbox row so the cloud can create a
// pending_invoice and submit the invoice on behalf of this edge node. Only the payment code
// is included — consecutive and request_payload are assigned by the cloud at submission time.
// This runs in both modes; in cloud mode there is no push loop so the row is never sent.
func (s *OrderService) appendPendingInvoiceCreateOutbox(ctx context.Context, p *dto.PendingInvoice) error {
	opID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate pending invoice outbox op_id: %w", err)
	}

	payload, err := json.Marshal(dto.PendingInvoiceSyncPayload{
		ID:          p.ID,
		BillID:      p.BillID,
		PaymentCode: p.PaymentCode,
	})
	if err != nil {
		return fmt.Errorf("marshal pending invoice sync payload: %w", err)
	}

	return s.outboxRepo.Append(ctx, &dto.SyncOutboxEntry{
		OpID:         opID.String(),
		OriginNodeID: s.syncIdentity.NodeID,
		EntityType:   dto.SyncEntityPendingInvoice,
		EntityID:     p.BillID,
		Operation:    dto.SyncOperationCreate,
		Payload:      payload,
	})
}

// appendBillCreateOutbox writes one sync_outbox row replicating a finalized bill to the
// cloud. It must be called inside a UnitOfWork transaction (Option A). CUFE/Tascode are nil
// here — they are filled in by a later update outbox row once the invoice is submitted.
func (s *OrderService) appendBillCreateOutbox(ctx context.Context, billDTO *dto.Bill) error {
	opID, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("generate bill outbox op_id: %w", err)
	}

	items := make([]dto.BillSyncProduct, 0, len(billDTO.Products))
	for _, p := range billDTO.Products {
		items = append(items, dto.BillSyncProduct{
			ProductID: p.ProductID,
			Quantity:  p.Quantity,
		})
	}

	payload := dto.BillSyncPayload{
		ID:             billDTO.ID,
		Customer:       billDTO.Customer,
		TotalAmount:    billDTO.TotalAmount,
		DiscountAmount: billDTO.DiscountAmount,
		PayAmount:      billDTO.PayAmount,
		PaymentMethod:  billDTO.PaymentMethod,
		VAT:            billDTO.VAT,
		ICO:            billDTO.ICO,
		Tip:            billDTO.Tip,
		DocumentURL:    billDTO.DocumentURL,
		Products:       items,
		CreatedAt:      billDTO.CreatedAt,
		UpdatedAt:      billDTO.UpdatedAt,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal bill sync payload: %w", err)
	}

	return s.outboxRepo.Append(ctx, &dto.SyncOutboxEntry{
		OpID:         opID.String(),
		OriginNodeID: s.syncIdentity.NodeID,
		EntityType:   dto.SyncEntityBill,
		EntityID:     billDTO.ID,
		Operation:    dto.SyncOperationCreate,
		Payload:      payloadBytes,
	})
}

func (s *OrderService) createOrUpdateBillOwner(ctx context.Context, customerDTO *dto.Customer) error {
	existingCustomer, err := s.billOwnerRepo.FindByID(ctx, customerDTO.DocumentNumber)
	if err != nil {
		if errors.Is(err, orderError.ErrBillOwnerNotFound) {
			var customerAggregate *customer.Aggregate
			customerAggregate, err = customer.NewCustomerFromDTO(customerDTO)
			if err != nil {
				return fmt.Errorf("failed to create customer aggregate: %w", err)
			}
			return s.billOwnerRepo.Create(ctx, customerAggregate)
		}
		return fmt.Errorf("failed to find bill owner: %w", err)
	}

	if err := existingCustomer.UpdateFromDTO(customerDTO); err != nil {
		return fmt.Errorf("failed to update customer from DTO: %w", err)
	}
	return s.billOwnerRepo.Update(ctx, existingCustomer)
}

// GetAllActiveOpenBills returns all open bills where deleted_at is NULL
func (s *OrderService) GetAllActiveOpenBills(ctx context.Context, filter dto.OrderListFilter) (*dto.OpenBillListResponse, error) {
	filter, err := s.normalizeListFilter(filter)
	if err != nil {
		return nil, err
	}

	openBills, err := s.openBillRepo.FindAll(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get active open bills: %w", err)
	}

	total := len(openBills)
	return &dto.OpenBillListResponse{
		OpenBills: openBills,
		Total:     &total,
	}, nil
}

// GetClosedOpenBills returns the soft-deleted (closed) open bills created within
// [from, to) — the read-only "Órdenes cerradas hoy" list. It reuses the open-bill list
// shape so the frontend can render closed orders with the same card as active ones.
func (s *OrderService) GetClosedOpenBills(ctx context.Context, from, to time.Time, filter dto.OrderListFilter) (*dto.OpenBillListResponse, error) {
	filter, err := s.normalizeListFilter(filter)
	if err != nil {
		return nil, err
	}

	openBills, err := s.openBillRepo.FindDeletedByCreatedAtBetween(ctx, from, to, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get closed open bills: %w", err)
	}

	total := len(openBills)
	return &dto.OpenBillListResponse{
		OpenBills: openBills,
		Total:     &total,
	}, nil
}

// normalizeListFilter applies the stored phone format so a search matches however it was typed.
func (s *OrderService) normalizeListFilter(filter dto.OrderListFilter) (dto.OrderListFilter, error) {
	switch filter.OrderType {
	case "", dto.OrderTypeDineIn, dto.OrderTypeTakeaway, dto.OrderTypeDelivery:
	default:
		return dto.OrderListFilter{}, openBillError.NewInvalidOrderTypeError(string(filter.OrderType))
	}
	if filter.Identity != nil {
		identity, err := normalizeListIdentity(*filter.Identity)
		if err != nil {
			return dto.OrderListFilter{}, err
		}
		filter.Identity = &identity
	}
	if filter.CustomerPhone == "" {
		return filter, nil
	}
	phone, err := shared.NewPhone(filter.CustomerPhone, s.phoneHomeRegion)
	if err != nil {
		return dto.OrderListFilter{}, err
	}
	filter.CustomerPhone = phone.Value()
	filter.Identity = nil
	return filter, nil
}

func normalizeListIdentity(in dto.ChannelIdentity) (dto.ChannelIdentity, error) {
	if (in.Channel == "") != (in.ID == "") {
		return dto.ChannelIdentity{}, &orderError.ValidationError{
			Field: "identity_channel", Reason: "identity_channel and identity_id go together",
		}
	}
	identity, err := shared.NewChannelIdentity(in.Channel, in.ID)
	var validation *orderError.ValidationError
	if errors.As(err, &validation) {
		field := "identity_channel"
		if validation.Field == "customer_identity.id" {
			field = "identity_id"
		}
		return dto.ChannelIdentity{}, &orderError.ValidationError{Field: field, Reason: validation.Reason}
	}
	return identity, err
}

// GetClosedOpenBillWithProducts returns a single closed (soft-deleted) open bill with
// its products, for the closed-order detail view and cuenta reprint.
func (s *OrderService) GetClosedOpenBillWithProducts(ctx context.Context, openBillID string) (*dto.OpenBillWithProducts, error) {
	openBill, err := s.openBillRepo.FindByIDIncludingDeletedWithProducts(ctx, openBillID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}

	return openBill, nil
}

// GetOpenBillWithProducts returns a specific open bill with inner joins to open_bills_products and products
func (s *OrderService) GetOpenBillWithProducts(ctx context.Context, openBillID string) (*dto.OpenBillWithProducts, error) {
	openBill, err := s.openBillRepo.FindByIDWithProducts(ctx, openBillID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}

	if isManualPayment(openBill.OrderFulfillment) && openBill.PaidAt == nil {
		s.showCurrentManualPayment(ctx, &openBill.OrderFulfillment)
	} else if s.paymentLinks != nil && openBill.OrderType.IsHeldUntilPaid() && openBill.PaidAt == nil {
		// The link only adds to the order; a failed read leaves it out rather than failing the read.
		if openBill.PaymentURL, err = s.paymentLinks.ActiveURL(ctx, openBillID); err != nil {
			s.logger.ErrorContext(ctx, "failed to read the order's payment link", slog.String("order_id", openBillID), slog.Any("error", err))
		}
		if s.paymentQR != nil {
			openBill.PaymentQRURL = s.paymentQR.ActiveURL(ctx, openBillID)
		}
	}
	return openBill, nil
}

// DeleteOrder soft deletes an open order by setting deleted_at
func (s *OrderService) DeleteOrder(ctx context.Context, openBillID string, user dto.UserDomain) error {
	// Read the order's line items before the soft-delete so the published event can carry
	// them for stock restoration — after the delete they'd be gone.
	existingOpenBill, err := s.openBillRepo.FindByIDWithProducts(ctx, openBillID)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}
	if err := ensureAgentMayChange(user, existingOpenBill.CreatedBy.ID, existingOpenBill.OrderType); err != nil {
		return err
	}

	// Soft-delete the order and append its tombstone outbox row in one transaction.
	if err := s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := s.openBillRepo.Delete(ctx, openBillID); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderDeletionFailed, err)
		}
		return s.recordVoid(ctx, existingOpenBill)
	}); err != nil {
		return err
	}

	s.publishOrderDeleted(ctx, existingOpenBill)
	if s.paymentLinks != nil && existingOpenBill.OrderType.IsHeldUntilPaid() {
		s.paymentLinks.Cancel(ctx, openBillID)
	}
	if s.paymentQR != nil {
		s.paymentQR.Retire(ctx, openBillID)
	}
	return nil
}

// ExpireOrder voids an agent order nobody paid in time, as staff voiding it does, with the void
// reason payment_expired and its link marked expired in the same transaction.
func (s *OrderService) ExpireOrder(ctx context.Context, link *dto.PaymentLink) error {
	return s.expireOrder(ctx, link.OrderID, func(ctx context.Context) error { return s.paymentLinks.MarkExpired(ctx, link.ID) })
}

// ExpireManualOrder voids a manual agent order nobody paid in time; it has no link to mark.
func (s *OrderService) ExpireManualOrder(ctx context.Context, orderID string) error {
	return s.expireOrder(ctx, orderID, nil)
}

func (s *OrderService) expireOrder(ctx context.Context, orderID string, inTx func(ctx context.Context) error) error {
	existingOpenBill, err := s.openBillRepo.FindByIDWithProducts(ctx, orderID)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}
	if err := s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := s.openBillRepo.DeleteWithReason(ctx, orderID, dto.VoidReasonPaymentExpired); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderDeletionFailed, err)
		}
		if err := s.recordVoid(ctx, existingOpenBill); err != nil {
			return err
		}
		if err := s.recordOrderEvent(ctx, dto.MarketingEventOrderExpired, orderID, existingOpenBill.OrderFulfillment, decimal.Zero, s.now()); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderDeletionFailed, err)
		}
		if inTx != nil {
			if err := inTx(ctx); err != nil {
				return fmt.Errorf("%w: %w", orderError.ErrOrderDeletionFailed, err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	s.publishOrderDeleted(ctx, existingOpenBill)
	if s.paymentQR != nil {
		s.paymentQR.Retire(ctx, orderID)
	}
	return nil
}

// MarkPaymentReview and ClearPaymentReview set and clear the "staff are checking this payment"
// mark of an unpaid manual agent order; both are idempotent.
func (s *OrderService) MarkPaymentReview(ctx context.Context, orderID string) (*dto.OpenBillWithProducts, error) {
	return s.setPaymentReview(ctx, orderID, true)
}

func (s *OrderService) ClearPaymentReview(ctx context.Context, orderID string) (*dto.OpenBillWithProducts, error) {
	return s.setPaymentReview(ctx, orderID, false)
}

func (s *OrderService) setPaymentReview(ctx context.Context, orderID string, review bool) (*dto.OpenBillWithProducts, error) {
	state, found, err := s.openBillRepo.FindPaymentState(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("read order payment state: %w", err)
	}
	if !found {
		return nil, orderError.ErrOrderNotFound
	}
	if state.Paid || state.Voided || state.Strategy == nil || *state.Strategy != dto.PaymentStrategyManual {
		return nil, orderError.ErrPaymentReviewNotAllowed
	}
	order, err := s.GetOpenBillWithProducts(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if (order.PaymentReviewStartedAt != nil) == review {
		return order, nil
	}
	var startedAt *time.Time
	if review {
		now := s.now()
		startedAt = &now
	}
	updated, err := s.openBillRepo.SetPaymentReview(ctx, orderID, startedAt)
	if err != nil {
		return nil, fmt.Errorf("set payment review: %w", err)
	}
	if !updated {
		return nil, orderError.ErrPaymentReviewNotAllowed
	}
	return s.GetOpenBillWithProducts(ctx, orderID)
}

func isManualPayment(f dto.OrderFulfillment) bool {
	return f.PaymentStrategy != nil && *f.PaymentStrategy == dto.PaymentStrategyManual
}

// showManualPayment adds what a manual order's reads carry beside the stored columns.
func (s *OrderService) showManualPayment(f *dto.OrderFulfillment, settings *dto.PaymentSettings) {
	instructions := settings.ManualInstructions
	review := f.PaymentReviewStartedAt != nil
	f.PaymentInstructions = &instructions
	f.PaymentUnderReview = &review
}

// showCurrentManualPayment shows the organization's current instructions; a failed read leaves them out.
func (s *OrderService) showCurrentManualPayment(ctx context.Context, f *dto.OrderFulfillment) {
	review := f.PaymentReviewStartedAt != nil
	f.PaymentUnderReview = &review
	if s.paymentSettings == nil {
		return
	}
	settings, err := s.paymentSettings.Get(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to read the payment instructions", slog.Any("error", err))
		return
	}
	f.PaymentInstructions = &settings.ManualInstructions
}

// recordVoid writes a voided order's tombstone and order.cancelled; it runs in the void's transaction.
func (s *OrderService) recordVoid(ctx context.Context, order *dto.OpenBillWithProducts) error {
	if err := s.appendOpenBillDeleteOutbox(ctx, order.ID); err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderDeletionFailed, err)
	}
	if err := s.recordOrderEvent(ctx, dto.MarketingEventOrderCancelled, order.ID, order.OrderFulfillment, order.TotalAmount, s.now()); err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderDeletionFailed, err)
	}
	return nil
}

// publishOrderDeleted returns the order's stock; after the commit, so a rolled-back void returns none.
func (s *OrderService) publishOrderDeleted(ctx context.Context, existingOpenBill *dto.OpenBillWithProducts) {
	openBillID := existingOpenBill.ID
	event := dto.NewOrderDeletedEvent(openBillID, existingOpenBill.Products)
	event.OrderType = existingOpenBill.OrderType
	event.OrganizationID, _ = tenant.OrgFrom(ctx)
	if err := s.eventBus.Publish(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "failed to publish order deleted event", slog.Any("error", err))
	}
}

// persistAndSyncStatus persists an open_bill product-status transition and replicates
// it to peers in one transaction (Option A): the local status write and the sync_outbox
// snapshot commit together, so kitchen completions/cancellations never stay local.
// finished is TryComplete's answer: every line is now done.
func (s *OrderService) persistAndSyncStatus(ctx context.Context, aggregate *openBill.Aggregate, finished bool) error {
	openBillDTO := aggregate.ToDTO()
	openBillDTO.CreatedByID = aggregate.CreatedByID()

	return s.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := s.openBillRepo.UpdateProductStatus(ctx, aggregate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
		}
		if err := s.appendOpenBillOutbox(ctx, openBillDTO, aggregate.CreatedByID(), openBillSyncProducts(aggregate), dto.SyncOperationUpdate); err != nil {
			return fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
		}
		if finished {
			return s.markReady(ctx, aggregate)
		}
		return nil
	})
}

// markReady stamps ready_at once per order, so a kitchen undo and re-complete notifies once.
// Only a takeaway's customer is told; a delivery's hears when it goes out.
func (s *OrderService) markReady(ctx context.Context, aggregate *openBill.Aggregate) error {
	if s.deliveries == nil || !aggregate.IsPaid() || !aggregate.OrderType().IsHeldUntilPaid() {
		return nil
	}
	now := s.now()
	marked, err := s.deliveries.MarkReady(ctx, aggregate.ID(), now)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
	}
	if !marked || aggregate.OrderType() != dto.OrderTypeTakeaway || s.marketingEvents == nil {
		return nil
	}
	fulfillment := aggregate.Fulfillment().ToDTO()
	if fulfillment.Origin == nil {
		return nil
	}
	subject := dto.MarketingOrderSubject{
		OrderID: aggregate.ID(), CustomerPhone: fulfillment.CustomerPhone, Origin: fulfillment.Origin, Amount: decimal.Zero, OccurredAt: now,
	}
	if err := s.marketingEvents.RecordDelivery(ctx, dto.MarketingEventOrderReady, subject, dto.MarketingDeliveryProgress{OrderType: dto.OrderTypeTakeaway}); err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderUpdateFailed, err)
	}
	return nil
}

// CompleteOpenBillProduct marks a product as completed and updates open_bill status if all products are finalized
func (s *OrderService) CompleteOpenBillProduct(ctx context.Context, openBillID, openBillProductID string) error {
	aggregate, err := s.openBillRepo.FindAggregateForKitchen(ctx, openBillID)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}

	if err := aggregate.CompleteProduct(openBillProductID); err != nil {
		return err
	}

	finished, completeErr := aggregate.TryComplete()
	if completeErr != nil {
		return completeErr
	}

	if _, err := aggregate.TryCancel(); err != nil {
		return err
	}

	return s.persistAndSyncStatus(ctx, aggregate, finished)
}

// UncompleteOpenBillProduct reverts a completed product back to "created" (undo a
// kitchen strike-through) and reopens the bill header if it had been auto-completed.
func (s *OrderService) UncompleteOpenBillProduct(ctx context.Context, openBillID, openBillProductID string) error {
	aggregate, err := s.openBillRepo.FindAggregateForKitchen(ctx, openBillID)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}

	if err := aggregate.UncompleteProduct(openBillProductID); err != nil {
		return err
	}

	return s.persistAndSyncStatus(ctx, aggregate, false)
}

// SetOpenBillProductInProgress marks a product as in_progress (fails if product is cancelled)
func (s *OrderService) SetOpenBillProductInProgress(ctx context.Context, openBillID, openBillProductID string) error {
	aggregate, err := s.openBillRepo.FindAggregateForKitchen(ctx, openBillID)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}

	if err := aggregate.SetProductInProgress(openBillProductID); err != nil {
		return err
	}

	return s.persistAndSyncStatus(ctx, aggregate, false)
}

// CancelOpenBillProduct marks a product as cancelled and updates open_bill status if all products are cancelled
func (s *OrderService) CancelOpenBillProduct(ctx context.Context, openBillID, openBillProductID string, user dto.UserDomain) error {
	aggregate, err := s.openBillRepo.FindAggregateForKitchen(ctx, openBillID)
	if err != nil {
		return fmt.Errorf("%w: %w", orderError.ErrOrderNotFound, err)
	}
	if err := ensureAgentMayChange(user, aggregate.CreatedByID(), aggregate.OrderType()); err != nil {
		return err
	}

	if err := aggregate.CancelProduct(openBillProductID); err != nil {
		return err
	}

	finished, completeErr := aggregate.TryComplete()
	if completeErr != nil {
		return completeErr
	}

	if _, err := aggregate.TryCancel(); err != nil {
		return err
	}

	return s.persistAndSyncStatus(ctx, aggregate, finished)
}

// resolveSideDishNames fetches, in one query per order, the display name for every ingredient
// referenced by any line's side-dish selection. Names are product attributes resolved at the SSE
// seam (design D7) rather than carried on the event, keeping the bus lean and names fresh.
func (s *OrderService) resolveSideDishNames(ctx context.Context, products []dto.OrderCreatedEventProduct) map[string]string {
	idSet := make(map[string]struct{})
	for _, p := range products {
		for _, sd := range p.SideDishes {
			idSet[sd.IngredientProductID] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return nil
	}

	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}

	ingredientProducts, err := s.productRepo.FindByIDs(ctx, ids)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to resolve side-dish names", slog.Any("error", err))
		return nil
	}

	nameByID := make(map[string]string, len(ingredientProducts))
	for _, p := range ingredientProducts {
		nameByID[p.ID] = p.Name
	}
	return nameByID
}

// buildSideDishSSE renders a line's resolved side dishes for the kitchen feed, pairing each
// selected quantity with the ingredient name resolved by resolveSideDishNames.
func buildSideDishSSE(line dto.OrderCreatedEventProduct, nameByID map[string]string) []dto.SideDishSSE {
	if len(line.SideDishes) == 0 {
		return nil
	}
	out := make([]dto.SideDishSSE, 0, len(line.SideDishes))
	for _, sd := range line.SideDishes {
		out = append(out, dto.SideDishSSE{
			Name:     nameByID[sd.IngredientProductID],
			Quantity: sd.Quantity,
		})
	}
	return out
}

// sideDishesChanged reports whether a line's resolved side-dish selection differs between two
// event snapshots, so an edit that touches only side dishes still re-notifies the kitchen.
func sideDishesChanged(previous, current dto.OrderCreatedEventProduct) bool {
	return consumptionKey(previous) != consumptionKey(current) || !slices.Equal(previous.Choices, current.Choices)
}

// HandleOrderCreatedSSE notifies frontend via SSE when products with preparation areas are created
func (s *OrderService) HandleOrderCreatedSSE(ctx context.Context, event dto.OrderCreatedEvent) error {
	s.logger.InfoContext(ctx, "HandleOrderCreatedSSE called",
		slog.String("open_bill_id", event.OpenBillID),
		slog.String("temporal_identifier", event.TemporalIdentifier),
		slog.Int("product_count", len(event.Products)),
	)

	if event.OrderType.IsHeldUntilPaid() {
		return nil
	}

	return s.notifyLinesCreated(ctx, event)
}

// HandleOrderReleasedToKitchenSSE shows a paid takeaway/delivery order's lines on the board,
// with the waiting time starting at the payment.
func (s *OrderService) HandleOrderReleasedToKitchenSSE(ctx context.Context, event dto.OrderReleasedToKitchenEvent) error {
	return s.notifyLinesCreated(ctx, dto.OrderCreatedEvent{
		OpenBillID:         event.OpenBillID,
		TemporalIdentifier: event.TemporalIdentifier,
		CreatedByID:        event.CreatedByID,
		CreatedAt:          event.PaidAt,
		OrderType:          event.OrderType,
		Products:           event.Products,
	})
}

func (s *OrderService) notifyLinesCreated(ctx context.Context, event dto.OrderCreatedEvent) error {
	if len(event.Products) == 0 {
		s.logger.InfoContext(ctx, "HandleOrderCreatedSSE: no products to process")
		return nil
	}

	productIDs := make([]string, len(event.Products))
	for i, p := range event.Products {
		productIDs[i] = p.ProductID
	}

	s.logger.DebugContext(ctx, "Fetching product preparation responsibilities", slog.Any("product_ids", productIDs))
	responsibilities, err := s.openBillRepo.GetProductPreparationResponsibilities(ctx, productIDs)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to get product preparation responsibilities", slog.Any("error", err))
		return fmt.Errorf("failed to get product preparation responsibilities: %w", err)
	}

	s.logger.InfoContext(ctx, "Product preparation responsibilities retrieved",
		slog.Int("responsibility_count", len(responsibilities)),
	)

	if len(responsibilities) == 0 {
		s.logger.WarnContext(ctx, "No preparation responsibilities found for products")
		return nil
	}

	var createdByName string
	if event.CreatedByID != "" {
		user, err := s.userRepo.FindByID(ctx, event.CreatedByID)
		if err != nil {
			s.logger.ErrorContext(ctx, "failed to get user", slog.Any("error", err))
		} else {
			createdByName = user.Name
		}
	}

	responsibilityMap := make(map[string]*dto.ProductPreparationResponsibilityWithProduct)
	for i := range responsibilities {
		responsibilityMap[responsibilities[i].ProductID] = &responsibilities[i]
	}

	sideDishNames := s.resolveSideDishNames(ctx, event.Products)

	notifiedCount := 0
	for _, p := range event.Products {
		responsibility, exists := responsibilityMap[p.ProductID]
		if !exists {
			s.logger.DebugContext(ctx, "No responsibility found for product", slog.String("product_id", p.ProductID))
			continue
		}

		sseData := &dto.OpenBillProductSSE{
			OpenBillProductID:  p.OpenBillProductID,
			OpenBillID:         event.OpenBillID,
			ProductName:        responsibility.ProductName,
			Quantity:           p.Quantity,
			Notes:              p.Notes,
			Area:               responsibility.Area,
			Status:             string(dto.CommandStatusCreated),
			TemporalIdentifier: event.TemporalIdentifier,
			OrderType:          event.OrderType,
			Priority:           responsibility.Priority,
			SideDishes:         buildSideDishSSE(p, sideDishNames),
			Choices:            p.Choices,
			// Stamp the live payload with the order's real creation instant so the
			// kitchen countdown starts correctly. Without this it defaults to Go's
			// zero time and the line shows "¡URGENTE!" until a refresh.
			CreatedAt:     event.CreatedAt,
			CreatedByName: createdByName,
		}

		s.logger.InfoContext(ctx, "Notifying SSE clients",
			slog.String("area", responsibility.Area),
			slog.String("event_type", OpenBillProductCreatedEventType),
			slog.String("product_name", responsibility.ProductName),
			slog.Int("quantity", p.Quantity),
		)

		if err := s.openBillProductSSENotifier.NotifyArea(ctx, responsibility.Area, OpenBillProductCreatedEventType, sseData); err != nil {
			s.logger.ErrorContext(ctx, "failed to notify open bill product created", slog.Any("error", err))
		} else {
			notifiedCount++
			s.logger.DebugContext(ctx, "SSE notification sent successfully",
				slog.String("area", responsibility.Area),
				slog.String("product_name", responsibility.ProductName),
			)
		}

	}

	s.logger.InfoContext(ctx, "kitchen lines notified",
		slog.Int("products_notified", notifiedCount),
		slog.Int("total_products", len(event.Products)),
	)

	return nil
}

// HandleOrderUpdatedSSE notifies frontend via SSE when order products are updated
func (s *OrderService) HandleOrderUpdatedSSE(ctx context.Context, event dto.OrderUpdatedEvent) error {
	// A held order is always unpaid here (a paid order cannot be edited), so the board never showed it.
	if event.OrderType.IsHeldUntilPaid() {
		return nil
	}

	var createdByName string
	if event.CreatedByID != "" {
		user, err := s.userRepo.FindByID(ctx, event.CreatedByID)
		if err != nil {
			s.logger.ErrorContext(ctx, "failed to get user", slog.Any("error", err))
		} else {
			createdByName = user.Name
		}
	}

	previousMap := make(map[string]dto.OrderCreatedEventProduct)
	for _, p := range event.PreviousProducts {
		previousMap[p.OpenBillProductID] = p
	}

	currentMap := make(map[string]dto.OrderCreatedEventProduct)
	for _, p := range event.CurrentProducts {
		currentMap[p.OpenBillProductID] = p
	}

	sideDishNames := s.resolveSideDishNames(ctx, append(append([]dto.OrderCreatedEventProduct{}, event.PreviousProducts...), event.CurrentProducts...))

	// Get responsibilities for all products
	allProductIDs := make([]string, 0)
	for _, p := range event.PreviousProducts {
		allProductIDs = append(allProductIDs, p.ProductID)
	}
	for _, p := range event.CurrentProducts {
		allProductIDs = append(allProductIDs, p.ProductID)
	}
	allProductIDs = lo.Uniq(allProductIDs)

	var responsibilityMap map[string]*dto.ProductPreparationResponsibilityWithProduct
	if len(allProductIDs) > 0 {
		responsibilities, err := s.openBillRepo.GetProductPreparationResponsibilities(ctx, allProductIDs)
		if err != nil {
			s.logger.ErrorContext(ctx, "failed to get product preparation responsibilities", slog.Any("error", err))
		} else {
			responsibilityMap = make(map[string]*dto.ProductPreparationResponsibilityWithProduct)
			for i := range responsibilities {
				responsibilityMap[responsibilities[i].ProductID] = &responsibilities[i]
			}
		}
	}

	// Stamp each live SSE payload with the line's real created_at from the DB.
	// OrderUpdatedEvent doesn't carry per-line timestamps, so without this the
	// payload's CreatedAt defaults to Go's zero time (0001-01-01); the kitchen
	// countdown then reads a huge elapsed and every added/modified line renders as
	// "¡URGENTE!" until a refresh reloads the snapshot. Reading created_at here (the
	// same column FindPendingByArea returns) keeps the live payload in agreement
	// with the refresh path. Mirrors the create-path fix in HandleOrderCreatedSSE.
	createdAtMap := make(map[string]time.Time)
	if openBillWithProducts, err := s.openBillRepo.FindByIDWithProducts(ctx, event.OpenBillID); err != nil {
		s.logger.ErrorContext(ctx, "failed to load open bill for created_at stamping",
			slog.String("open_bill_id", event.OpenBillID), slog.Any("error", err))
	} else {
		for _, p := range openBillWithProducts.Products {
			createdAtMap[p.OpenBillProductID] = p.CreatedAt
		}
	}

	// Cancel removed products
	for openBillProductID, product := range previousMap {
		if _, exists := currentMap[openBillProductID]; !exists {
			responsibility, hasArea := responsibilityMap[product.ProductID]
			if !hasArea {
				continue
			}

			sseData := &dto.OpenBillProductSSE{
				OpenBillProductID:  openBillProductID,
				OpenBillID:         event.OpenBillID,
				ProductName:        responsibility.ProductName,
				Quantity:           product.Quantity,
				Notes:              product.Notes,
				Area:               responsibility.Area,
				Status:             string(dto.CommandStatusCancelled),
				TemporalIdentifier: event.TemporalIdentifier,
				OrderType:          event.OrderType,
				Priority:           responsibility.Priority,
				SideDishes:         buildSideDishSSE(product, sideDishNames),
				Choices:            product.Choices,
				CreatedByName:      createdByName,
			}

			if err := s.openBillProductSSENotifier.NotifyArea(ctx, responsibility.Area, OpenBillProductCancelledEventType, sseData); err != nil {
				s.logger.ErrorContext(ctx, "failed to notify open bill product cancelled", slog.Any("error", err))
			}

		}
	}

	// Create new products and update modified products
	for openBillProductID, currentProduct := range currentMap {
		responsibility, hasArea := responsibilityMap[currentProduct.ProductID]
		if !hasArea {
			continue
		}

		previousProduct, existed := previousMap[openBillProductID]
		if !existed {
			// New product
			sseData := &dto.OpenBillProductSSE{
				OpenBillProductID:  openBillProductID,
				OpenBillID:         event.OpenBillID,
				ProductName:        responsibility.ProductName,
				Quantity:           currentProduct.Quantity,
				Notes:              currentProduct.Notes,
				Area:               responsibility.Area,
				Status:             string(dto.CommandStatusCreated),
				TemporalIdentifier: event.TemporalIdentifier,
				OrderType:          event.OrderType,
				Priority:           responsibility.Priority,
				SideDishes:         buildSideDishSSE(currentProduct, sideDishNames),
				Choices:            currentProduct.Choices,
				CreatedAt:          createdAtMap[openBillProductID],
				CreatedByName:      createdByName,
			}

			if err := s.openBillProductSSENotifier.NotifyArea(ctx, responsibility.Area, OpenBillProductCreatedEventType, sseData); err != nil {
				s.logger.ErrorContext(ctx, "failed to notify open bill product created", slog.Any("error", err))
			}
		} else {
			// Check if modified
			quantityChanged := previousProduct.Quantity != currentProduct.Quantity
			notesChanged := (previousProduct.Notes == nil && currentProduct.Notes != nil) ||
				(previousProduct.Notes != nil && currentProduct.Notes == nil) ||
				(previousProduct.Notes != nil && currentProduct.Notes != nil && *previousProduct.Notes != *currentProduct.Notes)

			if quantityChanged || notesChanged || sideDishesChanged(previousProduct, currentProduct) {
				sseData := &dto.OpenBillProductSSE{
					OpenBillProductID:  openBillProductID,
					OpenBillID:         event.OpenBillID,
					ProductName:        responsibility.ProductName,
					Quantity:           currentProduct.Quantity,
					Notes:              currentProduct.Notes,
					Area:               responsibility.Area,
					Status:             string(dto.CommandStatusCreated),
					TemporalIdentifier: event.TemporalIdentifier,
					OrderType:          event.OrderType,
					Priority:           responsibility.Priority,
					SideDishes:         buildSideDishSSE(currentProduct, sideDishNames),
					Choices:            currentProduct.Choices,
					CreatedAt:          createdAtMap[openBillProductID],
					CreatedByName:      createdByName,
				}

				if err := s.openBillProductSSENotifier.NotifyArea(ctx, responsibility.Area, OpenBillProductUpdatedEventType, sseData); err != nil {
					s.logger.ErrorContext(ctx, "failed to notify open bill product updated", slog.Any("error", err))
				}
			}
		}
	}

	return nil
}

// HandleOrderDeletedSSE notifies frontend via SSE when an order is deleted
func (s *OrderService) HandleOrderDeletedSSE(ctx context.Context, event dto.OrderDeletedEvent) error {
	if event.OrderType.IsHeldUntilPaid() {
		return nil
	}

	// The order is already soft-deleted when this runs, so only the including-deleted read finds it.
	openBill, err := s.openBillRepo.FindByIDIncludingDeletedWithProducts(ctx, event.OpenBillID)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to find open bill for deletion event", slog.String("open_bill_id", event.OpenBillID), slog.Any("error", err))
		return nil
	}

	for _, product := range openBill.Products {
		if product.Area == nil || *product.Area == "" {
			continue
		}

		sseData := &dto.OpenBillProductSSE{
			OpenBillProductID:  product.OpenBillProductID,
			OpenBillID:         event.OpenBillID,
			ProductName:        product.Product.Name,
			Quantity:           product.Quantity,
			Notes:              product.Notes,
			Area:               *product.Area,
			Status:             string(dto.CommandStatusCancelled),
			TemporalIdentifier: openBill.TemporalIdentifier,
			OrderType:          event.OrderType,
			Priority:           product.Priority,
			CreatedByName:      openBill.CreatedBy.Name,
		}

		if err := s.openBillProductSSENotifier.NotifyArea(ctx, *product.Area, OpenBillProductCancelledEventType, sseData); err != nil {
			s.logger.ErrorContext(ctx, "failed to notify open bill product cancelled",
				slog.String("area", *product.Area),
				slog.Any("error", err),
			)
		}
	}

	return nil
}

// GetPendingOpenBillProductsByArea returns all pending open bill products for a specific area (for initial SSE connection)
func (s *OrderService) GetPendingOpenBillProductsByArea(ctx context.Context, area string) ([]*dto.OpenBillProductSSE, error) {
	return s.openBillRepo.FindPendingByArea(ctx, area)
}

// GetCompletedOpenBillProductsByArea returns the completed lines of comandas that
// are fully done for an area, completed within [from, to) (for the "Comandas Listas"
// review view).
func (s *OrderService) GetCompletedOpenBillProductsByArea(ctx context.Context, area string, from, to time.Time) ([]*dto.OpenBillProductSSE, error) {
	return s.openBillRepo.FindCompletedByAreaBetween(ctx, area, from, to)
}

func ensureAgentMayChange(user dto.UserDomain, createdByID string, orderType dto.OrderType) error {
	if !permissions.IsAgentOnly(user.RoleIDs) {
		return nil
	}
	if createdByID != user.ID || !orderType.IsHeldUntilPaid() {
		return orderError.ErrOrderNotOwnedByAgent
	}
	return nil
}
