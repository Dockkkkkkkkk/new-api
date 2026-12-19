package model

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

var group2model2channels map[string]map[string][]int // enabled channel
var channelModelEnabledGroups map[int]map[string][]string
var channelsIDM map[int]*Channel // all channels include disabled
// channel2advancedCustomConfig caches parsed Advanced Custom (type 58) configs so
// path-aware selection avoids re-parsing JSON per request. Refreshed on full sync.
var channel2advancedCustomConfig map[int]*kitdto.AdvancedCustomConfig
var channelSyncLock sync.RWMutex

var (
	channelCacheHealthMu     sync.RWMutex
	channelCacheLastErr      string
	channelCacheLastSyncUnix int64
)

const (
	transientFailureStrikeThreshold = 3
	transientFailureWindow          = 60 * time.Second
	transientDegradedCooldown       = 60 * time.Second
)

type channelTransientBreakerState struct {
	consecutiveFailures int
	windowStart         time.Time
	degradedUntil       time.Time
}

var (
	channelBreakerMu    sync.RWMutex
	channelBreakerState = make(map[int]*channelTransientBreakerState)
)

func RecordChannelTransientFailure(channelID int) {
	if channelID <= 0 {
		return
	}
	now := time.Now()
	channelBreakerMu.Lock()
	defer channelBreakerMu.Unlock()
	st, ok := channelBreakerState[channelID]
	if !ok || now.Sub(st.windowStart) > transientFailureWindow {
		st = &channelTransientBreakerState{
			consecutiveFailures: 0,
			windowStart:         now,
		}
		channelBreakerState[channelID] = st
	}
	st.consecutiveFailures++
	if st.consecutiveFailures >= transientFailureStrikeThreshold {
		st.degradedUntil = now.Add(transientDegradedCooldown)
	}
}

func RecordChannelTransientSuccess(channelID int) {
	if channelID <= 0 {
		return
	}
	channelBreakerMu.Lock()
	delete(channelBreakerState, channelID)
	channelBreakerMu.Unlock()
}

func ResetChannelTransientCircuitBreaker() {
	channelBreakerMu.Lock()
	channelBreakerState = make(map[int]*channelTransientBreakerState)
	channelBreakerMu.Unlock()
}

func isChannelTransientlyDegraded(channelID int, now time.Time) bool {
	if channelID <= 0 {
		return false
	}
	channelBreakerMu.RLock()
	st, ok := channelBreakerState[channelID]
	if !ok {
		channelBreakerMu.RUnlock()
		return false
	}
	degraded := !st.degradedUntil.IsZero() && now.Before(st.degradedUntil)
	channelBreakerMu.RUnlock()
	return degraded
}

func recordChannelCacheHealth(err error) {
	channelCacheHealthMu.Lock()
	defer channelCacheHealthMu.Unlock()
	if err != nil {
		channelCacheLastErr = err.Error()
		return
	}
	channelCacheLastErr = ""
	channelCacheLastSyncUnix = time.Now().Unix()
}

func GetChannelCacheLastError() string {
	channelCacheHealthMu.RLock()
	defer channelCacheHealthMu.RUnlock()
	return channelCacheLastErr
}

func ResetChannelCacheHealth() {
	channelCacheHealthMu.Lock()
	defer channelCacheHealthMu.Unlock()
	channelCacheLastErr = ""
	channelCacheLastSyncUnix = 0
}

func InitChannelCache() {
	if err := InitChannelCacheWithError(); err != nil {
		common.SysError(common.LogText("failed to sync channels from database: %s", err.Error()))
	}
}

