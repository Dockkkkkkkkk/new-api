package model

import (
	"bytes"
	"database/sql/driver"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// ModelCallCapabilityKindVideo and ModelCallCapabilityKindImage are the only
// media kinds a capability row may describe. Text and audio pools keep the
// minimal "unknown" capability entry the catalog renders, because those pools
// have no call-capability metadata.
const (
	ModelCallCapabilityKindVideo = "video"
	ModelCallCapabilityKindImage = "image"
)

// Verification statuses. "unknown" is what the catalog publishes for a model
// that has no capability row at all, and what an empty verification entry
// normalizes to.
const (
	ModelCallCapabilityStatusVerified = "verified"
	ModelCallCapabilityStatusDeclared = "declared"
	ModelCallCapabilityStatusUnknown  = "unknown"
)

// Billing bases a capability row may advertise.
const (
	ModelCallCapabilityBillingSecond     = "billing_second"
	ModelCallCapabilityBillingPerRequest = "per_request"
	ModelCallCapabilityBillingPerImage   = "per_image"
	ModelCallCapabilityBillingToken      = "token"
)

// Input modes a media capability row may declare. They are a closed enum: the
// platform maps each value to one calling convention, so an unrecognised string
// would advertise a call the gateway cannot promise.
const (
	ModelCallCapabilityInputModeTextToVideo    = "text_to_video"
	ModelCallCapabilityInputModeFirstFrame     = "first_frame"
	ModelCallCapabilityInputModeLastFrame      = "last_frame"
	ModelCallCapabilityInputModeReferenceImage = "reference_image"
	ModelCallCapabilityInputModeReferenceVideo = "reference_video"
	ModelCallCapabilityInputModeFirstLastFrame = "first_last_frame"
	ModelCallCapabilityInputModeTextToImage    = "text_to_image"
	ModelCallCapabilityInputModeImageEdit      = "image_edit"
	ModelCallCapabilityInputModeVideoEdit      = "video_edit"
)

// modelCallCapabilityInputModes is the exact enum order; membership is checked
// case-sensitively because the platform matches the literal wire value.
var modelCallCapabilityInputModes = []string{
	ModelCallCapabilityInputModeTextToVideo,
	ModelCallCapabilityInputModeFirstFrame,
	ModelCallCapabilityInputModeLastFrame,
	ModelCallCapabilityInputModeReferenceImage,
	ModelCallCapabilityInputModeReferenceVideo,
	ModelCallCapabilityInputModeFirstLastFrame,
	ModelCallCapabilityInputModeTextToImage,
	ModelCallCapabilityInputModeImageEdit,
	ModelCallCapabilityInputModeVideoEdit,
}

// Reference-video billing modes describe how a model's reference-video input
// participates in billing. The enum is forwarded to the platform by A3, so an
// empty stored value is reported as "unknown" rather than an empty string.
const (
	ModelCallCapabilityReferenceVideoBillingNone                   = "none"
	ModelCallCapabilityReferenceVideoBillingAdditiveCeil           = "additive_ceil"
	ModelCallCapabilityReferenceVideoBillingSeparateReferencePrice = "separate_reference_price"
	ModelCallCapabilityReferenceVideoBillingConditionalIO          = "conditional_io"
	ModelCallCapabilityReferenceVideoBillingUnknown                = "unknown"
)

var modelCallCapabilityReferenceVideoBillingValues = []string{
	ModelCallCapabilityReferenceVideoBillingNone,
	ModelCallCapabilityReferenceVideoBillingAdditiveCeil,
	ModelCallCapabilityReferenceVideoBillingSeparateReferencePrice,
	ModelCallCapabilityReferenceVideoBillingConditionalIO,
	ModelCallCapabilityReferenceVideoBillingUnknown,
}

// IsModelCallCapabilityReferenceVideoBilling reports whether value belongs to
// the closed reference-video billing enum.
func IsModelCallCapabilityReferenceVideoBilling(value string) bool {
	return slices.Contains(modelCallCapabilityReferenceVideoBillingValues, value)
}

// NormalizeModelCallCapabilityReferenceVideoBilling trims and lowercases the
// value and maps an empty one to "unknown". Membership is still checked by the
// caller, because an unrecognised value must not silently become "unknown" on
// write.
func NormalizeModelCallCapabilityReferenceVideoBilling(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ModelCallCapabilityReferenceVideoBillingUnknown
	}
	return value
}

