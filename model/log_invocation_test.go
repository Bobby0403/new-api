package model

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupInvocationLogTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&Log{}, &Task{}, &User{}))

	prevDB, prevLogDB := DB, LOG_DB
	prevMain, prevLog := common.MainDatabaseType(), common.LogDatabaseType()
	prevConsume, prevExport, prevRedis := common.LogConsumeEnabled, common.DataExportEnabled, common.RedisEnabled
	DB, LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.LogConsumeEnabled = true
	common.DataExportEnabled = false
	common.RedisEnabled = false
	t.Cleanup(func() {
		DB, LOG_DB = prevDB, prevLogDB
		common.SetDatabaseTypes(prevMain, prevLog)
		common.LogConsumeEnabled, common.DataExportEnabled, common.RedisEnabled = prevConsume, prevExport, prevRedis
	})
	return db
}

func TestGetUserLogsByClientInvocationId(t *testing.T) {
	db := setupInvocationLogTestDB(t)
	now := common.GetTimestamp()

	// Seed users
	require.NoError(t, db.Create(&User{Id: 1, Username: "alice", AffCode: "alice1", Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&User{Id: 2, Username: "bob", AffCode: "bob2", Status: common.UserStatusEnabled}).Error)

	// 1) Successful async image task with result URL
	require.NoError(t, db.Create(&Task{
		TaskID:    "task_success_1",
		UserId:    1,
		Status:    TaskStatusSuccess,
		Quota:     83500,
		CreatedAt: now - 120,
		PrivateData: TaskPrivateData{
			ResultURL: "https://tempfile.aiquickdraw.com/image-4k.png",
		},
	}).Error)
	// 2) Failed + refunded task
	require.NoError(t, db.Create(&Task{
		TaskID:     "task_failed_1",
		UserId:     1,
		Status:     TaskStatusFailure,
		Quota:      0,
		FailReason: "Your prompt was blocked by the content safety policy.",
		CreatedAt:  now - 100,
	}).Error)
	// 3) Still-running task
	require.NoError(t, db.Create(&Task{
		TaskID:    "task_running_1",
		UserId:    1,
		Status:    TaskStatusInProgress,
		Quota:     83500,
		CreatedAt: now - 60,
	}).Error)

	// Seed logs:
	// - inv-1 (success)
	// - inv-10 (prefix collision trap)
	// - inv-fail (consume + refund sharing request_id)
	// - inv-running (in progress)
	// - inv-old (older than 30 min window)
	// - inv-1 for user 2 (cross-user isolation)
	logs := []Log{
		{
			UserId: 1, CreatedAt: now - 120, Type: LogTypeConsume, Quota: 83500,
			RequestId: "req-success-1",
			Other:     `{"is_task":true,"task_id":"task_success_1","client_invocation_id":"inv-1"}`,
		},
		{
			UserId: 1, CreatedAt: now - 115, Type: LogTypeConsume, Quota: 100,
			RequestId: "req-prefix-trap",
			Other:     `{"is_task":true,"client_invocation_id":"inv-10"}`,
		},
		{
			UserId: 1, CreatedAt: now - 100, Type: LogTypeConsume, Quota: 83500,
			RequestId: "req-fail-1",
			Other:     `{"is_task":true,"task_id":"task_failed_1","client_invocation_id":"inv-fail"}`,
		},
		{
			UserId: 1, CreatedAt: now - 90, Type: LogTypeRefund, Quota: 83500,
			RequestId: "req-fail-1",
			Other:     `{"is_task":true,"task_id":"task_failed_1","reason":"task failed"}`,
		},
		{
			UserId: 1, CreatedAt: now - 60, Type: LogTypeConsume, Quota: 83500,
			RequestId: "req-running-1",
			Other:     `{"is_task":true,"task_id":"task_running_1","client_invocation_id":"inv-running"}`,
		},
		{
			UserId: 1, CreatedAt: now - 3600, Type: LogTypeConsume, Quota: 83500,
			RequestId: "req-old-1",
			Other:     `{"is_task":true,"client_invocation_id":"inv-old"}`,
		},
		{
			UserId: 2, CreatedAt: now - 50, Type: LogTypeConsume, Quota: 999,
			RequestId: "req-bob-1",
			Other:     `{"is_task":true,"client_invocation_id":"inv-1"}`,
		},
	}
	for i := range logs {
		require.NoError(t, db.Create(&logs[i]).Error)
	}

	t.Run("success task returns exact match with result_url and excludes prefix trap and other users", func(t *testing.T) {
		got, total, err := GetUserLogs(1, LogFilter{ClientInvocationId: "inv-1"}, 0, 100)
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		assert.Equal(t, "req-success-1", got[0].RequestId)
		assert.Equal(t, 83500, got[0].Quota)
		require.NotNil(t, got[0].Task)
		assert.Equal(t, "task_success_1", got[0].Task.TaskId)
		assert.Equal(t, string(TaskStatusSuccess), got[0].Task.Status)
		assert.True(t, got[0].Task.Terminal)
		assert.Equal(t, "https://tempfile.aiquickdraw.com/image-4k.png", got[0].Task.ResultUrl)
		assert.Empty(t, got[0].Task.FailReason)
	})

	t.Run("failed task returns both consume and refund logs with fail_reason and empty result_url", func(t *testing.T) {
		got, total, err := GetUserLogs(1, LogFilter{ClientInvocationId: "inv-fail"}, 0, 100)
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		require.Len(t, got, 2)
		var consumed, refunded int
		for _, item := range got {
			assert.Equal(t, "req-fail-1", item.RequestId)
			require.NotNil(t, item.Task)
			assert.True(t, item.Task.Terminal)
			assert.Equal(t, string(TaskStatusFailure), item.Task.Status)
			assert.Equal(t, 0, item.Task.Quota)
			assert.Empty(t, item.Task.ResultUrl)
			assert.Contains(t, item.Task.FailReason, "content safety policy")
			if item.Type == LogTypeConsume {
				consumed += item.Quota
			} else if item.Type == LogTypeRefund {
				refunded += item.Quota
			}
		}
		assert.Equal(t, 83500, consumed)
		assert.Equal(t, 83500, refunded)
	})

	t.Run("in-progress task reports terminal=false and empty result_url", func(t *testing.T) {
		got, total, err := GetUserLogs(1, LogFilter{ClientInvocationId: "inv-running"}, 0, 100)
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		require.NotNil(t, got[0].Task)
		assert.False(t, got[0].Task.Terminal)
		assert.Equal(t, string(TaskStatusInProgress), got[0].Task.Status)
		assert.Empty(t, got[0].Task.ResultUrl)
	})

	t.Run("default 30 minute window excludes stale logs", func(t *testing.T) {
		got, total, err := GetUserLogs(1, LogFilter{ClientInvocationId: "inv-old"}, 0, 100)
		require.NoError(t, err)
		assert.Equal(t, int64(0), total)
		assert.Empty(t, got)
	})

	t.Run("invalid invocation_id rejected", func(t *testing.T) {
		_, _, err := GetUserLogs(1, LogFilter{ClientInvocationId: "bad%wildcard"}, 0, 100)
		require.Error(t, err)
	})

	t.Run("RecordConsumeLog captures X-Enjoyser-Invocation-Id automatically", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		ctx.Request.Header.Set(ClientInvocationIdHeader, "inv_chat_auto_1")
		ctx.Set("username", "alice")
		ctx.Set(common.RequestIdKey, "req-chat-auto-1")
		RecordConsumeLog(ctx, 1, RecordConsumeLogParams{
			ModelName: "gpt-4o",
			Quota:     420,
		})
		got, total, err := GetUserLogs(1, LogFilter{ClientInvocationId: "inv_chat_auto_1"}, 0, 100)
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, got, 1)
		assert.Equal(t, "req-chat-auto-1", got[0].RequestId)
		assert.Equal(t, 420, got[0].Quota)
		assert.Nil(t, got[0].Task)
	})
}