func InitChannelCacheWithError() error {
	if !common.MemoryCacheEnabled {
		InvalidatePricingCache()
		rebuildTaskAliasView()
		recordChannelCacheHealth(nil)
		return nil
	}
	if DB == nil {
		err := errors.New("database is not initialized")
		recordChannelCacheHealth(err)
		return err
	}
	newChannelId2channel := make(map[int]*Channel)
	newChannel2advancedCustomConfig := make(map[int]*kitdto.AdvancedCustomConfig)
	var channels []*Channel
	if err := DB.Find(&channels).Error; err != nil {
		recordChannelCacheHealth(err)
		return fmt.Errorf("query channels: %w", err)
	}
	for _, channel := range channels {
		newChannelId2channel[channel.Id] = channel
		if channel.Type == constant.ChannelTypeAdvancedCustom {
			if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
				newChannel2advancedCustomConfig[channel.Id] = config
			}
		}
	}
	var abilities []*Ability
	if err := DB.Find(&abilities).Error; err != nil {
		recordChannelCacheHealth(err)
		return fmt.Errorf("query abilities: %w", err)
	}
	groups := make(map[string]bool)
	indexedGroups := make(map[int]map[string][]string)
	for _, ability := range abilities {
		groups[ability.Group] = true
		if !ability.Enabled {
			continue
		}
		if indexedGroups[ability.ChannelId] == nil {
			indexedGroups[ability.ChannelId] = make(map[string][]string)
		}
		indexedGroups[ability.ChannelId][ability.Model] = append(indexedGroups[ability.ChannelId][ability.Model], ability.Group)
	}
	for _, models := range indexedGroups {
		for name, ids := range models {
			sort.Strings(ids)
			models[name] = ids
		}
	}
	newGroup2model2channels := make(map[string]map[string][]int)
	for group := range groups {
		newGroup2model2channels[group] = make(map[string][]int)
	}
	for _, channel := range channels {
		if channel.Status != common.ChannelStatusEnabled {
			continue // skip disabled channels
		}
		groups := strings.SplitSeq(channel.Group, ",")
		for group := range groups {
			if newGroup2model2channels[group] == nil {
				newGroup2model2channels[group] = make(map[string][]int)
			}
			models := channel.GetModels()
			for _, model := range models {
				if _, ok := newGroup2model2channels[group][model]; !ok {
					newGroup2model2channels[group][model] = make([]int, 0)
				}
				newGroup2model2channels[group][model] = append(newGroup2model2channels[group][model], channel.Id)
			}
		}
	}

	// sort by priority
	for group, model2channels := range newGroup2model2channels {
		for model, channels := range model2channels {
			sort.Slice(channels, func(i, j int) bool {
				return newChannelId2channel[channels[i]].GetPriority() > newChannelId2channel[channels[j]].GetPriority()
			})
			newGroup2model2channels[group][model] = channels
		}
	}

	channelSyncLock.Lock()
	group2model2channels = newGroup2model2channels
	channelModelEnabledGroups = indexedGroups
	//channelsIDM = newChannelId2channel
	for i, channel := range newChannelId2channel {
		if channel.ChannelInfo.IsMultiKey {
			channel.Keys = channel.GetKeys()
			if channel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
				if oldChannel, ok := channelsIDM[i]; ok {
					// 存在旧的渠道，如果是多key且轮询，保留轮询索引信息
					if oldChannel.ChannelInfo.IsMultiKey && oldChannel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
						channel.ChannelInfo.MultiKeyPollingIndex = oldChannel.ChannelInfo.MultiKeyPollingIndex
					}
				}
			}
		}
	}
	channelsIDM = newChannelId2channel
	channel2advancedCustomConfig = newChannel2advancedCustomConfig
	channelSyncLock.Unlock()
	recordChannelCacheHealth(nil)
	// Lock ordering: InvalidatePricingCache acquires updatePricingLock, and
	// GetPricing (holding updatePricingLock) nests channelSyncLock.RLock via
	// loadPricingAdvancedCustomConfigs. channelSyncLock MUST be released before
	// invalidating the pricing cache, otherwise the reversed order deadlocks.
	InvalidatePricingCache()
	rebuildTaskAliasView()
	common.SysLog(common.LogText("channels synced from database"))
	return nil
}

func SyncChannelCache(frequency int) {
	for {
		time.Sleep(time.Duration(frequency) * time.Second)
		func() {
			defer func() {
				if r := recover(); r != nil {
					err := fmt.Errorf("panic during channel cache sync: %v", r)
					recordChannelCacheHealth(err)
					common.SysError(common.LogText("%s", err.Error()))
				}
			}()
			common.SysLog(common.LogText("syncing channels from database"))
			if err := InitChannelCacheWithError(); err != nil {
				common.SysError(common.LogText("failed to sync channels from database: %s", err.Error()))
			}
		}()
	}
}

