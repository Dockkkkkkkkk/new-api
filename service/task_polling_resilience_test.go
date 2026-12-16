package service

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupPollingPass(t *testing.T, adaptor TaskPollingAdaptor) {
	t.Helper()
	ledgerTestDB(t)
	truncate(t)
	factory, limit, timeout, failures := GetTaskAdaptorFunc, constant.TaskQueryLimit, constant.TaskTimeoutMinutes, constant.TaskPollMaxFailures
	GetTaskAdaptorFunc = func(constant.TaskPlatform) TaskPollingAdaptor { return adaptor }
	constant.TaskQueryLimit, constant.TaskTimeoutMinutes, constant.TaskPollMaxFailures = 100, 60, 2
	t.Cleanup(func() {
		GetTaskAdaptorFunc, constant.TaskQueryLimit, constant.TaskTimeoutMinutes, constant.TaskPollMaxFailures = factory, limit, timeout, failures
	})
}

func readPolledTask(t *testing.T, id int64) *model.Task {
	t.Helper()
	var task model.Task
	require.NoError(t, model.DB.First(&task, id).Error)
	return &task
}

func TestPollUnavailableChannelRefundsOnlyAfterCutoff(t *testing.T) {
	for _, tc := range []struct {
		name    string
		adaptor TaskPollingAdaptor
	}{
		{"single", &taskPollingFetchAdaptor{}}, {"batch", &batchPollingAdaptor{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupPollingPass(t, tc.adaptor)
			seedUser(t, 1, 100)
			seedToken(t, 1, 1, "token-channel-failure", 200)
			task := makeTask(1, 999, 30, 1, BillingSourceWallet, 0)
			task.TaskID, task.SubmitTime = "channel_unavailable", time.Now().Unix()
			require.NoError(t, model.DB.Create(task).Error)
			RunTaskPollingOnce(context.Background(), nil)
			pending := readPolledTask(t, task.ID)
			require.EqualValues(t, model.TaskStatusInProgress, pending.Status)
			assert.Equal(t, 1, pending.PrivateData.PollFailures)
			assert.Equal(t, 100, getUserQuota(t, 1))
			pending.UpdatedAt = time.Now().Add(-time.Minute * 5).Unix()
			require.NoError(t, model.DB.Model(pending).UpdateColumn("updated_at", pending.UpdatedAt).Error)
			stale := *pending
			RunTaskPollingOnce(context.Background(), nil)
			DispatchPlatformUpdate(context.Background(), stale.Platform, map[int][]string{999: {stale.TaskID}}, map[string]*model.Task{stale.TaskID: &stale})
			failed := readPolledTask(t, task.ID)
			assert.EqualValues(t, model.TaskStatusFailure, failed.Status)
			assert.Positive(t, failed.FinishTime)
			assert.Zero(t, failed.Quota)
			assert.Equal(t, 130, getUserQuota(t, 1))
			assert.Equal(t, 230, getTokenRemainQuota(t, 1))
			assert.EqualValues(t, 1, countLogs(t))
			settlement, err := model.GetHarnessSettlementByTaskId(task.TaskID)
			require.NoError(t, err)
			require.NotNil(t, settlement)
			assert.Equal(t, model.HarnessSettlementStatusRefunded, settlement.Status)
		})
	}
}

func TestPollMissingIDsAndLostLease(t *testing.T) {
	setupPollingPass(t, &taskPollingFetchAdaptor{})
	seedUser(t, 1, 100)
	task := makeTask(1, 0, 25, 0, BillingSourceWallet, 0)
	task.TaskID, task.SubmitTime = "", time.Now().Unix()
	require.NoError(t, model.DB.Create(task).Error)
	old := makeTask(1, 0, 75, 0, BillingSourceWallet, 0)
	old.TaskID, old.SubmitTime = "", model.TaskRefundLegacyCutoff-1
	require.NoError(t, model.DB.Create(old).Error)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	RunTaskPollingOnce(ctx, nil)
	require.EqualValues(t, model.TaskStatusInProgress, readPolledTask(t, old.ID).Status)
	constant.TaskTimeoutMinutes = 0
	summary := RunTaskPollingOnce(context.Background(), nil)
	assert.Equal(t, 2, summary.NullTasksFailed)
	for _, id := range []int64{task.ID, old.ID} {
		failed := readPolledTask(t, id)
		assert.EqualValues(t, model.TaskStatusFailure, failed.Status)
		assert.Positive(t, failed.FinishTime)
		assert.Zero(t, failed.Quota)
	}
	assert.Equal(t, 125, getUserQuota(t, 1))
	assert.EqualValues(t, 1, countLogs(t))
}

