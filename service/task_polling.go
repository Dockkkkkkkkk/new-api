package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"

	"github.com/MoeForge/moego/ojson"
	"github.com/bytedance/gopkg/util/gopool"
	"github.com/shopspring/decimal"
)

// TaskPollingAdaptor 定义轮询所需的最小适配器接口，避免 service -> relay 的循环依赖
type TaskPollingAdaptor interface {
	Init(info *relaycommon.RelayInfo)
	FetchTask(baseURL string, key string, task *model.Task, proxy string) (*http.Response, error)
	ParseTaskResult(task *model.Task, resp *http.Response, body []byte) (*relaycommon.TaskInfo, error)
	// AdjustBillingOnComplete 在任务到达终态（成功/失败）时由轮询循环调用。
	// 返回正数触发差额结算（补扣/退还），返回 0 保持预扣费金额不变。
	AdjustBillingOnComplete(task *model.Task, taskResult *relaycommon.TaskInfo) int
}

type BatchTaskPollingAdaptor interface {
	TaskPollingAdaptor
	FetchMode() string
	FetchBatchTasks(baseURL, key string, tasks []*model.Task, proxy string) (*http.Response, error)
	ParseBatchResult(tasks []*model.Task, resp *http.Response, body []byte) (map[string]*BatchTaskResult, error)
}

const (
	pollClassChannel      = "channel_unavailable"
	pollClassOK           = "ok"
	pollClassOtherClient  = "other_client"
	pollClassNotFound     = "not_found"
	pollClassAuth         = "auth"
	pollClassTransient    = "transient"
	pollClassUnrecognized = "unrecognized"
	pollClassHookError    = "hook_error"
	pollClassTransport    = "transport_error"
)

type BatchTaskResult struct {
	TaskInfo   relaycommon.TaskInfo
	Action     string
	SubmitTime int64
	StartTime  int64
	FinishTime int64
	Data       any
}

// GetTaskAdaptorFunc 由 main 包注入，用于获取指定平台的任务适配器。
// 打破 service -> relay -> relay/channel -> service 的循环依赖。
var GetTaskAdaptorFunc func(platform constant.TaskPlatform) TaskPollingAdaptor

// sweepTimedOutTasks 在主轮询之前独立清理超时任务。
// 每次最多处理 100 条，剩余的下个周期继续处理。
// 使用 per-task CAS (UpdateWithStatus) 防止覆盖被正常轮询已推进的任务。
func sweepTimedOutTasks(ctx context.Context) error {
	if constant.TaskTimeoutMinutes <= 0 {
		return nil
	}
	cutoff := time.Now().Unix() - int64(constant.TaskTimeoutMinutes)*60
	tasks, err := model.GetTimedOutUnfinishedTasksWithError(cutoff, 100)
	if err != nil {
		logger.LogError(ctx, common.LogText("sweepTimedOutTasks query error: %v", err))
		return err
	}
	if len(tasks) == 0 {
		return nil
	}

	timedOutCount := 0
	for _, task := range tasks {
		if ctx.Err() != nil {
			break
		}
		won, err := failLocalPoll(ctx, task, *task, "Task timed out")
		if err != nil {
			logger.LogError(ctx, common.LogText("sweepTimedOutTasks CAS update error for task %s: %v", task.TaskID, err))
		} else if won {
			timedOutCount++
		}
	}

	if timedOutCount > 0 {
		logger.LogInfo(ctx, common.LogText("sweepTimedOutTasks: timed out %d tasks", timedOutCount))
	}
	return nil
}

// TaskPollSummary is the result recorded on an async_task_poll system task row,
// summarizing one polling pass.
type TaskPollSummary struct {
	UnfinishedTasks  int    `json:"unfinished_tasks"`
	PlatformsScanned int    `json:"platforms_scanned"`
	NullTasksFailed  int    `json:"null_tasks_failed"`
	ChannelErrors    int    `json:"channel_errors,omitempty"`
	QueryError       string `json:"query_error,omitempty"`
}

// RunTaskPollingOnce performs one async-task (Suno/video) polling pass
// synchronously.
func RunTaskPollingOnce(ctx context.Context, report func(processed, total int)) TaskPollSummary {
	summary, _ := RunTaskPollingOnceWithError(ctx, report)
	return summary
}