func GetRandomSatisfiedChannel(
	group string,
	model string,
	retry int,
	filters []dto.ChannelFilter,
) (*Channel, error) {
	// if memory cache is disabled, get channel directly from database
	if !common.MemoryCacheEnabled {
		return GetChannel(group, model, retry, filters)
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	// First, try to find channels with the exact model name.
	channels, _ := filterCandidateIDs(group2model2channels[group][model], model, filters)

	// If no channels found, try to find channels with the normalized model name.
	if len(channels) == 0 {
		normalizedModel := ratio_setting.RoutingMatchModelName(model)
		channels, _ = filterCandidateIDs(group2model2channels[group][normalizedModel], model, filters)
	}

	if len(channels) == 0 {
		return nil, nil
	}

	if len(channels) == 1 {
		if channel, ok := channelsIDM[channels[0]]; ok {
			return channel, nil
		}
		return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channels[0])
	}

	uniquePriorities := make(map[int]bool)
	for _, channelId := range channels {
		if channel, ok := channelsIDM[channelId]; ok {
			uniquePriorities[int(channel.GetPriority())] = true
		} else {
			return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channelId)
		}
	}
	var sortedUniquePriorities []int
	for priority := range uniquePriorities {
		sortedUniquePriorities = append(sortedUniquePriorities, priority)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(sortedUniquePriorities)))

	if retry >= len(uniquePriorities) {
		retry = len(uniquePriorities) - 1
	}
	targetPriority := int64(sortedUniquePriorities[retry])

	// get the priority for the given retry number
	var sumWeight = 0
	var targetChannels []*Channel
	for _, channelId := range channels {
		if channel, ok := channelsIDM[channelId]; ok {
			if channel.GetPriority() == targetPriority {
				sumWeight += channel.GetWeight()
				targetChannels = append(targetChannels, channel)
			}
		} else {
			return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channelId)
		}
	}

	if len(targetChannels) == 0 {
		return nil, errors.New(fmt.Sprintf("no channel found, group: %s, model: %s, priority: %d", group, model, targetPriority))
	}

	// smoothing factor and adjustment
	smoothingFactor := 1
	smoothingAdjustment := 0

	if sumWeight == 0 {
		// when all channels have weight 0, set sumWeight to the number of channels and set smoothing adjustment to 100
		// each channel's effective weight = 100
		sumWeight = len(targetChannels) * 100
		smoothingAdjustment = 100
	} else if sumWeight/len(targetChannels) < 10 {
		// when the average weight is less than 10, set smoothing factor to 100
		smoothingFactor = 100
	}

	// Calculate the total weight of all channels up to endIdx
	totalWeight := sumWeight * smoothingFactor

	// Generate a random value in the range [0, totalWeight)
	randomWeight := rand.Intn(totalWeight)

	// Find a channel based on its weight
	for _, channel := range targetChannels {
		randomWeight -= channel.GetWeight()*smoothingFactor + smoothingAdjustment
		if randomWeight < 0 {
			return channel, nil
		}
	}
	// return null if no channel is not found
	return nil, errors.New("channel not found")
}

func GetRandomSatisfiedChannelWithOrder(
	group string,
	model string,
	retry int,
	filters []dto.ChannelFilter,
	configuredOrder []int,
) (*Channel, error) {
	if configuredOrder != nil {
		return GetRandomSatisfiedChannelWithCostGroup(group, group, model, retry, filters, configuredOrder)
	}
	return GetRandomSatisfiedChannel(group, model, retry, filters)
}

func GetRandomSatisfiedChannelWithCostGroup(
	resourcePool string, costGroup string, modelName string, retry int,
	filters []dto.ChannelFilter, configuredOrder []int,
) (*Channel, error) {
	return getRandomSatisfiedChannelWithCostGroup(resourcePool, costGroup, modelName, retry, filters, configuredOrder, false)
}

// Opt-in pricing groups are mandatory only for intelligent routing.
func GetRandomSatisfiedChannelWithPricingGroups(
	resourcePool string, costGroup string, modelName string, retry int,
	filters []dto.ChannelFilter, configuredOrder []int,
) (*Channel, error) {
	return getRandomSatisfiedChannelWithCostGroup(resourcePool, costGroup, modelName, retry, filters, configuredOrder, true)
}

