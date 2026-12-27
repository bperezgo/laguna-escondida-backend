package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeleteOrder_ServerRoleIsForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	jwtService := service.NewJWTService("test-secret", tenant.AnyOrganization())

	tests := []struct {
		name       string
		roleID     int
		wantStatus int
		wantRan    bool
	}{
		{name: "server", roleID: permissions.RoleServer, wantStatus: http.StatusForbidden},
		{name: "no token", wantStatus: http.StatusUnauthorized},
		{name: "manager", roleID: permissions.RoleManager, wantStatus: http.StatusNoContent, wantRan: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ran := false
			router := gin.New()
			router.DELETE("/api/orders/:id", JWTAuthMiddleware(jwtService), RequirePermission(permissions.OrdersDelete), func(c *gin.Context) {
				ran = true
				c.Status(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodDelete, "/api/orders/019a0000-0000-7000-8000-0000000000b1", nil)
			if tt.roleID != 0 {
				token, err := jwtService.GenerateToken(
					"019a0000-0000-7000-8000-0000000000aa", "019a0000-0000-7000-8000-0000000000a1", "someone", []int{tt.roleID})
				require.NoError(t, err)
				req.Header.Set("Authorization", "Bearer "+token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantRan, ran)
		})
	}
}
