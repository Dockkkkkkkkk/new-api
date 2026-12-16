package controller

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
)

// harnessCatalogReadScope is the contract scope that grants catalog access.
const harnessCatalogReadScope = "gateway.catalog.read"

// harnessTierCatalogETagNamespace scopes the catalog ETag, so the digest can
// never collide with an ETag minted for another resource.
const harnessTierCatalogETagNamespace = "harness-tier-catalog:v1"

// harnessTierCatalogCapability* are the only capability names the contract
// allows. They are an enum, not free text.
const (
	harnessTierCatalogCapabilityChat   = "chat"
	harnessTierCatalogCapabilityStream = "stream"
	harnessTierCatalogCapabilityTools  = "tools"
)

// harnessTierCatalogResponse is the A3 body. The contract fixes this literal
// shape, so it is written directly and never wrapped in common.ApiSuccess: the
// platform reads "data" as an array of model objects, which the dashboard
// envelope ({success,message,data}) would replace with an object.
type harnessTierCatalogResponse struct {
	Object         string                   `json:"object"`
	Data           []harnessTierCatalogItem `json:"data"`
	CatalogVersion string                   `json:"catalog_version"`
	ETag           string                   `json:"etag"`
}

// harnessTierCatalogItem is one advertised resource pool. Each pool lists the
// real model ids it can route, so the platform can address a model directly and
// pick the pool it wants; channels, upstream vendors and procurement prices stay
// internal.
//
// Kind and Billing repeat the operator's pool labels so the platform can group
// the offering without parsing pool ids. They are the pool's own labels rather
// than something derived from its models: a video pool is advertised while it is
// still empty, so the platform can integrate against the final shape before the
// channels exist.
//
// Models and Capabilities are always serialised as arrays, never null: the
// platform iterates them directly, so an absent value would break its parser.
type harnessTierCatalogItem struct {
	ID           string   `json:"id"`
	Object       string   `json:"object"`
	DisplayName  string   `json:"display_name"`
	Kind         string   `json:"kind"`
	Billing      string   `json:"billing,omitempty"`
	Models       []string `json:"models"`
	Capabilities []string `json:"capabilities"`
	// ModelCapabilities is published only for media pools (kind video or image,
	// which includes the video-kind plan pool) and is keyed by the model id
	// listed in Models. Every listed media model gets an entry: a configured row
	// carries the operator's metadata, and a model without a row still gets the
	// minimal unknown entry so the platform can distinguish "not configured"
	// from "not advertised". The map is omitted for non-media and empty pools,
	// which keeps the response backward-compatible.
	ModelCapabilities map[string]harnessModelCapability `json:"model_capabilities,omitempty"`
}

// harnessModelCapability is the outward projection of a
// model.ModelCallCapability row. It deliberately contains no vendor, cost,
// billing note, internal note, source or operator id: those are procurement
// facts and must never reach the platform. Verification notes are free text an
// operator may use for internal remarks, so they stay behind as well; the
// request contract remains because it describes the public call shape the
// platform must build against.
type harnessModelCapability struct {
	ResourcePool string `json:"resource_pool"`
	Kind         string `json:"kind"`

	InputModes   []string `json:"input_modes,omitempty"`
	AspectRatios []string `json:"aspect_ratios,omitempty"`
	Resolutions  []string `json:"resolutions,omitempty"`

	DurationMin  int `json:"duration_min,omitempty"`
	DurationMax  int `json:"duration_max,omitempty"`
	DurationStep int `json:"duration_step,omitempty"`

	FixedDurations []int `json:"fixed_durations,omitempty"`

	MaxReferenceImages int `json:"max_reference_images,omitempty"`
	MaxReferenceVideos int `json:"max_reference_videos,omitempty"`
	MaxReferenceAudios int `json:"max_reference_audios,omitempty"`

	SupportsFirstFrame   bool `json:"supports_first_frame,omitempty"`
	SupportsLastFrame    bool `json:"supports_last_frame,omitempty"`
	SupportsAudio        bool `json:"supports_audio,omitempty"`
	SupportsAutoDuration bool `json:"supports_auto_duration,omitempty"`

	RequestContract map[string]any `json:"request_contract,omitempty"`

	BillingBasis string `json:"billing_basis,omitempty"`

	ReferenceVideoBilling string `json:"reference_video_billing,omitempty"`

	Verification []harnessModelCapabilityVerification `json:"verification"`
}

