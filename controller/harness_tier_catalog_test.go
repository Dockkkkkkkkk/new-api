package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// The A3/B4 contract is consumed by an external platform, so these tests pin the
// wire shapes and the revalidation behaviour rather than internal helpers.

const (
	harnessTierCatalogTestTextModelA = "test-text-model-a"
	harnessTierCatalogTestTextModelB = "test-text-model-b"
	harnessTierCatalogTestVideoModel = "test-video-model"
)

// setupHarnessTierCatalogTestDB installs a fresh SQLite database. When
// channelsForPool is given, it creates one enabled OpenAI-type channel per pool,
// listing that pool's model names, described by the pool's Intelligent Routing
// channel order. A pool absent from the map keeps no channels, which is how the
// video pools look until they are wired up.
func setupHarnessTierCatalogTestDB(t *testing.T, channelsForPool map[string][]string) {
	t.Helper()
	oldDB := model.DB
	oldLogDB := model.LOG_DB
	oldMemoryCacheEnabled := common.MemoryCacheEnabled
	oldOptionMap := common.OptionMap
	oldRouting := setting.GetIntelligentRoutingConfig()
	oldGroupRatio := ratio_setting.GroupRatio2JSONString()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "-"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)

	model.DB = db
	model.LOG_DB = db
	common.MemoryCacheEnabled = false
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.Model{}, &model.Vendor{}, &model.Option{}, &model.ModelCallCapability{}))
	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()

	t.Cleanup(func() {
		model.DB = oldDB
		model.LOG_DB = oldLogDB
		common.MemoryCacheEnabled = oldMemoryCacheEnabled
		require.NoError(t, setting.UpdateIntelligentRoutingConfig(oldRouting))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(oldGroupRatio))
		common.OptionMapRWMutex.Lock()
		common.OptionMap = oldOptionMap
		common.OptionMapRWMutex.Unlock()
		model.InvalidatePricingCache()
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	poolIDs := make([]string, 0, len(channelsForPool))
	for poolID := range channelsForPool {
		poolIDs = append(poolIDs, poolID)
	}
	// Deterministic channel creation keeps channel ids stable across runs.
	sortStrings(poolIDs)

	channelOrder := make(map[string][]int, len(channelsForPool))
	for _, poolID := range poolIDs {
		modelNames := channelsForPool[poolID]
		channel := model.Channel{
			Type:   constant.ChannelTypeOpenAI,
			Key:    "harness-tier-catalog-key-" + poolID,
			Status: common.ChannelStatusEnabled,
			Name:   "harness-tier-catalog-" + poolID,
			Models: strings.Join(modelNames, ","),
		}
		require.NoError(t, db.Create(&channel).Error)
		for _, modelName := range modelNames {
			require.NoError(t, db.Create(&model.Ability{
				Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true,
			}).Error)
		}
		channelOrder[poolID] = []int{channel.Id}
	}
	if len(channelOrder) > 0 {
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default": 1}`))
		payload, marshalErr := common.Marshal(struct {
			Groups            []map[string]any `json:"groups"`
			PricingGroupOrder []string         `json:"pricing_group_order"`
		}{
			Groups:            poolGroupsFromOrder(channelOrder, poolIDs),
			PricingGroupOrder: []string{"default"},
		})
		require.NoError(t, marshalErr)
		common.OptionMapRWMutex.Lock()
		common.OptionMap["IntelligentRouting"] = string(payload)
		common.OptionMapRWMutex.Unlock()
		require.NoError(t, setting.ValidateIntelligentRoutingJSON(string(payload)))
		require.NoError(t, setting.UpdateIntelligentRoutingConfigJSON(string(payload)))
	}
	model.InvalidatePricingCache()
}

