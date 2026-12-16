package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// openModelCallCapabilityDB opens one supported dialect and migrates only the
// capability table. SQLite always runs; MySQL and PostgreSQL run when the suite
// provides TEST_MYSQL_DSN / TEST_POSTGRES_DSN.
func openModelCallCapabilityDB(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	var dialector gorm.Dialector
	switch dialect {
	case "sqlite":
		dialector = sqlite.Open(filepath.Join(t.TempDir(), "model_call_capability.db"))
	case "mysql":
		dsn := strings.TrimSpace(os.Getenv("TEST_MYSQL_DSN"))
		if dsn == "" {
			t.Skip("TEST_MYSQL_DSN is not configured")
		}
		dialector = mysql.Open(dsn)
	case "postgres":
		dsn := strings.TrimSpace(os.Getenv("TEST_POSTGRES_DSN"))
		if dsn == "" {
			t.Skip("TEST_POSTGRES_DSN is not configured")
		}
		dialector = postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
	default:
		t.Fatalf("unknown dialect %q", dialect)
	}

	db, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

	require.NoError(t, db.AutoMigrate(&ModelCallCapability{}))
	// Startup runs AutoMigrate every boot, so a second run must be a no-op.
	require.NoError(t, db.AutoMigrate(&ModelCallCapability{}))
	if db.Migrator().HasTable(&ModelCallCapability{}) {
		require.NoError(t, db.Exec("DELETE FROM model_call_capabilities").Error)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM model_call_capabilities")
		_ = db.Migrator().DropTable("model_call_capabilities")
	})
	return db
}

// TestModelCallCapabilityJSONColumnsRoundTripAcrossDialects covers the
// text-column JSON contract: each custom Value must return a string (PostgreSQL
// simple protocol would encode []byte as bytea), and Scan must accept both the
// []byte and string shapes drivers return.
func TestModelCallCapabilityJSONColumnsRoundTripAcrossDialects(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := openModelCallCapabilityDB(t, dialect)
			previous := DB
			DB = db
			t.Cleanup(func() { DB = previous })

			row := ModelCallCapability{
				ModelName:          "capability-model-a",
				ResourcePool:       "video",
				Kind:               ModelCallCapabilityKindVideo,
				InputModes:         ModelCallCapabilityStringList{"text_to_video", "reference_image"},
				AspectRatios:       ModelCallCapabilityStringList{"16:9", "9:16"},
				Resolutions:        ModelCallCapabilityStringList{"720p", "1080p"},
				DurationMin:        5,
				DurationMax:        10,
				DurationStep:       5,
				FixedDurations:     ModelCallCapabilityIntList{5, 10},
				MaxReferenceImages: 1,
				SupportsFirstFrame: true,
				SupportsAudio:      true,
				RequestContract: ModelCallCapabilityRequestContract{
					"prompt_field": "prompt",
					"mode":         "text_to_video",
				},
				BillingBasis:          ModelCallCapabilityBillingSecond,
				BillingNote:           "billed per generated second",
				ReferenceVideoBilling: ModelCallCapabilityReferenceVideoBillingSeparateReferencePrice,
				Verification: ModelCallCapabilityVerificationList{{
					InputMode:         "text_to_video",
					AspectRatio:       "16:9",
					Resolution:        "720p",
					Status:            ModelCallCapabilityStatusVerified,
					EvidenceRequestID: "req-evidence-1",
					VerifiedAt:        1000,
					Note:              "observed upstream",
				}},
				InternalVendor: "internal-vendor",
				InternalCost:   "0.10",
				Source:         "seed",
				UpdatedBy:      7,
			}
			require.NoError(t, CreateModelCallCapability(&row))
			require.Positive(t, row.ID)

			stored, err := GetModelCallCapabilityById(row.ID)
			require.NoError(t, err)
			require.NotNil(t, stored)
			assert.Equal(t, row.InputModes, stored.InputModes)
			assert.Equal(t, row.AspectRatios, stored.AspectRatios)
			assert.Equal(t, row.Resolutions, stored.Resolutions)
			assert.Equal(t, row.FixedDurations, stored.FixedDurations)
			assert.Equal(t, row.RequestContract, stored.RequestContract)
			assert.Equal(t, row.Verification, stored.Verification)
			assert.Equal(t, row.BillingBasis, stored.BillingBasis)
			assert.Equal(t, "separate_reference_price", stored.ReferenceVideoBilling)
			assert.True(t, stored.SupportsFirstFrame)
			assert.True(t, stored.SupportsAudio)

			// The composite uniqueness contract holds at the database layer: the
			// same model in a different pool is a different capability.
			otherPool := row
			otherPool.ID = 0
			otherPool.ResourcePool = "plan"
			require.NoError(t, CreateModelCallCapability(&otherPool))
			require.NotEqual(t, row.ID, otherPool.ID)

			duplicate := row
			duplicate.ID = 0
			err = CreateModelCallCapability(&duplicate)
			require.ErrorIs(t, err, ErrModelCallCapabilityDuplicate,
				"the (model_name, resource_pool) pair must stay unique")
		})
	}
}