func TestPollBatchMatchesOnlyRequestedTasks(t *testing.T) {
	setupPollingPass(t, &batchPollingAdaptor{})
	seedTaskPollingChannel(t, 1, true)
	requested := seedPollingTask(t, 1, "req", "pending")
	outside := seedPollingTask(t, 2, "extra", "outside")
	missing := seedPollingTask(t, 1, "missing", "absent")
	response := &batchPollingAdaptor{results: map[string]*BatchTaskResult{
		"pending": {TaskInfo: relaycommon.TaskInfo{Status: model.TaskStatusInProgress, Progress: "100%"}},
		"outside": {TaskInfo: relaycommon.TaskInfo{Status: model.TaskStatusSuccess}},
	}}
	require.NoError(t, updateBatchTasks(context.Background(), response, 1, []string{"pending", "absent"}, map[string]*model.Task{
		"pending": requested, "outside": outside, "absent": missing,
	}))
	assert.EqualValues(t, model.TaskStatusInProgress, readPolledTask(t, outside.ID).Status)
	assert.NotEqual(t, "100%", readPolledTask(t, requested.ID).Progress)
	assert.Equal(t, 1, readPolledTask(t, missing.ID).PrivateData.PollFailures)
}

func TestPollDuplicateUpstreamIDsAcrossChannelsAndBackoff(t *testing.T) {
	adaptor := &batchPollingAdaptor{results: map[string]*BatchTaskResult{
		"same":     {TaskInfo: relaycommon.TaskInfo{Status: model.TaskStatusSuccess}},
		"deferred": {TaskInfo: relaycommon.TaskInfo{Status: model.TaskStatusSuccess}},
	}}
	setupPollingPass(t, adaptor)
	constant.TaskTimeoutMinutes = 0
	seedTaskPollingChannel(t, 1, true)
	seedTaskPollingChannel(t, 2, true)
	deferred := seedPollingTask(t, 1, "a", "deferred")
	deferred.PrivateData.PollFailures = 8
	require.NoError(t, deferred.Update())
	first := seedPollingTask(t, 1, "b", "same")
	second := seedPollingTask(t, 2, "c", "same")
	RunTaskPollingOnce(context.Background(), nil)
	assert.EqualValues(t, model.TaskStatusInProgress, readPolledTask(t, deferred.ID).Status)
	for _, task := range []*model.Task{first, second} {
		assert.EqualValues(t, model.TaskStatusSuccess, readPolledTask(t, task.ID).Status)
	}
	require.NoError(t, model.DB.Model(deferred).UpdateColumn("updated_at", time.Now().Add(-5*time.Minute).Unix()).Error)
	RunTaskPollingOnce(context.Background(), nil)
	assert.EqualValues(t, model.TaskStatusSuccess, readPolledTask(t, deferred.ID).Status)
}

func TestPollVideoProgressAndTerminalCAS(t *testing.T) {
	setupPollingPass(t, &taskPollingFetchAdaptor{})
	ch := &model.Channel{Id: 1, Type: constant.ChannelTypeKling}
	task := seedPollingTask(t, 1, "video", "up")
	poll := func(current *model.Task, adaptor TaskPollingAdaptor) {
		require.NoError(t, updateVideoSingleTask(context.Background(), adaptor, ch, current))
	}
	poll(task, &scriptedPollingAdaptor{parse: &relaycommon.TaskInfo{Status: model.TaskStatusInProgress, Progress: "100%"}})
	assert.NotEqual(t, "100%", readPolledTask(t, task.ID).Progress)
	preserved := string(task.Data)
	badBody, err := common.Marshal(taskdto.TaskResponse[model.Task]{
		Code: taskdto.TaskSuccessCode, Data: model.Task{Status: model.TaskStatusUnknown, Data: []byte(`{"unexpected":true}`)},
	})
	require.NoError(t, err)
	poll(task, &scriptedPollingAdaptor{body: badBody})
	assert.Equal(t, preserved, string(readPolledTask(t, task.ID).Data))
	stale := *task
	poll(task, &scriptedPollingAdaptor{parse: &relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Progress: "80%"}})
	assert.Equal(t, "100%", readPolledTask(t, task.ID).Progress)
	rejected := &scriptedPollingAdaptor{statusCode: 404}
	poll(&stale, rejected)
	assert.EqualValues(t, model.TaskStatusSuccess, stale.Status, "the caller must see the CAS winner")
	poll(task, rejected)
	assert.EqualValues(t, model.TaskStatusSuccess, readPolledTask(t, task.ID).Status)
}

func TestRunTaskPollingOnceWithErrorSurfacesDatabaseReadFailure(t *testing.T) {
	setupPollingPass(t, &taskPollingFetchAdaptor{})
	require.NoError(t, model.DB.Migrator().DropTable(&model.Task{}))
	t.Cleanup(func() {
		_ = model.DB.AutoMigrate(&model.Task{})
	})

	_, hasErr := model.HasUnfinishedSyncTasksWithError()
	require.Error(t, hasErr)
	assert.True(t, model.HasUnfinishedSyncTasks(), "DB failure must schedule a poll run so the error is recorded rather than masked as idle")

	summary, err := RunTaskPollingOnceWithError(context.Background(), nil)
	require.Error(t, err)
	assert.NotEmpty(t, summary.QueryError)
}