// poolGroupsFromOrder renders Intelligent Routing groups from the test's pool to
// channel mapping.
func poolGroupsFromOrder(channelOrder map[string][]int, poolIDs []string) []map[string]any {
	groups := make([]map[string]any, 0, len(poolIDs))
	for _, poolID := range poolIDs {
		groups = append(groups, map[string]any{
			"id":            poolID,
			"name":          poolID,
			"channel_order": channelOrder[poolID],
		})
	}
	return groups
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// configureHarnessTierCatalogTiers publishes the pool config through the option
// map, which is how an administrator configures it in production.
func configureHarnessTierCatalogTiers(t *testing.T, tiers []setting.HarnessCatalogTier) {
	t.Helper()
	payload, err := common.Marshal(setting.HarnessCatalogConfig{Tiers: tiers, HarnessCatalogVersion: 1})
	require.NoError(t, err)
	common.OptionMapRWMutex.Lock()
	common.OptionMap[setting.HarnessCatalogOptionKey] = string(payload)
	common.OptionMapRWMutex.Unlock()
}

// priceHarnessTierCatalogModels gives every named model a configured ratio, so
// the catalog treats it as billable and actually advertises it. A model with no
// price is deliberately not advertised, which is a separate test.
func priceHarnessTierCatalogModels(t *testing.T, modelNames ...string) {
	t.Helper()
	payload := make(map[string]float64, len(modelNames))
	for _, name := range modelNames {
		payload[name] = 1.5
	}
	encoded, err := common.Marshal(payload)
	require.NoError(t, err)
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(string(encoded)))
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{}`))
	})
}

// harnessTierCatalogTestRouter serves the handler through a throwaway gin engine.
// A real engine is required rather than calling the handler directly: gin defers
// writing the status line until the engine's ServeHTTP runs, so a directly
// invoked handler would report 200 even for c.Status(304).
func harnessTierCatalogTestRouter(authenticated bool) *gin.Engine {
	var scopes []string
	if authenticated {
		scopes = []string{gatewayCatalogReadScopeForTest}
	}
	return harnessTierCatalogTestRouterWithScopes(scopes)
}

// harnessTierCatalogTestRouterWithScopes installs a verified principal holding
// exactly the given scopes. A nil slice serves the request without a principal,
// which is how an unauthenticated caller is modelled.
func harnessTierCatalogTestRouterWithScopes(scopes []string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	// main.go mounts RequestId() globally; the test engine mirrors that so the
	// contract body can be checked against the correlation header.
	engine.Use(middleware.RequestId())
	engine.Use(func(c *gin.Context) {
		if scopes != nil {
			c.Set(middleware.HarnessPrincipalContextKey, middleware.HarnessPrincipal{
				Subject: "harness-gateway",
				Scopes:  scopes,
				JTI:     "jti-catalog",
				TokenID: 1,
			})
		}
		c.Next()
	})
	engine.GET("/internal/v1/gateway/tier-catalog", GetHarnessTierCatalog)
	engine.GET("/internal/v1/gateway/health", GetHarnessHealth)
	return engine
}

// gatewayCatalogReadScopeForTest mirrors the constant the handler checks, so the
// test fails loudly if the scope name ever drifts.
const gatewayCatalogReadScopeForTest = "gateway.catalog.read"

func requestHarnessTierCatalog(t *testing.T, ifNoneMatch string, authenticated bool) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/internal/v1/gateway/tier-catalog", nil)
	if ifNoneMatch != "" {
		request.Header.Set("If-None-Match", ifNoneMatch)
	}
	recorder := httptest.NewRecorder()
	harnessTierCatalogTestRouter(authenticated).ServeHTTP(recorder, request)
	return recorder
}

func requestHarnessHealth(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	harnessTierCatalogTestRouter(true).ServeHTTP(recorder,
		httptest.NewRequest(http.MethodGet, "/internal/v1/gateway/health", nil))
	return recorder
}

// catalogItems decodes the A3 body's data array into per-pool maps.
func catalogItems(t *testing.T, recorder *httptest.ResponseRecorder) (map[string]any, []map[string]any) {
	t.Helper()
	var body map[string]any
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
	raw, ok := body["data"].([]any)
	require.True(t, ok, "data must be an array, got %T", body["data"])
	items := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		item, ok := entry.(map[string]any)
		require.True(t, ok)
		items = append(items, item)
	}
	return body, items
}

// TestGetHarnessTierCatalogWireContract pins the literal A3 body: each pool
// carries its id, labels, real model ids, and capabilities, and nothing about
// channels or pricing leaks.
func TestGetHarnessTierCatalogWireContract(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat":  {harnessTierCatalogTestTextModelA},
		"audio": {harnessTierCatalogTestTextModelB},
	})
	priceHarnessTierCatalogModels(t, harnessTierCatalogTestTextModelA, harnessTierCatalogTestTextModelB)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
	})

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, recorder.Code)

	body, items := catalogItems(t, recorder)
	// The contract requires a bare object, never the dashboard envelope.
	assert.NotContains(t, body, "success")
	assert.NotContains(t, body, "message")
	assert.Equal(t, "list", body["object"])

	require.Len(t, items, 2)
	first := items[0]
	assert.Equal(t, "chat", first["id"])
	assert.Equal(t, "model", first["object"])
	assert.Equal(t, "通用对话", first["display_name"])
	assert.Equal(t, "text", first["kind"])
	assert.Equal(t, []any{harnessTierCatalogTestTextModelA}, first["models"],
		"a pool must advertise the real model ids it can route")
	assert.Equal(t, []any{"chat", "stream", "tools"}, first["capabilities"])

	// catalog_version is a decimal string, never a float.
	version, ok := body["catalog_version"].(string)
	require.True(t, ok, "catalog_version must be a string, got %T", body["catalog_version"])
	parsedVersion, err := strconv.ParseInt(version, 10, 64)
	require.NoError(t, err)
	assert.Positive(t, parsedVersion)

	etag, ok := body["etag"].(string)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(etag, `W/"`), "etag must be weak, got %q", etag)
	assert.Equal(t, etag, recorder.Header().Get("ETag"))

	// Nothing internal may reach the platform.
	serialized := recorder.Body.String()
	for _, forbidden := range []string{
		"upstream_models",
		"pricing",
		"model_mapping",
		"harness-tier-catalog-key",
		"channel_id",
	} {
		assert.NotContains(t, serialized, forbidden)
	}
}

// An empty pool is still advertised, with models and capabilities serialised as
// arrays rather than null: the platform iterates them directly.
func TestGetHarnessTierCatalogAdvertisesEmptyVideoPools(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {harnessTierCatalogTestTextModelA},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "image", DisplayName: "图片生成", Kind: setting.HarnessCatalogKindImage},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
		{
			ID:          "plan",
			DisplayName: "畅用计划",
			Kind:        setting.HarnessCatalogKindVideo,
			Billing:     setting.HarnessCatalogBillingPerCall,
		},
	})

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, recorder.Code)

	_, items := catalogItems(t, recorder)
	require.Len(t, items, 5, "a pool with no channels is still advertised")

	byID := make(map[string]map[string]any, len(items))
	for _, item := range items {
		byID[item["id"].(string)] = item
	}

	// The single video pool has no pool-level billing: it holds both token- and
	// second-billed models, so the label is omitted rather than guessed.
	video := byID["video"]
	require.NotNil(t, video)
	assert.Equal(t, "video", video["kind"])
	assert.NotContains(t, video, "billing")

	image := byID["image"]
	require.NotNil(t, image)
	assert.Equal(t, "image", image["kind"])
	assert.NotContains(t, image, "billing")

	// The reserved audio pool carries no billing label either.
	audio := byID["audio"]
	require.NotNil(t, audio)
	assert.Equal(t, "audio", audio["kind"])
	assert.NotContains(t, audio, "billing")

	plan := byID["plan"]
	require.NotNil(t, plan)
	assert.Equal(t, "video", plan["kind"])
	assert.Equal(t, "per_call", plan["billing"])

	serialized := recorder.Body.String()
	assert.Contains(t, serialized, `"models":[]`, "empty models must be an array, not null")
	assert.Contains(t, serialized, `"capabilities":[]`, "empty capabilities must be an array, not null")
	assert.NotContains(t, serialized, `"models":null`)
	assert.NotContains(t, serialized, `"capabilities":null`)
	// A pool with no models omits model_capabilities entirely, so consumers of
	// the previous A3 shape keep seeing the same fields.
	assert.NotContains(t, serialized, `"model_capabilities"`)
}

// modelCapabilities decodes one pool's model_capabilities object.
func modelCapabilities(t *testing.T, item map[string]any) map[string]map[string]any {
	t.Helper()
	raw, ok := item["model_capabilities"].(map[string]any)
	require.True(t, ok, "model_capabilities must be an object, got %T", item["model_capabilities"])
	capabilities := make(map[string]map[string]any, len(raw))
	for modelName, entry := range raw {
		capability, ok := entry.(map[string]any)
		require.True(t, ok, "capability entry must be an object")
		capabilities[modelName] = capability
	}
	return capabilities
}

