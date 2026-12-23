package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	zoneError "laguna-escondida/backend/internal/domain/aggregate/delivery_zone/error"
	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/ports/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Marinilla is the production zone; its neighbor reuses positions 18 to 25.
const marinillaPositions = `[[-75.351595,6.171173],[-75.351595,6.175903],[-75.350217,6.176417],[-75.349797,6.177228],[-75.349787,6.185093],[-75.346819,6.185093],[-75.346394,6.183827],[-75.34499,6.183122],[-75.344312,6.181741],[-75.341415,6.181497],[-75.340892,6.180114],[-75.340209,6.179722],[-75.337272,6.179467],[-75.332476,6.17982],[-75.331787,6.180576],[-75.331694,6.183297],[-75.328772,6.183297],[-75.328234,6.181921],[-75.32675,6.181263],[-75.32675,6.178413],[-75.329782,6.178168],[-75.330354,6.177188],[-75.330096,6.174825],[-75.329375,6.174346],[-75.32675,6.174303],[-75.32675,6.171386],[-75.328135,6.170852],[-75.328777,6.169421],[-75.331594,6.16913],[-75.332447,6.167584],[-75.33662,6.167547],[-75.337278,6.16717],[-75.337802,6.165783],[-75.342559,6.165783],[-75.342559,6.170483],[-75.341103,6.171129],[-75.34082,6.172056],[-75.342415,6.173143],[-75.342875,6.174356],[-75.343534,6.174734],[-75.346178,6.174494],[-75.346596,6.1738],[-75.346641,6.171173],[-75.351595,6.171173]]`

func newZoneService(repo *mocks.MockDeliveryZoneRepository) *DeliveryZoneService {
	repo.EXPECT().LockAndListActive(mock.Anything).Return(nil, nil).Maybe()
	return NewDeliveryZoneService(repo, passthroughUnitOfWork{})
}

type testRing [][]float64

func boxRing(lngMin, lngMax, latMin, latMax float64) testRing {
	return testRing{{lngMin, latMin}, {lngMax, latMin}, {lngMax, latMax}, {lngMin, latMax}, {lngMin, latMin}}
}

func polygonBoundary(t *testing.T, rings ...testRing) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"type": "Polygon", "coordinates": rings})
	require.NoError(t, err)
	return string(raw)
}

func boxBoundary(t *testing.T, lngMin, lngMax, latMin, latMax float64) string {
	t.Helper()
	return polygonBoundary(t, boxRing(lngMin, lngMax, latMin, latMax))
}

func verticalComb(t *testing.T) string {
	t.Helper()
	r := testRing{{-74.10, 4.57}}
	for i := range 150 {
		x := -74.10 + 0.0002*float64(i)
		r = append(r, []float64{x, 4.58}, []float64{x, 4.62}, []float64{x + 0.0001, 4.62}, []float64{x + 0.0001, 4.58})
	}
	r = append(r, []float64{-74.0701, 4.57}, []float64{-74.10, 4.57})
	return polygonBoundary(t, r)
}

func horizontalComb(t *testing.T) string {
	t.Helper()
	r := testRing{{-74.11, 4.585}}
	for i := range 150 {
		y := 4.585 + 0.0002*float64(i)
		r = append(r, []float64{-74.105, y}, []float64{-74.06, y}, []float64{-74.06, y + 0.0001}, []float64{-74.105, y + 0.0001})
	}
	r = append(r, []float64{-74.11, 4.6149}, []float64{-74.11, 4.585})
	return polygonBoundary(t, r)
}

func circleBoundary(t *testing.T, positions int) string {
	t.Helper()
	r := make(testRing, 0, positions)
	for k := range positions - 1 {
		a := 2 * math.Pi * float64(k) / float64(positions-1)
		r = append(r, []float64{-74.30 + 0.01*math.Cos(a), 4.60 + 0.01*math.Sin(a)})
	}
	r = append(r, r[0])
	return polygonBoundary(t, r)
}

func overlapService(t *testing.T, active ...*dto.DeliveryZone) (*DeliveryZoneService, *mocks.MockDeliveryZoneRepository) {
	t.Helper()
	repo := mocks.NewMockDeliveryZoneRepository(t)
	repo.EXPECT().LockAndListActive(mock.Anything).Return(active, nil).Once()
	return NewDeliveryZoneService(repo, passthroughUnitOfWork{}), repo
}

