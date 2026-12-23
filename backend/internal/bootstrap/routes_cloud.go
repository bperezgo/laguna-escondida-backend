package bootstrap

import (
	"net/http"
	"time"

	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/platform/handler"

	"github.com/gin-gonic/gin"
)

const (
	leadSubmissionsPerAddress = 5
	leadSubmissionWindow      = time.Hour
	// Twice the ten per ten minutes a restaurant behind one connection may need while retrying.
	installerDownloadsPerAddress = 20
	installerDownloadWindow      = 10 * time.Minute
)

// cloudHandlers back the cloud-only routes; telemetry is nil while the ingest is disabled.
type cloudHandlers struct {
	invoice         *handler.InvoiceHandler
	productPhoto    *handler.ProductPhotoHandler
	supportDocument *handler.SupportDocumentHandler
	invoiceNote     *handler.InvoiceNoteHandler
	sync            *handler.SyncHandler
	telemetry       *handler.TelemetryHandler
	stock           *handler.StockHandler
	organization    *handler.OrganizationHandler
	lead            *handler.LeadHandler
	installer       *handler.InstallerDownloadHandler
	plans           *handler.PlansHandler
	apiKey          *handler.APIKeyHandler
	integration     *handler.OrganizationIntegrationHandler
	paymentSettings *handler.PaymentSettingsHandler
	paymentQR       *handler.PaymentQRHandler
	order           *handler.OrderHandler
	deliveryZone    *handler.DeliveryZoneHandler
	orgSettings     *handler.OrganizationSettingsHandler
	reservation     *handler.ReservationHandler
	reservationLive *handler.ReservationStreamHandler
	contact         *handler.ContactHandler
	notifChannel    *handler.NotificationChannelHandler
	notifRule       *handler.NotificationRuleHandler
	paymentWebhook  *handler.PaymentWebhookHandler
	delivery        *handler.DeliveryHandler
	nodes           *service.NodeService
	edgeEnroll      *handler.EdgeEnrollHandler
	// minEdgeVersion is the sync floor (config MIN_EDGE_VERSION); empty accepts any edge.
	minEdgeVersion string
	// nodeRefusalRetryAfter is the Retry-After on node refusals (config NODE_REFUSAL_RETRY_AFTER).
	nodeRefusalRetryAfter time.Duration
}