// TestGetHarnessTierCatalogPublishesCapabilitiesPerPool pins the A3 capability
// map: the same model may carry different metadata in different pools, an
// unconfigured model still reports "unknown", and procurement fields never leak.
func TestGetHarnessTierCatalogPublishesCapabilitiesPerPool(t *testing.T) {
	const (
		sharedModel       = "shared-video-model"
		unconfiguredModel = "unconfigured-video-model"
		imageModel        = "image-capability-model"
		chatModel         = "chat-text-model-with-capability-metadata"
		audioModel        = "audio-text-model-with-capability-metadata"
	)

	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat":  {chatModel},
		"video": {sharedModel, unconfiguredModel},
		"plan":  {sharedModel},
		"image": {imageModel},
		"audio": {audioModel},
	})
	priceHarnessTierCatalogModels(t, sharedModel, unconfiguredModel, imageModel, chatModel, audioModel)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "plan", DisplayName: "畅用计划", Kind: setting.HarnessCatalogKindVideo, Billing: setting.HarnessCatalogBillingPerCall},
		{ID: "image", DisplayName: "图片生成", Kind: setting.HarnessCatalogKindImage},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
	})

	videoRow := model.ModelCallCapability{
		ModelName:    sharedModel,
		ResourcePool: "video",
		Kind:         model.ModelCallCapabilityKindVideo,
		InputModes:   model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo},
		Resolutions:  model.ModelCallCapabilityStringList{"720p"},
		BillingBasis: model.ModelCallCapabilityBillingSecond,
		BillingNote:  "video pool note",
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode:         model.ModelCallCapabilityInputModeTextToVideo,
			Status:            model.ModelCallCapabilityStatusVerified,
			EvidenceRequestID: "req-video",
		}},
		InternalVendor: "internal-vendor-video",
		InternalCost:   "0.10",
		InternalNote:   "internal video note",
		Source:         "seed",
	}
	require.NoError(t, model.CreateModelCallCapability(&videoRow))

	planRow := model.ModelCallCapability{
		ModelName:    sharedModel,
		ResourcePool: "plan",
		Kind:         model.ModelCallCapabilityKindVideo,
		InputModes:   model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeReferenceImage},
		Resolutions:  model.ModelCallCapabilityStringList{"1080p"},
		BillingBasis: model.ModelCallCapabilityBillingPerRequest,
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode: model.ModelCallCapabilityInputModeReferenceImage,
			Status:    model.ModelCallCapabilityStatusDeclared,
		}},
		InternalVendor: "internal-vendor-plan",
		InternalCost:   "0.20",
	}
	require.NoError(t, model.CreateModelCallCapability(&planRow))

	imageRow := model.ModelCallCapability{
		ModelName:    imageModel,
		ResourcePool: "image",
		Kind:         model.ModelCallCapabilityKindImage,
		InputModes:   model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToImage},
		Resolutions:  model.ModelCallCapabilityStringList{"1024x1024"},
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode: model.ModelCallCapabilityInputModeTextToImage,
			Status:    model.ModelCallCapabilityStatusDeclared,
		}},
	}
	require.NoError(t, model.CreateModelCallCapability(&imageRow))

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, recorder.Code)
	_, items := catalogItems(t, recorder)

	byID := make(map[string]map[string]any, len(items))
	for _, item := range items {
		byID[item["id"].(string)] = item
	}

	videoCapabilities := modelCapabilities(t, byID["video"])
	require.Contains(t, videoCapabilities, sharedModel)
	videoShared := videoCapabilities[sharedModel]
	assert.Equal(t, "video", videoShared["resource_pool"])
	assert.Equal(t, "video", videoShared["kind"])
	assert.Equal(t, []any{"text_to_video"}, videoShared["input_modes"])
	assert.Equal(t, []any{"720p"}, videoShared["resolutions"])
	assert.Equal(t, "billing_second", videoShared["billing_basis"])
	// A routable, priced model with no row still advertises its existence as
	// unknown rather than disappearing from the map.
	require.Contains(t, videoCapabilities, unconfiguredModel)
	unconfigured := videoCapabilities[unconfiguredModel]
	assert.Equal(t, "video", unconfigured["resource_pool"])
	assert.Equal(t, "video", unconfigured["kind"])
	assert.Len(t, unconfigured, 3, "the minimal object carries only resource_pool, kind and verification")
	unconfiguredVerification, ok := unconfigured["verification"].([]any)
	require.True(t, ok)
	require.Len(t, unconfiguredVerification, 1)
	assert.Equal(t, "unknown", unconfiguredVerification[0].(map[string]any)["status"])

	// The same model key in another pool resolves to that pool's own row.
	planCapabilities := modelCapabilities(t, byID["plan"])
	require.Contains(t, planCapabilities, sharedModel)
	planShared := planCapabilities[sharedModel]
	assert.Equal(t, "plan", planShared["resource_pool"])
	assert.Equal(t, []any{"reference_image"}, planShared["input_modes"])
	assert.Equal(t, []any{"1080p"}, planShared["resolutions"])
	assert.Equal(t, "per_request", planShared["billing_basis"])

	imageCapabilities := modelCapabilities(t, byID["image"])
	require.Contains(t, imageCapabilities, imageModel)
	assert.Equal(t, "image", imageCapabilities[imageModel]["kind"])
	assert.Equal(t, []any{"1024x1024"}, imageCapabilities[imageModel]["resolutions"])
	// Reference audio and automatic duration are video-only spec fields, so an
	// image row must project the zero values and omit them from the wire object.
	assert.NotContains(t, imageCapabilities[imageModel], "max_reference_audios")
	assert.NotContains(t, imageCapabilities[imageModel], "supports_auto_duration")

	// Chat and audio pools keep their text model lists but carry no media
	// capability objects: the field stays omitted for backward compatibility.
	for _, poolID := range []string{"chat", "audio"} {
		require.Contains(t, byID, poolID)
		assert.NotContains(t, byID[poolID], "model_capabilities",
			"non-media pool %q must not publish model_capabilities", poolID)
	}

	serialized := recorder.Body.String()
	for _, forbidden := range []string{
		"internal-vendor-video",
		"internal-vendor-plan",
		"0.10",
		"0.20",
		"video pool note",
		"internal video note",
		"billing_note",
		"internal_note",
		"internal_vendor",
		"internal_cost",
		"updated_by",
	} {
		assert.NotContains(t, serialized, forbidden)
	}
}

