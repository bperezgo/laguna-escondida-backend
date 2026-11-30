package shared

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"laguna-escondida/backend/internal/domain/dto"
)

func TestNewOrigin_MarketingContactID(t *testing.T) {
	const valid = "7f3a2b1c-0000-4000-8000-000000000001"
	tests := []struct {
		name    string
		value   string
		kept    bool
		dropped []string
	}{
		{name: "canonical lowercase", value: valid, kept: true},
		{name: "surrounding spaces", value: " " + valid + " ", kept: true},
		{name: "upper case", value: strings.ToUpper(valid)},
		{name: "no hyphens", value: strings.ReplaceAll(valid, "-", "")},
		{name: "braced", value: "{" + valid + "}"},
		{name: "urn", value: "urn:uuid:" + valid},
		{name: "injection", value: "'; DROP TABLE contacts;--"},
		{name: "long", value: strings.Repeat("a", 300)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origin, dropped, err := NewOrigin(&dto.OriginRequest{MarketingContactID: &tt.value}, time.Now())

			require.NoError(t, err)
			if tt.kept {
				require.NotNil(t, origin.MarketingContactID)
				assert.Equal(t, valid, *origin.MarketingContactID)
				assert.Empty(t, dropped)
				return
			}
			assert.Nil(t, origin.MarketingContactID)
			assert.Equal(t, []string{"origin.marketing_contact_id"}, dropped)
		})
	}
}
