package deliveries

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/permissions"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Half covers the eastern half of Centro; Este shares only its eastern side.
const (
	halfBoundary = `{"type":"Polygon","coordinates":[[[-74.08,4.58],[-74.04,4.58],[-74.04,4.62],[-74.08,4.62],[-74.08,4.58]]]}`
	esteBoundary = `{"type":"Polygon","coordinates":[[[-74.06,4.58],[-74.02,4.58],[-74.02,4.62],[-74.06,4.62],[-74.06,4.58]]]}`
)

func zoneBody(name, boundary string) map[string]any {
	return map[string]any{"name": name, "boundary": json.RawMessage(boundary)}
}

func (f *feeFixture) listZones() []dto.DeliveryZone {
	f.c.t.Helper()
	status, raw := f.c.get(f.manager, "/api/delivery-zones")
	require.Equal(f.c.t, http.StatusOK, status, string(raw))
	var list struct {
		Zones []dto.DeliveryZone `json:"delivery_zones"`
	}
	require.NoError(f.c.t, json.Unmarshal(raw, &list))
	return list.Zones
}

func (f *feeFixture) zone(id string) dto.DeliveryZone {
	f.c.t.Helper()
	for _, z := range f.listZones() {
		if z.ID == id {
			return z
		}
	}
	require.FailNow(f.c.t, "zone not listed", id)
	return dto.DeliveryZone{}
}

func requireOverlapRefusal(t *testing.T, status int, raw []byte) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, status, string(raw))
	var refusal struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(raw, &refusal))
	assert.Equal(t, "DELIVERY_ZONE_OVERLAP", refusal.Code)
	assert.Contains(t, refusal.Error, `"Centro"`)
}

func TestCloud_ZoneOverlapIsRefused(t *testing.T) {
	f := newFeeFixture(t)
	f.createZone("Centro", centroBoundary, nil)

	status, raw := f.c.post(f.manager, "/api/delivery-zones", zoneBody("Half", halfBoundary))
	requireOverlapRefusal(t, status, raw)
	assert.Len(t, f.listZones(), 1)

	este := f.createZone("Este", esteBoundary, nil)
	status, raw = f.c.do(http.MethodPut, f.manager, "/api/delivery-zones/"+este.ID,
		jsonBody(t, map[string]any{"boundary": json.RawMessage(halfBoundary)}))
	requireOverlapRefusal(t, status, raw)
	assert.JSONEq(t, esteBoundary, string(f.zone(este.ID).Boundary))

	draft := zoneBody("Borrador", halfBoundary)
	draft["active"] = false
	status, raw = f.c.post(f.manager, "/api/delivery-zones", draft)
	require.Equal(t, http.StatusCreated, status, string(raw))
	var half dto.DeliveryZone
	require.NoError(t, json.Unmarshal(raw, &half))

	status, raw = f.c.do(http.MethodPut, f.manager, "/api/delivery-zones/"+half.ID,
		jsonBody(t, map[string]any{"active": true}))
	requireOverlapRefusal(t, status, raw)
	assert.False(t, f.zone(half.ID).Active)
}

func TestCloud_ZoneOverlapIsPerOrganization(t *testing.T) {
	f := newFeeFixture(t)
	centro := f.createZone("Centro", centroBoundary, nil)
	before := f.zone(centro.ID)
	other := seedRestaurant(t)
	manager := f.c.token(other, other.seedUser("Gerente", permissions.RoleManager), permissions.RoleManager)

	status, raw := f.c.post(manager, "/api/delivery-zones", zoneBody("Ajena", centroBoundary))

	assert.Equal(t, http.StatusCreated, status, string(raw))
	assert.NotContains(t, string(raw), "Centro")
	assert.NotContains(t, string(raw), centro.ID)
	assert.Equal(t, []dto.DeliveryZone{before}, f.listZones())
}

func TestCloud_ZoneOverlapConcurrentCreates(t *testing.T) {
	f := newFeeFixture(t)

	requests := make([]*http.Request, 0, 2)
	for _, body := range []map[string]any{zoneBody("Centro", centroBoundary), zoneBody("Half", halfBoundary)} {
		req, err := http.NewRequest(http.MethodPost, f.c.server.URL+"/api/delivery-zones", jsonBody(t, body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.manager)
		requests = append(requests, req)
	}

	type response struct {
		status int
		body   []byte
		err    error
	}
	responses := make([]response, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, req := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				responses[i].err = err
				return
			}
			defer func() { _ = resp.Body.Close() }()
			raw, err := io.ReadAll(resp.Body)
			responses[i] = response{status: resp.StatusCode, body: raw, err: err}
		}()
	}
	close(start)
	wg.Wait()

	var created, refused []response
	for _, r := range responses {
		require.NoError(t, r.err)
		if r.status == http.StatusCreated {
			created = append(created, r)
		} else {
			refused = append(refused, r)
		}
	}
	require.Len(t, created, 1, "%d %s / %d %s", responses[0].status, responses[0].body, responses[1].status, responses[1].body)
	require.Len(t, refused, 1)
	require.Equal(t, http.StatusBadRequest, refused[0].status, string(refused[0].body))
	assert.Contains(t, string(refused[0].body), `"code":"DELIVERY_ZONE_OVERLAP"`)
	assert.Len(t, f.listZones(), 1)
}

func TestCloud_ZoneOverlapAgentIsRefused(t *testing.T) {
	f := newFeeFixture(t)
	f.createZone("Centro", centroBoundary, nil)
	agent := f.c.token(f.r, f.r.seedUser("Agente", permissions.RoleAgent), permissions.RoleAgent)

	status, raw := f.c.post(agent, "/api/delivery-zones", zoneBody("Half", halfBoundary))

	assert.Equal(t, http.StatusForbidden, status, string(raw))
	assert.NotContains(t, string(raw), "Centro")
	assert.Len(t, f.listZones(), 1)
}

func requireInvalidBody(t *testing.T, status int, raw []byte) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, status, string(raw))
	var refusal struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(raw, &refusal))
	assert.Equal(t, "Invalid request body", refusal.Error)
}

func TestCloud_ZoneBodyTooLarge(t *testing.T) {
	f := newFeeFixture(t)
	name := strings.Repeat("a", 600*1024)

	status, raw := f.c.do(http.MethodPost, f.manager, "/api/delivery-zones", jsonBody(t, zoneBody(name, centroBoundary)))
	requireInvalidBody(t, status, raw)
	assert.Empty(t, f.listZones())

	centro := f.createZone("Centro", centroBoundary, nil)
	before := f.zone(centro.ID)
	status, raw = f.c.do(http.MethodPut, f.manager, "/api/delivery-zones/"+centro.ID, jsonBody(t, map[string]any{"name": name}))
	requireInvalidBody(t, status, raw)
	assert.Equal(t, before, f.zone(centro.ID))
}
