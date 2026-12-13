package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/handler"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestEdgeRoutes_ProductPhotoRequiresSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	registerEdgeProductPhotoRoutes(router, service.NewJWTService("test-secret", tenant.AnyOrganization()), handler.NewEdgeProductPhotoHandler(nil))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products/p1/photo", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
