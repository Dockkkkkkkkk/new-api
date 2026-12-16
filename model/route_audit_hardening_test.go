package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openRouteAuditTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "-"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// R01: InitChannelCacheWithError must initialize groups absent from abilities
// without panicking, and must preserve the last good snapshot if a DB read fails.
func TestInitChannelCachePreservesSnapshotOnDBErrorAndInitializesMissingGroups(t *testing.T) {
	oldDB := DB
	oldMemCache := common.MemoryCacheEnabled
	DB = openRouteAuditTestDB(t)
	common.MemoryCacheEnabled = true
	t.Cleanup(func() {
		DB = oldDB
		common.MemoryCacheEnabled = oldMemCache
		ResetChannelCacheHealth()
	})

	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}))
	ch := Channel{
		Type:   constant.ChannelTypeOpenAI,
		Key:    "sk-test-r01",
		Status: common.ChannelStatusEnabled,
		Name:   "r01-channel",
		Group:  "group-without-ability",
		Models: "gpt-r01-test",
	}
	require.NoError(t, DB.Create(&ch).Error)

	// No Ability rows exist for "group-without-ability"; previously this panicked
	// with assignment to entry in nil map.
	require.NoError(t, InitChannelCacheWithError())
	assert.Empty(t, GetChannelCacheLastError())

	got, err := GetRandomSatisfiedChannel("group-without-ability", "gpt-r01-test", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, ch.Id, got.Id)

	// Simulate transient DB failure by dropping the channels table.
	require.NoError(t, DB.Exec("DROP TABLE channels").Error)
	err = InitChannelCacheWithError()
	require.Error(t, err)
	assert.NotEmpty(t, GetChannelCacheLastError())

	// Last-known-good snapshot must remain intact.
	gotAfterFail, err := GetRandomSatisfiedChannel("group-without-ability", "gpt-r01-test", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, gotAfterFail)
	assert.Equal(t, ch.Id, gotAfterFail.Id)
}

// R02: FixAbility must read channels before deleting abilities and rebuild
// atomically so a read failure never leaves abilities truncated.
func TestFixAbilityReadsChannelsBeforeDeleteAndRollsBackOnError(t *testing.T) {
	oldDB := DB
	oldMemCache := common.MemoryCacheEnabled
	DB = openRouteAuditTestDB(t)
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		DB = oldDB
		common.MemoryCacheEnabled = oldMemCache
	})

	require.NoError(t, DB.AutoMigrate(&Channel{}, &Ability{}))
	ch := Channel{
		Type:   constant.ChannelTypeOpenAI,
		Key:    "sk-test-r02",
		Status: common.ChannelStatusEnabled,
		Name:   "r02-channel",
		Group:  "default",
		Models: "gpt-r02-a,gpt-r02-b",
	}
	require.NoError(t, DB.Create(&ch).Error)

	success, fail, err := FixAbility()
	require.NoError(t, err)
	assert.Equal(t, 1, success)
	assert.Equal(t, 0, fail)

	var count int64
	require.NoError(t, DB.Model(&Ability{}).Count(&count).Error)
	assert.EqualValues(t, 2, count)

	// Drop channels table to simulate a channel read failure; abilities must NOT be wiped.
	require.NoError(t, DB.Exec("DROP TABLE channels").Error)
	_, _, err = FixAbility()
	require.Error(t, err)

	require.NoError(t, DB.Model(&Ability{}).Count(&count).Error)
	assert.EqualValues(t, 2, count, "failed channel read must not truncate existing abilities")
}

// R03: UpdateOption must check DB persistence errors before mutating OptionMap.
func TestUpdateOptionFailsClosedWithoutMutatingOptionMapOnDBError(t *testing.T) {
	oldDB := DB
	oldOptionMap := common.OptionMap
	DB = openRouteAuditTestDB(t)
	t.Cleanup(func() {
		DB = oldDB
		common.OptionMapRWMutex.Lock()
		common.OptionMap = oldOptionMap
		common.OptionMapRWMutex.Unlock()
	})

	// Do NOT migrate Option table so DB writes fail.
	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{"Notice": "original-notice"}
	common.OptionMapRWMutex.Unlock()

	err := UpdateOption("Notice", "mutated-notice")
	require.Error(t, err)

	common.OptionMapRWMutex.RLock()
	got := common.OptionMap["Notice"]
	common.OptionMapRWMutex.RUnlock()
	assert.Equal(t, "original-notice", got)
}

