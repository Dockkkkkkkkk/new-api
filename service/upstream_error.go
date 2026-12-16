package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	kittypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

const (
	// UpstreamRedirectStatusContextKey and UpstreamRedirectLocationContextKey
	// keep the sanitized redirect facts of a 3xx upstream response on the gin
	// context for request diagnostics. They intentionally hold no headers.
	UpstreamRedirectStatusContextKey   = "upstream_redirect_status"
	UpstreamRedirectLocationContextKey = "upstream_redirect_location"

	// MaxUpstreamErrorBodyBytes bounds how much of an upstream failure body is
	// read for classification; the rest is discarded.
	MaxUpstreamErrorBodyBytes     = 1 << 20
	maxUpstreamErrorLocationBytes = 2048
	maxUpstreamErrorMessageRunes  = 1024
)

var (
	missingTaskFieldPattern    = regexp.MustCompile(`(?i)(?:field\s+)?([a-z][a-z0-9_.-]{0,63})\s+(?:field\s+)?is\s+required`)
	unsupportedTaskSpecPattern = regexp.MustCompile(
		`(?i)not\s+supported|unsupported|do(?:es)?\s+not\s+support|do(?:es)?\s+not\s+accept|supports\s+at\s+most\s+0\s+items|invalid\s+(?:size|resolution|aspect[ _-]?ratio)|(?:size|resolution|aspect[ _-]?ratio)\s+is\s+invalid`,
	)
)

// UpstreamErrorBody is the subset of an upstream error payload used for
// classification. Providers put the code at either error.code or the top level.
type UpstreamErrorBody struct {
	Error    json.RawMessage `json:"error"`
	Code     any             `json:"code"`
	Message  string          `json:"message"`
	Msg      string          `json:"msg"`
	Err      string          `json:"err"`
	ErrorMsg string          `json:"error_msg"`
	Model    string          `json:"model"`
}

// TaskUpstreamFailure is the stable task/video error that an upstream response
// maps to. Details are safe to expose: they never contain credentials or
// unsanitized redirect URLs.
type TaskUpstreamFailure struct {
	Code       string
	StatusCode int
	Message    string
	Details    map[string]any
}

// SanitizeUpstreamLocation reduces an upstream Location header to a
// diagnosable value without exposing credentials: userinfo and the fragment
// are dropped and every query value is masked. Invalid or control-character
// values are discarded rather than echoed.
func SanitizeUpstreamLocation(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxUpstreamErrorLocationBytes || strings.ContainsAny(raw, "\r\n") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parsed.User = nil
	parsed.Fragment = ""
	if parsed.RawQuery != "" {
		values, queryErr := url.ParseQuery(parsed.RawQuery)
		if queryErr != nil {
			parsed.RawQuery = "***"
		} else {
			masked := make(url.Values, len(values))
			for key := range values {
				masked[key] = []string{"***"}
			}
			parsed.RawQuery = masked.Encode()
		}
	}
	result := parsed.String()
	if len(result) > 512 {
		result = result[:512] + "..."
	}
	return result
}

// ParseUpstreamErrorBody extracts the provider code, message, and model from
// common upstream error shapes: {error:{code,message}}, {code,message}, and
// plain message/msg/err members.
func ParseUpstreamErrorBody(body []byte) (code, message, model string) {
	if len(body) == 0 {
		return "", "", ""
	}
	var payload UpstreamErrorBody
	if err := common.Unmarshal(body, &payload); err != nil {
		return "", "", ""
	}
	model = strings.TrimSpace(payload.Model)
	if len(payload.Error) > 0 {
		switch common.GetJsonType(payload.Error) {
		case "object":
			var openAIError kittypes.OpenAIError
			if err := common.Unmarshal(payload.Error, &openAIError); err == nil {
				code = upstreamCodeString(openAIError.Code)
				message = strings.TrimSpace(openAIError.Message)
			}
			// Some providers attach the rejected model inside the error object
			// instead of at the top level.
			var errorEnvelope struct {
				Model string `json:"model"`
			}
			if err := common.Unmarshal(payload.Error, &errorEnvelope); err == nil && strings.TrimSpace(errorEnvelope.Model) != "" {
				model = strings.TrimSpace(errorEnvelope.Model)
			}
		case "string":
			var text string
			if err := common.Unmarshal(payload.Error, &text); err == nil {
				message = strings.TrimSpace(text)
			}
		}
	}
	if code == "" {
		code = upstreamCodeString(payload.Code)
	}
	if message == "" {
		message = firstNonEmpty(payload.Message, payload.Msg, payload.Err, payload.ErrorMsg)
	}
	return code, truncateUpstreamMessage(message), model
}