// IsModelCallCapabilityInputMode reports whether value belongs to the closed
// input-mode enum.
func IsModelCallCapabilityInputMode(value string) bool {
	return slices.Contains(modelCallCapabilityInputModes, value)
}

// ValidateModelCallCapabilityInputModes checks every declared mode and rejects
// duplicates after the caller has canonicalized the values.
func ValidateModelCallCapabilityInputModes(modes []string) error {
	seen := make(map[string]struct{}, len(modes))
	for _, mode := range modes {
		if !IsModelCallCapabilityInputMode(mode) {
			return fmt.Errorf("input_mode %q is not a valid input mode", mode)
		}
		if _, exists := seen[mode]; exists {
			return fmt.Errorf("input_mode %q is listed more than once", mode)
		}
		seen[mode] = struct{}{}
	}
	return nil
}

// DeriveFrameSupportFromInputModes overwrites the legacy first/last frame
// booleans from the declared input modes. The columns stay in the schema for
// compatibility, but input modes are the source of truth for both the admin API
// and the A3 projection.
func (row *ModelCallCapability) DeriveFrameSupportFromInputModes() {
	row.SupportsFirstFrame = slices.Contains(row.InputModes, ModelCallCapabilityInputModeFirstFrame) ||
		slices.Contains(row.InputModes, ModelCallCapabilityInputModeFirstLastFrame)
	row.SupportsLastFrame = slices.Contains(row.InputModes, ModelCallCapabilityInputModeLastFrame) ||
		slices.Contains(row.InputModes, ModelCallCapabilityInputModeFirstLastFrame)
}

// ValidateModelCallCapabilityRow statically validates one capability row.
// Startup seeding uses it so a malformed compiled seed fails before any write.
// It deliberately knows nothing about the live tier configuration (the model
// package must not import setting); the controller enforces that each row's
// kind matches the configured pool.
func ValidateModelCallCapabilityRow(row ModelCallCapability) error {
	if strings.TrimSpace(row.ModelName) == "" {
		return errors.New("model_name is required")
	}
	switch row.ResourcePool {
	case "video", "image", "plan":
	default:
		return fmt.Errorf("resource_pool %q must be video, image or plan", row.ResourcePool)
	}
	switch row.Kind {
	case ModelCallCapabilityKindVideo, ModelCallCapabilityKindImage:
	default:
		return errors.New("kind must be video or image")
	}
	switch row.BillingBasis {
	case ModelCallCapabilityBillingSecond, ModelCallCapabilityBillingPerRequest,
		ModelCallCapabilityBillingPerImage, ModelCallCapabilityBillingToken:
	default:
		return errors.New("billing_basis must be billing_second, per_request, per_image or token")
	}
	if row.DurationMin > row.DurationMax {
		return errors.New("duration_min must not exceed duration_max")
	}
	if referenceVideoBilling := NormalizeModelCallCapabilityReferenceVideoBilling(row.ReferenceVideoBilling); !IsModelCallCapabilityReferenceVideoBilling(referenceVideoBilling) {
		return errors.New("reference_video_billing must be none, additive_ceil, separate_reference_price, conditional_io or unknown")
	}
	if err := ValidateModelCallCapabilityInputModes(row.InputModes); err != nil {
		return err
	}
	for index := range row.Verification {
		entry := row.Verification[index]
		switch entry.Status {
		case ModelCallCapabilityStatusVerified:
			if strings.TrimSpace(entry.EvidenceRequestID) == "" {
				return fmt.Errorf("verification[%d] is verified but has no evidence_request_id", index)
			}
		case ModelCallCapabilityStatusDeclared, ModelCallCapabilityStatusUnknown:
		default:
			return fmt.Errorf("verification[%d] status %q must be verified, declared or unknown", index, entry.Status)
		}
		if entry.InputMode == "" {
			return fmt.Errorf("verification[%d].input_mode is required", index)
		}
		if !IsModelCallCapabilityInputMode(entry.InputMode) {
			return fmt.Errorf("verification[%d].input_mode %q is not a valid input mode", index, entry.InputMode)
		}
	}
	return nil
}

// ErrModelCallCapabilityDuplicate reports a create/update that would violate
// the (model_name, resource_pool) uniqueness contract.
var ErrModelCallCapabilityDuplicate = errors.New("model call capability already exists for this model and resource pool")