// TestModelCallCapabilityJSONValueScanShapes pins the exact driver-value shapes
// so a driver returning string instead of []byte cannot silently zero the field.
func TestModelCallCapabilityJSONValueScanShapes(t *testing.T) {
	var fromBytes ModelCallCapabilityStringList
	require.NoError(t, fromBytes.Scan([]byte(`["text","image"]`)))
	assert.Equal(t, ModelCallCapabilityStringList{"text", "image"}, fromBytes)

	var fromString ModelCallCapabilityStringList
	require.NoError(t, fromString.Scan(`["video"]`))
	assert.Equal(t, ModelCallCapabilityStringList{"video"}, fromString)

	value, err := fromBytes.Value()
	require.NoError(t, err)
	require.IsType(t, "", value, "Value must return string, never []byte")
	assert.Equal(t, `["text","image"]`, value)

	var empty ModelCallCapabilityStringList
	value, err = empty.Value()
	require.NoError(t, err)
	assert.Equal(t, "[]", value, "an empty list must be a JSON array, not null")

	var durations ModelCallCapabilityIntList
	require.NoError(t, durations.Scan(" [5, 10] "))
	assert.Equal(t, ModelCallCapabilityIntList{5, 10}, durations)

	var contract ModelCallCapabilityRequestContract
	require.NoError(t, contract.Scan([]byte(`{"mode":"image_to_video"}`)))
	assert.Equal(t, "image_to_video", contract["mode"])
	value, err = contract.Value()
	require.NoError(t, err)
	require.IsType(t, "", value)
	assert.JSONEq(t, `{"mode":"image_to_video"}`, value.(string))

	var emptyContract ModelCallCapabilityRequestContract
	value, err = emptyContract.Value()
	require.NoError(t, err)
	assert.Equal(t, "{}", value, "an absent request contract must still be a JSON object")

	var verification ModelCallCapabilityVerificationList
	require.NoError(t, verification.Scan([]byte(`[{"status":"verified","evidence_request_id":"req-1"}]`)))
	require.Len(t, verification, 1)
	assert.Equal(t, ModelCallCapabilityStatusVerified, verification[0].Status)
	assert.Equal(t, "req-1", verification[0].EvidenceRequestID)

	value, err = verification.Value()
	require.NoError(t, err)
	require.IsType(t, "", value)
	assert.Contains(t, value.(string), `"status":"verified"`)
}