// RunTaskPollingOnceWithError performs one async-task (Suno/video) polling pass
// synchronously and returns database query failures so the scheduler does not
// mark broken passes as succeeded.
func RunTaskPollingOnceWithError(ctx context.Context, report func(processed, total int)) (TaskPollSummary, error) {
	summary := TaskPollSummary{}
	if GetTaskAdaptorFunc == nil {
		return summary, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if ctx.Err() != nil {
		return summary, ctx.Err()
	}
	common.SysLog(common.LogText("task progress polling started"))
	sweepErr := sweepTimedOutTasks(ctx)
	allTasks, queryErr := model.GetAllUnFinishSyncTasksWithError(constant.TaskQueryLimit)
	if queryErr != nil {
		summary.QueryError = queryErr.Error()
		recordTaskPollerHealth(queryErr)
		logger.LogError(ctx, common.LogText("GetAllUnFinishSyncTasks error: %v", queryErr))
		return summary, queryErr
	}
	if sweepErr != nil && summary.QueryError == "" {
		summary.QueryError = sweepErr.Error()
	}
	summary.UnfinishedTasks = len(allTasks)
	platformTask := make(map[constant.TaskPlatform][]*model.Task)
	for _, t := range allTasks {
		platformTask[t.Platform] = append(platformTask[t.Platform], t)
	}

	totalPlatforms := len(platformTask)
	processedPlatforms := 0
	for platform, tasks := range platformTask {
		if ctx.Err() != nil {
			break
		}
		if report != nil {
			report(processedPlatforms, totalPlatforms)
		}
		processedPlatforms++
		if len(tasks) == 0 {
			continue
		}
		summary.PlatformsScanned++
		taskChannelM := make(map[int][]string)
		taskM := make(map[string]*model.Task)
		for _, task := range tasks {
			if ctx.Err() != nil {
				break
			}
			if strings.TrimSpace(task.GetUpstreamTaskID()) == "" {
				won, err := failLocalPoll(ctx, task, *task, "Missing upstream task identifier")
				if err != nil {
					logger.LogError(ctx, common.LogText("missing task id: CAS failed for row %d: %v", task.ID, err))
				} else if won {
					summary.NullTasksFailed++
				}
				continue
			}
			// Provider IDs need not be unique across channels. The local key
			// never leaves the dispatcher: adaptors receive the original task.
			key := fmt.Sprint(task.ID)
			taskM[key] = task
			taskChannelM[task.ChannelId] = append(taskChannelM[task.ChannelId], key)
		}
		if len(taskChannelM) == 0 {
			continue
		}

		if err := DispatchPlatformUpdateWithError(ctx, platform, taskChannelM, taskM); err != nil {
			summary.ChannelErrors++
		}
	}
	if report != nil && ctx.Err() == nil {
		report(totalPlatforms, totalPlatforms)
	}
	recordTaskPollerHealth(sweepErr)
	common.SysLog(common.LogText("task progress polling finished"))
	return summary, sweepErr
}

// DispatchPlatformUpdate 按平台分发轮询更新
func DispatchPlatformUpdate(ctx context.Context, platform constant.TaskPlatform, taskChannelM map[int][]string, taskM map[string]*model.Task) {
	_ = DispatchPlatformUpdateWithError(ctx, platform, taskChannelM, taskM)
}

func DispatchPlatformUpdateWithError(ctx context.Context, platform constant.TaskPlatform, taskChannelM map[int][]string, taskM map[string]*model.Task) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if platform == constant.TaskPlatformMidjourney {
		// MJ 轮询由其自身处理，这里预留入口
		return nil
	}
	adaptor := GetTaskAdaptorFunc(platform)
	if batchAdaptor, ok := adaptor.(BatchTaskPollingAdaptor); ok && batchAdaptor.FetchMode() == "batch" {
		if err := UpdateBatchTasks(ctx, batchAdaptor, taskChannelM, taskM); err != nil {
			common.SysLog(common.LogText("UpdateBatchTasks fail: %s", err))
			return err
		}
		return nil
	}
	if err := UpdateVideoTasks(ctx, platform, taskChannelM, taskM); err != nil {
		common.SysLog(common.LogText("UpdateVideoTasks fail: %s", err))
		return err
	}
	return nil
}

func UpdateBatchTasks(ctx context.Context, adaptor BatchTaskPollingAdaptor, taskChannelM map[int][]string, taskM map[string]*model.Task) error {
	for channelId, taskIds := range taskChannelM {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := updateBatchTasks(ctx, adaptor, channelId, taskIds, taskM)
		if err != nil {
			logger.LogError(ctx, common.LogText("channel #%d failed to update async tasks: %s", channelId, err.Error()))
		}
	}
	return nil
}