func registerCloudRoutes(router *gin.Engine, adminAPIKey string, jwtService *service.JWTService, h cloudHandlers) {
	// Cutover only, and admin-gated rather than permission-gated: this is an operational
	// step run once when the cloud adopts on-hand, not something a stock manager does.
	router.POST("/api/stock/opening-balances", handler.AdminAPIKeyMiddleware(adminAPIKey), h.stock.WriteStockOpeningBalancesHandler)

	// Admin routes (protected with admin API key)
	router.POST("/api/invoices/update-missing-document-urls", handler.AdminAPIKeyMiddleware(adminAPIKey), h.invoice.UpdateMissingDocumentURLsHandler)
	router.POST("/api/support-documents/update-missing-document-urls", handler.AdminAPIKeyMiddleware(adminAPIKey), h.supportDocument.UpdateMissingSupportDocumentURLsHandler)

	// Platform organization management: cross-org, so the admin API key until platform_admin exists.
	// No DELETE on purpose: an organization's invoices are legal records; retire it with status=suspended.
	organizations := router.Group("/api/platform/organizations", handler.AdminAPIKeyMiddleware(adminAPIKey))
	organizations.POST("", h.organization.CreateHandler)
	organizations.GET("", h.organization.ListHandler)
	organizations.GET("/:id", h.organization.GetHandler)
	organizations.PATCH("/:id", h.organization.UpdateHandler)
	organizations.POST("/:id/start-trial", h.organization.StartTrialHandler)
	organizations.PUT("/:id/einvoicing", h.organization.SetEInvoicingHandler)
	organizations.POST("/:id/api-keys", h.apiKey.IssueHandler)
	organizations.GET("/:id/api-keys", h.apiKey.ListHandler)
	organizations.DELETE("/:id/api-keys/:keyId", h.apiKey.RevokeHandler)
	// Provider credentials are write-only: reads return hints, never the secrets.
	organizations.GET("/:id/integrations", h.integration.ListHandler)
	organizations.GET("/:id/integrations/:provider", h.integration.GetHandler)
	organizations.PUT("/:id/integrations/:provider", h.integration.PutHandler)
	organizations.DELETE("/:id/integrations/:provider", h.integration.DeleteHandler)
	organizations.POST("/:id/integrations/:provider/secret", h.integration.GenerateSecretHandler)

	// Leads are platform data from the public marketing site: the form posts without a credential
	// (limited per address), and the operator follows them up with the admin API key.
	// Wompi signs its events with each organization's events secret; the path names the organization.
	router.POST("/api/webhooks/wompi/:organization_id", h.paymentWebhook.WompiHandler)

	router.POST("/api/public/leads", handler.RateLimitMiddleware(leadSubmissionsPerAddress, leadSubmissionWindow), h.lead.SubmitHandler)
	// The landing's download button links here; it redirects to the newest installer this cloud can sync with.
	router.GET("/api/public/edge/installer", handler.RateLimitMiddleware(installerDownloadsPerAddress, installerDownloadWindow), h.installer.DownloadHandler)
	// Constants, so no limit beyond the global one; the landing's release checks its prices against it.
	router.GET("/api/plans", h.plans.ListHandler)
	leads := router.Group("/api/platform/leads", handler.AdminAPIKeyMiddleware(adminAPIKey))
	leads.GET("", h.lead.ListHandler)
	leads.GET("/:id", h.lead.GetHandler)
	leads.PATCH("/:id", h.lead.UpdateHandler)
	leads.DELETE("/:id", h.lead.DeleteHandler)

	// Invoice routes
	router.POST("/api/invoices", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoicesCreate), h.invoice.CreateElectronicInvoiceHandler)
	router.GET("/api/invoices", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoicesRead), h.invoice.ListInvoicesHandler)
	router.GET("/api/invoices/export", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoicesExport), h.invoice.ExportInvoicesCSVHandler)

	// Support Document routes
	router.POST("/api/support-documents", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupportDocumentsCreate), h.supportDocument.CreateSupportDocumentHandler)
	router.GET("/api/support-documents", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupportDocumentsRead), h.supportDocument.ListSupportDocumentsHandler)
	router.GET("/api/support-documents/export", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupportDocumentsExport), h.supportDocument.ExportSupportDocumentsCSVHandler)
	router.GET("/api/support-documents/providers", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupportDocumentsCreate), h.supportDocument.ListSupportDocumentProvidersHandler)

	// Invoice note routes: the credit and debit notes that correct an electronic invoice
	router.GET("/api/invoice-notes", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoiceNotesRead), h.invoiceNote.ListNotesHandler)
	router.GET("/api/invoice-notes/invoices/:bill_id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoiceNotesRead), h.invoiceNote.InvoiceForNotesHandler)
	router.POST("/api/invoice-notes", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoiceNotesCreate), h.invoiceNote.CreateNoteHandler)
	router.POST("/api/invoice-notes/void", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.InvoiceNotesCreate), h.invoiceNote.VoidInvoiceHandler)

	// Cloud sync aggregate: accept pushes from edge nodes and serve reference changes.
	// Each acts for the organization the calling node is registered to.
	nodeAuth := handler.NodeAuthMiddleware(h.nodes, handler.WithRefusalRetryAfter(h.nodeRefusalRetryAfter))
	// Alloy drops a batch on 401/403 and sends the next at once; it waits out a 429's Retry-After.
	telemetryNodeAuth := handler.NodeAuthMiddleware(h.nodes,
		handler.WithRefusalRetryAfter(h.nodeRefusalRetryAfter), handler.WithRefusalStatus(http.StatusTooManyRequests))
	edgeVersion := handler.EdgeVersionMiddleware(h.minEdgeVersion)
	router.POST("/api/sync/push", handler.PushNodeIDFromBody(), nodeAuth, edgeVersion, h.sync.PushHandler)
	router.GET("/api/sync/pull", nodeAuth, edgeVersion, h.sync.PullHandler)
	router.GET("/api/sync/pull/stock", nodeAuth, edgeVersion, h.sync.PullStockHandler)
	router.GET("/api/sync/product-photos/:photo_key", nodeAuth, edgeVersion, h.productPhoto.NodeThumbHandler)

	if h.telemetry != nil {
		router.POST("/api/telemetry/v1/logs", telemetryNodeAuth, h.telemetry.IngestLogsHandler)
		router.POST("/api/telemetry/v1/traces", telemetryNodeAuth, h.telemetry.IngestTracesHandler)
		router.POST("/api/telemetry/v1/metrics", telemetryNodeAuth, h.telemetry.IngestMetricsHandler)
	}

	RegisterDeliveryZoneRoutes(router, h.deliveryZone, jwtService)
	RegisterNotificationRoutes(router, h.notifChannel, h.notifRule, jwtService)
	RegisterOrganizationSettingsRoutes(router, h.orgSettings, jwtService)
	RegisterOrganizationIntegrationRoutes(router, h.integration, jwtService)
	RegisterPaymentStrategyRoutes(router, h.paymentSettings, h.order, jwtService)
	// Public on purpose: WhatsApp fetches the image with no credentials; the URL's random token is the secret.
	router.GET("/api/payments/qr/:token", h.paymentQR.ImageHandler)
	RegisterOrganizationAPIKeyRoutes(router, h.apiKey, jwtService)
	router.POST("/api/edge/enroll", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.EdgeEnroll), h.edgeEnroll.EnrollHandler)
	RegisterReservationRoutes(router, h.reservation, h.contact, jwtService)
	RegisterDeliveryRoutes(router, h.delivery, jwtService)
	// Staff screens only: the WhatsApp agent holds reservations:read but has no use for a live feed.
	router.GET("/api/sse/reservations", handler.SSEMiddleware(), handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ReservationsManage), h.reservationLive.StreamHandler)
}