// ClassifyTaskUpstreamFailure maps a non-2xx upstream task/video response to a
// stable error code. HTTP status behavior is preserved except for redirects,
// which become 502 because the gateway must never hand a client an upstream
// Location to follow.
func ClassifyTaskUpstreamFailure(status int, header http.Header, body []byte, model string) TaskUpstreamFailure {
	location := ""
	if header != nil {
		location = SanitizeUpstreamLocation(header.Get("Location"))
	}
	upstreamCode, upstreamMessage, upstreamModel := ParseUpstreamErrorBody(body)
	if upstreamModel != "" {
		model = upstreamModel
	}
	baseMessage := upstreamMessage
	if baseMessage == "" {
		baseMessage = fmt.Sprintf("upstream returned HTTP %d", status)
	}

	details := map[string]any{"upstream_status": status}
	if upstreamCode != "" {
		details["upstream_code"] = upstreamCode
	}
	if model != "" {
		details["model"] = model
	}

	switch {
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		if location != "" {
			details["location"] = location
		}
		message := fmt.Sprintf("upstream returned HTTP %d redirect", status)
		if location != "" {
			message += " to " + location
		}
		if upstreamMessage != "" {
			message += ": " + upstreamMessage
		}
		return TaskUpstreamFailure{Code: string(kittypes.ErrorCodeUpstreamRedirect), StatusCode: http.StatusBadGateway, Message: message, Details: details}
	case status == http.StatusTooManyRequests:
		return TaskUpstreamFailure{Code: string(kittypes.ErrorCodeUpstreamRateLimited), StatusCode: status, Message: baseMessage, Details: details}
	case status >= http.StatusInternalServerError, status == http.StatusRequestTimeout:
		return TaskUpstreamFailure{Code: string(kittypes.ErrorCodeUpstreamUnavailable), StatusCode: status, Message: baseMessage, Details: details}
	case isUpstreamModelDisabled(upstreamCode, upstreamMessage):
		return TaskUpstreamFailure{Code: string(kittypes.ErrorCodeUpstreamModelDisabled), StatusCode: status, Message: withUpstreamFacts(baseMessage, upstreamCode, model), Details: details}
	case isUnsupportedTaskSpec(upstreamCode, upstreamMessage):
		return TaskUpstreamFailure{Code: string(kittypes.ErrorCodeModelSpecUnsupported), StatusCode: status, Message: withUpstreamFacts(baseMessage, upstreamCode, model), Details: details}
	default:
		return TaskUpstreamFailure{Code: string(kittypes.ErrorCodeUpstreamRejected), StatusCode: status, Message: withUpstreamFacts(baseMessage, upstreamCode, model), Details: details}
	}
}

// NormalizeTaskErrorContract upgrades a local task validation error to the
// stable contract codes without touching an already classified error.
// NormalizeTaskErrorForCaller applies the Harness stable task error contract
// only to requests that arrived through a verified Harness JWT. Ordinary
// sk-token callers keep the legacy task error codes.
func NormalizeTaskErrorForCaller(c *gin.Context, taskErr *taskdto.TaskError) {
	if c == nil || taskErr == nil || common.GetContextKeyString(c, constant.ContextKeyHarnessSubject) == "" {
		return
	}
	NormalizeTaskErrorContract(taskErr)
}

func NormalizeTaskErrorContract(taskErr *taskdto.TaskError) {
	if taskErr == nil || IsStableTaskErrorCode(taskErr.Code) {
		return
	}
	if taskErr.StatusCode >= http.StatusInternalServerError {
		return
	}
	message := strings.TrimSpace(taskErr.Message)
	if field, ok := missingTaskField(message); ok {
		taskErr.Code = string(kittypes.ErrorCodeRequestInvalid)
		taskErr.Data = map[string]any{"missing_field": field}
		return
	}
	if taskErr.Code == "invalid_api_platform" || unsupportedTaskSpecPattern.MatchString(message) {
		taskErr.Code = string(kittypes.ErrorCodeModelSpecUnsupported)
	}
}

// IsStableTaskErrorCode reports whether code already belongs to the stable
// task/video error contract. Such codes must not be reclassified.
func IsStableTaskErrorCode(code string) bool {
	switch kittypes.ErrorCode(strings.TrimSpace(code)) {
	case kittypes.ErrorCodeRequestInvalid,
		kittypes.ErrorCodeModelSpecUnsupported,
		kittypes.ErrorCodeUpstreamModelDisabled,
		kittypes.ErrorCodeUpstreamRejected,
		kittypes.ErrorCodeUpstreamRedirect,
		kittypes.ErrorCodeUpstreamUnavailable,
		kittypes.ErrorCodeUpstreamRateLimited:
		return true
	default:
		return false
	}
}

func missingTaskField(message string) (string, bool) {
	matches := missingTaskFieldPattern.FindStringSubmatch(message)
	if len(matches) != 2 {
		return "", false
	}
	return matches[1], true
}

func isUpstreamModelDisabled(code, message string) bool {
	normalizedCode := strings.ToUpper(strings.TrimSpace(code))
	normalizedCode = strings.NewReplacer("-", "_", " ", "_").Replace(normalizedCode)
	if strings.Contains(normalizedCode, "MODEL_DISABLED") || normalizedCode == "MODELDISABLED" {
		return true
	}
	lowerMessage := strings.ToLower(strings.TrimSpace(message))
	return strings.Contains(lowerMessage, "model_disabled") || strings.Contains(lowerMessage, "model is disabled")
}

func isUnsupportedTaskSpec(code, message string) bool {
	normalizedCode := strings.ToUpper(strings.TrimSpace(code))
	normalizedCode = strings.NewReplacer("-", "_", " ", "_").Replace(normalizedCode)
	if strings.Contains(normalizedCode, "NOT_SUPPORTED") || strings.Contains(normalizedCode, "UNSUPPORTED") ||
		normalizedCode == "INVALID_MODEL" {
		return true
	}
	return unsupportedTaskSpecPattern.MatchString(strings.TrimSpace(message))
}

func withUpstreamFacts(message, code, model string) string {
	facts := make([]string, 0, 2)
	if code != "" {
		facts = append(facts, "upstream code "+code)
	}
	if model != "" {
		facts = append(facts, "model "+model)
	}
	if len(facts) == 0 {
		return message
	}
	return message + " (" + strings.Join(facts, ", ") + ")"
}

func upstreamCodeString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func truncateUpstreamMessage(message string) string {
	message = strings.TrimSpace(message)
	runes := []rune(message)
	if len(runes) <= maxUpstreamErrorMessageRunes {
		return message
	}
	return string(runes[:maxUpstreamErrorMessageRunes]) + "..."
}
