package shared

import (
	"fmt"
	"regexp"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
)

const maxChannelUserIDLength = 140

// channelUserIDPatterns is the one place a new channel is added (with the CHECK in migration 000103).
// TikTok and web ids are not documented to us yet, so they take a bounded safe charset.
var channelUserIDPatterns = map[string]*regexp.Regexp{
	dto.ChannelWhatsApp:  regexp.MustCompile(`^[A-Z]{2}\.[A-Za-z0-9.]{1,137}$`),
	dto.ChannelInstagram: regexp.MustCompile(`^[0-9]{1,32}$`),
	dto.ChannelMessenger: regexp.MustCompile(`^[0-9]{1,32}$`),
	dto.ChannelTikTok:    regexp.MustCompile(`^[A-Za-z0-9._:-]{1,140}$`),
	dto.ChannelWeb:       regexp.MustCompile(`^[A-Za-z0-9._:-]{1,140}$`),
}

// NewChannelIdentity validates a messaging channel's user id, which is only meaningful with its channel.
func NewChannelIdentity(channel, id string) (dto.ChannelIdentity, error) {
	pattern, known := channelUserIDPatterns[channel]
	if !known {
		return dto.ChannelIdentity{}, &domainError.ValidationError{
			Field: "customer_identity.channel", Reason: "must be one of whatsapp, instagram, messenger, tiktok, web",
		}
	}
	if len(id) > maxChannelUserIDLength || !pattern.MatchString(id) {
		return dto.ChannelIdentity{}, &domainError.ValidationError{
			Field: "customer_identity.id", Reason: fmt.Sprintf("is not a valid %s user id", channel),
		}
	}
	return dto.ChannelIdentity{Channel: channel, ID: id}, nil
}

// AgentOriginChannel is the channel an agent order or reservation came from: the identity's,
// else the requested one, else WhatsApp, the only channel the agent had before identities.
func AgentOriginChannel(identity *dto.ChannelIdentity, requested *string) (string, error) {
	if identity != nil {
		return identity.Channel, nil
	}
	if requested == nil {
		return dto.ChannelWhatsApp, nil
	}
	if _, known := channelUserIDPatterns[*requested]; !known {
		return "", &domainError.ValidationError{
			Field: "origin.channel", Reason: "must be one of whatsapp, instagram, messenger, tiktok, web",
		}
	}
	return *requested, nil
}
