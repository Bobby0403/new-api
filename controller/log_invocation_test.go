package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetUserLogsSupportsInvocationIdQuery(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.Task{}, &model.User{}))
	useLogExportDatabases(t, db, db, common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)

	now := common.GetTimestamp()
	require.NoError(t, db.Create(&model.Task{
		TaskID:    "task_ctrl_1",
		UserId:    7,
		Status:    model.TaskStatusSuccess,
		Quota:     83500,
		CreatedAt: now - 30,
		PrivateData: model.TaskPrivateData{
			ResultURL: "https://cdn.example/out-4k.png",
		},
	}).Error)
	require.NoError(t, db.Create(&model.Log{
		UserId:    7,
		CreatedAt: now - 30,
		Type:      model.LogTypeConsume,
		Quota:     83500,
		RequestId: "req-ctrl-1",
		Other:     `{"is_task":true,"task_id":"task_ctrl_1","client_invocation_id":"inv-ctrl-1"}`,
	}).Error)

	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/log/self?invocation_id=inv-ctrl-1&type=0&p=1&page_size=100", nil)
	ctx.Set("id", 7)
	ctx.Set("role", common.RoleAdminUser)
	GetUserLogs(ctx)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			Total int          `json:"total"`
			Items []*model.Log `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, common.UnmarshalJsonStr(rec.Body.String(), &resp))
	assert.True(t, resp.Success)
	assert.Equal(t, 1, resp.Data.Total)
	require.Len(t, resp.Data.Items, 1)
	assert.Equal(t, "req-ctrl-1", resp.Data.Items[0].RequestId)
	require.NotNil(t, resp.Data.Items[0].Task)
	assert.True(t, resp.Data.Items[0].Task.Terminal)
	assert.Equal(t, "https://cdn.example/out-4k.png", resp.Data.Items[0].Task.ResultUrl)
}