type harnessModelCapabilityVerification struct {
	InputMode         string `json:"input_mode,omitempty"`
	AspectRatio       string `json:"aspect_ratio,omitempty"`
	Resolution        string `json:"resolution,omitempty"`
	Status            string `json:"status"`
	EvidenceRequestID string `json:"evidence_request_id,omitempty"`
	VerifiedAt        int64  `json:"verified_at,omitempty"`
}

// harnessModelCapabilityFromRow projects a stored row onto the public contract.
// Internal procurement fields are intentionally not copied. Frame support is
// derived from input modes so legacy rows whose booleans disagree still publish
// the call shape the modes actually describe.
func harnessModelCapabilityFromRow(row model.ModelCallCapability) harnessModelCapability {
	referenceVideoBilling := model.NormalizeModelCallCapabilityReferenceVideoBilling(row.ReferenceVideoBilling)
	if !model.IsModelCallCapabilityReferenceVideoBilling(referenceVideoBilling) {
		// Keep the public enum closed even if an old database value predates it.
		referenceVideoBilling = model.ModelCallCapabilityReferenceVideoBillingUnknown
	}
	row.DeriveFrameSupportFromInputModes()
	verification := make([]harnessModelCapabilityVerification, 0, len(row.Verification))
	for _, entry := range row.Verification {
		verification = append(verification, harnessModelCapabilityVerification{
			InputMode:         entry.InputMode,
			AspectRatio:       entry.AspectRatio,
			Resolution:        entry.Resolution,
			Status:            entry.Status,
			EvidenceRequestID: entry.EvidenceRequestID,
			VerifiedAt:        entry.VerifiedAt,
		})
	}
	if len(verification) == 0 {
		// A configured row without evidence is still unverified; publishing an
		// empty array would claim nothing rather than the honest "unknown".
		verification = append(verification, harnessModelCapabilityVerification{
			Status: model.ModelCallCapabilityStatusUnknown,
		})
	}
	return harnessModelCapability{
		ResourcePool:          row.ResourcePool,
		Kind:                  row.Kind,
		InputModes:            []string(row.InputModes),
		AspectRatios:          []string(row.AspectRatios),
		Resolutions:           []string(row.Resolutions),
		DurationMin:           row.DurationMin,
		DurationMax:           row.DurationMax,
		DurationStep:          row.DurationStep,
		FixedDurations:        []int(row.FixedDurations),
		MaxReferenceImages:    row.MaxReferenceImages,
		MaxReferenceVideos:    row.MaxReferenceVideos,
		MaxReferenceAudios:    row.MaxReferenceAudios,
		SupportsFirstFrame:    row.SupportsFirstFrame,
		SupportsLastFrame:     row.SupportsLastFrame,
		SupportsAudio:         row.SupportsAudio,
		SupportsAutoDuration:  row.SupportsAutoDuration,
		RequestContract:       map[string]any(row.RequestContract),
		BillingBasis:          row.BillingBasis,
		ReferenceVideoBilling: referenceVideoBilling,
		Verification:          verification,
	}
}

// harnessModelCapabilityUnconfigured is the minimal object the catalog must
// still publish for a routable, priced model that has no capability row. Kind
// repeats the pool's label because there is no model-level row to read it from.
func harnessModelCapabilityUnconfigured(poolID, poolKind string) harnessModelCapability {
	return harnessModelCapability{
		ResourcePool: poolID,
		Kind:         poolKind,
		Verification: []harnessModelCapabilityVerification{{
			Status: model.ModelCallCapabilityStatusUnknown,
		}},
	}
}

