package open_bill

import (
	"strings"

	openBillError "laguna-escondida/backend/internal/domain/aggregate/open_bill/error"
	"laguna-escondida/backend/internal/domain/aggregate/shared"
	"laguna-escondida/backend/internal/domain/dto"

	"github.com/shopspring/decimal"
)

const coordinateScale = 6 // numeric(9,6)

var (
	maxLatitude  = decimal.NewFromInt(90)
	maxLongitude = decimal.NewFromInt(180)
)

// Fulfillment is how an order leaves the restaurant. It is fixed at creation: a customer who
// moved cancels and re-orders.
type Fulfillment struct {
	orderType       dto.OrderType
	customerName    *string
	customerPhone   *string
	deliveryAddress *string
	deliveryLat     *decimal.Decimal
	deliveryLng     *decimal.Decimal
	deliveryZoneID  *string
	deliveryFee     *dto.DeliveryFeeAmounts
	origin          *dto.Origin
	// customerIdentity only travels from create to the contact touch; it is not stored on the order.
	customerIdentity *dto.ChannelIdentity
	contactID        *string
}

func DineInFulfillment() Fulfillment {
	return Fulfillment{orderType: dto.OrderTypeDineIn}
}

// NewFulfillment validates a create request's type, contact and location. The delivery zone
// and its fee are resolved afterwards by the caller (InZone), since they need the active zones.
func NewFulfillment(req dto.OrderContactRequest, homeRegion string, agent bool) (Fulfillment, error) {
	orderType := req.OrderType
	if orderType == "" {
		orderType = dto.OrderTypeDineIn
	}
	if orderType != dto.OrderTypeDineIn && orderType != dto.OrderTypeTakeaway && orderType != dto.OrderTypeDelivery {
		return Fulfillment{}, openBillError.NewInvalidOrderTypeError(string(orderType))
	}

	f := Fulfillment{
		orderType:       orderType,
		customerName:    trimmedOrNil(req.CustomerName),
		deliveryAddress: trimmedOrNil(req.DeliveryAddress),
	}

	if phone := trimmedOrNil(req.CustomerPhone); phone != nil {
		normalized, err := shared.NewPhone(*phone, homeRegion)
		if err != nil {
			return Fulfillment{}, err
		}
		value := normalized.Value()
		f.customerPhone = &value
	}

	if agent && req.CustomerIdentity != nil && (strings.TrimSpace(req.CustomerIdentity.Channel) != "" || strings.TrimSpace(req.CustomerIdentity.ID) != "") {
		identity, err := shared.NewChannelIdentity(req.CustomerIdentity.Channel, req.CustomerIdentity.ID)
		if err != nil {
			return Fulfillment{}, err
		}
		f.customerIdentity = &identity
	}

	if orderType.IsHeldUntilPaid() && f.customerPhone == nil && f.customerIdentity == nil {
		return Fulfillment{}, openBillError.NewMissingOrderFieldError("customer_phone")
	}

	if orderType != dto.OrderTypeDelivery {
		return f, nil
	}

	if f.deliveryAddress == nil {
		return Fulfillment{}, openBillError.NewMissingOrderFieldError("delivery_address")
	}
	lat, lng, err := parseLocation(req.DeliveryLat, req.DeliveryLng)
	if err != nil {
		return Fulfillment{}, err
	}
	f.deliveryLat, f.deliveryLng = &lat, &lng
	return f, nil
}

func parseLocation(rawLat, rawLng *string) (decimal.Decimal, decimal.Decimal, error) {
	latText, lngText := trimmedOrNil(rawLat), trimmedOrNil(rawLng)
	if latText == nil || lngText == nil {
		return decimal.Zero, decimal.Zero, openBillError.NewMissingOrderFieldError("delivery_lat, delivery_lng")
	}
	lat, latErr := decimal.NewFromString(*latText)
	lng, lngErr := decimal.NewFromString(*lngText)
	if latErr != nil || lngErr != nil ||
		lat.Abs().GreaterThan(maxLatitude) || lng.Abs().GreaterThan(maxLongitude) {
		return decimal.Zero, decimal.Zero, openBillError.NewInvalidDeliveryLocationError(*latText + "," + *lngText)
	}
	return lat.Round(coordinateScale), lng.Round(coordinateScale), nil
}