// ErrModelCallCapabilityNotFound reports a capability row that does not exist.
var ErrModelCallCapabilityNotFound = errors.New("model call capability not found")

// ModelCallCapability is operator-maintained metadata describing how a model
// can be called inside one Harness resource pool.
//
// The JSON array/object columns are stored as TEXT, never as a database-native
// JSON type, so the same schema works on SQLite, MySQL and PostgreSQL. Values
// are written as strings rather than []byte for the same PostgreSQL simple-
// protocol reason documented on Properties.Value.
type ModelCallCapability struct {
	ID           int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	ModelName    string `json:"model_name" gorm:"type:varchar(191);uniqueIndex:idx_model_call_capability_pool_model,priority:1"`
	ResourcePool string `json:"resource_pool" gorm:"type:varchar(64);uniqueIndex:idx_model_call_capability_pool_model,priority:2;index:idx_model_call_capability_resource_pool"`
	Kind         string `json:"kind" gorm:"type:varchar(16);index:idx_model_call_capability_kind"`

	InputModes   ModelCallCapabilityStringList `json:"input_modes" gorm:"type:text"`
	AspectRatios ModelCallCapabilityStringList `json:"aspect_ratios" gorm:"type:text"`
	Resolutions  ModelCallCapabilityStringList `json:"resolutions" gorm:"type:text"`

	DurationMin  int `json:"duration_min"`
	DurationMax  int `json:"duration_max"`
	DurationStep int `json:"duration_step"`

	FixedDurations ModelCallCapabilityIntList `json:"fixed_durations" gorm:"type:text"`

	MaxReferenceImages int `json:"max_reference_images"`
	MaxReferenceVideos int `json:"max_reference_videos"`
	MaxReferenceAudios int `json:"max_reference_audios"`

	SupportsAutoDuration bool `json:"supports_auto_duration"`
	SupportsFirstFrame   bool `json:"supports_first_frame"`
	SupportsLastFrame    bool `json:"supports_last_frame"`
	SupportsAudio        bool `json:"supports_audio"`

	RequestContract ModelCallCapabilityRequestContract `json:"request_contract" gorm:"type:text"`

	BillingBasis string `json:"billing_basis" gorm:"type:varchar(32)"`
	BillingNote  string `json:"billing_note" gorm:"type:text"`

	ReferenceVideoBilling string `json:"reference_video_billing" gorm:"type:varchar(32)"`

	Verification ModelCallCapabilityVerificationList `json:"verification" gorm:"type:text"`

	InternalVendor string `json:"internal_vendor" gorm:"type:varchar(128)"`
	InternalCost   string `json:"internal_cost" gorm:"type:varchar(128)"`
	InternalNote   string `json:"internal_note" gorm:"type:text"`
	Source         string `json:"source" gorm:"type:varchar(64)"`

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
	UpdatedBy int   `json:"updated_by"`
}

func (ModelCallCapability) TableName() string {
	return "model_call_capabilities"
}

// ModelCallCapabilityVerification records one evidence row for a claimed input
// combination. A "verified" row must name the gateway request that demonstrated
// it; the controller enforces that before persisting.
type ModelCallCapabilityVerification struct {
	// The console renders every verification column, so the admin representation
	// keeps empty strings explicit. The A3 projection has its own omission rules.
	InputMode         string `json:"input_mode"`
	AspectRatio       string `json:"aspect_ratio"`
	Resolution        string `json:"resolution"`
	Status            string `json:"status"`
	EvidenceRequestID string `json:"evidence_request_id"`
	VerifiedAt        int64  `json:"verified_at,omitempty"`
	Note              string `json:"note"`
}

type ModelCallCapabilityStringList []string

func (list *ModelCallCapabilityStringList) Scan(value any) error {
	raw := jsonScanBytes(value)
	if len(raw) == 0 {
		*list = nil
		return nil
	}
	return common.Unmarshal(raw, list)
}