// RegisterDeliveryRoutes is cloud-only: the agent's takeaway and delivery orders live in the cloud,
// and the box's till orders reach it as dine-in. A transition lets manage or carry through; the
// service narrows what a courier's carry may do.
func RegisterDeliveryRoutes(router *gin.Engine, deliveries *handler.DeliveryHandler, jwtService *service.JWTService) {
	d := router.Group("/api/deliveries", handler.JWTAuthMiddleware(jwtService))
	change := handler.RequireAnyPermission(permissions.DeliveriesManage, permissions.DeliveriesCarry)
	d.GET("/orders", handler.RequirePermission(permissions.DeliveriesRead), deliveries.ListHandler)
	d.GET("/orders/:id/history", handler.RequirePermission(permissions.DeliveriesRead), deliveries.HistoryHandler)
	d.GET("/couriers", handler.RequirePermission(permissions.DeliveriesManage), deliveries.CouriersHandler)
	d.GET("/mine", handler.RequirePermission(permissions.DeliveriesCarry), deliveries.MineHandler)
	d.POST("/orders/:id/dispatch", change, deliveries.DispatchHandler)
	d.POST("/orders/:id/deliver", change, deliveries.DeliverHandler)
	d.POST("/orders/:id/fail", change, deliveries.FailHandler)
}

// RegisterReservationRoutes is cloud-only: reservations and contacts live in the cloud,
// and the box never reaches the agent or marketing-app. Creating and cancelling let the agent's
// reservations:create through; the handler holds it to WhatsApp requests and its own guest.
func RegisterReservationRoutes(router *gin.Engine, reservations *handler.ReservationHandler, contacts *handler.ContactHandler, jwtService *service.JWTService) {
	r := router.Group("/api/reservations", handler.JWTAuthMiddleware(jwtService))
	r.GET("", handler.RequirePermission(permissions.ReservationsRead), reservations.ListHandler)
	r.GET("/hours", handler.RequireAnyPermission(permissions.ReservationsRead, permissions.ReservationsCreate), reservations.HoursHandler)
	r.GET("/:id", handler.RequirePermission(permissions.ReservationsRead), reservations.GetHandler)
	r.POST("", handler.RequireAnyPermission(permissions.ReservationsCreate, permissions.ReservationsManage), reservations.CreateHandler)
	r.POST("/:id/confirm", handler.RequirePermission(permissions.ReservationsManage), reservations.ConfirmHandler)
	r.POST("/:id/decline", handler.RequirePermission(permissions.ReservationsManage), reservations.DeclineHandler)
	r.POST("/:id/cancel", handler.RequireAnyPermission(permissions.ReservationsCreate, permissions.ReservationsManage), reservations.CancelHandler)
	r.POST("/:id/no-show", handler.RequirePermission(permissions.ReservationsManage), reservations.NoShowHandler)
	r.POST("/:id/visited", handler.RequirePermission(permissions.ReservationsManage), reservations.VisitedHandler)

	c := router.Group("/api/contacts", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ReservationsRead))
	c.GET("", contacts.ListHandler)
	c.GET("/:id", contacts.GetHandler)
}

