package shared

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainError "laguna-escondida/backend/internal/domain/error"
)

func TestNewChannelIdentity(t *testing.T) {
	tests := []struct {
		name    string
		channel string
		id      string
		field   string
	}{
		{name: "whatsapp_bsuid", channel: "whatsapp", id: "CO.1708865504238704"},
		{name: "whatsapp_ent", channel: "whatsapp", id: "US.ENT.11815799212886844830"},
		{name: "instagram_digits", channel: "instagram", id: "17841400000000000"},
		{name: "messenger_digits", channel: "messenger", id: "6123456789012345"},
		{name: "tiktok_token", channel: "tiktok", id: "_000abc-Def.123"},
		{name: "web_session", channel: "web", id: "ws_01HZX9K2B7:3f9a"},
		{name: "empty_id_rejected", channel: "whatsapp", id: "", field: "customer_identity.id"},
		{name: "script_rejected", channel: "whatsapp", id: "CO.<script>", field: "customer_identity.id"},
		{name: "too_long_rejected", channel: "web", id: strings.Repeat("a", 141), field: "customer_identity.id"},
		{name: "lowercase_country_rejected", channel: "whatsapp", id: "co.1708865504238704", field: "customer_identity.id"},
		{name: "instagram_letters_rejected", channel: "instagram", id: "CO.1708865504238704", field: "customer_identity.id"},
		{name: "unknown_channel_rejected", channel: "snapchat", id: "abc", field: "customer_identity.channel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			identity, err := NewChannelIdentity(tt.channel, tt.id)

			if tt.field == "" {
				require.NoError(t, err)
				assert.Equal(t, tt.channel, identity.Channel)
				assert.Equal(t, tt.id, identity.ID)
				return
			}
			var validation *domainError.ValidationError
			require.ErrorAs(t, err, &validation)
			assert.Equal(t, tt.field, validation.Field)
		})
	}
}