func (list ModelCallCapabilityStringList) Value() (driver.Value, error) {
	if list == nil {
		list = ModelCallCapabilityStringList{}
	}
	data, err := common.Marshal(list)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

type ModelCallCapabilityIntList []int

func (list *ModelCallCapabilityIntList) Scan(value any) error {
	raw := jsonScanBytes(value)
	if len(raw) == 0 {
		*list = nil
		return nil
	}
	return common.Unmarshal(raw, list)
}

func (list ModelCallCapabilityIntList) Value() (driver.Value, error) {
	if list == nil {
		list = ModelCallCapabilityIntList{}
	}
	data, err := common.Marshal(list)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

// ModelCallCapabilityRequestContract keeps the opaque provider request shape as
// a JSON object. It is stored as text; an absent contract is written as "{}" so
// the column never holds a scalar or null where an object is expected.
type ModelCallCapabilityRequestContract map[string]any

func (contract *ModelCallCapabilityRequestContract) Scan(value any) error {
	raw := jsonScanBytes(value)
	if len(raw) == 0 {
		*contract = nil
		return nil
	}
	return common.Unmarshal(raw, contract)
}

func (contract ModelCallCapabilityRequestContract) Value() (driver.Value, error) {
	if len(contract) == 0 {
		return "{}", nil
	}
	data, err := common.Marshal(contract)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

type ModelCallCapabilityVerificationList []ModelCallCapabilityVerification

func (list *ModelCallCapabilityVerificationList) Scan(value any) error {
	raw := jsonScanBytes(value)
	if len(raw) == 0 {
		*list = nil
		return nil
	}
	return common.Unmarshal(raw, list)
}

func (list ModelCallCapabilityVerificationList) Value() (driver.Value, error) {
	if list == nil {
		list = ModelCallCapabilityVerificationList{}
	}
	data, err := common.Marshal(list)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

// ModelCallCapabilityListQuery filters the operator-facing capability list.
// Status matches any verification entry with that status; a row with no
// verification entry matches "unknown".
type ModelCallCapabilityListQuery struct {
	Page         int
	PageSize     int
	ResourcePool string
	Kind         string
	Status       string
	Keyword      string
}

// ListModelCallCapabilities returns one page of capability rows, newest first.
func ListModelCallCapabilities(query ModelCallCapabilityListQuery) ([]ModelCallCapability, int64, error) {
	if DB == nil {
		return []ModelCallCapability{}, 0, errors.New("database is not initialized")
	}
	page := query.Page
	if page < 1 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	build := func() *gorm.DB {
		tx := DB.Model(&ModelCallCapability{})
		if resourcePool := strings.TrimSpace(query.ResourcePool); resourcePool != "" {
			tx = tx.Where("resource_pool = ?", resourcePool)
		}
		if kind := strings.ToLower(strings.TrimSpace(query.Kind)); kind != "" {
			tx = tx.Where("kind = ?", kind)
		}
		if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
			pattern := "%" + escapeLikeContains(strings.ToLower(keyword)) + "%"
			tx = tx.Where("LOWER(model_name) LIKE ? ESCAPE '!' OR LOWER(resource_pool) LIKE ? ESCAPE '!'", pattern, pattern)
		}
		return tx
	}

	status := strings.ToLower(strings.TrimSpace(query.Status))
	if status != "" {
		// Status lives inside the verification JSON array. Filtering it in the
		// database would need a JSON-native predicate, which the three supported
		// engines do not share; capability rows are small and admin-only, so
		// filtering in Go keeps pagination exact without a dialect branch.
		var all []ModelCallCapability
		if err := build().Order("id DESC").Find(&all).Error; err != nil {
			return nil, 0, err
		}
		matched := make([]ModelCallCapability, 0, len(all))
		for _, row := range all {
			if row.hasVerificationStatus(status) {
				matched = append(matched, row)
			}
		}
		total := int64(len(matched))
		rows := modelCallCapabilityPage(matched, page, pageSize)
		normalizeModelCallCapabilityListRows(rows)
		return rows, total, nil
	}

	var total int64
	if err := build().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]ModelCallCapability, 0)
	err := build().Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	normalizeModelCallCapabilityListRows(rows)
	return rows, total, nil
}

// normalizeModelCallCapabilityListRows makes the admin list consistent with the
// current contract without writing anything back: frame support is derived from
// input modes, and an empty reference-video billing value is reported as
// "unknown".
func normalizeModelCallCapabilityListRows(rows []ModelCallCapability) {
	for index := range rows {
		rows[index].DeriveFrameSupportFromInputModes()
		rows[index].ReferenceVideoBilling = NormalizeModelCallCapabilityReferenceVideoBilling(rows[index].ReferenceVideoBilling)
	}
}

// hasVerificationStatus reports whether the row claims the given status. A row
// without verification rows is still "unknown" for filtering purposes, matching
// what the catalog publishes for it.
func (row *ModelCallCapability) hasVerificationStatus(status string) bool {
	if len(row.Verification) == 0 {
		return status == ModelCallCapabilityStatusUnknown
	}
	for _, entry := range row.Verification {
		if strings.ToLower(strings.TrimSpace(entry.Status)) == status {
			return true
		}
	}
	return false
}

func modelCallCapabilityPage(rows []ModelCallCapability, page, pageSize int) []ModelCallCapability {
	start := (page - 1) * pageSize
	if start >= len(rows) {
		return []ModelCallCapability{}
	}
	end := start + pageSize
	if end > len(rows) {
		end = len(rows)
	}
	pageRows := make([]ModelCallCapability, 0, end-start)
	pageRows = append(pageRows, rows[start:end]...)
	return pageRows
}

// escapeLikeContains builds an escaped contains-pattern. '!' is used as the
// escape character because a backslash needs different literal quoting on
// MySQL, PostgreSQL and SQLite.
func escapeLikeContains(term string) string {
	replacer := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return replacer.Replace(term)
}

// GetModelCallCapabilityById returns nil when the row does not exist.
func GetModelCallCapabilityById(id int64) (*ModelCallCapability, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	var row ModelCallCapability
	err := DB.First(&row, id).Error
	exists, err := RecordExist(err)
	if err != nil || !exists {
		return nil, err
	}
	return &row, nil
}

// GetModelCallCapabilityByPair returns nil when no row owns the pair.
func GetModelCallCapabilityByPair(modelName, resourcePool string) (*ModelCallCapability, error) {
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	var row ModelCallCapability
	err := DB.Where("model_name = ? AND resource_pool = ?", modelName, resourcePool).First(&row).Error
	exists, err := RecordExist(err)
	if err != nil || !exists {
		return nil, err
	}
	return &row, nil
}

func modelCallCapabilityPairExists(modelName, resourcePool string, excludeID int64) (bool, error) {
	tx := DB.Model(&ModelCallCapability{}).
		Where("model_name = ? AND resource_pool = ?", modelName, resourcePool)
	if excludeID > 0 {
		tx = tx.Where("id <> ?", excludeID)
	}
	var count int64
	if err := tx.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateModelCallCapability inserts a row and classifies a uniqueness race as
// ErrModelCallCapabilityDuplicate instead of returning a driver-specific error.
func CreateModelCallCapability(row *ModelCallCapability) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	exists, err := modelCallCapabilityPairExists(row.ModelName, row.ResourcePool, 0)
	if err != nil {
		return err
	}
	if exists {
		return ErrModelCallCapabilityDuplicate
	}
	now := common.GetTimestamp()
	row.ID = 0
	row.CreatedAt = now
	row.UpdatedAt = now
	if err := DB.Create(row).Error; err != nil {
		if exists, pairErr := modelCallCapabilityPairExists(row.ModelName, row.ResourcePool, 0); pairErr == nil && exists {
			return ErrModelCallCapabilityDuplicate
		}
		return err
	}
	return nil
}

// UpdateModelCallCapability replaces every mutable column of an existing row.
// It refuses to move a row onto another row's (model_name, resource_pool).
func UpdateModelCallCapability(row *ModelCallCapability) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	exists, err := modelCallCapabilityPairExists(row.ModelName, row.ResourcePool, row.ID)
	if err != nil {
		return err
	}
	if exists {
		return ErrModelCallCapabilityDuplicate
	}
	row.UpdatedAt = common.GetTimestamp()
	if err := DB.Save(row).Error; err != nil {
		if exists, pairErr := modelCallCapabilityPairExists(row.ModelName, row.ResourcePool, row.ID); pairErr == nil && exists {
			return ErrModelCallCapabilityDuplicate
		}
		return err
	}
	return nil
}