// harnessTierCatalogCapabilitySet answers which of the three enum capabilities a
// downstream endpoint type implies.
//
// The mapping is derived from this gateway's own request DTOs rather than from
// provider marketing data, so it stays true to what the gateway actually relays:
//   - chat: the endpoint family serves conversational completions
//     (/v1/chat/completions, /v1/messages, :generateContent, /v1/responses,
//     /v1/alpha/search). Embeddings, image generation, rerank, and video
//     endpoints are excluded because they produce no assistant turn.
//   - stream: the relay path for that endpoint writes server-sent events and the
//     request DTO carries a stream flag (OpenAI chat, Responses, Anthropic
//     messages, Gemini generateContent, alpha search). Compact, embeddings,
//     image generation, rerank, and video are one-shot and are not streamed.
//   - tools: the request DTO for that endpoint carries a tools/tool_choice
//     passthrough (OpenAI chat, Responses, Anthropic messages, Gemini), so a
//     tool-bearing request can actually be forwarded. Alpha search has no tools
//     field, so it does not advertise tools.
//
// An endpoint type absent from this table (including an empty
// SupportedEndpointTypes, i.e. "unknown") contributes nothing: the catalog must
// never claim a capability the gateway cannot verify.
type harnessTierCatalogCapabilitySet struct {
	Chat   bool
	Stream bool
	Tools  bool
}

var harnessTierCatalogCapabilitiesByEndpoint = map[constant.EndpointType]harnessTierCatalogCapabilitySet{
	constant.EndpointTypeOpenAI:            {Chat: true, Stream: true, Tools: true},
	constant.EndpointTypeAnthropic:         {Chat: true, Stream: true, Tools: true},
	constant.EndpointTypeGemini:            {Chat: true, Stream: true, Tools: true},
	constant.EndpointTypeOpenAIResponse:    {Chat: true, Stream: true, Tools: true},
	constant.EndpointTypeOpenAIAlphaSearch: {Chat: true, Stream: true},
	// Compaction rewrites a conversation into a compact form and returns no
	// streamed tokens, so it advertises chat only.
	constant.EndpointTypeOpenAIResponseCompact: {Chat: true},
}

// harnessTierCatalogCapabilities maps a pricing entry's supported endpoint types
// to the contract enum. The result is de-duplicated and emitted in the fixed
// order chat, stream, tools; no endpoint type maps to anything, the result is an
// empty slice (never nil, never an invented capability).
func harnessTierCatalogCapabilities(endpointTypes []constant.EndpointType) []string {
	capabilities := make([]string, 0, 3)
	union := harnessTierCatalogCapabilitySet{}
	for _, endpointType := range endpointTypes {
		supported := harnessTierCatalogCapabilitiesByEndpoint[endpointType]
		union.Chat = union.Chat || supported.Chat
		union.Stream = union.Stream || supported.Stream
		union.Tools = union.Tools || supported.Tools
	}
	if union.Chat {
		capabilities = append(capabilities, harnessTierCatalogCapabilityChat)
	}
	if union.Stream {
		capabilities = append(capabilities, harnessTierCatalogCapabilityStream)
	}
	if union.Tools {
		capabilities = append(capabilities, harnessTierCatalogCapabilityTools)
	}
	return capabilities
}

// buildHarnessTierCatalog renders every configured pool, each with the real
// model ids it can route.
//
// Every pool is advertised, including one with no channels yet: the platform has
// to see the whole offering (chat, video, audio and the 畅用计划 plan pool) before
// the channels exist, otherwise it cannot build its model picker against the final
// shape. A pool's model ids come from its channels, never from a stored copy, so
// the platform's model list follows channel changes automatically and the catalog
// can never advertise a model the pool cannot route.
func buildHarnessTierCatalog(pricingByModel map[string]model.Pricing) []harnessTierCatalogItem {
	items, _ := buildHarnessTierCatalogWithError(pricingByModel)
	return items
}

