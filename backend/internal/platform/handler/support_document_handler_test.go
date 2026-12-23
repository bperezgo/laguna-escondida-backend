package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type supportDocumentRig struct {
	router *gin.Engine
	jwt    *service.JWTService
	repo   *mocks.MockSupportDocumentRepository
}

func newSupportDocumentRig(t *testing.T) *supportDocumentRig {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := &supportDocumentRig{
		jwt:  service.NewJWTService("test-secret", tenant.AnyOrganization()),
		repo: mocks.NewMockSupportDocumentRepository(t),
	}
	svc := service.NewSupportDocumentService(mocks.NewMockElectronicInvoiceClient(t), r.repo, mocks.NewMockStorageClient(t))
	h := NewSupportDocumentHandler(svc, nil)
	r.router = gin.New()
	r.router.GET("/api/support-documents/providers", JWTAuthMiddleware(r.jwt), RequirePermission(permissions.SupportDocumentsCreate), h.ListSupportDocumentProvidersHandler)
	return r
}

func (r *supportDocumentRig) getProviders(t *testing.T, roleID int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/support-documents/providers", nil)
	if roleID != 0 {
		token, err := r.jwt.GenerateToken(noteUserID, noteOrgID, "someone", []int{roleID})
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.router.ServeHTTP(rec, req)
	return rec
}

func TestListSupportDocumentProviders_Success(t *testing.T) {
	r := newSupportDocumentRig(t)
	r.repo.EXPECT().FindProviders(mock.Anything).Return([]dto.Provider{
		{DocumentNumber: "1020304", DocumentType: dto.DocumentTypeNationalIdentificationNumber, Name: "Ana Ruiz", Email: "ana@example.com"},
	}, nil)

	rec := r.getProviders(t, permissions.RoleAdmin)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"providers":[{"id":"1020304","document_type":"CC","name":"Ana Ruiz","email":"ana@example.com"}]}`, rec.Body.String())
}

func TestListSupportDocumentProviders_Empty(t *testing.T) {
	r := newSupportDocumentRig(t)
	r.repo.EXPECT().FindProviders(mock.Anything).Return(nil, nil)

	rec := r.getProviders(t, permissions.RoleAdmin)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"providers":[]}`, rec.Body.String())
}

func TestListSupportDocumentProviders_Forbidden(t *testing.T) {
	r := newSupportDocumentRig(t)

	rec := r.getProviders(t, permissions.RoleCooker)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	r.repo.AssertNotCalled(t, "FindProviders", mock.Anything)
}

func TestListSupportDocumentProviders_Unauthenticated(t *testing.T) {
	r := newSupportDocumentRig(t)

	assert.Equal(t, http.StatusUnauthorized, r.getProviders(t, 0).Code)
	r.repo.AssertNotCalled(t, "FindProviders", mock.Anything)
}

func TestListSupportDocumentProviders_RepositoryError(t *testing.T) {
	r := newSupportDocumentRig(t)
	r.repo.EXPECT().FindProviders(mock.Anything).Return(nil, errors.New("db password leaked"))

	rec := r.getProviders(t, permissions.RoleAdmin)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"error":"Failed to list support document providers"}`, rec.Body.String())
}