// DeleteModelCallCapability removes one row.
func DeleteModelCallCapability(id int64) error {
	if DB == nil {
		return errors.New("database is not initialized")
	}
	result := DB.Delete(&ModelCallCapability{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrModelCallCapabilityNotFound
	}
	return nil
}

// UpsertModelCallCapability applies one import item by (model_name,
// resource_pool). A fresh row reports created; an existing row is skipped unless
// overwrite is set, in which case it reports updated. created and skipped are
// mutually exclusive.
func UpsertModelCallCapability(row *ModelCallCapability, overwrite bool) (created bool, skipped bool, err error) {
	existing, err := GetModelCallCapabilityByPair(row.ModelName, row.ResourcePool)
	if err != nil {
		return false, false, err
	}
	if existing != nil {
		if !overwrite {
			return false, true, nil
		}
		row.ID = existing.ID
		row.CreatedAt = existing.CreatedAt
		if err := UpdateModelCallCapability(row); err != nil {
			return false, false, err
		}
		return false, false, nil
	}
	if err := CreateModelCallCapability(row); err != nil {
		if !errors.Is(err, ErrModelCallCapabilityDuplicate) {
			return false, false, err
		}
		// A concurrent insert won the pair. Apply the same overwrite rule as if
		// the row had existed when the import started.
		existing, getErr := GetModelCallCapabilityByPair(row.ModelName, row.ResourcePool)
		if getErr != nil {
			return false, false, getErr
		}
		if existing == nil {
			return false, false, err
		}
		if !overwrite {
			return false, true, nil
		}
		row.ID = existing.ID
		row.CreatedAt = existing.CreatedAt
		if updateErr := UpdateModelCallCapability(row); updateErr != nil {
			return false, false, updateErr
		}
		return false, false, nil
	}
	return true, false, nil
}

// ListModelCallCapabilitiesForCatalog loads every capability row in one query
// so the A3 catalog can index them by pool and model without N+1 reads.
func ListModelCallCapabilitiesForCatalog() ([]ModelCallCapability, error) {
	if DB == nil {
		return []ModelCallCapability{}, nil
	}
	rows := make([]ModelCallCapability, 0)
	err := DB.Order("resource_pool ASC, model_name ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// modelCallCapabilitySeedJSON is compiled into the binary so a release can seed
// capabilities without shipping a mutable file.
//
//go:embed model_call_capability_seed.json
var modelCallCapabilitySeedJSON []byte

// SeedModelCallCapabilitiesIfEmpty installs the compiled seed only when the
// table has no rows. It is intentionally not part of AutoMigrate: a restart
// never overwrites operator edits, and the explicit POST /seed endpoint remains
// available for a deliberate re-import.
//
// Every seed row is validated before the transaction starts, and the rows are
// inserted inside one transaction, so a malformed or failing row can never
// leave a partially seeded table.
func SeedModelCallCapabilitiesIfEmpty() (int, error) {
	if DB == nil {
		return 0, nil
	}
	var count int64
	if err := DB.Model(&ModelCallCapability{}).Count(&count).Error; err != nil {
		return 0, err
	}
	if count > 0 {
		// A non-empty table belongs to the operator; skip before decoding or
		// validating the compiled seed so an edited install never depends on it.
		return 0, nil
	}
	rows, err := LoadModelCallCapabilitySeed()
	if err != nil {
		return 0, err
	}
	return installModelCallCapabilitySeed(DB, rows)
}

// installModelCallCapabilitySeed validates every candidate row, then inserts
// them after re-checking that the table is still empty inside the transaction.
// Validation happens before the transaction, so an invalid row aborts the whole
// batch without writing anything; the transaction then makes a failing insert
// roll back every row.
func installModelCallCapabilitySeed(db *gorm.DB, rows []ModelCallCapability) (int, error) {
	if db == nil {
		return 0, nil
	}
	var count int64
	if err := db.Model(&ModelCallCapability{}).Count(&count).Error; err != nil {
		return 0, err
	}
	if count > 0 {
		return 0, nil
	}
	for index := range rows {
		if err := ValidateModelCallCapabilityRow(rows[index]); err != nil {
			return 0, fmt.Errorf("model call capability seed row %d (%q): %w", index, rows[index].ModelName, err)
		}
	}
	if len(rows) == 0 {
		return 0, nil
	}

	installed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&ModelCallCapability{}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			// Another writer seeded first; rerunning must stay a no-op.
			return nil
		}
		now := common.GetTimestamp()
		for index := range rows {
			rows[index].ID = 0
			rows[index].CreatedAt = now
			rows[index].UpdatedAt = now
		}
		if err := tx.CreateInBatches(&rows, 50).Error; err != nil {
			return err
		}
		installed = true
		return nil
	})
	if err != nil {
		return 0, err
	}
	if !installed {
		return 0, nil
	}
	return len(rows), nil
}