func updateBatchTasks(ctx context.Context, adaptor BatchTaskPollingAdaptor, channelId int, taskIds []string, taskM map[string]*model.Task) error {
	logger.LogInfo(ctx, common.LogText("channel #%d has %d unfinished tasks", channelId, len(taskIds)))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(taskIds) == 0 {
		return nil
	}
	tasks := channelPollTasks(channelId, taskIds, taskM)
	if len(tasks) == 0 {
		return nil
	}
	ch, err := model.CacheGetChannel(channelId)
	if err != nil || ch == nil {
		return recordPollFailureForTasks(ctx, tasks, pollClassChannel, 0)
	}
	proxy := ch.GetSetting().Proxy
	baseURL := ch.GetBaseURL()
	if baseURL == "" {
		baseURL = constant.GetChannelBaseURL(ch.Type)
	}
	// The channel type tells plugin adaptors whether the upstream is another
	// New API gateway, the same signal submission derives from the request.
	info := &relaycommon.RelayInfo{}
	info.ChannelMeta = &relaycommon.ChannelMeta{
		ChannelType:     ch.Type,
		ChannelId:       ch.Id,
		ChannelBaseUrl:  baseURL,
		ChannelSetting:  ch.GetSetting(),
		HeadersOverride: ch.GetHeaderOverride(),
	}
	info.ApiKey = ch.Key
	adaptor.Init(info)
	resp, err := adaptor.FetchBatchTasks(baseURL, ch.Key, tasks, proxy)
	if err != nil || resp == nil || resp.Body == nil {
		return recordPollFailureForTasks(ctx, tasks, pollClassTransport, 0)
	}
	defer resp.Body.Close()
	httpClass := classifyPollHTTP(resp.StatusCode)
	if httpClass != pollClassOK && httpClass != pollClassOtherClient {
		return recordPollFailureForTasks(ctx, tasks, httpClass, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return recordPollFailureForTasks(ctx, tasks, pollClassTransport, resp.StatusCode)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	items, err := adaptor.ParseBatchResult(tasks, resp, body)
	if err != nil {
		return recordPollFailureForTasks(ctx, tasks, pollClassHookError, resp.StatusCode)
	}
	// Always visit the requested rows. A missing item is one failed poll, and
	// extra provider IDs must never mutate unrelated tasks from another batch.
	var firstErr error
	for _, task := range tasks {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		item := items[task.GetUpstreamTaskID()]
		if item == nil || !acceptPollStatus(&item.TaskInfo, httpClass) {
			err = recordPollFailure(ctx, task, pollClassUnrecognized, resp.StatusCode)
		} else {
			err = applyBatchPoll(ctx, adaptor, task, item)
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func applyBatchPoll(ctx context.Context, adaptor TaskPollingAdaptor, task *model.Task, item *BatchTaskResult) error {
	next := *task
	if item.SubmitTime != 0 && next.SubmitTime == 0 {
		next.SubmitTime = item.SubmitTime
	}
	if item.StartTime != 0 {
		next.StartTime = item.StartTime
	}
	if item.FinishTime != 0 && terminalPollStatus(model.TaskStatus(item.TaskInfo.Status)) {
		next.FinishTime = item.FinishTime
	}
	applyPollState(&next, &item.TaskInfo)
	if item.Data != nil {
		next.SetData(item.Data)
	} else if terminalPollStatus(next.Status) {
		logger.LogWarn(ctx, common.LogText("Batch task %s reached terminal status without data; preserving existing task data", task.TaskID))
	}
	if item.TaskInfo.Url != "" {
		next.PrivateData.ResultURL = item.TaskInfo.Url
	}
	won, err := persistPoll(ctx, task, &next)
	if won && terminalPollStatus(task.Status) {
		finalizeTerminalTask(ctx, adaptor, task, &item.TaskInfo)
	}
	return err
}

// UpdateVideoTasks 按渠道更新所有视频任务
func UpdateVideoTasks(ctx context.Context, platform constant.TaskPlatform, taskChannelM map[int][]string, taskM map[string]*model.Task) error {
	channelIDs := make([]int, 0, len(taskChannelM))
	for channelID := range taskChannelM {
		channelIDs = append(channelIDs, channelID)
	}
	sort.Ints(channelIDs)

	var wg sync.WaitGroup
	for _, channelId := range channelIDs {
		taskIds := taskChannelM[channelId]
		if len(taskIds) == 0 {
			continue
		}
		taskIds = append([]string(nil), taskIds...)

		wg.Add(1)
		gopool.Go(func() {
			defer wg.Done()
			if err := updateVideoTasks(ctx, platform, channelId, taskIds, taskM); err != nil {
				logger.LogError(ctx, common.LogText("Channel #%d failed to update video async tasks: %s", channelId, err.Error()))
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}

func updateVideoTasks(ctx context.Context, platform constant.TaskPlatform, channelId int, taskIds []string, taskM map[string]*model.Task) error {
	logger.LogInfo(ctx, common.LogText("Channel #%d pending video tasks: %d", channelId, len(taskIds)))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(taskIds) == 0 {
		return nil
	}
	tasks := channelPollTasks(channelId, taskIds, taskM)
	if len(tasks) == 0 {
		return nil
	}
	cacheGetChannel, err := model.CacheGetChannel(channelId)
	if err != nil || cacheGetChannel == nil {
		return recordPollFailureForTasks(ctx, tasks, pollClassChannel, 0)
	}
	adaptor := GetTaskAdaptorFunc(platform)
	if adaptor == nil {
		return recordPollFailureForTasks(ctx, tasks, pollClassHookError, 0)
	}
	info := &relaycommon.RelayInfo{}
	info.ChannelMeta = &relaycommon.ChannelMeta{
		ChannelType:     cacheGetChannel.Type,
		ChannelId:       cacheGetChannel.Id,
		ChannelBaseUrl:  cacheGetChannel.GetBaseURL(),
		ChannelSetting:  cacheGetChannel.GetSetting(),
		HeadersOverride: cacheGetChannel.GetHeaderOverride(),
	}
	info.ApiKey = cacheGetChannel.Key
	adaptor.Init(info)
	disablePollingSleep := cacheGetChannel.GetOtherSettings().DisableTaskPollingSleep
	for i, task := range tasks {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := PollVideoTask(ctx, adaptor, cacheGetChannel, task); err != nil {
			logger.LogError(ctx, common.LogText("Failed to update video task %s: %s", task.TaskID, err.Error()))
		}
		if disablePollingSleep || i == len(tasks)-1 {
			continue
		}

		// sleep 1 second between tasks for this channel only.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
	return nil
}

// PollVideoTask shares one fetch, state transition and settlement path between
// the scheduler and realtime observers. The caller initializes the adaptor.
func PollVideoTask(ctx context.Context, adaptor TaskPollingAdaptor, ch *model.Channel, task *model.Task) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !pollDue(task, time.Now().Unix()) {
		return nil
	}
	return updateVideoSingleTask(ctx, adaptor, ch, task)
}

func updateVideoSingleTask(ctx context.Context, adaptor TaskPollingAdaptor, ch *model.Channel, task *model.Task) error {
	if terminalPollStatus(task.Status) {
		return nil
	}
	baseURL := ch.GetBaseURL()
	if baseURL == "" {
		baseURL = constant.GetChannelBaseURL(ch.Type)
	}
	key := ch.Key
	if task.PrivateData.Key != "" {
		key = task.PrivateData.Key
	}
	resp, err := adaptor.FetchTask(baseURL, key, task, ch.GetSetting().Proxy)
	if err != nil || resp == nil || resp.Body == nil {
		return recordPollFailure(ctx, task, pollClassTransport, 0)
	}
	defer resp.Body.Close()
	httpClass := classifyPollHTTP(resp.StatusCode)
	if httpClass != pollClassOK && httpClass != pollClassOtherClient {
		return recordPollFailureForTasks(ctx, []*model.Task{task}, httpClass, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return recordPollFailure(ctx, task, pollClassTransport, resp.StatusCode)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	logger.LogDebug(ctx, "video task poll channel_id=%d http=%d bytes=%d", ch.Id, resp.StatusCode, len(body))
	var result *relaycommon.TaskInfo
	var wrapped taskdto.TaskResponse[model.Task]
	if err = common.Unmarshal(body, &wrapped); err == nil && wrapped.IsSuccess() {
		t := wrapped.Data
		result = &relaycommon.TaskInfo{TaskID: t.TaskID, Status: string(t.Status), Url: t.GetResultURL(), Progress: t.Progress, Reason: t.FailReason}
	} else if result, err = adaptor.ParseTaskResult(task, resp, body); err != nil {
		return recordPollFailure(ctx, task, pollClassHookError, resp.StatusCode)
	}
	if !acceptPollStatus(result, httpClass) {
		return recordPollFailure(ctx, task, pollClassUnrecognized, resp.StatusCode)
	}
	next := *task
	next.Data = redactVideoResponseBody(body)
	applyPollState(&next, result)
	if next.Status == model.TaskStatusSuccess {
		if result.Url == "" || strings.HasPrefix(result.Url, "data:") {
			next.PrivateData.ResultURL = taskcommon.BuildProxyURL(task.TaskID)
		} else {
			next.PrivateData.ResultURL = result.Url
		}
	}
	if task.Snapshot().Equal(next.Snapshot()) {
		return nil
	}
	won, err := persistPoll(ctx, task, &next)
	if won && terminalPollStatus(task.Status) {
		finalizeTerminalTask(ctx, adaptor, task, result)
	}
	return err
}

// finalizeTerminalTask 终态统一收尾（状态 CAS 赢家调用，恰好一次）：采样 + 结算 + 失败兜底退款。
// Every terminal task passes through here, so this is also where the Harness
// settlement ledger is closed whenever no billing-adjustment path did it.
func finalizeTerminalTask(ctx context.Context, adaptor TaskPollingAdaptor, task *model.Task, taskResult *relaycommon.TaskInfo) {
	perfmetrics.RecordTaskResult(task, taskResult)
	// Fold P1-A2 media facts into the billing context before any settlement
	// path runs, so per-call, tiered, token-fallback and refund branches all
	// publish the same completion evidence.
	MergeTaskCompletionMediaFacts(task, taskResult)
	billingSettled := settleTaskBillingOnComplete(ctx, adaptor, task, taskResult)
	if billingSettled {
		// RecalculateTaskQuota already closed the ledger with the actual amount.
		return
	}
	if task.Status == model.TaskStatusFailure {
		// Failure with no usage-based settlement means nothing is owed: refund
		// whatever was held, which also closes the ledger as refunded. This also
		// covers a zero reservation, where only the ledger write happens.
		RefundTaskQuota(ctx, task, task.FailReason)
		return
	}
	// Success without a usage settlement (per-request billing, or a task whose
	// completion carries no billable usage): the reservation is the final cost.
	// The total the completion reported is passed through when it has one, so the
	// usage stream states the consumed quantity instead of leaving every async
	// event at zero.
	var completionTotal []int
	if total := taskResultTotalTokens(taskResult); total > 0 {
		completionTotal = []int{total}
	}
	recordTaskHarnessSettlement(task, model.HarnessSettlementStatusSettled, task.Quota, completionTotal...)
}

// taskResultTotalTokens returns the total the completion reported, preferring the
// total field and falling back to the completion count when a provider reports
// only that. It is used for the usage stream, never for the charge: the charge has
// its own settlement path.
func taskResultTotalTokens(taskResult *relaycommon.TaskInfo) int {
	if taskResult == nil {
		return 0
	}
	if taskResult.TotalTokens > 0 {
		return taskResult.TotalTokens
	}
	return taskResult.CompletionTokens
}

func redactVideoResponseBody(body []byte) []byte {
	// Only the redacted members change; the rest keeps the upstream bytes.
	if !ojson.ValidBytes(body) || !ojson.GetBytesNoCopy(body, "@this").IsObject() {
		return body
	}
	doc := ojson.NewDoc(body)
	if resp := ojson.GetBytesNoCopy(body, "response"); resp.IsObject() {
		_ = doc.Delete("response.bytesBase64Encoded")
		if video := resp.Get("video"); video.Type == ojson.String {
			_ = doc.Set("response.video", truncateBase64(video.Str))
		}
		if videos := resp.Get("videos"); videos.IsArray() {
			for i, video := range videos.Array() {
				if video.IsObject() {
					_ = doc.Delete(fmt.Sprintf("response.videos.%d.bytesBase64Encoded", i))
				}
			}
		}
	}
	if steps := ojson.GetBytesNoCopy(body, "steps"); steps.IsArray() {
		for i, step := range steps.Array() {
			parts := step.Get("content")
			if !parts.IsArray() {
				continue
			}
			for j, part := range parts.Array() {
				if part.Get("type").String() == "video" {
					_ = doc.Delete(fmt.Sprintf("steps.%d.content.%d.data", i, j))
				}
			}
		}
	}
	return doc.Bytes()
}

func truncateBase64(s string) string {
	const maxKeep = 256
	if len(s) <= maxKeep {
		return s
	}
	return s[:maxKeep] + "..."
}

// settleTaskBillingOnComplete 任务完成时的统一计费调整。
// 返回 true 表示用量结算路径已接管最终计费；失败任务仅在返回 false 时补做全额退款。
// 优先级：1. tiered snapshot → 2. adaptor 调整 → 3. token 重算。
//
// 表达式求值失败会保留预扣额度，因此也视为已接管，避免错误全退。
func settleTaskBillingOnComplete(ctx context.Context, adaptor TaskPollingAdaptor, task *model.Task, taskResult *relaycommon.TaskInfo) bool {
	if bc := task.PrivateData.BillingContext; bc != nil && bc.TieredSnapshot != nil {
		// 用量表达式结算只适用于成功任务；失败任务由调用方全额退款。
		if task.Status == model.TaskStatusFailure {
			return false
		}
		result, usageFacts, err := EvaluateTaskCompletionUsage(bc.TieredSnapshot, taskResult.UsageFacts)
		if err != nil {
			logger.LogWarn(ctx, common.LogText("task %s expression settlement failed, keeping the pre-consumed quota: %v", task.TaskID, err))
			// Nothing was refunded: the pre-consumed quota is what this task
			// actually costs, so the ledger settles at task.Quota rather than
			// staying pending until reconciliation. The completion's own total is
			// still passed through: it is a real measurement even though the
			// expression could not price it.
			var completionTotal []int
			if total := taskResultTotalTokens(taskResult); total > 0 {
				completionTotal = []int{total}
			}
			recordTaskHarnessSettlement(task, model.HarnessSettlementStatusSettled, task.Quota, completionTotal...)
			return true
		}
		if result.Clamp != nil {
			logger.LogWarn(ctx, common.LogText("task %s expression settlement quota was clamped: %+v", task.TaskID, result.Clamp))
		}
		bc.TieredSnapshot.UsageFacts = usageFacts
		bc.TieredSnapshot.EstimatedTier = result.MatchedTier
		// The expression priced the usage against the frozen snapshot, so its
		// pre-group amount is the procurement base. Recording it before settlement
		// keeps the ledger independent of the customer group ratio, which the
		// expression result already excludes from this field.
		stampFrozenProcurementPreGroupQuota(task, decimal.NewFromFloat(result.ActualQuotaBeforeGroup))
		RecalculateTaskQuotaWithUsage(ctx, task, result.ActualQuotaAfterGroup, common.NewMessage("Settled by the task usage expression"), taskResultTotalTokens(taskResult), result.Clamp)
		return true
	}
	// 按次计费的成功任务保持预扣；失败任务由调用方全额退款。
	if bc := task.PrivateData.BillingContext; bc != nil && bc.PerCallBilling {
		logger.LogInfo(ctx, common.LogText("task %s is billed per request, skipping difference settlement", task.TaskID))
		// The reservation is the final cost. It is closed as settled on success
		// and as refunded on failure by finalizeTerminalTask, which is the single
		// place that knows the terminal status.
		return false
	}
	// 优先让 adaptor 决定最终额度。
	if actualQuota := adaptor.AdjustBillingOnComplete(task, taskResult); actualQuota > 0 {
		RecalculateTaskQuotaWithUsage(ctx, task, actualQuota, common.NewMessage("Adjusted by the channel adaptor"), taskResultTotalTokens(taskResult))
		return true
	}
	// 回退到 token 重算。
	tokens := taskResult.TotalTokens
	if tokens == 0 && taskResult.CompletionTokens > 0 {
		tokens = taskResult.CompletionTokens
	}
	if tokens > 0 {
		return RecalculateTaskQuotaByTokens(ctx, task, tokens)
	}
	return false
}

func classifyPollHTTP(statusCode int) string {
	switch {
	case statusCode >= 200 && statusCode < 300:
		return pollClassOK
	case statusCode == http.StatusNotFound || statusCode == http.StatusGone:
		return pollClassNotFound
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return pollClassAuth
	case statusCode == http.StatusTooManyRequests || statusCode >= 500:
		return pollClassTransient
	case statusCode >= 400 && statusCode < 500:
		return pollClassOtherClient
	default:
		return pollClassTransient
	}
}

func knownPollStatus(status model.TaskStatus) bool {
	switch status {
	case model.TaskStatusNotStart, model.TaskStatusSubmitted, model.TaskStatusQueued, model.TaskStatusInProgress, model.TaskStatusSuccess, model.TaskStatusFailure:
		return true
	default:
		return false
	}
}