func trimmedOrNil(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// RestoreFulfillment rebuilds a stored fulfillment without re-validating it.
func RestoreFulfillment(f dto.OrderFulfillment) Fulfillment {
	orderType := f.OrderType
	if orderType == "" {
		orderType = dto.OrderTypeDineIn
	}
	return Fulfillment{
		orderType:       orderType,
		customerName:    f.CustomerName,
		customerPhone:   f.CustomerPhone,
		deliveryAddress: f.DeliveryAddress,
		deliveryLat:     f.DeliveryLat,
		deliveryLng:     f.DeliveryLng,
		deliveryZoneID:  f.DeliveryZoneID,
		deliveryFee:     restoreFee(f),
		origin:          f.Origin,
		contactID:       f.ContactID,
	}
}

func restoreFee(f dto.OrderFulfillment) *dto.DeliveryFeeAmounts {
	if f.DeliveryFee == nil {
		return nil
	}
	fee := dto.DeliveryFeeAmounts{DeliveryFee: *f.DeliveryFee}
	if f.DeliveryFeeBase != nil {
		fee.DeliveryFeeBase = *f.DeliveryFeeBase
	}
	if f.DeliveryFeeICO != nil {
		fee.DeliveryFeeICO = *f.DeliveryFeeICO
	}
	if f.DeliveryFeeICORate != nil {
		fee.DeliveryFeeICORate = *f.DeliveryFeeICORate
	}
	return &fee
}

// WithOrigin records where an agent order came from; an empty origin is no origin.
func (f Fulfillment) WithOrigin(origin dto.Origin) Fulfillment {
	if origin.ChannelID == nil && origin.ConversationID == nil && origin.MarketingContactID == nil && origin.Attribution == nil &&
		origin.Channel == nil && origin.UserID == nil {
		f.origin = nil
		return f
	}
	f.origin = &origin
	return f
}

// InZone records the zone and its fee and rate as they are now; repricing the zone later changes neither.
func (f Fulfillment) InZone(zoneID string, fee dto.DeliveryFeeAmounts) Fulfillment {
	f.deliveryZoneID = &zoneID
	f.deliveryFee = &fee
	return f
}

// DeliveryFee is zero for an order with no fee (dine-in, takeaway).
func (f Fulfillment) DeliveryFee() decimal.Decimal {
	if f.deliveryFee == nil {
		return decimal.Zero
	}
	return f.deliveryFee.DeliveryFee
}

// CustomerIdentity is the agent caller's channel user id, nil when there is none.
func (f Fulfillment) CustomerIdentity() *dto.ChannelIdentity {
	return f.customerIdentity
}

func (f Fulfillment) OrderType() dto.OrderType {
	return f.orderType
}

func (f Fulfillment) IsDelivery() bool {
	return f.orderType == dto.OrderTypeDelivery
}

// DeliveryLocation is only meaningful for a delivery.
func (f Fulfillment) DeliveryLocation() (lat, lng decimal.Decimal) {
	if f.deliveryLat == nil || f.deliveryLng == nil {
		return decimal.Zero, decimal.Zero
	}
	return *f.deliveryLat, *f.deliveryLng
}

func (f Fulfillment) ToDTO() dto.OrderFulfillment {
	out := dto.OrderFulfillment{
		OrderType:       f.orderType,
		CustomerName:    f.customerName,
		CustomerPhone:   f.customerPhone,
		DeliveryAddress: f.deliveryAddress,
		DeliveryLat:     f.deliveryLat,
		DeliveryLng:     f.deliveryLng,
		DeliveryZoneID:  f.deliveryZoneID,
		ContactID:       f.contactID,
		Origin:          f.origin,
	}
	if f.deliveryFee != nil {
		fee := *f.deliveryFee
		out.DeliveryFee, out.DeliveryFeeBase, out.DeliveryFeeICO = &fee.DeliveryFee, &fee.DeliveryFeeBase, &fee.DeliveryFeeICO
		out.DeliveryFeeICORate = &fee.DeliveryFeeICORate
	}
	if f.deliveryLat != nil && f.deliveryLng != nil {
		mapURL := shared.DeliveryMapURL(*f.deliveryLat, *f.deliveryLng)
		out.DeliveryMapURL = &mapURL
	}
	return out
}