func isSeedManagedCapabilitySource(source string) bool {
	switch strings.TrimSpace(source) {
	case "", "seed", "excel+supplier_doc", "display-migration":
		return true
	default:
		return false
	}
}

func mergeModelCallCapabilityVerification(existing, seed ModelCallCapabilityVerificationList) ModelCallCapabilityVerificationList {
	verifiedByKey := make(map[string]ModelCallCapabilityVerification)
	keyOf := func(v ModelCallCapabilityVerification) string {
		return v.InputMode + "|" + v.AspectRatio + "|" + v.Resolution
	}
	for _, entry := range existing {
		if entry.Status == ModelCallCapabilityStatusVerified && strings.TrimSpace(entry.EvidenceRequestID) != "" {
			verifiedByKey[keyOf(entry)] = entry
		}
	}
	if len(verifiedByKey) == 0 {
		out := make(ModelCallCapabilityVerificationList, len(seed))
		copy(out, seed)
		return out
	}
	merged := make(ModelCallCapabilityVerificationList, 0, len(seed)+len(verifiedByKey))
	seen := make(map[string]struct{}, len(seed))
	for _, entry := range seed {
		k := keyOf(entry)
		seen[k] = struct{}{}
		if verified, ok := verifiedByKey[k]; ok {
			merged = append(merged, verified)
			continue
		}
		merged = append(merged, entry)
	}
	for _, entry := range existing {
		if entry.Status == ModelCallCapabilityStatusVerified && strings.TrimSpace(entry.EvidenceRequestID) != "" {
			k := keyOf(entry)
			if _, ok := seen[k]; !ok {
				merged = append(merged, entry)
			}
		}
	}
	return merged
}

