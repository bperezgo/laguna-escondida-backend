package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	openBill "laguna-escondida/backend/internal/domain/aggregate/open_bill"
	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestOrderHandler_CancelOpenBillProduct_PaidOrder_Returns409(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		orderID   = "550e8400-e29b-41d4-a716-446655440010"
		lineID    = "660e8400-e29b-41d4-a716-446655440001"
		productID = "550e8400-e29b-41d4-a716-446655440001"
		userID    = "550e8400-e29b-41d4-a716-446655440020"
	)
	area := "kitchen"
	line, err := openBill.NewOpenBillProductFromRepository(lineID, productID, 1, nil, dto.CommandStatusInProgress, &area, 1, userID)
	require.NoError(t, err)
	paidAt := time.Now()
	aggregate, err := openBill.NewAggregateFromRepository(orderID, "T1", decimal.NewFromInt(100), nil,
		[]*openBill.OpenBillProduct{line}, userID, paidAt, paidAt, &paidAt, &paidAt)
	require.NoError(t, err)

	repo := mocks.NewMockOpenBillRepository(t)
	repo.EXPECT().FindAggregateForKitchen(mock.Anything, orderID).Return(aggregate, nil).Once()
	orderService := service.NewOrderService(repo, nil, nil, nil, dto.PendingInvoiceStatusPending, nil, nil, nil, nil, dto.SyncIdentity{}, nil, nil, "CO")

	router := gin.New()
	router.PATCH("/api/orders/:id/products/:open_bill_product_id/cancel",
		func(c *gin.Context) { c.Set("user_id", userID) },
		NewOrderHandler(orderService, nil).CancelOpenBillProductHandler)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/orders/"+orderID+"/products/"+lineID+"/cancel", nil))

	assert.Equal(t, http.StatusConflict, rec.Code)
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "A line of a paid order cannot be cancelled", body["error"])
}

func TestOrderHandler_CreateOrder_DeliveryOnTheBox_Returns422(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const userID = "550e8400-e29b-41d4-a716-446655440020"
	// No repository is reached: the refusal comes before any zone lookup or write.
	orderService := service.NewOrderService(nil, nil, nil, nil, dto.PendingInvoiceStatusPendingCloud, nil, nil, nil, nil,
		dto.SyncIdentity{}, nil, nil, "CO", service.WithDeliveryEnabled(false))

	router := gin.New()
	router.POST("/api/orders", func(c *gin.Context) { c.Set("user_id", userID) }, NewOrderHandler(orderService, nil).CreateOrderHandler)

	body := `{"open_bill_id":"550e8400-e29b-41d4-a716-446655440010","temporal_identifier":"550e8400-e29b-41d4-a716-446655440011",
		"products":[],"order_type":"delivery","customer_phone":"+573005551234","delivery_address":"Cra 7 # 12-34",
		"delivery_lat":"4.590000","delivery_lng":"-74.095000"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(body)))

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "DELIVERY_CLOUD_ONLY", resp["code"])
	assert.Equal(t, "Deliveries are taken in the cloud", resp["error"])
}

func TestOrderHandler_CreateOrder_OrderingUnavailable_Returns422(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const userID = "550e8400-e29b-41d4-a716-446655440020"
	bogota, err := time.LoadLocation("America/Bogota")
	require.NoError(t, err)
	monday23 := time.Date(2026, time.October, 26, 23, 0, 0, 0, bogota)
	reason := "cocina saturada"

	tests := []struct {
		name     string
		settings dto.OrderingSettings
		body     string
		want     string
	}{
		{
			name:     "delivery paused",
			settings: dto.OrderingSettings{Delivery: dto.OrderTypeSettings{Paused: true, PausedReason: &reason}},
			body: `{"open_bill_id":"550e8400-e29b-41d4-a716-446655440010","temporal_identifier":"550e8400-e29b-41d4-a716-446655440011",
				"products":[],"order_type":"delivery","customer_phone":"+573005551234","delivery_address":"Cra 7 # 12-34",
				"delivery_lat":"4.590000","delivery_lng":"-74.095000"}`,
			want: `{"error":"Delivery orders are paused","code":"ORDERING_PAUSED","order_type":"delivery","paused_reason":"cocina saturada"}`,
		},
		{
			name: "takeaway outside its hours",
			settings: dto.OrderingSettings{Takeaway: dto.OrderTypeSettings{Schedule: []dto.OpeningWindow{
				{Day: "mon", Opens: "11:30", Closes: "22:30"},
			}}},
			body: `{"open_bill_id":"550e8400-e29b-41d4-a716-446655440010","temporal_identifier":"550e8400-e29b-41d4-a716-446655440011",
				"products":[],"order_type":"takeaway","customer_phone":"+573005551234"}`,
			want: `{"error":"Takeaway orders are outside their hours","code":"OUTSIDE_ORDERING_HOURS","order_type":"takeaway",
				"next_opens_at":"2026-11-02T11:30:00-05:00"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := mocks.NewMockOrganizationSettingsRepository(t)
			settings.EXPECT().Get(mock.Anything).Return(&dto.OrganizationSettingsView{Ordering: tt.settings, Timezone: "America/Bogota"}, nil).Once()
			// Nothing else is reached: the gate refuses before any duplicate, zone or write.
			orderService := service.NewOrderService(nil, nil, nil, nil, dto.PendingInvoiceStatusPending, nil, nil, nil, nil,
				dto.SyncIdentity{}, nil, nil, "CO", service.WithOrderingSettings(settings), service.WithClock(func() time.Time { return monday23 }))

			router := gin.New()
			router.POST("/api/orders", func(c *gin.Context) { c.Set("user_id", userID) }, NewOrderHandler(orderService, nil).CreateOrderHandler)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(tt.body)))

			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			assert.JSONEq(t, tt.want, rec.Body.String())
		})
	}
}