// TestModelCallCapabilityReferenceVideoBillingValidation pins the closed enum:
// empty is still valid and reported as unknown, while an unrecognised value must
// fail the static row contract.
func TestModelCallCapabilityReferenceVideoBillingValidation(t *testing.T) {
	validRow := ModelCallCapability{
		ModelName:    "reference-video-billing-model",
		ResourcePool: "video",
		Kind:         ModelCallCapabilityKindVideo,
		InputModes:   ModelCallCapabilityStringList{ModelCallCapabilityInputModeTextToVideo},
		BillingBasis: ModelCallCapabilityBillingSecond,
	}
	for _, value := range []string{
		"",
		ModelCallCapabilityReferenceVideoBillingNone,
		ModelCallCapabilityReferenceVideoBillingAdditiveCeil,
		ModelCallCapabilityReferenceVideoBillingSeparateReferencePrice,
		ModelCallCapabilityReferenceVideoBillingConditionalIO,
		ModelCallCapabilityReferenceVideoBillingUnknown,
	} {
		row := validRow
		row.ReferenceVideoBilling = value
		require.NoError(t, ValidateModelCallCapabilityRow(row), "value %q must validate", value)
	}

	invalid := validRow
	invalid.ReferenceVideoBilling = "per_reference"
	require.ErrorContains(t, ValidateModelCallCapabilityRow(invalid), "reference_video_billing")
}