func capabilityStructuralFieldsEqual(a, b ModelCallCapability) bool {
	a.DeriveFrameSupportFromInputModes()
	b.DeriveFrameSupportFromInputModes()
	aRef := NormalizeModelCallCapabilityReferenceVideoBilling(a.ReferenceVideoBilling)
	bRef := NormalizeModelCallCapabilityReferenceVideoBilling(b.ReferenceVideoBilling)
	if a.Kind != b.Kind ||
		a.DurationMin != b.DurationMin ||
		a.DurationMax != b.DurationMax ||
		a.DurationStep != b.DurationStep ||
		a.MaxReferenceImages != b.MaxReferenceImages ||
		a.MaxReferenceVideos != b.MaxReferenceVideos ||
		a.MaxReferenceAudios != b.MaxReferenceAudios ||
		a.SupportsAutoDuration != b.SupportsAutoDuration ||
		a.SupportsFirstFrame != b.SupportsFirstFrame ||
		a.SupportsLastFrame != b.SupportsLastFrame ||
		a.SupportsAudio != b.SupportsAudio ||
		a.BillingBasis != b.BillingBasis ||
		aRef != bRef ||
		!slices.Equal(a.InputModes, b.InputModes) ||
		!slices.Equal(a.AspectRatios, b.AspectRatios) ||
		!slices.Equal(a.Resolutions, b.Resolutions) ||
		!slices.Equal(a.FixedDurations, b.FixedDurations) {
		return false
	}
	aContract, _ := a.RequestContract.Value()
	bContract, _ := b.RequestContract.Value()
	return aContract == bContract
}

// SyncModelCallCapabilitiesFromSeed reconciles a non-empty capability table
// with the compiled seed: missing (model_name, resource_pool) rows are inserted,
// and seed-managed rows whose structural capability contract changed are updated
// while preserving verified evidence and operator-authoredrows (UpdatedBy != 0
// or custom Source).
func SyncModelCallCapabilitiesFromSeed() (int, int, error) {
	if DB == nil {
		return 0, 0, nil
	}
	rows, err := LoadModelCallCapabilitySeed()
	if err != nil {
		return 0, 0, err
	}
	return syncModelCallCapabilitySeed(DB, rows)
}