// TestGetHarnessTierCatalogDerivesFrameSupportAndReferenceVideoBilling pins the
// legacy-row compatibility contract: A3 derives first/last frame support from
// input modes even when the stored booleans disagree, publishes
// reference_video_billing as a closed enum (empty becomes unknown), and exposes
// no internal procurement fields.
func TestGetHarnessTierCatalogDerivesFrameSupportAndReferenceVideoBilling(t *testing.T) {
	const (
		frameModel  = "frame-derived-model"
		legacyModel = "legacy-boolean-model"
	)

	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"video": {frameModel, legacyModel},
	})
	priceHarnessTierCatalogModels(t, frameModel, legacyModel)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})

	frameRow := model.ModelCallCapability{
		ModelName:    frameModel,
		ResourcePool: "video",
		Kind:         model.ModelCallCapabilityKindVideo,
		InputModes:   model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeFirstLastFrame},
		// The stored booleans are stale and must not override the modes.
		SupportsFirstFrame:    false,
		SupportsLastFrame:     false,
		ReferenceVideoBilling: model.ModelCallCapabilityReferenceVideoBillingConditionalIO,
		InternalVendor:        "a3-internal-vendor",
		InternalCost:          "a3-internal-cost",
		InternalNote:          "a3-internal-note",
	}
	require.NoError(t, model.CreateModelCallCapability(&frameRow))

	legacyRow := model.ModelCallCapability{
		ModelName:    legacyModel,
		ResourcePool: "video",
		Kind:         model.ModelCallCapabilityKindVideo,
		InputModes:   model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo},
		// Legacy rows may still carry booleans that no input mode supports.
		SupportsFirstFrame: true,
		SupportsLastFrame:  true,
		// The column predates this field, so it is empty.
		ReferenceVideoBilling: "",
		InternalVendor:        "a3-legacy-internal-vendor",
	}
	require.NoError(t, model.CreateModelCallCapability(&legacyRow))

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, recorder.Code)
	_, items := catalogItems(t, recorder)
	require.Len(t, items, 1)
	videoCapabilities := modelCapabilities(t, items[0])

	require.Contains(t, videoCapabilities, frameModel)
	frame := videoCapabilities[frameModel]
	assert.Equal(t, true, frame["supports_first_frame"],
		"first_last_frame must derive first-frame support")
	assert.Equal(t, true, frame["supports_last_frame"],
		"first_last_frame must derive last-frame support")
	assert.Equal(t, "conditional_io", frame["reference_video_billing"])

	require.Contains(t, videoCapabilities, legacyModel)
	legacy := videoCapabilities[legacyModel]
	assert.NotContains(t, legacy, "supports_first_frame",
		"a stale true boolean must not survive when text_to_video is the only mode")
	assert.NotContains(t, legacy, "supports_last_frame")
	assert.Equal(t, "unknown", legacy["reference_video_billing"],
		"an empty reference-video billing mode is published as unknown")

	serialized := recorder.Body.String()
	for _, forbidden := range []string{
		"internal_vendor",
		"internal_cost",
		"internal_note",
		"a3-internal",
		"a3-legacy-internal",
		"updated_by",
		"billing_note",
	} {
		assert.NotContains(t, serialized, forbidden,
			"A3 must not publish the internal field %q", forbidden)
	}
}

// TestGetHarnessTierCatalogDoesNotPublishProcurementNotes is the P0-1
// regression: billing and verification notes are operator free text and can
// contain procurement prices or source-document names, so none of them may reach
// the platform through A3.
func TestGetHarnessTierCatalogDoesNotPublishProcurementNotes(t *testing.T) {
	const modelName = "billing-note-leak-model"
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"video": {modelName},
	})
	priceHarnessTierCatalogModels(t, modelName)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})

	row := model.ModelCallCapability{
		ModelName:    modelName,
		ResourcePool: "video",
		Kind:         model.ModelCallCapabilityKindVideo,
		InputModes:   model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo},
		BillingBasis: model.ModelCallCapabilityBillingSecond,
		BillingNote:  "USD 0.35×O Excel internal",
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode:         model.ModelCallCapabilityInputModeTextToVideo,
			Status:            model.ModelCallCapabilityStatusVerified,
			EvidenceRequestID: "req-leak",
			Note:              "USD 0.35×O Excel internal",
		}},
		InternalVendor: "supplier-internal",
		InternalCost:   "USD 0.35×O",
		InternalNote:   "Excel internal",
	}
	require.NoError(t, model.CreateModelCallCapability(&row))

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, recorder.Code)
	serialized := recorder.Body.String()
	for _, forbidden := range []string{
		"billing_note",
		"USD",
		"×",
		"Excel",
		"internal",
	} {
		assert.NotContains(t, serialized, forbidden,
			"A3 must not publish the procurement value %q", forbidden)
	}
	assert.Contains(t, serialized, `"billing_basis":"billing_second"`,
		"the billing basis is public contract metadata and stays published")
}

// TestHarnessModelCapabilitySeedProjectionHasNoProcurementData proves the
// compiled seed's real values cannot leak through the A3 projection, including
// the internal_cost column the audit called out.
func TestHarnessModelCapabilitySeedProjectionHasNoProcurementData(t *testing.T) {
	rows, err := model.LoadModelCallCapabilitySeed()
	require.NoError(t, err)
	// The model package pins the reviewed seed count. Exercise every
	// row here even when new display names are added to that dataset.
	require.NotEmpty(t, rows)
	for index, row := range rows {
		payload, err := common.Marshal(harnessModelCapabilityFromRow(row))
		require.NoError(t, err)
		serialized := string(payload)
		for _, forbidden := range []string{
			"billing_note",
			"internal_cost",
			"internal_note",
			"internal_vendor",
			"USD",
			"Excel",
			"×",
			"internal",
		} {
			assert.NotContains(t, serialized, forbidden,
				"seed row %d (%q) projection leaked %q", index, row.ModelName, forbidden)
		}
	}
}