func buildHarnessTierCatalogWithError(pricingByModel map[string]model.Pricing) ([]harnessTierCatalogItem, error) {
	config := setting.GetHarnessCatalogConfig()
	// One query supplies every pool's capability metadata. Indexing by pool and
	// model keeps the same model name in different pools distinct.
	capabilityRows, err := model.ListModelCallCapabilitiesForCatalog()
	if err != nil {
		return nil, err
	}
	capabilityIndex := make(map[string]map[string]model.ModelCallCapability, len(config.Tiers))
	for _, row := range capabilityRows {
		poolModels := capabilityIndex[row.ResourcePool]
		if poolModels == nil {
			poolModels = make(map[string]model.ModelCallCapability)
			capabilityIndex[row.ResourcePool] = poolModels
		}
		poolModels[row.ModelName] = row
	}

	items := make([]harnessTierCatalogItem, 0, len(config.Tiers))
	for _, tier := range config.Tiers {
		// A channel can list a model the gateway has no price for. Advertising it
		// would send the platform a model it can never call, so it is dropped
		// here: the catalog lists exactly the models that are both routable and
		// billable, which is the set A1-A9 can actually serve.
		routable, err := model.ResourcePoolModelsWithError(tier.ID)
		if err != nil {
			return nil, err
		}
		models := make([]string, 0, len(routable))
		capabilities := make([]string, 0, 3)
		// Model capability metadata is media-only: a chat/audio pool's text
		// models have no input-mode, aspect-ratio or duration contract, and
		// filling them with unknown objects would only bloat the catalog. The
		// plan pool is a video pool by kind, so it is covered automatically.
		isMediaPool := tier.Kind == setting.HarnessCatalogKindVideo || tier.Kind == setting.HarnessCatalogKindImage
		var modelCapabilities map[string]harnessModelCapability
		if isMediaPool {
			modelCapabilities = make(map[string]harnessModelCapability, len(routable))
		}
		for _, modelName := range routable {
			pricing, ok := pricingByModel[modelName]
			if !ok || !publicPriceConfigured(pricing) {
				continue
			}
			models = append(models, modelName)
			capabilities = harnessTierCatalogMergeCapabilities(
				capabilities,
				harnessTierCatalogCapabilities(pricing.SupportedEndpointTypes),
			)
			if isMediaPool {
				if row, configured := capabilityIndex[tier.ID][modelName]; configured {
					modelCapabilities[modelName] = harnessModelCapabilityFromRow(row)
				} else {
					modelCapabilities[modelName] = harnessModelCapabilityUnconfigured(tier.ID, tier.Kind)
				}
			}
		}
		items = append(items, harnessTierCatalogItem{
			ID:                tier.ID,
			Object:            "model",
			DisplayName:       tier.DisplayName,
			Kind:              tier.Kind,
			Billing:           tier.Billing,
			Models:            models,
			Capabilities:      capabilities,
			ModelCapabilities: modelCapabilities,
		})
	}
	return items, nil
}

// harnessTierCatalogMergeCapabilities unions two enum slices while keeping the
// fixed chat, stream, tools order, so the fingerprint cannot depend on the order
// tiers happen to list their backing models in.
func harnessTierCatalogMergeCapabilities(into, add []string) []string {
	present := make(map[string]struct{}, len(into)+len(add))
	for _, capability := range into {
		present[capability] = struct{}{}
	}
	for _, capability := range add {
		present[capability] = struct{}{}
	}
	merged := make([]string, 0, 3)
	for _, capability := range []string{
		harnessTierCatalogCapabilityChat,
		harnessTierCatalogCapabilityStream,
		harnessTierCatalogCapabilityTools,
	} {
		if _, ok := present[capability]; ok {
			merged = append(merged, capability)
		}
	}
	return merged
}

// harnessTierCatalogPricingByModel indexes the priced models once per request.
func harnessTierCatalogPricingByModel(pricings []model.Pricing) map[string]model.Pricing {
	byModel := make(map[string]model.Pricing, len(pricings))
	for _, pricing := range pricings {
		byModel[pricing.ModelName] = pricing
	}
	return byModel
}

// harnessTierCatalogErrorEnvelope is the contract error body for A3. It is
// declared here rather than reusing another endpoint's envelope so this wire
// shape stays exactly the three agreed fields.
type harnessTierCatalogErrorEnvelope struct {
	Error harnessTierCatalogErrorBody `json:"error"`
}

type harnessTierCatalogErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// writeHarnessTierCatalogError renders the contract error body. The helper adds
// request_id and uses retryable=true for 5xx; details can carry the missing
// scope without changing the three-field public shape of successful reads.
func writeHarnessTierCatalogError(c *gin.Context, status int, code, message string, details ...map[string]any) {
	var detail map[string]any
	if len(details) > 0 {
		detail = details[0]
	}
	middleware.WriteHarnessContractError(c, status, code, message, middleware.HarnessRetryable(status), detail)
}