// RegisterOrganizationSettingsRoutes is cloud-only: settings aren't synced, so the box reads as unconfigured.
// PATCH checks ordering:pause and ordering:manage per field in the handler.
func RegisterOrganizationSettingsRoutes(router *gin.Engine, settingsHandler *handler.OrganizationSettingsHandler, jwtService *service.JWTService) {
	settings := router.Group("/api/organization/settings", handler.JWTAuthMiddleware(jwtService),
		handler.RequirePermission(permissions.OrderingRead))
	settings.GET("", settingsHandler.GetSettingsHandler)
	settings.PATCH("", settingsHandler.PatchSettingsHandler)
}

// RegisterPaymentStrategyRoutes is cloud-only: how agent orders are paid, and staff's check of a manual
// order's payment. The settings share the integrations permissions; the review needs the one paying needs.
func RegisterPaymentStrategyRoutes(router *gin.Engine, settings *handler.PaymentSettingsHandler, orders *handler.OrderHandler, jwtService *service.JWTService) {
	g := router.Group("/api/organization/payment-settings", handler.JWTAuthMiddleware(jwtService))
	g.GET("", handler.RequirePermission(permissions.IntegrationsRead), settings.GetHandler)
	g.PUT("", handler.RequirePermission(permissions.IntegrationsManage), settings.PutHandler)
	router.PUT("/api/orders/:id/payment-review", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.OrdersPay), orders.MarkPaymentReviewHandler)
	router.DELETE("/api/orders/:id/payment-review", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.OrdersPay), orders.ClearPaymentReviewHandler)
}

// RegisterOrganizationIntegrationRoutes is cloud-only: provider credentials never reach a box.
// They act on the token's organization; only admin holds the integrations permissions.
func RegisterOrganizationIntegrationRoutes(router *gin.Engine, integrations *handler.OrganizationIntegrationHandler, jwtService *service.JWTService) {
	g := router.Group("/api/organization/integrations", handler.JWTAuthMiddleware(jwtService))
	g.GET("", handler.RequirePermission(permissions.IntegrationsRead), integrations.OwnListHandler)
	g.GET("/:provider", handler.RequirePermission(permissions.IntegrationsRead), integrations.OwnGetHandler)
	g.PUT("/:provider", handler.RequirePermission(permissions.IntegrationsManage), integrations.OwnPutHandler)
	g.DELETE("/:provider", handler.RequirePermission(permissions.IntegrationsManage), integrations.OwnDeleteHandler)
	g.POST("/:provider/secret", handler.RequirePermission(permissions.IntegrationsManage), integrations.OwnGenerateSecretHandler)
}

// RegisterOrganizationAPIKeyRoutes is cloud-only: keys authenticate only against the cloud.
// They act on the token's organization; only admin holds api_keys:manage.
func RegisterOrganizationAPIKeyRoutes(router *gin.Engine, apiKeys *handler.APIKeyHandler, jwtService *service.JWTService) {
	g := router.Group("/api/organization/api-keys", handler.JWTAuthMiddleware(jwtService),
		handler.RequirePermission(permissions.APIKeysManage))
	g.POST("", apiKeys.OwnIssueHandler)
	g.GET("", apiKeys.OwnListHandler)
	g.DELETE("/:keyId", apiKeys.OwnRevokeHandler)
}

// RegisterDeliveryZoneRoutes is cloud-only: deliveries are taken in the cloud, and the edge's
// empty zone table keeps a delivery from being created there by accident.
func RegisterDeliveryZoneRoutes(router *gin.Engine, zoneHandler *handler.DeliveryZoneHandler, jwtService *service.JWTService) {
	zones := router.Group("/api/delivery-zones", handler.JWTAuthMiddleware(jwtService))
	zones.GET("", handler.RequirePermission(permissions.DeliveryZonesRead), zoneHandler.ListHandler)
	zones.GET("/check", handler.RequirePermission(permissions.OrdersCreate), zoneHandler.CheckHandler)
	zones.POST("", handler.RequirePermission(permissions.DeliveryZonesManage), zoneHandler.CreateHandler)
	zones.PUT("/:id", handler.RequirePermission(permissions.DeliveryZonesManage), zoneHandler.UpdateHandler)
	zones.DELETE("/:id", handler.RequirePermission(permissions.DeliveryZonesManage), zoneHandler.DeleteHandler)
}

// registerCatalogImportRoutes is cloud-only, like every catalog write. The dry run needs the
// permission too: it reads the organization's catalog to report conflicts.
func registerCatalogImportRoutes(router *gin.Engine, jwtService *service.JWTService, imports *handler.CatalogImportHandler) {
	g := router.Group("/api/catalog/import", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.CatalogImport))
	g.POST("/validate", imports.ValidateHandler)
	g.POST("", imports.ApplyHandler)
}