func TestOrderHandler_CreateOrder_OverlongChannel_Returns400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const userID = "550e8400-e29b-41d4-a716-446655440020"
	// No repository is reached: the origin is refused before any write.
	orderService := service.NewOrderService(nil, nil, nil, nil, dto.PendingInvoiceStatusPending, nil, nil, nil, nil,
		dto.SyncIdentity{}, nil, nil, "CO")

	router := gin.New()
	router.POST("/api/orders", func(c *gin.Context) { c.Set("user_id", userID) }, NewOrderHandler(orderService, nil).CreateOrderHandler)

	body := `{"open_bill_id":"550e8400-e29b-41d4-a716-446655440010","temporal_identifier":"550e8400-e29b-41d4-a716-446655440011",
		"products":[],"origin":{"channel_id":"` + strings.Repeat("c", 129) + `"}}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(body)))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "VALIDATION_ERROR", resp["code"])
	assert.Equal(t, "origin.channel_id", resp["field"])
}

func TestOrderHandler_CreateOrder_PaymentLinksNotConfigured_Returns422(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		userID = "550e8400-e29b-41d4-a716-446655440020"
		orgID  = "550e8400-e29b-41d4-a716-446655440030"
	)
	orgs := mocks.NewMockOrganizationRepository(t)
	config := mocks.NewMockPaymentLinkConfig(t)
	config.EXPECT().For(mock.Anything, orgID).Return(dto.WompiCredentials{}, false, nil).Once()
	links := service.NewPaymentLinkService(nil, nil, config, orgs, 30*time.Minute, nil, nil)
	// Nothing else is reached: the refusal comes before any duplicate check, zone or write.
	orderService := service.NewOrderService(nil, nil, nil, nil, dto.PendingInvoiceStatusPending, nil, nil, nil, nil,
		dto.SyncIdentity{}, nil, nil, "CO", service.WithPaymentLinks(links))

	router := gin.New()
	router.POST("/api/orders", func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("role_ids", []int{permissions.RoleAgent})
		c.Request = c.Request.WithContext(tenant.WithOrg(c.Request.Context(), orgID))
	}, NewOrderHandler(orderService, nil).CreateOrderHandler)
	body := `{"open_bill_id":"550e8400-e29b-41d4-a716-446655440010","temporal_identifier":"550e8400-e29b-41d4-a716-446655440011",
		"products":[],"order_type":"takeaway","customer_phone":"+573005551234"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(body)))

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.JSONEq(t, `{"error":"Payment links are not configured for this organization","code":"PAYMENT_LINKS_NOT_CONFIGURED"}`, rec.Body.String())
}

