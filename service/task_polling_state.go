package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

type TaskPollerHealthSnapshot struct {
	LastAttemptAt time.Time
	LastSuccessAt time.Time
	LastError     string
}

var taskPollerHealth struct {
	mu       sync.RWMutex
	snapshot TaskPollerHealthSnapshot
}

func recordTaskPollerHealth(err error) {
	now := time.Now()
	taskPollerHealth.mu.Lock()
	defer taskPollerHealth.mu.Unlock()
	taskPollerHealth.snapshot.LastAttemptAt = now
	if err != nil {
		taskPollerHealth.snapshot.LastError = err.Error()
		return
	}
	taskPollerHealth.snapshot.LastSuccessAt = now
	taskPollerHealth.snapshot.LastError = ""
}

func GetTaskPollerHealthSnapshot() TaskPollerHealthSnapshot {
	taskPollerHealth.mu.RLock()
	defer taskPollerHealth.mu.RUnlock()
	return taskPollerHealth.snapshot
}

func terminalPollStatus(status model.TaskStatus) bool {
	return status == model.TaskStatusSuccess || status == model.TaskStatusFailure
}

// The scheduler and foreground observers can race on the same row. Only expose
// the candidate to a waiting caller once its transition was persisted. If the
// CAS lost, prefer the row that actually won, never an uncommitted terminal.
func persistPoll(ctx context.Context, task, next *model.Task) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if terminalPollStatus(task.Status) {
		return false, nil
	}
	won, err := next.UpdateWithStatus(task.Status)
	if err != nil {
		return false, err
	}
	if won {
		*task = *next
		return true, nil
	}
	if task.TaskID != "" {
		current, exists, err := model.GetTaskForProtocolObservation(ctx, task.UserId, task.Platform, task.TaskID)
		if err != nil {
			return false, err
		}
		if exists && current.ID == task.ID {
			*task = *current
		}
	}
	return false, nil
}

// A local failure has no provider usage. Never run a provider billing hook
// against a fabricated completion or refund pre-rollout reservations.
func failLocalPoll(ctx context.Context, task *model.Task, next model.Task, reason string) (bool, error) {
	legacy := next.SubmitTime > 0 && next.SubmitTime < model.TaskRefundLegacyCutoff
	next.Status = model.TaskStatusFailure
	next.Progress = taskcommon.ProgressComplete
	next.FinishTime = time.Now().Unix()
	next.FailReason = reason
	if legacy {
		next.FailReason += " (a task left by the old system is not refunded; contact the administrator)"
		next.Quota = 0
	}
	won, err := persistPoll(ctx, task, &next)
	if won && !legacy {
		RefundTaskQuota(ctx, task, reason)
	}
	return won, err
}

// Do not sleep on a failing task: the next scheduler pass will pick it up.
// UpdatedAt and the consecutive count survive a worker restart. Delays go
// from 5s through 10,20,40,80 to a 120s cap, including for large old counts.
func pollDue(task *model.Task, now int64) bool {
	if task == nil || terminalPollStatus(task.Status) {
		return false
	}
	failures := task.PrivateData.PollFailures
	if failures <= 0 || task.UpdatedAt > now {
		return true
	}
	delay := min(120, 5<<min(5, failures-1))
	return now-task.UpdatedAt >= int64(delay)
}

func channelPollTasks(channelID int, ids []string, taskM map[string]*model.Task) []*model.Task {
	now := time.Now().Unix()
	tasks := make([]*model.Task, 0, len(ids))
	for _, id := range ids {
		task := taskM[id]
		if task != nil && task.ChannelId == channelID && pollDue(task, now) {
			tasks = append(tasks, task)
		}
	}
	return tasks
}

// Progress is advisory. "100%" on a pending task must not remove it from the
// scheduler, and a provider may send stale progress with a final result.
func applyPollState(next *model.Task, result *relaycommon.TaskInfo) {
	next.Status = model.TaskStatus(result.Status)
	if len(result.PluginState) > 0 {
		next.PrivateData.PluginState = result.PluginState
	}
	if terminalPollStatus(next.Status) {
		next.Progress = taskcommon.ProgressComplete
		if next.FinishTime == 0 {
			next.FinishTime = time.Now().Unix()
		}
		if next.Status == model.TaskStatusFailure {
			next.FailReason = result.Reason
		}
		return
	}
	next.PrivateData.PollFailures = 0
	if next.Status == model.TaskStatusInProgress && next.StartTime == 0 {
		next.StartTime = time.Now().Unix()
	}
	if p := strings.TrimSpace(result.Progress); p != "" && p != taskcommon.ProgressComplete {
		next.Progress = p
		return
	}
	switch next.Status {
	case model.TaskStatusNotStart:
		next.Progress = "0%"
	case model.TaskStatusSubmitted:
		next.Progress = taskcommon.ProgressSubmitted
	case model.TaskStatusQueued:
		next.Progress = taskcommon.ProgressQueued
	case model.TaskStatusInProgress:
		next.Progress = taskcommon.ProgressInProgress
	}
}

func acceptPollStatus(result *relaycommon.TaskInfo, httpClass string) bool {
	if result == nil {
		return false
	}
	status := model.TaskStatus(result.Status)
	return knownPollStatus(status) && (httpClass == pollClassOK || (httpClass == pollClassOtherClient && terminalPollStatus(status)))
}

func recordPollFailure(ctx context.Context, task *model.Task, class string, statusCode int) error {
	if terminalPollStatus(task.Status) {
		return nil
	}
	next := *task
	next.PrivateData.PollFailures++
	failures := next.PrivateData.PollFailures
	giveUp := constant.TaskPollMaxFailures > 0 && failures >= constant.TaskPollMaxFailures
	// Do not log provider bodies, request URLs, or raw plugin errors.
	if giveUp || failures == 1 || class == pollClassAuth || class == pollClassUnrecognized || class == pollClassHookError {
		logger.LogWarn(ctx, common.LogText("task %s poll %s (channel_id=%d, failures=%d, http=%d, cutoff=%t)", task.TaskID, class, task.ChannelId, failures, statusCode, giveUp))
	}
	if giveUp {
		_, err := failLocalPoll(ctx, task, next, "Failed to query the upstream task status")
		return err
	}
	_, err := persistPoll(ctx, task, &next)
	return err
}

func recordPollFailureForTasks(ctx context.Context, tasks []*model.Task, class string, statusCode int) error {
	var firstErr error
	for _, task := range tasks {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if task == nil || terminalPollStatus(task.Status) {
			continue
		}
		var err error
		if class == pollClassNotFound {
			logger.LogWarn(ctx, common.LogText("task %s poll not_found (channel_id=%d, http=%d)", task.TaskID, task.ChannelId, statusCode))
			_, err = failLocalPoll(ctx, task, *task, "Upstream task not found")
		} else {
			err = recordPollFailure(ctx, task, class, statusCode)
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
