package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaydto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
)

func TestChannelSettingsModelDisallowedPathsFiltersResponsesProtocol(t *testing.T) {
	gptDirect := &Channel{
		Id:     76,
		Type:   1,
		Name:   "OpenAI Direct (GPT-S)",
		Status: common.ChannelStatusEnabled,
	}
	gptDirect.SetSetting(relaydto.ChannelSettings{
		PassThroughBodyEnabled:    true,
		ResponsesWebSocketEnabled: true,
		ModelDisallowedPaths: map[string][]string{
			"gpt-5.6-terra": {"/v1/responses"},
			"gpt-6-sol":     {"/v1/responses"},
			"gpt-6-astra":   {"/v1/responses"},
			"gpt-6.1-sol":   {"/v1/responses"},
			"gpt-6.1-terra": {"/v1/responses"},
		},
	})

	gptPool := &Channel{
		Id:     77,
		Type:   1,
		Name:   "OpenAI Pool (GPT-A)",
		Status: common.ChannelStatusEnabled,
	}
	gptPool.SetSetting(relaydto.ChannelSettings{
		PassThroughBodyEnabled:    true,
		ResponsesWebSocketEnabled: true,
		ModelDisallowedPaths: map[string][]string{
			"gpt-6.1-sol-Ultrafast":   {"/v1/responses"},
			"gpt-6.2-sol-Ultrafast":   {"/v1/responses"},
			"gpt-6.2-astra-Ultrafast": {"/v1/responses"},
		},
	})

	responsesFilter := []dto.ChannelFilter{{Kind: dto.FilterRequestPath, RequestPath: "/v1/responses"}}
	chatFilter := []dto.ChannelFilter{{Kind: dto.FilterRequestPath, RequestPath: "/v1/chat/completions"}}

	// gpt-6.1-sol on /v1/responses: rejected on GPT-S (#76), allowed on GPT-A (#77)
	ok, kind := ChannelSatisfiesFilters(gptDirect, "gpt-6.1-sol", responsesFilter)
	assert.False(t, ok)
	assert.Equal(t, dto.FilterRequestPath, kind)

	ok, kind = ChannelSatisfiesFilters(gptPool, "gpt-6.1-sol", responsesFilter)
	assert.True(t, ok)
	assert.Empty(t, kind)

	// gpt-6.1-sol on /v1/chat/completions: allowed on both
	ok, _ = ChannelSatisfiesFilters(gptDirect, "gpt-6.1-sol", chatFilter)
	assert.True(t, ok)
	ok, _ = ChannelSatisfiesFilters(gptPool, "gpt-6.1-sol", chatFilter)
	assert.True(t, ok)

	// gpt-6.2-sol on /v1/responses: allowed on both GPT-S and GPT-A
	ok, _ = ChannelSatisfiesFilters(gptDirect, "gpt-6.2-sol", responsesFilter)
	assert.True(t, ok)
	ok, _ = ChannelSatisfiesFilters(gptPool, "gpt-6.2-sol", responsesFilter)
	assert.True(t, ok)

	// Ultrafast on /v1/responses: rejected on GPT-A, allowed on /v1/chat/completions
	ok, kind = ChannelSatisfiesFilters(gptPool, "gpt-6.1-sol-Ultrafast", responsesFilter)
	assert.False(t, ok)
	assert.Equal(t, dto.FilterRequestPath, kind)

	ok, _ = ChannelSatisfiesFilters(gptPool, "gpt-6.1-sol-Ultrafast", chatFilter)
	assert.True(t, ok)
}
