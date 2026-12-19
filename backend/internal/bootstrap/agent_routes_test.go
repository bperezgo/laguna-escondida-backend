package bootstrap

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/config"
	"laguna-escondida/backend/internal/platform/handler"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every route the WhatsApp agent's user can get past the guards of. Any other route must
// refuse it with 401 or 403, so a new route reachable by the agent fails this test until it
// is added here on purpose.
var agentReachableRoutes = map[string]bool{
	// Public.
	"GET /api/health":       true,
	"GET /api/edge/status":  true,
	"POST /api/auth/signin": true,
	"GET /api/auth/context": true,
	// The marketing site's lead form: no credential, so any caller reaches it.
	"POST /api/public/leads": true,
	// The landing's installer download: no credential.
	"GET /api/public/edge/installer": true,
	// The price list: constants, no credential.
	"GET /api/plans": true,
	// The QR image WhatsApp fetches: no credential, the random token in the URL is the secret.
	"GET /api/payments/qr/:token": true,
	// Any signed-in user.
	"GET /api/auth/me": true,
	// products:read
	"GET /api/products":                     true,
	"GET /api/products/categories":          true,
	"GET /api/products/:id":                 true,
	"GET /api/product-responsibilities/:id": true,
	"GET /api/products/:id/ingredients":     true,
	"GET /api/products/:id/option-slots":    true,
	// products:read — get_product_photos reads the signed display URL with the agent's key.
	"GET /api/products/:id/photo":     true,
	"GET /api/products/:id/photo-url": true,
	// orders:read — includes every order and both kitchen boards, not only the agent's own.
	"GET /api/orders":                             true,
	"GET /api/orders/closed":                      true,
	"GET /api/orders/closed/:id":                  true,
	"GET /api/orders/:id":                         true,
	"GET /api/open-bill-products/:area/pending":   true,
	"GET /api/open-bill-products/:area/completed": true,
	// orders:create — the service further limits it to takeaway and delivery.
	"POST /api/orders":              true,
	"GET /api/delivery-zones/check": true,
	// orders:update / orders:delete — the service further limits them to the agent's own orders.
	"PUT /api/orders/:id": true,
	"PATCH /api/orders/:id/products/:open_bill_product_id/cancel": true,
	"DELETE /api/orders/:id": true,
	// ordering:read — an empty PATCH passes; any field then needs ordering:pause or ordering:manage.
	"GET /api/organization/settings":   true,
	"PATCH /api/organization/settings": true,
	// reservations:read — every reservation and contact, as orders:read reads every order.
	"GET /api/reservations":       true,
	"GET /api/reservations/:id":   true,
	"GET /api/reservations/hours": true,
	"GET /api/contacts":           true,
	"GET /api/contacts/:id":       true,
	// reservations:create — cancelling then needs the guest's phone and finds only their reservations.
	// POST /api/reservations refuses this probe's empty body: only a whatsapp request passes for the agent.
	"POST /api/reservations/:id/cancel": true,
}

func fullRouter(mode config.Mode, jwtService *service.JWTService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	// Recovery turns the nil services behind a reachable route into a 500: past the guards.
	router := gin.New()
	router.Use(gin.Recovery())

	registerAPIRoutes(router, jwtService, apiHandlers{
		order: &handler.OrderHandler{}, product: &handler.ProductHandler{}, stock: &handler.StockHandler{},
		user: &handler.UserHandler{}, billOwner: &handler.BillOwnerHandler{},
		productIngredient: &handler.ProductIngredientHandler{}, sse: &handler.SSEHandler{}, edge: &handler.EdgeHandler{},
		plateOptionSlot: &handler.PlateOptionSlotHandler{},
	}, mode == config.ModeCloud)
	switch mode {
	case config.ModeCloud:
		registerCloudBackOfficeRoutes(router, "admin-key", jwtService, backOfficeHandlers{
			productPhoto: &handler.ProductPhotoHandler{},
			product:      &handler.ProductHandler{}, productIngredient: &handler.ProductIngredientHandler{},
			plateOptionSlot: &handler.PlateOptionSlotHandler{},
			user:            &handler.UserHandler{}, supplier: &handler.SupplierHandler{},
			purchaseEntry: &handler.PurchaseEntryHandler{}, expense: &handler.ExpenseHandler{},
			financial: &handler.FinancialHandler{},
		})
		registerCloudRoutes(router, "admin-key", jwtService, cloudHandlers{
			productPhoto: &handler.ProductPhotoHandler{},
			invoice:      &handler.InvoiceHandler{}, supportDocument: &handler.SupportDocumentHandler{},
			sync: &handler.SyncHandler{}, telemetry: &handler.TelemetryHandler{},
			organization: &handler.OrganizationHandler{}, lead: &handler.LeadHandler{}, installer: &handler.InstallerDownloadHandler{}, plans: &handler.PlansHandler{}, apiKey: &handler.APIKeyHandler{}, deliveryZone: &handler.DeliveryZoneHandler{},
			orgSettings:  &handler.OrganizationSettingsHandler{},
			notifChannel: &handler.NotificationChannelHandler{}, notifRule: &handler.NotificationRuleHandler{},
			delivery: &handler.DeliveryHandler{}, edgeEnroll: &handler.EdgeEnrollHandler{},
			nodes: service.NewNodeService(noNodes{}, nil, nil, slog.Default(), ""),
		})
	case config.ModeEdge:
		registerEdgeRoutes(router, jwtService, &handler.DeviceHandler{})
		registerEdgeUpdateRoutes(router, jwtService, &handler.EdgeUpdateHandler{})
	}
	return router
}