// TestGetHarnessTierCatalogCapabilityChangeAdvancesVersion pins that capability
// metadata participates in the existing content fingerprint: an edit changes the
// ETag and advances catalog_version.
func TestGetHarnessTierCatalogCapabilityChangeAdvancesVersion(t *testing.T) {
	const videoModel = "capability-version-model"
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"video": {videoModel},
	})
	priceHarnessTierCatalogModels(t, videoModel)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})

	row := model.ModelCallCapability{
		ModelName:    videoModel,
		ResourcePool: "video",
		Kind:         model.ModelCallCapabilityKindVideo,
		Resolutions:  model.ModelCallCapabilityStringList{"720p"},
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode: model.ModelCallCapabilityInputModeTextToVideo,
			Status:    model.ModelCallCapabilityStatusUnknown,
		}},
	}
	require.NoError(t, model.CreateModelCallCapability(&row))

	first := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, first.Code)
	firstETag := first.Header().Get("ETag")
	require.NotEmpty(t, firstETag)
	firstVersion := catalogVersionFromRecorder(t, first)

	repeated := requestHarnessTierCatalog(t, firstETag, true)
	require.Equal(t, http.StatusNotModified, repeated.Code)
	assert.Equal(t, firstVersion, catalogVersionFromRecorder(t, first),
		"an unchanged capability must keep the version")

	stored, err := model.GetModelCallCapabilityById(row.ID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	stored.Resolutions = model.ModelCallCapabilityStringList{"1080p"}
	require.NoError(t, model.UpdateModelCallCapability(stored))

	changed := requestHarnessTierCatalog(t, firstETag, true)
	require.Equal(t, http.StatusOK, changed.Code, "a capability edit must invalidate the old ETag")
	assert.NotEqual(t, firstETag, changed.Header().Get("ETag"))
	changedVersion := catalogVersionFromRecorder(t, changed)
	assert.Greater(t, changedVersion, firstVersion)
	assert.Contains(t, changed.Body.String(), `"1080p"`)
	_, changedItems := catalogItems(t, changed)
	changedCapabilities := modelCapabilities(t, changedItems[0])
	require.Contains(t, changedCapabilities, videoModel)
	assert.Equal(t, []any{"1080p"}, changedCapabilities[videoModel]["resolutions"],
		"the refreshed catalog must carry the edited resolution")
}

func catalogVersionFromRecorder(t *testing.T, recorder *httptest.ResponseRecorder) int64 {
	t.Helper()
	var body map[string]any
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
	raw, ok := body["catalog_version"].(string)
	require.True(t, ok)
	version, err := strconv.ParseInt(raw, 10, 64)
	require.NoError(t, err)
	return version
}

// TestGetHarnessTierCatalogRevalidation covers the three caching requirements:
// the validator headers are present, a matching If-None-Match answers 304 without
// a body, and a changed catalog answers a fresh 200.
func TestGetHarnessTierCatalogRevalidation(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat":  {harnessTierCatalogTestTextModelA},
		"audio": {harnessTierCatalogTestTextModelB},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
	})

	first := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, first.Code)
	etag := first.Header().Get("ETag")
	require.NotEmpty(t, etag)
	// no-store would forbid the client from keeping the body, which makes 304
	// unreachable; the contract requires revalidating no-cache.
	assert.Equal(t, "no-cache", first.Header().Get("Cache-Control"))
	assert.Equal(t, "Authorization, Accept-Encoding", first.Header().Get("Vary"))

	notModified := requestHarnessTierCatalog(t, etag, true)
	require.Equal(t, http.StatusNotModified, notModified.Code)
	assert.Empty(t, notModified.Body.String(), "a 304 must carry no body")
	assert.Equal(t, etag, notModified.Header().Get("ETag"))

	// A non-matching validator still gets the full representation.
	stale := requestHarnessTierCatalog(t, `W/"stale-validator"`, true)
	require.Equal(t, http.StatusOK, stale.Code)
	assert.NotEmpty(t, stale.Body.String())

	// Changing a display name changes the content, so the same validator must no
	// longer match.
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话（新）", Kind: setting.HarnessCatalogKindText},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
	})

	changed := requestHarnessTierCatalog(t, etag, true)
	require.Equal(t, http.StatusOK, changed.Code, "a changed catalog must not answer 304")
	assert.NotEqual(t, etag, changed.Header().Get("ETag"))
}

// TestGetHarnessTierCatalogVersionAdvancesOnlyOnContentChange pins the monotonic
// version: repeated reads of identical content reuse it, while a real content
// change advances it.
func TestGetHarnessTierCatalogVersionAdvancesOnlyOnContentChange(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat":  {harnessTierCatalogTestTextModelA},
		"audio": {harnessTierCatalogTestTextModelB},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
	})

	catalogVersion := func(recorder *httptest.ResponseRecorder) int64 {
		t.Helper()
		var body map[string]any
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
		raw, ok := body["catalog_version"].(string)
		require.True(t, ok)
		version, err := strconv.ParseInt(raw, 10, 64)
		require.NoError(t, err)
		return version
	}

	baseline := catalogVersion(requestHarnessTierCatalog(t, "", true))
	assert.Equal(t, baseline, catalogVersion(requestHarnessTierCatalog(t, "", true)),
		"identical content must reuse the version")
	assert.Equal(t, baseline, catalogVersion(requestHarnessTierCatalog(t, "", true)),
		"repeated reads must never advance the version")

	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话（新）", Kind: setting.HarnessCatalogKindText},
		{ID: "audio", DisplayName: "语音", Kind: setting.HarnessCatalogKindAudio},
	})

	advanced := catalogVersion(requestHarnessTierCatalog(t, "", true))
	assert.Greater(t, advanced, baseline, "a content change must advance the version")
	assert.Equal(t, advanced, catalogVersion(requestHarnessTierCatalog(t, "", true)),
		"the advanced version must then stay stable")
}

// TestGetHarnessTierCatalogRejectsUnverifiedCaller pins the 403 contract. The
// pool list is commercial information, so an unauthenticated caller learns
// nothing about it.
func TestGetHarnessTierCatalogRejectsUnverifiedCaller(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {harnessTierCatalogTestTextModelA},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
	})

	recorder := requestHarnessTierCatalog(t, "", false)
	require.Equal(t, http.StatusForbidden, recorder.Code)

	var body harnessTierCatalogErrorEnvelope
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
	assert.Equal(t, "GATEWAY_UNAUTHORIZED", body.Error.Code)
	assert.NotEmpty(t, body.Error.Message)
	assert.False(t, body.Error.Retryable)
	assert.NotContains(t, recorder.Body.String(), "chat")
}

// harnessTierCatalogErrorPayload decodes the full A3 error contract, including
// request_id and details, without relying on the implementation struct.
type harnessTierCatalogErrorPayload struct {
	Error struct {
		Code      string         `json:"code"`
		Message   string         `json:"message"`
		Retryable *bool          `json:"retryable"`
		RequestId string         `json:"request_id"`
		Details   map[string]any `json:"details"`
	} `json:"error"`
}

func decodeHarnessTierCatalogError(t *testing.T, recorder *httptest.ResponseRecorder) harnessTierCatalogErrorPayload {
	t.Helper()
	var body harnessTierCatalogErrorPayload
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
	return body
}