func syncModelCallCapabilitySeed(db *gorm.DB, rows []ModelCallCapability) (int, int, error) {
	if db == nil || len(rows) == 0 {
		return 0, 0, nil
	}
	for index := range rows {
		if err := ValidateModelCallCapabilityRow(rows[index]); err != nil {
			return 0, 0, fmt.Errorf("model call capability seed row %d (%q): %w", index, rows[index].ModelName, err)
		}
	}

	created := 0
	updated := 0
	err := db.Transaction(func(tx *gorm.DB) error {
		var existingRows []ModelCallCapability
		if err := tx.Find(&existingRows).Error; err != nil {
			return err
		}
		byKey := make(map[string]ModelCallCapability, len(existingRows))
		for _, row := range existingRows {
			byKey[row.ResourcePool+"\x00"+row.ModelName] = row
		}

		now := common.GetTimestamp()
		var toInsert []ModelCallCapability
		for _, seedRow := range rows {
			seedRow.DeriveFrameSupportFromInputModes()
			seedRow.ReferenceVideoBilling = NormalizeModelCallCapabilityReferenceVideoBilling(seedRow.ReferenceVideoBilling)
			key := seedRow.ResourcePool + "\x00" + seedRow.ModelName
			existing, found := byKey[key]
			if !found {
				seedRow.ID = 0
				seedRow.CreatedAt = now
				seedRow.UpdatedAt = now
				toInsert = append(toInsert, seedRow)
				continue
			}
			if existing.UpdatedBy != 0 || !isSeedManagedCapabilitySource(existing.Source) {
				continue
			}
			if capabilityStructuralFieldsEqual(existing, seedRow) {
				continue
			}

			merged := existing
			merged.Kind = seedRow.Kind
			merged.InputModes = seedRow.InputModes
			merged.AspectRatios = seedRow.AspectRatios
			merged.Resolutions = seedRow.Resolutions
			merged.DurationMin = seedRow.DurationMin
			merged.DurationMax = seedRow.DurationMax
			merged.DurationStep = seedRow.DurationStep
			merged.FixedDurations = seedRow.FixedDurations
			merged.MaxReferenceImages = seedRow.MaxReferenceImages
			merged.MaxReferenceVideos = seedRow.MaxReferenceVideos
			merged.MaxReferenceAudios = seedRow.MaxReferenceAudios
			merged.SupportsAutoDuration = seedRow.SupportsAutoDuration
			merged.SupportsFirstFrame = seedRow.SupportsFirstFrame
			merged.SupportsLastFrame = seedRow.SupportsLastFrame
			merged.SupportsAudio = seedRow.SupportsAudio
			merged.RequestContract = seedRow.RequestContract
			merged.BillingBasis = seedRow.BillingBasis
			merged.ReferenceVideoBilling = seedRow.ReferenceVideoBilling
			merged.Verification = mergeModelCallCapabilityVerification(existing.Verification, seedRow.Verification)
			if merged.BillingNote == "" {
				merged.BillingNote = seedRow.BillingNote
			}
			if merged.InternalVendor == "" {
				merged.InternalVendor = seedRow.InternalVendor
			}
			if merged.InternalCost == "" {
				merged.InternalCost = seedRow.InternalCost
			}
			if merged.InternalNote == "" {
				merged.InternalNote = seedRow.InternalNote
			}
			if merged.Source == "" {
				merged.Source = seedRow.Source
			}
			merged.UpdatedAt = now
			if err := tx.Save(&merged).Error; err != nil {
				return err
			}
			updated++
		}
		if len(toInsert) > 0 {
			if err := tx.CreateInBatches(&toInsert, 50).Error; err != nil {
				return err
			}
			created = len(toInsert)
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return created, updated, nil
}

type modelCallCapabilitySeedDocument struct {
	Items []ModelCallCapability `json:"items"`
}

// LoadModelCallCapabilitySeed decodes the embedded seed document. Both a bare
// JSON array and a {"items":[...]} document are accepted because the seed file is
// maintained by hand.
func LoadModelCallCapabilitySeed() ([]ModelCallCapability, error) {
	raw := bytes.TrimSpace(modelCallCapabilitySeedJSON)
	rows := []ModelCallCapability{}
	if len(raw) == 0 {
		return rows, nil
	}
	if raw[0] == '[' {
		if err := common.Unmarshal(raw, &rows); err != nil {
			return nil, fmt.Errorf("parse model call capability seed: %w", err)
		}
	} else {
		var document modelCallCapabilitySeedDocument
		if err := common.Unmarshal(raw, &document); err != nil {
			return nil, fmt.Errorf("parse model call capability seed: %w", err)
		}
		rows = document.Items
	}
	if rows == nil {
		rows = []ModelCallCapability{}
	}
	return rows, nil
}