var pathParams = strings.NewReplacer(
	":open_bill_product_id", "019a0000-0000-7000-8000-000000000002",
	":ingredient_id", "019a0000-0000-7000-8000-000000000003",
	":product_id", "019a0000-0000-7000-8000-000000000004",
	":id", "019a0000-0000-7000-8000-000000000001",
	":area", "kitchen",
)

// testOrgID is the organization every test token belongs to.
const testOrgID = "bb0cad3e-be13-4bad-9a37-bba9525bfece"

func TestAgentRole_ReachesOnlyItsRoutes(t *testing.T) {
	jwtService := service.NewJWTService("test-secret", tenant.AnyOrganization())
	token, err := jwtService.GenerateToken(
		"019a0000-0000-7000-8000-0000000000aa", testOrgID, "whatsapp-agent", []int{permissions.RoleAgent})
	require.NoError(t, err)

	for _, mode := range []config.Mode{config.ModeCloud, config.ModeEdge} {
		t.Run(string(mode), func(t *testing.T) {
			router := fullRouter(mode, jwtService)
			routes := router.Routes()
			sort.Slice(routes, func(i, j int) bool { return routes[i].Path+routes[i].Method < routes[j].Path+routes[j].Method })
			require.NotEmpty(t, routes)

			for _, route := range routes {
				key := route.Method + " " + route.Path
				req := httptest.NewRequest(route.Method, pathParams.Replace(route.Path), strings.NewReader("{}"))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				refused := rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden || rec.Code == http.StatusTooManyRequests
				if agentReachableRoutes[key] {
					assert.False(t, refused, "%s should be reachable by the agent, got %d", key, rec.Code)
				} else {
					assert.True(t, refused, "%s must refuse the agent, got %d", key, rec.Code)
				}
			}
		})
	}
}

// Keeps the list honest: an entry for a route that no longer exists is a stale promise.
func TestAgentRole_ReachableRoutesExist(t *testing.T) {
	registered := map[string]bool{}
	for _, mode := range []config.Mode{config.ModeCloud, config.ModeEdge} {
		for _, route := range fullRouter(mode, service.NewJWTService("test-secret", tenant.AnyOrganization())).Routes() {
			registered[route.Method+" "+route.Path] = true
		}
	}
	for key := range agentReachableRoutes {
		assert.True(t, registered[key], "%s is listed as agent-reachable but is not registered", key)
	}
}

func TestRoutes_TheRemovedFeedbackRoutesAreNotRegistered(t *testing.T) {
	for _, mode := range []config.Mode{config.ModeCloud, config.ModeEdge} {
		for _, route := range fullRouter(mode, service.NewJWTService("test-secret", tenant.AnyOrganization())).Routes() {
			assert.NotContains(t, route.Path, "/api/feedback", "%s %s", route.Method, route.Path)
		}
	}
}

func TestAgentRole_CannotMarkAVisit(t *testing.T) {
	jwtService := service.NewJWTService("test-secret", tenant.AnyOrganization())
	agent := tokenFor(t, jwtService, permissions.RoleAgent)

	code := serve(t, config.ModeCloud, jwtService, agent, http.MethodPost, "/api/reservations/"+testReservationID+"/visited", "{}")

	assert.Equal(t, http.StatusForbidden, code)
}

// noNodes registers no node, so every node-authenticated route answers 401.
type noNodes struct{ ports.NodeRepository }

func (noNodes) FindForAuth(context.Context, string) (*dto.NodeAuthRecord, error) {
	return nil, domainError.ErrNodeNotFound
}