func TestDeliveryZoneService_Overlap_Create(t *testing.T) {
	base := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	centro := zoneDTO("zone-centro", "Centro", boxBoundary(t, -74.10, -74.06, 4.58, 4.62), true, base)
	holed := zoneDTO("zone-holed", "Centro", centroPolygon, true, base)
	broken := zoneDTO("zone-broken", "Rota", `{"type":"Point","coordinates":[0,0]}`, true, base)
	twoParts, err := json.Marshal(map[string]any{"type": "MultiPolygon", "coordinates": [][]testRing{
		{boxRing(-74.30, -74.28, 4.58, 4.60)},
		{boxRing(-74.08, -74.04, 4.58, 4.62)},
	}})
	require.NoError(t, err)
	inactive := false

	tests := []struct {
		name     string
		existing *dto.DeliveryZone
		boundary string
		active   *bool
		refused  bool
		contains []string
	}{
		{"este touches centro", centro, boxBoundary(t, -74.06, -74.02, 4.58, 4.62), nil, false, nil},
		{"half", centro, overlapPolygon, nil, true, []string{"Centro", "9881781 m²"}},
		{"inside", centro, boxBoundary(t, -74.09, -74.08, 4.59, 4.60), nil, true, nil},
		{"two parts", centro, string(twoParts), nil, true, nil},
		{"small sliver", centro, boxBoundary(t, -74.0600005, -74.02, 4.58, 4.59), nil, false, nil},
		{"large sliver", centro, boxBoundary(t, -74.060005, -74.02, 4.58, 4.59), nil, true, nil},
		{"inactive half", centro, overlapPolygon, &inactive, false, nil},
		{"fills the hole", holed, boxBoundary(t, -74.085, -74.075, 4.595, 4.605), nil, false, nil},
		{"unreadable neighbor is skipped", broken, overlapPolygon, nil, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := overlapService(t, tt.existing)
			if !tt.refused {
				repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Once()
			}

			_, err := svc.Create(context.Background(), &dto.CreateDeliveryZoneRequest{
				Name: "Nueva", Boundary: json.RawMessage(tt.boundary), Active: tt.active,
			})

			if !tt.refused {
				require.NoError(t, err)
				return
			}
			requireBaseErrorCode(t, err, zoneError.CodeOverlap)
			for _, want := range tt.contains {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
}

func TestDeliveryZoneService_Overlap_CreateNextToMarinilla(t *testing.T) {
	var marinilla testRing
	require.NoError(t, json.Unmarshal([]byte(marinillaPositions), &marinilla))
	neighbor := append(testRing{}, marinilla[18:26]...)
	neighbor = append(neighbor, []float64{-75.318, 6.171}, []float64{-75.318, 6.1815}, marinilla[18])

	svc, repo := overlapService(t, zoneDTO("zone-marinilla", "Marinilla", polygonBoundary(t, marinilla), true, time.Now()))
	repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Once()

	_, err := svc.Create(context.Background(), &dto.CreateDeliveryZoneRequest{
		Name: "Vecina", Boundary: json.RawMessage(polygonBoundary(t, neighbor)),
	})

	require.NoError(t, err)
}

func TestDeliveryZoneService_Overlap_Update(t *testing.T) {
	base := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	centro := zoneDTO("zone-centro", "Centro", boxBoundary(t, -74.10, -74.06, 4.58, 4.62), true, base)
	este := zoneDTO("zone-este", "Este", boxBoundary(t, -74.06, -74.02, 4.58, 4.62), true, base.Add(time.Hour))
	draft := zoneDTO("zone-half", "Mitad", overlapPolygon, false, base.Add(time.Hour))
	overlapping := zoneDTO("zone-half", "Mitad", overlapPolygon, true, base.Add(time.Hour))
	on, off := true, false
	fee := "5000"

	tests := []struct {
		name    string
		zone    *dto.DeliveryZone
		active  []*dto.DeliveryZone
		req     *dto.UpdateDeliveryZoneRequest
		refused bool
	}{
		{"redrawn into a neighbor", este, []*dto.DeliveryZone{centro, este},
			&dto.UpdateDeliveryZoneRequest{Boundary: json.RawMessage(overlapPolygon)}, true},
		{"activated draft", draft, []*dto.DeliveryZone{centro},
			&dto.UpdateDeliveryZoneRequest{Active: &on}, true},
		{"new fee with unchanged boundary", overlapping, []*dto.DeliveryZone{centro, overlapping},
			&dto.UpdateDeliveryZoneRequest{DeliveryFee: &fee, Boundary: json.RawMessage(overlapPolygon)}, false},
		{"deactivated", overlapping, []*dto.DeliveryZone{centro, overlapping},
			&dto.UpdateDeliveryZoneRequest{Active: &off}, false},
		{"never compared with itself", centro, []*dto.DeliveryZone{centro},
			&dto.UpdateDeliveryZoneRequest{Boundary: json.RawMessage(overlapPolygon)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := overlapService(t, tt.active...)
			repo.EXPECT().FindByID(mock.Anything, tt.zone.ID).Return(tt.zone, nil).Once()
			if !tt.refused {
				repo.EXPECT().Update(mock.Anything, mock.Anything).Return(nil).Once()
			}

			updated, err := svc.Update(context.Background(), tt.zone.ID, tt.req)

			if !tt.refused {
				require.NoError(t, err)
				if tt.req.DeliveryFee != nil {
					assert.Equal(t, *tt.req.DeliveryFee, updated.DeliveryFee.String())
				}
				if tt.req.Active != nil {
					assert.Equal(t, *tt.req.Active, updated.Active)
				}
				repo.AssertCalled(t, "Update", mock.Anything, updated)
				return
			}
			requireBaseErrorCode(t, err, zoneError.CodeOverlap)
			repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		})
	}
}

func TestDeliveryZoneService_Overlap_Limits(t *testing.T) {
	create := func(svc *DeliveryZoneService, boundary string) error {
		_, err := svc.Create(context.Background(), &dto.CreateDeliveryZoneRequest{
			Name: "Nueva", Boundary: json.RawMessage(boundary),
		})
		return err
	}

	t.Run("2000 positions", func(t *testing.T) {
		repo := mocks.NewMockDeliveryZoneRepository(t)
		repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Once()

		require.NoError(t, create(newZoneService(repo), circleBoundary(t, 2000)))
	})

	t.Run("2001 positions", func(t *testing.T) {
		repo := mocks.NewMockDeliveryZoneRepository(t)

		err := create(newZoneService(repo), circleBoundary(t, 2001))

		requireBaseErrorCode(t, err, zoneError.CodeInvalidBoundary)
		assert.Contains(t, err.Error(), "at most 2000 positions are allowed")
	})

	t.Run("horizontal comb against vertical", func(t *testing.T) {
		svc, _ := overlapService(t, zoneDTO("zone-comb", "Peine", verticalComb(t), true, time.Now()))

		err := create(svc, horizontalComb(t))

		requireBaseErrorCode(t, err, zoneError.CodeInvalidBoundary)
		assert.Contains(t, err.Error(), "too complex to compare")
	})

	t.Run("stored oversized zone still delivers", func(t *testing.T) {
		repo := mocks.NewMockDeliveryZoneRepository(t)
		stored := zoneDTO("zone-big", "Grande", circleBoundary(t, 2001), true, time.Now())
		repo.EXPECT().ListActive(mock.Anything).Return([]*dto.DeliveryZone{stored}, nil).Once()

		result, err := newZoneService(repo).Check(context.Background(), 4.60, -74.30)

		require.NoError(t, err)
		assert.True(t, result.Deliverable)
	})

	t.Run("stored oversized zone accepts a new fee", func(t *testing.T) {
		stored := zoneDTO("zone-big", "Grande", circleBoundary(t, 2001), true, time.Now())
		svc, repo := overlapService(t, stored)
		repo.EXPECT().FindByID(mock.Anything, "zone-big").Return(stored, nil).Once()
		repo.EXPECT().Update(mock.Anything, mock.Anything).Return(nil).Once()
		fee := "5000"

		updated, err := svc.Update(context.Background(), "zone-big", &dto.UpdateDeliveryZoneRequest{DeliveryFee: &fee})

		require.NoError(t, err)
		assert.Equal(t, fee, updated.DeliveryFee.String())
		repo.AssertCalled(t, "Update", mock.Anything, updated)
	})
}
