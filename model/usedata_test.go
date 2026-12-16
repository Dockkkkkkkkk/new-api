package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSaveQuotaDataCacheRequeuesFailedWritesAndDeduplicatesReplay(t *testing.T) {
	origDB := DB
	origCache := CacheQuotaData
	t.Cleanup(func() {
		DB = origDB
		CacheQuotaDataLock.Lock()
		CacheQuotaData = origCache
		CacheQuotaDataLock.Unlock()
	})

	CacheQuotaDataLock.Lock()
	CacheQuotaData = make(map[string]*QuotaData)
	CacheQuotaDataLock.Unlock()

	// 1. DB unavailable (table missing / nil DB) -> increments must stay re-queued, never lost.
	DB = nil
	LogQuotaData(QuotaDataLogParams{
		UserID:          7,
		Username:        "alice",
		ModelName:       "gpt-5.4",
		Quota:           1500,
		CreatedAt:       1700000123,
		TokenUsed:       420,
		CacheReadTokens: 80,
		UseGroup:        "Pro",
		TokenID:         5,
		ChannelID:       78,
		NodeName:        "gw-1",
	})
	SaveQuotaDataCache()

	CacheQuotaDataLock.Lock()
	require.Len(t, CacheQuotaData, 1, "failed flush must re-queue buffered quota increment")
	CacheQuotaDataLock.Unlock()

	// 2. Concurrent increment arrives before DB recovers; both must merge cleanly without loss.
	LogQuotaData(QuotaDataLogParams{
		UserID:          7,
		Username:        "alice",
		ModelName:       "gpt-5.4",
		Quota:           500,
		CreatedAt:       1700000456, // same hour bucket
		TokenUsed:       180,
		CacheReadTokens: 20,
		UseGroup:        "Pro",
		TokenID:         5,
		ChannelID:       78,
		NodeName:        "gw-1",
	})

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&QuotaData{}))
	DB = db

	SaveQuotaDataCache()

	CacheQuotaDataLock.Lock()
	require.Empty(t, CacheQuotaData)
	CacheQuotaDataLock.Unlock()

	var rows []QuotaData
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, 2, rows[0].Count)
	require.Equal(t, 2000, rows[0].Quota)
	require.Equal(t, 600, rows[0].TokenUsed)
	require.Equal(t, int64(100), rows[0].CacheReadTokens)
}
