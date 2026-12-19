package model

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestIntelligentRoutingWeightedSticky60To40AndCircuitBreaker(t *testing.T) {
	oldDB := DB
	oldCache := common.MemoryCacheEnabled
	oldConfig := setting.GetIntelligentRoutingConfig()
	oldRatios := ratio_setting.GroupRatio2JSONString()

	channelSyncLock.RLock()
	oldGroup2Model2Channels := group2model2channels
	oldChannelModelEnabledGroups := channelModelEnabledGroups
	oldChannelsIDM := channelsIDM
	oldChannel2AdvancedCustomConfig := channel2advancedCustomConfig
	channelSyncLock.RUnlock()

	db, err := gorm.Open(sqlite.Open("file:weighted-routing-test?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		ResetChannelTransientCircuitBreaker()
		DB = oldDB
		common.MemoryCacheEnabled = oldCache
		require.NoError(t, setting.UpdateIntelligentRoutingConfig(oldConfig))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(oldRatios))
		if oldDB != nil {
			InitChannelCache()
		} else {
			channelSyncLock.Lock()
			group2model2channels = oldGroup2Model2Channels
			channelModelEnabledGroups = oldChannelModelEnabledGroups
			channelsIDM = oldChannelsIDM
			channel2advancedCustomConfig = oldChannel2AdvancedCustomConfig
			channelSyncLock.Unlock()
		}
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	DB = db
	common.MemoryCacheEnabled = true
	ResetChannelTransientCircuitBreaker()
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"claude-A":0.5,"Claude-S":0.75}`))
	require.NoError(t, db.AutoMigrate(&Channel{}, &Ability{}))

	chDirect := Channel{Type: 14, Key: "k1", Name: "Claude-S", Models: "claude-opus-5-5", Group: "Claude-S", Status: common.ChannelStatusEnabled}
	chPool := Channel{Type: 14, Key: "k2", Name: "claude-A", Models: "claude-opus-5-5", Group: "claude-A", Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(&chDirect).Error)
	require.NoError(t, db.Create(&chPool).Error)
	require.NoError(t, db.Create(&Ability{Group: "Claude-S", Model: "claude-opus-5-5", ChannelId: chDirect.Id, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "claude-A", Model: "claude-opus-5-5", ChannelId: chPool.Id, Enabled: true}).Error)
	InitChannelCache()

	config := setting.IntelligentRoutingConfig{
		PricingGroupOrder: []string{"claude-A", "Claude-S"},
		Groups: []setting.IntelligentRoutingGroup{
			{
				ID:           "chat",
				Name:         "对话模型",
				ChannelOrder: []int{chPool.Id, chDirect.Id},
				ChannelWeights: map[int]int{
					chPool.Id:   60,
					chDirect.Id: 40,
				},
			},
		},
	}
	require.NoError(t, setting.UpdateIntelligentRoutingConfig(config))
	weights := map[int]int{chPool.Id: 60, chDirect.Id: 40}
	order := []int{chPool.Id, chDirect.Id}

	// 1. Distribution across 500 distinct session runs converges ~60% Pool / ~40% Direct
	poolWins := 0
	directWins := 0
	for i := 0; i < 500; i++ {
		seed := fmt.Sprintf("run_session_%04d", i)
		chosen, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 0, nil, order, weights, seed)
		require.NoError(t, err)
		require.NotNil(t, chosen)
		if chosen.Id == chPool.Id {
			poolWins++
		} else if chosen.Id == chDirect.Id {
			directWins++
		}
	}
	assert.Equal(t, 500, poolWins+directWins)
	assert.InDelta(t, 300, poolWins, 35, "expected ~60%% (300/500) routed to A-pool, got %d", poolWins)
	assert.InDelta(t, 200, directWins, 35, "expected ~40%% (200/500) routed to S-direct, got %d", directWins)

	// 2. Session stickiness: same session run seed returns identical channel 20/20 times,
	//    and retry=1 immediately fails over to the sibling channel.
	stickySeed := "run_sticky_prompt_cache_check"
	first, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 0, nil, order, weights, stickySeed)
	require.NoError(t, err)
	require.NotNil(t, first)
	for turn := 0; turn < 20; turn++ {
		again, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 0, nil, order, weights, stickySeed)
		require.NoError(t, err)
		require.Equal(t, first.Id, again.Id)
	}
	failover, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 1, nil, order, weights, stickySeed)
	require.NoError(t, err)
	require.NotNil(t, failover)
	assert.NotEqual(t, first.Id, failover.Id)

	exhausted, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 2, nil, order, weights, stickySeed)
	require.NoError(t, err)
	assert.Nil(t, exhausted)

	// 3. Transient circuit breaker: 3 consecutive transient failures deprioritize primary to fallback
	for n := 0; n < 3; n++ {
		RecordChannelTransientFailure(first.Id)
	}
	afterTrip, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 0, nil, order, weights, stickySeed)
	require.NoError(t, err)
	require.NotNil(t, afterTrip)
	assert.Equal(t, failover.Id, afterTrip.Id, "degraded primary channel should be deprioritized to backup")

	// Recovery clears circuit breaker
	RecordChannelTransientSuccess(first.Id)
	recovered, err := GetWeightedSatisfiedChannelWithPricingGroups("chat", "default", "claude-opus-5-5", 0, nil, order, weights, stickySeed)
	require.NoError(t, err)
	require.Equal(t, first.Id, recovered.Id)
}