// TestListModelCallCapabilitiesDerivesFrameSupportInMemory pins the admin-list
// projection: legacy frame booleans are derived from input modes in the returned
// rows only, and an empty reference-video billing mode is reported as unknown
// without being written back.
func TestListModelCallCapabilitiesDerivesFrameSupportInMemory(t *testing.T) {
	db := openModelCallCapabilityDB(t, "sqlite")
	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })

	firstLast := ModelCallCapability{
		ModelName:    "list-frame-model",
		ResourcePool: "video",
		Kind:         ModelCallCapabilityKindVideo,
		InputModes:   ModelCallCapabilityStringList{ModelCallCapabilityInputModeFirstLastFrame},
		// Deliberately stale stored values.
		SupportsFirstFrame: false,
		SupportsLastFrame:  false,
		BillingBasis:       ModelCallCapabilityBillingSecond,
	}
	require.NoError(t, CreateModelCallCapability(&firstLast))

	textOnly := ModelCallCapability{
		ModelName:             "list-text-model",
		ResourcePool:          "video",
		Kind:                  ModelCallCapabilityKindVideo,
		InputModes:            ModelCallCapabilityStringList{ModelCallCapabilityInputModeTextToVideo},
		SupportsFirstFrame:    true,
		SupportsLastFrame:     true,
		BillingBasis:          ModelCallCapabilityBillingSecond,
		ReferenceVideoBilling: ModelCallCapabilityReferenceVideoBillingNone,
	}
	require.NoError(t, CreateModelCallCapability(&textOnly))

	rows, total, err := ListModelCallCapabilities(ModelCallCapabilityListQuery{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	byName := make(map[string]ModelCallCapability, len(rows))
	for _, row := range rows {
		byName[row.ModelName] = row
	}

	firstLastRow := byName[firstLast.ModelName]
	assert.True(t, firstLastRow.SupportsFirstFrame)
	assert.True(t, firstLastRow.SupportsLastFrame)
	assert.Equal(t, ModelCallCapabilityReferenceVideoBillingUnknown, firstLastRow.ReferenceVideoBilling)

	textOnlyRow := byName[textOnly.ModelName]
	assert.False(t, textOnlyRow.SupportsFirstFrame)
	assert.False(t, textOnlyRow.SupportsLastFrame)
	assert.Equal(t, ModelCallCapabilityReferenceVideoBillingNone, textOnlyRow.ReferenceVideoBilling)

	storedFirstLast, err := GetModelCallCapabilityById(firstLast.ID)
	require.NoError(t, err)
	require.NotNil(t, storedFirstLast)
	assert.False(t, storedFirstLast.SupportsFirstFrame, "the list must not persist derived booleans")
	assert.False(t, storedFirstLast.SupportsLastFrame)
	assert.Equal(t, "", storedFirstLast.ReferenceVideoBilling, "an empty billing mode stays empty in the database")

	storedTextOnly, err := GetModelCallCapabilityById(textOnly.ID)
	require.NoError(t, err)
	require.NotNil(t, storedTextOnly)
	assert.True(t, storedTextOnly.SupportsFirstFrame)
	assert.True(t, storedTextOnly.SupportsLastFrame)
}

// TestModelCallCapabilitySeedRowsValidate pins the compiled seed's shape: every
// row must satisfy the same static contract the startup seed enforces, including
// the closed input-mode enum and verification evidence rules.
func TestModelCallCapabilitySeedRowsValidate(t *testing.T) {
	rows, err := LoadModelCallCapabilitySeed()
	require.NoError(t, err)
	require.Len(t, rows, 116, "the compiled seed is the reviewed 116-row dataset (75 API IDs + 41 display names)")

	// Only the six wan3.0 per-second API IDs and their six TA Wan display names
	// accept a -1 (automatic) duration in the supplyvideo plugin. The PAI branch
	// never sets autoSeconds, so the wan3-*-second-* / Wan 3.0 * PAI rows must stay false.
	autoDurationModels := map[string]struct{}{
		"wan3.0-video-480p":        {},
		"wan3.0-video-720p":        {},
		"wan3.0-video-1080p":       {},
		"wan3.0-video-prime-480p":  {},
		"wan3.0-video-prime-720p":  {},
		"wan3.0-video-prime-1080p": {},
		"Wan 3.0 Standard 480P":    {},
		"Wan 3.0 Standard 720P":    {},
		"Wan 3.0 Standard 1080P":   {},
		"Wan 3.0 Prime 480P":       {},
		"Wan 3.0 Prime 720P":       {},
		"Wan 3.0 Prime 1080P":      {},
	}
	autoDurationCount := 0
	for index := range rows {
		row := rows[index]
		require.NoError(t, ValidateModelCallCapabilityRow(row),
			"seed row %d (%q) must validate", index, row.ModelName)
		require.GreaterOrEqual(t, row.MaxReferenceAudios, 0,
			"seed row %d (%q) must not carry a negative reference-audio limit", index, row.ModelName)
		if row.Kind == ModelCallCapabilityKindImage {
			assert.Zero(t, row.MaxReferenceAudios, "image row %q has no reference audio", row.ModelName)
			assert.False(t, row.SupportsAutoDuration, "image row %q has no duration choice", row.ModelName)
		}
		_, expectedAutoDuration := autoDurationModels[row.ModelName]
		assert.Equal(t, expectedAutoDuration, row.SupportsAutoDuration,
			"seed row %d (%q) supports_auto_duration must match the plugin's autoSeconds support",
			index, row.ModelName)
		if row.SupportsAutoDuration {
			autoDurationCount++
		}
		// The controller prunes verification that no longer fits the declared
		// spec, so a consistent seed must never lose evidence on import.
		for entryIndex, entry := range row.Verification {
			assert.Contains(t, []string(row.InputModes), entry.InputMode,
				"seed row %q verification[%d] input_mode must be declared", row.ModelName, entryIndex)
			if entry.AspectRatio != "" {
				assert.Contains(t, []string(row.AspectRatios), entry.AspectRatio,
					"seed row %q verification[%d] aspect_ratio must be declared", row.ModelName, entryIndex)
			}
			if entry.Resolution != "" {
				assert.Contains(t, []string(row.Resolutions), entry.Resolution,
					"seed row %q verification[%d] resolution must be declared", row.ModelName, entryIndex)
			}
		}
	}
	assert.Equal(t, 12, autoDurationCount, "only the twelve TA wan3.0 API IDs and display models support automatic duration")
	assert.Equal(t, 104, len(rows)-autoDurationCount)

	// Pin representative reference-audio limits taken from the plugin's family
	// profiles, including the 2.5/fast/plain Seedance distinction.
	byName := make(map[string]ModelCallCapability, len(rows))
	for _, row := range rows {
		byName[row.ModelName] = row
	}
	for name, want := range map[string]int{
		"wan3.0-video-720p":              5,
		"wan3-720p-second-1":             5,
		"seedance2.5-720p-second-1":      10,
		"seedance2-fast-720p-second-1":   5,
		"seedance2-720p-second-1":        3,
		"happyhorse1.1-720p-second":      0,
		"grok-video1.5-720p-second":      0,
		"kling4-720p-second-with-video":  0,
		"MiniMax-H3-Max-480p":            0,
		"muse-video-720p":                0,
		"gemini-omni-1.1-flash-720p-10s": 0,
		"Nano Banana 2.1 1K":             0,
	} {
		row, ok := byName[name]
		require.True(t, ok, "seed must contain %q", name)
		assert.Equal(t, want, row.MaxReferenceAudios, "reference-audio limit for %q", name)
	}
}

// TestModelCallCapabilitySeedInstallAtomicity covers the startup seed contract:
// an empty table is seeded in one transaction, a non-empty table is skipped, and
// a single invalid or failing row leaves the table untouched.
func TestModelCallCapabilitySeedInstallAtomicity(t *testing.T) {
	db := openModelCallCapabilityDB(t, "sqlite")
	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })

	rows, err := LoadModelCallCapabilitySeed()
	require.NoError(t, err)
	require.Len(t, rows, 116)

	created, err := SeedModelCallCapabilitiesIfEmpty()
	require.NoError(t, err)
	assert.Equal(t, 116, created)
	assert.EqualValues(t, 116, countModelCallCapabilityRows(t, db))

	// A second boot must not duplicate or overwrite operator edits.
	created, err = SeedModelCallCapabilitiesIfEmpty()
	require.NoError(t, err)
	assert.Zero(t, created)
	assert.EqualValues(t, 116, countModelCallCapabilityRows(t, db))

	validRow := ModelCallCapability{
		ModelName:    "seed-valid-row",
		ResourcePool: "video",
		Kind:         ModelCallCapabilityKindVideo,
		InputModes:   ModelCallCapabilityStringList{ModelCallCapabilityInputModeTextToVideo},
		DurationMin:  1,
		DurationMax:  5,
		BillingBasis: ModelCallCapabilityBillingSecond,
		Verification: ModelCallCapabilityVerificationList{{
			InputMode: ModelCallCapabilityInputModeTextToVideo,
			Status:    ModelCallCapabilityStatusDeclared,
		}},
	}

	// One invalid row rejects the whole batch before the transaction, so not even
	// the valid neighbour is written.
	require.NoError(t, db.Exec("DELETE FROM model_call_capabilities").Error)
	invalidRow := validRow
	invalidRow.ModelName = "seed-invalid-row"
	invalidRow.BillingBasis = "bogus"
	created, err = installModelCallCapabilitySeed(db, []ModelCallCapability{validRow, invalidRow})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "billing_basis")
	assert.Zero(t, created)
	assert.Zero(t, countModelCallCapabilityRows(t, db), "an invalid batch must not write a partial table")

	// Two statically valid rows that collide on the database unique key prove the
	// insert really runs in a transaction: the first row must be rolled back too.
	require.NoError(t, db.Exec("DELETE FROM model_call_capabilities").Error)
	duplicate := validRow
	created, err = installModelCallCapabilitySeed(db, []ModelCallCapability{validRow, duplicate})
	require.Error(t, err)
	assert.Zero(t, created)
	assert.Zero(t, countModelCallCapabilityRows(t, db), "a failed batch must roll back every row")

	// A pre-existing row makes the seed a no-op before validation runs, so even
	// an invalid compiled seed cannot disturb an operator-managed table.
	require.NoError(t, CreateModelCallCapability(&validRow))
	countBefore := countModelCallCapabilityRows(t, db)
	created, err = installModelCallCapabilitySeed(db, []ModelCallCapability{invalidRow})
	require.NoError(t, err)
	assert.Zero(t, created)
	assert.Equal(t, countBefore, countModelCallCapabilityRows(t, db))
}

