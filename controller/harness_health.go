package controller

import (
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// harnessUpstreamBaseline is the New API upstream commit the platform tracks for
// feature-compatibility questions. It is a fixed constant from the contract: the
// gateway reports the agreed baseline, never its own build commit.
const harnessUpstreamBaseline = "45fbb149"

// harnessInterfaceVersion is the frozen interface version of this contract.
const harnessInterfaceVersion = "v2"

// harnessHealthTimeFormat is RFC 3339 in UTC with exactly millisecond precision,
// as the contract fixes it. Fractional-second layout "000" keeps the trailing
// zeros instead of trimming them the way "999" would.
const harnessHealthTimeFormat = "2006-01-02T15:04:05.000Z"

// harnessHealthResponse is the B4 body. The contract fixes this literal shape,
// so it is written directly rather than wrapped in common.ApiSuccess: the
// platform polls liveness and must not receive a success envelope for a "down"
// gateway.
type harnessHealthResponse struct {
	Status           string                               `json:"status"`
	InterfaceVersion string                               `json:"interface_version"`
	UpstreamBaseline string                               `json:"upstream_baseline"`
	Time             string                               `json:"time"`
	RequestId        string                               `json:"request_id"`
	Error            *middleware.HarnessContractErrorBody `json:"error,omitempty"`
}

// GetHarnessHealth serves B4: liveness, the interface version, and the tracked
// upstream baseline.
func GetHarnessHealth(c *gin.Context) {
	requestID := middleware.HarnessRequestID(c)
	response := harnessHealthResponse{
		Status:           "ok",
		InterfaceVersion: harnessInterfaceVersion,
		UpstreamBaseline: harnessUpstreamBaseline,
		Time:             time.Now().UTC().Format(harnessHealthTimeFormat),
		RequestId:        requestID,
	}

	// The nil check comes first: model.PingDB dereferences model.DB, so an
	// uninitialized database would panic instead of reporting "down".
	dbReachable := model.DB != nil && model.PingDB() == nil

	status := http.StatusOK
	switch {
	case !dbReachable:
		response.Status = "down"
		response.Error = &middleware.HarnessContractErrorBody{
			Code:      "GATEWAY_UPSTREAM",
			Message:   "the gateway database is unreachable",
			Retryable: true,
			RequestId: requestID,
			Details:   map[string]any{"status": "down"},
		}
		status = http.StatusServiceUnavailable
	case len(model.GetAllEnableAbilities()) == 0,
		common.PingRedis() != nil,
		common.MemoryCacheEnabled && model.GetChannelCacheLastError() != "",
		service.GetTaskPollerHealthSnapshot().LastError != "":
		response.Status = "degraded"
	}

	c.JSON(status, response)
}