// GetWeightedSatisfiedChannelWithPricingGroups selects from an intelligent-routing pool
// using deterministic session-sticky weighted sampling (e.g. 60% Pool A / 40% Direct S)
// on retry=0, walks the remaining fallback permutation on retry>=1, and deprioritizes
// channels with an open transient circuit breaker behind healthy siblings.
func GetWeightedSatisfiedChannelWithPricingGroups(
	resourcePool string, costGroup string, modelName string, retry int,
	filters []dto.ChannelFilter, configuredOrder []int,
	channelWeights map[int]int, affinitySeed string,
) (*Channel, error) {
	ordered, channelByID, err := resolveSatisfiedOrderedChannels(costGroup, modelName, filters, configuredOrder, true)
	if err != nil || len(ordered) == 0 {
		return nil, err
	}
	now := time.Now()
	healthy := make([]int, 0, len(ordered))
	degraded := make([]int, 0)
	for _, id := range ordered {
		if isChannelTransientlyDegraded(id, now) {
			degraded = append(degraded, id)
		} else {
			healthy = append(healthy, id)
		}
	}
	seedKey := strings.TrimSpace(affinitySeed)
	if seedKey == "" {
		seedKey = fmt.Sprintf("rand-%d", rand.Int63())
	}
	seedKey = seedKey + ":" + modelName
	attemptOrder := make([]int, 0, len(ordered))
	attemptOrder = append(attemptOrder, buildWeightedChannelPermutation(healthy, channelWeights, seedKey+":healthy")...)
	attemptOrder = append(attemptOrder, buildWeightedChannelPermutation(degraded, channelWeights, seedKey+":degraded")...)

	channelID := configuredChannelForRetry(attemptOrder, retry)
	if channelID == nil {
		return nil, nil
	}
	return channelByID[*channelID], nil
}

func buildWeightedChannelPermutation(candidates []int, channelWeights map[int]int, seedKey string) []int {
	if len(candidates) <= 1 || len(channelWeights) == 0 {
		out := make([]int, len(candidates))
		copy(out, candidates)
		return out
	}
	hasPositiveWeight := false
	for _, id := range candidates {
		if channelWeights[id] > 0 {
			hasPositiveWeight = true
			break
		}
	}
	if !hasPositiveWeight {
		out := make([]int, len(candidates))
		copy(out, candidates)
		return out
	}
	remaining := make([]int, len(candidates))
	copy(remaining, candidates)
	out := make([]int, 0, len(candidates))
	step := 0
	for len(remaining) > 1 {
		totalWeight := 0
		weights := make([]int, len(remaining))
		for i, id := range remaining {
			w := channelWeights[id]
			if w <= 0 {
				w = 1
			}
			weights[i] = w
			totalWeight += w
		}
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s#%d", seedKey, step)))
		pick := int(binary.BigEndian.Uint64(sum[:8]) % uint64(totalWeight))
		chosenIdx := 0
		for i, w := range weights {
			pick -= w
			if pick < 0 {
				chosenIdx = i
				break
			}
		}
		out = append(out, remaining[chosenIdx])
		remaining = append(remaining[:chosenIdx], remaining[chosenIdx+1:]...)
		step++
	}
	if len(remaining) == 1 {
		out = append(out, remaining[0])
	}
	return out
}

func getRandomSatisfiedChannelWithCostGroup(
	resourcePool string, costGroup string, modelName string, retry int,
	filters []dto.ChannelFilter, configuredOrder []int, requirePricing bool,
) (*Channel, error) {
	if configuredOrder == nil && !requirePricing {
		return GetRandomSatisfiedChannel(costGroup, modelName, retry, filters)
	}
	ordered, channelByID, err := resolveSatisfiedOrderedChannels(costGroup, modelName, filters, configuredOrder, requirePricing)
	if err != nil || len(ordered) == 0 {
		return nil, err
	}
	channelID := configuredChannelForRetry(ordered, retry)
	if channelID == nil {
		return nil, nil
	}
	return channelByID[*channelID], nil
}