func countModelCallCapabilityRows(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&ModelCallCapability{}).Count(&count).Error)
	return count
}

func TestSyncModelCallCapabilitiesFromSeedInsertsMissingAndPreservesOperatorAndVerifiedRows(t *testing.T) {
	db := openModelCallCapabilityDB(t, "sqlite")
	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })

	// 1. Seed initial 116 rows, then simulate an older DB missing the 6 Wan 3.0 Standard/Prime rows,
	// having an outdated Kling 4.0 720P row (with one verified entry), and having one operator-edited row.
	created, err := SeedModelCallCapabilitiesIfEmpty()
	require.NoError(t, err)
	require.Equal(t, 116, created)

	require.NoError(t, db.Where("model_name LIKE ?", "Wan 3.0 Standard%").Or("model_name LIKE ?", "Wan 3.0 Prime%").Delete(&ModelCallCapability{}).Error)
	assert.EqualValues(t, 110, countModelCallCapabilityRows(t, db))

	kling, err := GetModelCallCapabilityByPair("Kling 4.0 720P", "video")
	require.NoError(t, err)
	require.NotNil(t, kling)
	kling.InputModes = ModelCallCapabilityStringList{ModelCallCapabilityInputModeTextToVideo, ModelCallCapabilityInputModeFirstFrame}
	kling.MaxReferenceVideos = 0
	kling.Verification = ModelCallCapabilityVerificationList{{
		InputMode:         ModelCallCapabilityInputModeTextToVideo,
		AspectRatio:       "16:9",
		Resolution:        "720p",
		Status:            ModelCallCapabilityStatusVerified,
		EvidenceRequestID: "req_verified_kling_01",
		VerifiedAt:        1700000000,
	}}
	require.NoError(t, db.Save(kling).Error)

	operatorRow, err := GetModelCallCapabilityByPair("Seedance 2.0 720P", "video")
	require.NoError(t, err)
	require.NotNil(t, operatorRow)
	operatorRow.DurationMax = 12
	operatorRow.UpdatedBy = 42
	operatorRow.Source = "manual"
	require.NoError(t, db.Save(operatorRow).Error)

	// 2. Reconcile from seed: 6 missing Wan rows created, 1 outdated Kling row updated, operator row untouched!
	syncCreated, syncUpdated, err := SyncModelCallCapabilitiesFromSeed()
	require.NoError(t, err)
	assert.Equal(t, 6, syncCreated)
	assert.Equal(t, 1, syncUpdated)
	assert.EqualValues(t, 116, countModelCallCapabilityRows(t, db))

	klingAfter, err := GetModelCallCapabilityByPair("Kling 4.0 720P", "video")
	require.NoError(t, err)
	require.NotNil(t, klingAfter)
	assert.Contains(t, []string(klingAfter.InputModes), ModelCallCapabilityInputModeReferenceVideo)
	assert.Equal(t, 5, klingAfter.MaxReferenceVideos)
	assert.True(t, klingAfter.hasVerificationStatus(ModelCallCapabilityStatusVerified), "verified evidence must be preserved")

	operatorAfter, err := GetModelCallCapabilityByPair("Seedance 2.0 720P", "video")
	require.NoError(t, err)
	require.NotNil(t, operatorAfter)
	assert.Equal(t, 12, operatorAfter.DurationMax, "operator-edited row must not be overwritten")

	// 3. Second sync is an exact idempotent no-op.
	syncCreated2, syncUpdated2, err := SyncModelCallCapabilitiesFromSeed()
	require.NoError(t, err)
	assert.Zero(t, syncCreated2)
	assert.Zero(t, syncUpdated2)
}