// TestGetHarnessTierCatalogMissingScopeAnswersContractBody pins the 403 a
// verified credential without gateway.catalog.read receives: the contract body
// names the missing scope so the platform can correct its authorization.
func TestGetHarnessTierCatalogMissingScopeAnswersContractBody(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {harnessTierCatalogTestTextModelA},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
	})

	recorder := httptest.NewRecorder()
	harnessTierCatalogTestRouterWithScopes([]string{"gateway.usage.read"}).ServeHTTP(recorder,
		httptest.NewRequest(http.MethodGet, "/internal/v1/gateway/tier-catalog", nil))
	require.Equal(t, http.StatusForbidden, recorder.Code)

	body := decodeHarnessTierCatalogError(t, recorder)
	assert.Equal(t, "GATEWAY_UNAUTHORIZED", body.Error.Code)
	assert.Contains(t, body.Error.Message, gatewayCatalogReadScopeForTest)
	require.NotNil(t, body.Error.Retryable)
	assert.False(t, *body.Error.Retryable, "a missing scope is a permanent caller error")
	require.NotEmpty(t, body.Error.RequestId, "the A3 error must carry request_id")
	assert.Equal(t, body.Error.RequestId, recorder.Header().Get(middleware.NewAPIRequestIdHeader))
	assert.Equal(t, gatewayCatalogReadScopeForTest, body.Error.Details["required_scope"])
	assert.NotContains(t, recorder.Body.String(), harnessTierCatalogTestTextModelA,
		"a scope failure must not disclose catalog contents")
}

// TestGetHarnessTierCatalogRenderFailureIsRetryable pins the 5xx contract: a
// database failure while rendering the catalog is retryable and still
// correlatable, and the empty catalog is never served as a success.
func TestGetHarnessTierCatalogRenderFailureIsRetryable(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {harnessTierCatalogTestTextModelA},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
	})
	// Removing the table makes the pool lookup fail the way a database outage
	// would, without touching the settings path that supplies the tier list.
	require.NoError(t, model.DB.Migrator().DropTable(&model.Channel{}))

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusInternalServerError, recorder.Code)

	body := decodeHarnessTierCatalogError(t, recorder)
	assert.Equal(t, "GATEWAY_UPSTREAM", body.Error.Code)
	assert.NotEmpty(t, body.Error.Message)
	require.NotNil(t, body.Error.Retryable)
	assert.True(t, *body.Error.Retryable, "a gateway rendering failure is retryable")
	require.NotEmpty(t, body.Error.RequestId, "the 5xx must carry request_id")
	assert.Equal(t, body.Error.RequestId, recorder.Header().Get(middleware.NewAPIRequestIdHeader))
	assert.NotContains(t, recorder.Body.String(), `"data"`, "a failed render must not answer a catalog")
}

func TestHarnessCatalogPricingReadFailureDoesNotPublishFallback(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{"chat": {"model-a"}})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "文本", Kind: setting.HarnessCatalogKindText},
	})
	priceHarnessTierCatalogModels(t, "model-a")
	first := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, first.Code)
	// A pricing-only metadata failure does not affect the pool or ability query.
	// Returning the fallback price or a 304 would hide the failed refresh.
	require.NoError(t, model.DB.Migrator().DropTable(&model.Model{}))
	model.InvalidatePricingCache()
	response := requestHarnessTierCatalog(t, first.Header().Get("ETag"), true)
	require.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Empty(t, response.Header().Get("ETag"))
	assert.Equal(t, "GATEWAY_UPSTREAM", decodeHarnessTierCatalogError(t, response).Error.Code)

	pricing := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(pricing)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	GetPricing(context)
	assert.Equal(t, http.StatusServiceUnavailable, pricing.Code)
	assert.NotContains(t, pricing.Body.String(), "model-a")
}