// R04: FlushBatchUpdates must re-queue failed deltas on DB errors and flush
// cleanly on recovery / shutdown.
func TestFlushBatchUpdatesRequeuesFailedDeltasAndFlushesCleanly(t *testing.T) {
	oldDB := DB
	oldRedis := common.RedisEnabled
	brokenDB := openRouteAuditTestDB(t)
	DB = brokenDB
	common.RedisEnabled = false
	t.Cleanup(func() {
		DB = oldDB
		common.RedisEnabled = oldRedis
		for i := range BatchUpdateTypeCount {
			batchUpdateLocks[i].Lock()
			batchUpdateStores[i] = make(map[int]int)
			batchUpdateLocks[i].Unlock()
		}
	})

	for i := range BatchUpdateTypeCount {
		batchUpdateLocks[i].Lock()
		batchUpdateStores[i] = make(map[int]int)
		batchUpdateLocks[i].Unlock()
	}

	// Queue deltas while tables do not exist yet -> flush fails and must re-queue.
	addNewRecord(BatchUpdateTypeTokenQuota, 1, 50)
	addNewRecord(BatchUpdateTypeChannelUsedQuota, 1, 120)
	addNewRecord(BatchUpdateTypeUserQuota, 1, -120)
	addNewRecord(BatchUpdateTypeUsedQuota, 1, 120)
	addNewRecord(BatchUpdateTypeRequestCount, 1, 3)

	FlushBatchUpdates()

	batchUpdateLocks[BatchUpdateTypeTokenQuota].Lock()
	tokenPending := batchUpdateStores[BatchUpdateTypeTokenQuota][1]
	batchUpdateLocks[BatchUpdateTypeTokenQuota].Unlock()
	assert.Equal(t, 50, tokenPending, "failed token delta must be re-queued")

	batchUpdateLocks[BatchUpdateTypeChannelUsedQuota].Lock()
	channelPending := batchUpdateStores[BatchUpdateTypeChannelUsedQuota][1]
	batchUpdateLocks[BatchUpdateTypeChannelUsedQuota].Unlock()
	assert.Equal(t, 120, channelPending, "failed channel delta must be re-queued")

	batchUpdateLocks[BatchUpdateTypeUserQuota].Lock()
	userPending := batchUpdateStores[BatchUpdateTypeUserQuota][1]
	batchUpdateLocks[BatchUpdateTypeUserQuota].Unlock()
	assert.Equal(t, -120, userPending, "failed user quota delta must be re-queued")

	// Migrate tables + seed rows, then flush again -> must apply and drain stores.
	require.NoError(t, DB.AutoMigrate(&Token{}, &Channel{}, &User{}))
	require.NoError(t, DB.Create(&Token{Id: 1, UserId: 1, Key: "tok-r04-key-1234567890", Name: "r04-tok", RemainQuota: 100}).Error)
	require.NoError(t, DB.Create(&Channel{Id: 1, Name: "r04-ch", Key: "sk-r04", Type: constant.ChannelTypeOpenAI, UsedQuota: 10}).Error)
	require.NoError(t, DB.Create(&User{Id: 1, Username: "r04user", Password: "hashedpassword123", Quota: 500, UsedQuota: 20, RequestCount: 1}).Error)

	FlushBatchUpdates()

	var tok Token
	require.NoError(t, DB.First(&tok, 1).Error)
	assert.Equal(t, 150, tok.RemainQuota)

	var ch Channel
	require.NoError(t, DB.First(&ch, 1).Error)
	assert.EqualValues(t, 130, ch.UsedQuota)

	var usr User
	require.NoError(t, DB.First(&usr, 1).Error)
	assert.Equal(t, 380, usr.Quota)
	assert.Equal(t, 140, usr.UsedQuota)
	assert.Equal(t, 4, usr.RequestCount)
}