func TestOrderHandler_Create_ProductNotAvailableToAgent422(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		userID    = "550e8400-e29b-41d4-a716-446655440020"
		orgID     = "550e8400-e29b-41d4-a716-446655440030"
		productID = "550e8400-e29b-41d4-a716-446655440040"
	)
	openBills := mocks.NewMockOpenBillRepository(t)
	openBills.EXPECT().ExistsActiveByTemporalIdentifier(mock.Anything, mock.Anything).Return(false, nil).Once()
	products := mocks.NewMockProductRepository(t)
	products.EXPECT().FindByIDs(mock.Anything, []string{productID}).
		Return([]*dto.Product{{ID: productID, Name: "Limonada vaso", AvailableToAgent: false}}, nil).Once()
	orderService := service.NewOrderService(openBills, products, nil, nil, dto.PendingInvoiceStatusPending, nil, nil, nil, nil,
		dto.SyncIdentity{}, nil, nil, "CO")

	router := gin.New()
	router.POST("/api/orders", func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("role_ids", []int{permissions.RoleAgent})
		c.Request = c.Request.WithContext(tenant.WithOrg(c.Request.Context(), orgID))
	}, NewOrderHandler(orderService, nil).CreateOrderHandler)
	body := `{"open_bill_id":"550e8400-e29b-41d4-a716-446655440010","temporal_identifier":"550e8400-e29b-41d4-a716-446655440011",
		"products":[{"open_bill_product_id":"550e8400-e29b-41d4-a716-446655440012","product_id":"` + productID + `","quantity":1}],
		"order_type":"takeaway","customer_phone":"+573005551234"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(body)))

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.JSONEq(t, `{"error":"A product in the order is not offered for takeaway or delivery","code":"PRODUCT_NOT_AVAILABLE_TO_AGENT"}`, rec.Body.String())
}

func listRouter(t *testing.T) (*gin.Engine, *mocks.MockOpenBillRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	repo := mocks.NewMockOpenBillRepository(t)
	orderService := service.NewOrderService(repo, nil, nil, nil, dto.PendingInvoiceStatusPending, nil, nil, nil, nil, dto.SyncIdentity{}, nil, nil, "CO")
	handler := NewOrderHandler(orderService, nil)
	router := gin.New()
	router.GET("/api/orders", handler.GetAllActiveOpenBillsHandler)
	router.GET("/api/orders/closed", handler.GetClosedOpenBillsTodayHandler)
	return router, repo
}

func getList(router *gin.Engine, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func fieldOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body["field"]
}

func TestOrderHandler_List_BlankFilter(t *testing.T) {
	tests := []struct{ query, field string }{
		{"customer_phone=", "customer_phone"},
		{"identity_channel=whatsapp&identity_id=", "identity_id"},
		{"identity_id=", "identity_id"},
	}
	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			router, _ := listRouter(t)

			rec := getList(router, "/api/orders?"+tc.query)

			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, tc.field, fieldOf(t, rec))
		})
	}
}

func TestOrderHandler_List_IdentityWithoutChannel(t *testing.T) {
	router, _ := listRouter(t)

	rec := getList(router, "/api/orders?identity_id=CO.1708865504238704")

	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "identity_channel", fieldOf(t, rec))
}

func TestOrderHandler_ListClosed_BlankFilter(t *testing.T) {
	router, _ := listRouter(t)

	rec := getList(router, "/api/orders/closed?customer_phone=")

	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "customer_phone", fieldOf(t, rec))
}