func TestHarnessCatalogAndPricingOnlyPublishActivePrices(t *testing.T) {
	names := []string{"explicit-free", "inactive", "valid", "blank", "broken", "missing"}
	setupHarnessTierCatalogTestDB(t, map[string][]string{"chat": names})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "文本", Kind: setting.HarnessCatalogKindText},
	})
	cfg := config.GlobalConfig.Get("billing_setting").(*billing_setting.BillingSetting)
	original, prices := *cfg, ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() {
		*cfg = original
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(prices))
	})
	cfg.BillingMode = map[string]string{
		"valid": "tiered_expr", "broken": "tiered_expr", "blank": "tiered_expr", "inactive": "ratio",
	}
	cfg.BillingExpr = map[string]string{
		"valid": `tier("base", p * 1.5)`, "broken": "(", "blank": "  ", "inactive": "p * 1.5",
	}
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"explicit-free":0,"broken":2.5,"blank":1}`))
	response := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, response.Code)
	_, items := catalogItems(t, response)
	require.Len(t, items, 1)
	assert.Equal(t, []any{"explicit-free", "valid"}, items[0]["models"])
	rows := filterPricingByUsableGroups(model.GetPricing(), map[string]string{"default": "default"})
	var published []string
	for _, row := range rows {
		published = append(published, row.ModelName)
	}
	assert.ElementsMatch(t, []string{"explicit-free", "valid"}, published)
}

// TestHarnessTierCatalogCapabilitiesMapping pins the endpoint-type to capability
// mapping, including the "unknown means empty" rule: the catalog must never claim
// a capability the gateway cannot verify.
func TestHarnessTierCatalogCapabilitiesMapping(t *testing.T) {
	tests := []struct {
		name          string
		endpointTypes []constant.EndpointType
		expected      []string
	}{
		{
			name:          "no endpoint types yields no capabilities",
			endpointTypes: nil,
			expected:      []string{},
		},
		{
			name:          "unmapped endpoint yields no capabilities",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeJinaRerank},
			expected:      []string{},
		},
		{
			name:          "embeddings and image generation are not conversational",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeEmbeddings, constant.EndpointTypeImageGeneration},
			expected:      []string{},
		},
		{
			name:          "openai chat supports chat stream and tools",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
			expected:      []string{"chat", "stream", "tools"},
		},
		{
			name:          "anthropic messages supports chat stream and tools",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeAnthropic},
			expected:      []string{"chat", "stream", "tools"},
		},
		{
			name:          "gemini generateContent supports chat stream and tools",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeGemini},
			expected:      []string{"chat", "stream", "tools"},
		},
		{
			name:          "responses supports chat stream and tools",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIResponse},
			expected:      []string{"chat", "stream", "tools"},
		},
		{
			name:          "alpha search streams but carries no tools",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIAlphaSearch},
			expected:      []string{"chat", "stream"},
		},
		{
			name:          "compaction is a one-shot chat transformation",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIResponseCompact},
			expected:      []string{"chat"},
		},
		{
			name:          "duplicate endpoint types collapse and keep enum order",
			endpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIResponseCompact, constant.EndpointTypeOpenAI, constant.EndpointTypeOpenAI},
			expected:      []string{"chat", "stream", "tools"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, harnessTierCatalogCapabilities(test.endpointTypes))
		})
	}
}

// TestBuildHarnessTierCatalogUnionsPoolCapabilities pins the per-pool capability
// aggregation: it is the union over the pool's routable models in a stable order,
// and an empty pool reports empty arrays rather than an invented capability.
func TestBuildHarnessTierCatalogUnionsPoolCapabilities(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {harnessTierCatalogTestTextModelA, harnessTierCatalogTestVideoModel},
	})
	priceHarnessTierCatalogModels(t, harnessTierCatalogTestTextModelA, harnessTierCatalogTestVideoModel)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
	})

	items := buildHarnessTierCatalog(map[string]model.Pricing{
		harnessTierCatalogTestTextModelA: {
			ModelName:              harnessTierCatalogTestTextModelA,
			SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
		},
		harnessTierCatalogTestVideoModel: {
			ModelName:              harnessTierCatalogTestVideoModel,
			SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAIVideo},
		},
	})

	require.Len(t, items, 2, "both pools are advertised")
	assert.Equal(t, "chat", items[0].ID)
	assert.Equal(t, []string{"chat", "stream", "tools"}, items[0].Capabilities,
		"capabilities are unioned over the pool's models")

	// The video pool has no channels yet, so it reports empty arrays.
	assert.Equal(t, "video", items[1].ID)
	assert.Equal(t, []string{}, items[1].Models)
	assert.Equal(t, []string{}, items[1].Capabilities)
}

// A channel may list a model the gateway has no price for. Advertising it would
// hand the platform a model that fails on the first call with "model price is not
// configured", so the catalog must omit it instead.
func TestBuildHarnessTierCatalogOmitsUnpricedModels(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {"priced-model", "unpriced-model"},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
	})

	pricing := map[string]model.Pricing{
		"priced-model": {
			ModelName:              "priced-model",
			SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
		},
		"unpriced-model": {
			ModelName:              "unpriced-model",
			SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI},
		},
	}

	// With no price configured for either model, nothing may be advertised: an
	// unpriced model is not callable, so listing it would be a false promise.
	items := buildHarnessTierCatalog(pricing)
	require.Len(t, items, 1)
	assert.Equal(t, []string{}, items[0].Models,
		"models without any configured price must not be advertised")

	// Pricing one of them makes exactly that model appear.
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"priced-model": 1.5}`))
	t.Cleanup(func() {
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{}`))
	})

	items = buildHarnessTierCatalog(pricing)
	require.Len(t, items, 1)
	assert.Equal(t, []string{"priced-model"}, items[0].Models,
		"only the priced model is advertised")
	assert.Equal(t, []string{"chat", "stream", "tools"}, items[0].Capabilities)
}

// TestGetHarnessTierCatalogProjectsAudioLimitAndAutoDuration pins the additive
// A3 spec fields: a video row publishes its reference-audio limit and automatic
// duration support, while an image row publishes neither because both are
// video-only concepts. Internal procurement fields stay hidden in both cases.
func TestGetHarnessTierCatalogProjectsAudioLimitAndAutoDuration(t *testing.T) {
	const (
		videoModel = "audio-limit-video-model"
		imageModel = "audio-limit-image-model"
	)

	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"video": {videoModel},
		"image": {imageModel},
	})
	priceHarnessTierCatalogModels(t, videoModel, imageModel)
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		{ID: "image", DisplayName: "图片生成", Kind: setting.HarnessCatalogKindImage},
	})

	videoRow := model.ModelCallCapability{
		ModelName:            videoModel,
		ResourcePool:         "video",
		Kind:                 model.ModelCallCapabilityKindVideo,
		InputModes:           model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToVideo},
		Resolutions:          model.ModelCallCapabilityStringList{"720p"},
		MaxReferenceAudios:   5,
		SupportsAutoDuration: true,
		BillingBasis:         model.ModelCallCapabilityBillingSecond,
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode: model.ModelCallCapabilityInputModeTextToVideo,
			Status:    model.ModelCallCapabilityStatusDeclared,
		}},
		InternalVendor: "audio-limit-internal-vendor",
		InternalCost:   "0.30",
		InternalNote:   "audio-limit internal note",
	}
	require.NoError(t, model.CreateModelCallCapability(&videoRow))

	// The image row carries the normalized 0/false values the controller forces
	// for image rows; A3 must project exactly those and omit them from the wire.
	imageRow := model.ModelCallCapability{
		ModelName:            imageModel,
		ResourcePool:         "image",
		Kind:                 model.ModelCallCapabilityKindImage,
		InputModes:           model.ModelCallCapabilityStringList{model.ModelCallCapabilityInputModeTextToImage},
		Resolutions:          model.ModelCallCapabilityStringList{"1024x1024"},
		MaxReferenceAudios:   0,
		SupportsAutoDuration: false,
		Verification: model.ModelCallCapabilityVerificationList{{
			InputMode: model.ModelCallCapabilityInputModeTextToImage,
			Status:    model.ModelCallCapabilityStatusDeclared,
		}},
		InternalVendor: "audio-limit-image-internal-vendor",
	}
	require.NoError(t, model.CreateModelCallCapability(&imageRow))

	recorder := requestHarnessTierCatalog(t, "", true)
	require.Equal(t, http.StatusOK, recorder.Code)
	_, items := catalogItems(t, recorder)
	byID := make(map[string]map[string]any, len(items))
	for _, item := range items {
		byID[item["id"].(string)] = item
	}

	video := modelCapabilities(t, byID["video"])[videoModel]
	assert.EqualValues(t, 5, video["max_reference_audios"])
	assert.Equal(t, true, video["supports_auto_duration"])

	image := modelCapabilities(t, byID["image"])[imageModel]
	assert.Equal(t, "image", image["kind"])
	assert.NotContains(t, image, "max_reference_audios",
		"an image row's audio limit is zero and therefore omitted")
	assert.NotContains(t, image, "supports_auto_duration",
		"an image row cannot support automatic duration")

	// The projection itself carries the stored zeros, not only an omitted key.
	projectedImage := harnessModelCapabilityFromRow(imageRow)
	assert.Zero(t, projectedImage.MaxReferenceAudios)
	assert.False(t, projectedImage.SupportsAutoDuration)
	projectedVideo := harnessModelCapabilityFromRow(videoRow)
	assert.Equal(t, 5, projectedVideo.MaxReferenceAudios)
	assert.True(t, projectedVideo.SupportsAutoDuration)

	serialized := recorder.Body.String()
	for _, forbidden := range []string{
		"audio-limit-internal-vendor",
		"audio-limit-image-internal-vendor",
		"0.30",
		"audio-limit internal note",
		"internal_vendor",
		"internal_cost",
		"internal_note",
	} {
		assert.NotContains(t, serialized, forbidden,
			"A3 must not publish the internal field %q", forbidden)
	}
}

// TestGetHarnessHealthStatusBranches pins B4's three states and the exact body.
func TestGetHarnessHealthStatusBranches(t *testing.T) {
	healthBody := func(t *testing.T, recorder *httptest.ResponseRecorder) harnessHealthResponse {
		t.Helper()
		var body harnessHealthResponse
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &body))
		return body
	}
	requestHealth := func() *httptest.ResponseRecorder {
		return requestHarnessHealth(t)
	}

	timePattern := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$`)

	t.Run("ok when the database answers and a channel is enabled", func(t *testing.T) {
		setupHarnessTierCatalogTestDB(t, map[string][]string{
			"chat": {harnessTierCatalogTestTextModelA},
		})
		recorder := requestHealth()
		require.Equal(t, http.StatusOK, recorder.Code)
		body := healthBody(t, recorder)
		assert.Equal(t, "ok", body.Status)
		assert.Equal(t, "v2", body.InterfaceVersion)
		assert.Equal(t, "45fbb149", body.UpstreamBaseline)
		assert.Regexp(t, timePattern, body.Time, "time must be UTC RFC3339 with millisecond precision")
	})

	t.Run("degraded when no channel is enabled", func(t *testing.T) {
		setupHarnessTierCatalogTestDB(t, nil)
		recorder := requestHealth()
		require.Equal(t, http.StatusOK, recorder.Code, "degraded is still a served response")
		body := healthBody(t, recorder)
		assert.Equal(t, "degraded", body.Status)
		assert.Equal(t, "v2", body.InterfaceVersion)
		assert.Equal(t, "45fbb149", body.UpstreamBaseline)
		assert.Regexp(t, timePattern, body.Time)
	})

	t.Run("down when the database is unreachable", func(t *testing.T) {
		oldDB := model.DB
		model.DB = nil
		t.Cleanup(func() { model.DB = oldDB })

		recorder := requestHealth()
		require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
		body := healthBody(t, recorder)
		assert.Equal(t, "down", body.Status)
		assert.Equal(t, "v2", body.InterfaceVersion)
		assert.Equal(t, "45fbb149", body.UpstreamBaseline)
		assert.Regexp(t, timePattern, body.Time)
		require.NotEmpty(t, body.RequestId, "the 503 must carry request_id")
		assert.Equal(t, body.RequestId, recorder.Header().Get(middleware.NewAPIRequestIdHeader))
		require.NotNil(t, body.Error, "the 503 must carry an error object")
		assert.Equal(t, "GATEWAY_UPSTREAM", body.Error.Code)
		assert.NotEmpty(t, body.Error.Message)
		assert.True(t, body.Error.Retryable, "an unreachable database is retryable")
		assert.Equal(t, body.RequestId, body.Error.RequestId)
	})

	t.Run("degraded when memory channel cache has a sync error", func(t *testing.T) {
		setupHarnessTierCatalogTestDB(t, map[string][]string{
			"chat": {harnessTierCatalogTestTextModelA},
		})
		t.Cleanup(func() { model.ResetChannelCacheHealth() })
		common.MemoryCacheEnabled = true
		require.NoError(t, model.DB.Exec("DROP TABLE channels").Error)
		require.Error(t, model.InitChannelCacheWithError())

		recorder := requestHealth()
		require.Equal(t, http.StatusOK, recorder.Code)
		body := healthBody(t, recorder)
		assert.Equal(t, "degraded", body.Status)
	})
}