// GetHarnessTierCatalog serves A3.
//
// Only a verified Harness principal gets an answer: the tier catalog is a
// platform-only view, and an unauthenticated caller must not learn which tiers an
// operator sells. The body is a literal contract shape, and the response is
// revalidatable rather than uncacheable: the weak ETag plus Cache-Control
// no-cache (deliberately NOT no-store, which would forbid the client from
// reusing the body and make every conditional request a full 200) lets the
// platform long-poll with If-None-Match and receive an empty 304.
func GetHarnessTierCatalog(c *gin.Context) {
	principal, ok := middleware.GetHarnessPrincipal(c)
	if !ok {
		writeHarnessTierCatalogError(c, http.StatusForbidden,
			"GATEWAY_UNAUTHORIZED", "a verified Harness credential is required")
		return
	}
	// The contract defines a dedicated read scope for the catalog, so a credential
	// granted only ledger access must not learn which tiers an operator sells.
	if !slices.Contains(principal.Scopes, harnessCatalogReadScope) {
		writeHarnessTierCatalogError(c, http.StatusForbidden,
			"GATEWAY_UNAUTHORIZED", "the credential lacks the "+harnessCatalogReadScope+" scope",
			map[string]any{"required_scope": harnessCatalogReadScope})
		return
	}

	snapshot, err := model.GetPricingSnapshot()
	if err != nil {
		writeHarnessTierCatalogError(c, http.StatusInternalServerError,
			"GATEWAY_UPSTREAM", "the gateway could not load catalog pricing")
		return
	}
	items, err := buildHarnessTierCatalogWithError(harnessTierCatalogPricingByModel(snapshot.Models))
	if err != nil {
		writeHarnessTierCatalogError(c, http.StatusInternalServerError,
			"GATEWAY_UPSTREAM", "the gateway could not render its catalog")
		return
	}

	// The fingerprint covers the rendered tiers only, never the version: a
	// version inside its own fingerprint would advance on every read.
	content, marshalErr := common.Marshal(items)
	if marshalErr != nil {
		writeHarnessTierCatalogError(c, http.StatusInternalServerError,
			"GATEWAY_UPSTREAM", "the gateway could not render its catalog")
		return
	}
	etag := common.ETagFor(harnessTierCatalogETagNamespace, string(content))

	config, advanced := setting.AdvanceHarnessCatalogVersion(etag)
	if advanced {
		// Persisting keeps the monotonic version across restarts. A failure is
		// logged but not fatal: the in-memory version is already correct for
		// this process, and refusing to serve a valid catalog would be worse.
		persistHarnessTierCatalogVersion(config)
	}

	c.Header("ETag", etag)
	c.Header("Cache-Control", "no-cache")
	c.Header("Vary", "Authorization, Accept-Encoding")
	if common.ETagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return
	}

	response := harnessTierCatalogResponse{
		Object:         "list",
		Data:           items,
		CatalogVersion: strconv.FormatInt(config.HarnessCatalogVersion, 10),
		ETag:           etag,
	}
	body, err := common.Marshal(response)
	if err != nil {
		writeHarnessTierCatalogError(c, http.StatusInternalServerError,
			"GATEWAY_UPSTREAM", "the gateway could not render its catalog")
		return
	}

	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}

// persistHarnessTierCatalogVersion stores the version and fingerprint in the
// catalog option row. It runs outside the catalog lock so the option write path
// (which takes its own lock and may itself read options) cannot deadlock.
func persistHarnessTierCatalogVersion(config setting.HarnessCatalogConfig) {
	if model.DB == nil {
		// Without a database there is nowhere to persist the version; the
		// in-memory counter still serves this process correctly.
		return
	}
	merged := setting.MergeHarnessCatalogVersionForPersist(config.HarnessCatalogVersion, config.Fingerprint)
	value, err := setting.HarnessCatalogConfigJSON(merged)
	if err != nil {
		common.SysError(common.LogText("failed to encode HarnessCatalog option: %s", err.Error()))
		return
	}
	if err := model.UpdateOption(setting.HarnessCatalogOptionKey, value); err != nil {
		common.SysError(common.LogText("failed to persist HarnessCatalog version: %s", err.Error()))
	}
}