// backOfficeHandlers back the cloud's accounting and the writes to data the box only pulls.
type backOfficeHandlers struct {
	product           *handler.ProductHandler
	productPhoto      *handler.ProductPhotoHandler
	productIngredient *handler.ProductIngredientHandler
	plateOptionSlot   *handler.PlateOptionSlotHandler
	user              *handler.UserHandler
	supplier          *handler.SupplierHandler
	purchaseEntry     *handler.PurchaseEntryHandler
	expense           *handler.ExpenseHandler
	financial         *handler.FinancialHandler
}

// registerCloudBackOfficeRoutes is cloud-only: a write on the box would be overwritten by its
// next pull, and expenses or purchases recorded there would never reach the cloud.
func registerCloudBackOfficeRoutes(router *gin.Engine, adminAPIKey string, jwtService *service.JWTService, h backOfficeHandlers) {
	// User routes (protected with admin API key) — kept for first-admin bootstrap via curl.
	router.POST("/api/users", handler.AdminAPIKeyMiddleware(adminAPIKey), h.user.CreateUserHandler)

	adminUsers := router.Group("/api/admin", handler.JWTAuthMiddleware(jwtService))
	adminUsers.POST("/users", handler.RequirePermission(permissions.UsersCreate), h.user.CreateUserHandler)
	adminUsers.PUT("/users/:id", handler.RequirePermission(permissions.UsersUpdate), h.user.UpdateUserHandler)
	adminUsers.POST("/users/:id/reset-password", handler.RequirePermission(permissions.UsersUpdate), h.user.ResetPasswordHandler)
	adminUsers.DELETE("/users/:id", handler.RequirePermission(permissions.UsersDelete), h.user.DeleteUserHandler)

	// Product routes
	router.POST("/api/products", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsCreate), h.product.CreateProductHandler)
	router.POST("/api/products/bulk", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsCreate), h.product.BulkCreateProductsHandler)
	router.PUT("/api/products/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.product.UpdateProductHandler)
	router.DELETE("/api/products/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsDelete), h.product.DeleteProductHandler)
	router.POST("/api/products/:id/photo", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.productPhoto.UploadHandler)
	router.DELETE("/api/products/:id/photo", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.productPhoto.RemoveHandler)
	router.GET("/api/products/:id/photo", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsRead), h.productPhoto.RedirectThumbHandler)
	router.GET("/api/products/:id/photo-url", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsRead), h.productPhoto.PhotoURLHandler)

	// Product responsibility routes
	router.POST("/api/product-responsibilities", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.product.CreateProductResponsibilityHandler)
	router.PUT("/api/product-responsibilities/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.product.UpdateProductResponsibilityHandler)
	router.DELETE("/api/product-responsibilities/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.product.DeleteProductResponsibilityHandler)

	// Product ingredient routes
	router.POST("/api/products/:id/ingredients", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.productIngredient.AddIngredientHandler)
	router.PUT("/api/products/:id/ingredients/:ingredient_id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.productIngredient.UpdateIngredientHandler)
	router.DELETE("/api/products/:id/ingredients/:ingredient_id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.productIngredient.RemoveIngredientHandler)

	// Plate option slot routes
	router.PUT("/api/products/:id/option-slots", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsUpdate), h.plateOptionSlot.ReplaceHandler)

	// Supplier routes
	router.POST("/api/suppliers", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SuppliersCreate), h.supplier.CreateSupplierHandler)
	router.GET("/api/suppliers", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SuppliersRead), h.supplier.ListSuppliersHandler)
	router.GET("/api/suppliers/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SuppliersRead), h.supplier.GetSupplierByIDHandler)
	router.PUT("/api/suppliers/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SuppliersUpdate), h.supplier.UpdateSupplierHandler)
	router.DELETE("/api/suppliers/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SuppliersDelete), h.supplier.DeleteSupplierHandler)

	// Supplier Catalog routes
	router.POST("/api/suppliers/:id/products", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupplierCatalogCreate), h.supplier.AddProductToSupplierHandler)
	router.PUT("/api/suppliers/:id/products/:product_id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupplierCatalogUpdate), h.supplier.UpdateSupplierCatalogHandler)
	router.DELETE("/api/suppliers/:id/products/:product_id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupplierCatalogDelete), h.supplier.RemoveProductFromSupplierHandler)
	router.GET("/api/suppliers/:id/products", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupplierCatalogRead), h.supplier.GetSupplierProductsHandler)
	router.GET("/api/products/:id/suppliers", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.SupplierCatalogRead), h.supplier.GetProductSuppliersHandler)

	// Purchase Entry routes
	router.POST("/api/purchase-entries", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.PurchaseEntriesCreate), h.purchaseEntry.CreatePurchaseEntryHandler)
	router.GET("/api/purchase-entries", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.PurchaseEntriesRead), h.purchaseEntry.ListPurchaseEntriesHandler)
	router.GET("/api/purchase-entries/export", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.PurchaseEntriesExport), h.purchaseEntry.ExportPurchaseEntriesCSVHandler)
	router.GET("/api/purchase-entries/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.PurchaseEntriesRead), h.purchaseEntry.GetPurchaseEntryByIDHandler)
	router.GET("/api/suppliers/:id/purchase-entries", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.PurchaseEntriesRead), h.purchaseEntry.GetPurchaseEntriesBySupplierHandler)
	router.POST("/api/purchase-entries/:id/documents", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.PurchaseEntriesUpload), h.purchaseEntry.UploadPurchaseEntryDocumentHandler)

	// Expense Category routes
	router.POST("/api/expense-categories", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpenseCategoriesCreate), h.expense.CreateCategoryHandler)
	router.GET("/api/expense-categories", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpenseCategoriesRead), h.expense.ListCategoriesHandler)
	router.GET("/api/expense-categories/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpenseCategoriesRead), h.expense.GetCategoryByIDHandler)
	router.PUT("/api/expense-categories/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpenseCategoriesUpdate), h.expense.UpdateCategoryHandler)

	// Expense routes
	router.POST("/api/expenses", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesCreate), h.expense.CreateExpenseHandler)
	router.GET("/api/expenses", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesRead), h.expense.ListExpensesHandler)
	router.GET("/api/expenses/export", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesExport), h.expense.ExportExpensesCSVHandler)
	router.GET("/api/expenses/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesRead), h.expense.GetExpenseByIDHandler)
	router.PUT("/api/expenses/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesUpdate), h.expense.UpdateExpenseHandler)
	router.DELETE("/api/expenses/:id", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesDelete), h.expense.DeleteExpenseHandler)
	router.POST("/api/expenses/:id/documents", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ExpensesUpload), h.expense.UploadExpenseDocumentHandler)

	// Financial routes
	router.GET("/api/financial/summary", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.FinancialRead), h.financial.GetFinancialSummaryHandler)

	// Reports routes
	router.GET("/api/reports/daily-close", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.FinancialRead), h.financial.GetDailyCloseHandler)
}