func resolveSatisfiedOrderedChannels(
	costGroup string, modelName string,
	filters []dto.ChannelFilter, configuredOrder []int, requirePricing bool,
) ([]int, map[int]*Channel, error) {
	if configuredOrder == nil {
		return nil, nil, fmt.Errorf("intelligent routing order is not configured")
	}
	if len(configuredOrder) == 0 {
		return nil, nil, nil
	}
	channels, err := GetChannelsByIds(configuredOrder)
	if err != nil {
		return nil, nil, err
	}
	channelByID := make(map[int]*Channel, len(channels))
	for _, channel := range channels {
		channelByID[channel.Id] = channel
	}
	candidates := make([]int, 0, len(configuredOrder))
	for _, channelID := range configuredOrder {
		channel := channelByID[channelID]
		if channel == nil || channel.Status != common.ChannelStatusEnabled {
			continue
		}
		if requirePricing {
			if _, eligible, err := GetPreferredPricingGroupForChannelModel(channelID, modelName); err != nil {
				return nil, nil, err
			} else if !eligible {
				continue
			}
		} else if !channelServesModel(channelID, modelName) {
			continue
		}
		if allowed, _ := ChannelSatisfiesFilters(channel, modelName, filters); !allowed {
			continue
		}
		candidates = append(candidates, channelID)
	}
	ordered := configuredChannelOrderIndex(configuredOrder, candidates)
	return ordered, channelByID, nil
}

func configuredChannelForRetry(ordered []int, retry int) *int {
	if retry < 0 || retry >= len(ordered) {
		return nil
	}
	return &ordered[retry]
}

func configuredChannelOrderIndex(configuredOrder []int, candidates []int) []int {
	candidateSet := make(map[int]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidateSet[candidate] = struct{}{}
	}
	ordered := make([]int, 0, len(candidates))
	for _, channelID := range configuredOrder {
		if _, ok := candidateSet[channelID]; ok {
			ordered = append(ordered, channelID)
			delete(candidateSet, channelID)
		}
	}
	return ordered
}

func channelServesModel(channelID int, modelName string) bool {
	modelNames := []string{modelName}
	if normalizedModel := ratio_setting.RoutingMatchModelName(modelName); normalizedModel != modelName {
		modelNames = append(modelNames, normalizedModel)
	}
	var count int64
	err := DB.Model(&Ability{}).
		Where("model IN ? and channel_id = ? and enabled = ?", modelNames, channelID, true).
		Count(&count).Error
	return err == nil && count > 0
}

func CacheGetChannel(id int) (*Channel, error) {
	if !common.MemoryCacheEnabled {
		return GetChannelById(id, true)
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("channel #%d no longer exists", id)
	}
	return c, nil
}

func CacheGetChannelInfo(id int) (*ChannelInfo, error) {
	if !common.MemoryCacheEnabled {
		channel, err := GetChannelById(id, true)
		if err != nil {
			return nil, err
		}
		return &channel.ChannelInfo, nil
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("channel #%d no longer exists", id)
	}
	return &c.ChannelInfo, nil
}

func CacheUpdateChannelStatus(id int, status int) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	defer channelSyncLock.Unlock()
	if channel, ok := channelsIDM[id]; ok {
		channel.Status = status
	}
	if status != common.ChannelStatusEnabled {
		// delete the channel from group2model2channels
		for group, model2channels := range group2model2channels {
			for model, channels := range model2channels {
				for i, channelId := range channels {
					if channelId == id {
						// remove the channel from the slice
						group2model2channels[group][model] = append(channels[:i], channels[i+1:]...)
						break
					}
				}
			}
		}
	}
}

func CacheUpdateChannel(channel *Channel) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	if channel == nil {
		channelSyncLock.Unlock()
		return
	}

	if channelsIDM == nil {
		channelsIDM = make(map[int]*Channel)
	}
	if oldChannel, ok := channelsIDM[channel.Id]; ok {
		logger.LogDebug(nil, "CacheUpdateChannel before: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, oldChannel.ChannelInfo.MultiKeyPollingIndex)
	}
	channelsIDM[channel.Id] = channel
	if channel2advancedCustomConfig == nil {
		channel2advancedCustomConfig = make(map[int]*kitdto.AdvancedCustomConfig)
	}
	delete(channel2advancedCustomConfig, channel.Id)
	if channel.Type == constant.ChannelTypeAdvancedCustom {
		if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
			channel2advancedCustomConfig[channel.Id] = config
		}
	}
	logger.LogDebug(nil, "CacheUpdateChannel after: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, channel.ChannelInfo.MultiKeyPollingIndex)
	// Lock ordering: do NOT hold channelSyncLock while calling
	// InvalidatePricingCache. GetPricing acquires updatePricingLock first and then
	// channelSyncLock.RLock (via loadPricingAdvancedCustomConfigs); acquiring
	// updatePricingLock while holding channelSyncLock would be an AB-BA deadlock.
	channelSyncLock.Unlock()
	InvalidatePricingCache()
}