func TestPersistHarnessTierCatalogVersionPreservesConcurrentTierEdits(t *testing.T) {
	setupHarnessTierCatalogTestDB(t, map[string][]string{
		"chat": {harnessTierCatalogTestTextModelA},
	})
	configureHarnessTierCatalogTiers(t, []setting.HarnessCatalogTier{
		{ID: "chat", DisplayName: "通用对话", Kind: setting.HarnessCatalogKindText},
	})

	targetVersion := setting.GetHarnessCatalogConfig().HarnessCatalogVersion + 5
	staleSnapshot := setting.HarnessCatalogConfig{
		Tiers: []setting.HarnessCatalogTier{
			{ID: "chat", DisplayName: "旧名称", Kind: setting.HarnessCatalogKindText},
		},
		DefaultTier:           "chat",
		HarnessCatalogVersion: targetVersion,
		Fingerprint:           "W/\"catalog-fp-7\"",
	}

	// Simulate an admin concurrently updating Tiers/DefaultTier in OptionMap
	// right before persistHarnessTierCatalogVersion runs.
	concurrentPayload, err := common.Marshal(setting.HarnessCatalogConfig{
		Tiers: []setting.HarnessCatalogTier{
			{ID: "chat", DisplayName: "新名称", Kind: setting.HarnessCatalogKindText},
			{ID: "video", DisplayName: "视频", Kind: setting.HarnessCatalogKindVideo},
		},
		DefaultTier:           "chat",
		HarnessCatalogVersion: targetVersion - 2,
	})
	require.NoError(t, err)
	common.OptionMapRWMutex.Lock()
	common.OptionMap[setting.HarnessCatalogOptionKey] = string(concurrentPayload)
	common.OptionMapRWMutex.Unlock()

	persistHarnessTierCatalogVersion(staleSnapshot)

	after := setting.GetHarnessCatalogConfig()
	require.Len(t, after.Tiers, 2, "concurrently added tier must not be clobbered")
	assert.Equal(t, "新名称", after.Tiers[0].DisplayName)
	assert.Equal(t, targetVersion, after.HarnessCatalogVersion)
	assert.Equal(t, "W/\"catalog-fp-7\"", after.Fingerprint)
}