// RegisterNotificationRoutes is cloud-only: staff notifications run from the durable events the cloud records.
func RegisterNotificationRoutes(router *gin.Engine, channels *handler.NotificationChannelHandler, rules *handler.NotificationRuleHandler, jwtService *service.JWTService) {
	c := router.Group("/api/notification-channels", handler.JWTAuthMiddleware(jwtService))
	c.GET("", handler.RequirePermission(permissions.NotificationChannelsRead), channels.ListHandler)
	c.GET("/:id", handler.RequirePermission(permissions.NotificationChannelsRead), channels.GetHandler)
	c.POST("", handler.RequirePermission(permissions.NotificationChannelsManage), channels.CreateHandler)
	c.PUT("/:id", handler.RequirePermission(permissions.NotificationChannelsManage), channels.UpdateHandler)
	c.DELETE("/:id", handler.RequirePermission(permissions.NotificationChannelsManage), channels.DeleteHandler)
	c.POST("/:id/test", handler.RequirePermission(permissions.NotificationChannelsManage), channels.TestHandler)

	r := router.Group("/api/notification-rules", handler.JWTAuthMiddleware(jwtService))
	r.GET("", handler.RequirePermission(permissions.NotificationChannelsRead), rules.ListHandler)
	r.GET("/:id", handler.RequirePermission(permissions.NotificationChannelsRead), rules.GetHandler)
	r.POST("", handler.RequirePermission(permissions.NotificationChannelsManage), rules.CreateHandler)
	r.PUT("/:id", handler.RequirePermission(permissions.NotificationChannelsManage), rules.UpdateHandler)
	r.DELETE("/:id", handler.RequirePermission(permissions.NotificationChannelsManage), rules.DeleteHandler)
}
