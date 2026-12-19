package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/server/auth"
)

// seenCall is one request the planner tools made to the in-process API.
type seenCall struct {
	Method string
	URL    string
	Body   map[string]any
}

// plannerAPI is a stand-in for the planner REST API that records what the tools send and answers from todos.
type plannerAPI struct {
	todos map[string]map[string]any // by path
	calls []seenCall
}

func newPlannerToolsServer(t *testing.T, scope string, api *plannerAPI) *echo.Echo {
	t.Helper()
	echoServer := echo.New()
	echoServer.Any("/api/v1/planner/*", func(c *echo.Context) error {
		request := c.Request()
		call := seenCall{Method: request.Method, URL: request.URL.RequestURI()}
		if data, _ := io.ReadAll(request.Body); len(data) > 0 {
			_ = json.Unmarshal(data, &call.Body)
		}
		api.calls = append(api.calls, call)
		if todo, ok := api.todos[request.URL.Path]; ok && request.Method == http.MethodGet {
			return c.JSON(http.StatusOK, todo)
		}
		if request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/api/v1/planner/todos/") {
			return c.JSON(http.StatusNotFound, map[string]any{"code": 5, "message": "todo not found"})
		}
		return c.JSON(http.StatusOK, map[string]any{"ok": "yes"})
	})
	service, err := NewMCPService(&profile.Profile{Version: "test-version"}, echoServer, &resourceStub{
		stubAuthorizer: stubAuthorizer{acceptToken: "kb-token", scope: auth.MCPScopeRead},
		tokens:         map[string]string{"/mcp/planner": "planner-token"},
		scopes:         map[string]string{"/mcp/planner": scope},
	})
	require.NoError(t, err)
	service.RegisterRoutes(echoServer)
	return echoServer
}

func callTool(t *testing.T, echoServer *echo.Echo, name string, arguments map[string]any) (isError bool, text string) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": arguments}})
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodPost, "/mcp/planner", strings.NewReader(string(payload)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer planner-token")
	recorder := httptest.NewRecorder()
	echoServer.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var response struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.NotEmpty(t, response.Result.Content)
	return response.Result.IsError, response.Result.Content[0].Text
}

func TestPlannedWorkoutToolPreviewsByDefaultAndKeepsItsRules(t *testing.T) {
	api := &plannerAPI{}
	echoServer := newPlannerToolsServer(t, auth.PlannerScopeRead+" "+auth.PlannerScopeWrite, api)
	arguments := map[string]any{"habit": "planner/habits/a", "date": "2026-12-21", "localDate": "2026-12-20"}

	isError, _ := callTool(t, echoServer, "planner_set_planned_workout", arguments)
	require.False(t, isError)
	require.Len(t, api.calls, 1)
	require.Equal(t, http.MethodPost, api.calls[0].Method)
	require.Equal(t, true, api.calls[0].Body["dryRun"], "a preview unless the caller says otherwise")
	require.Equal(t, true, api.calls[0].Body["strict"])

	arguments["dryRun"] = false
	arguments["workout"] = map[string]any{"exercises": []any{map[string]any{"name": "Hip thrust", "doc": "memos/abc", "reps": []any{12, 12}}}}
	isError, _ = callTool(t, echoServer, "planner_set_planned_workout", arguments)
	require.False(t, isError)
	require.Equal(t, false, api.calls[1].Body["dryRun"])
	require.Equal(t, true, api.calls[1].Body["strict"], "the agent cannot switch the rules off")

	// An exercise without a guide never reaches the API.
	arguments["workout"] = map[string]any{"exercises": []any{map[string]any{"name": "No doc"}}}
	isError, _ = callTool(t, echoServer, "planner_set_planned_workout", arguments)
	require.True(t, isError)
	require.Len(t, api.calls, 2)

	// Nor can the agent send strict itself.
	arguments["workout"] = nil
	arguments["strict"] = false
	isError, _ = callTool(t, echoServer, "planner_set_planned_workout", arguments)
	require.True(t, isError)
}

func TestWriteToolsNeedThePlannerWriteScope(t *testing.T) {
	api := &plannerAPI{}
	echoServer := newPlannerToolsServer(t, auth.PlannerScopeRead, api)

	isError, text := callTool(t, echoServer, "planner_create_todo", map[string]any{"title": "续签护照", "localDate": "2026-12-20"})
	require.True(t, isError)
	require.Contains(t, text, auth.PlannerScopeWrite)
	isError, _ = callTool(t, echoServer, "planner_set_planned_workout", map[string]any{"habit": "planner/habits/a", "date": "2026-12-21", "localDate": "2026-12-20"})
	require.True(t, isError)
	require.Empty(t, api.calls)

	// Reads are open to a read-only connection.
	isError, _ = callTool(t, echoServer, "planner_list_habits", map[string]any{})
	require.False(t, isError)
}

func TestCreateTodoSendsTheFieldsItIsGiven(t *testing.T) {
	api := &plannerAPI{}
	echoServer := newPlannerToolsServer(t, auth.PlannerScopeWrite, api)

	isError, _ := callTool(t, echoServer, "planner_create_todo", map[string]any{
		"title": "续签护照", "date": "2027-03-01", "note": "截止 5 月\n\n- 带照片", "important": true, "localDate": "2026-12-20",
	})
	require.False(t, isError)
	require.Equal(t, "/api/v1/planner/todos?localDate=2026-12-20", api.calls[0].URL)
	require.Equal(t, map[string]any{"title": "续签护照", "date": "2027-03-01", "note": "截止 5 月\n\n- 带照片", "important": true}, api.calls[0].Body)
}

func TestRescheduleTodoPostponesLaterAndCorrectsEarlier(t *testing.T) {
	api := &plannerAPI{todos: map[string]map[string]any{"/api/v1/planner/todos/t1": {"name": "planner/todos/t1", "date": "2026-12-22"}}}
	echoServer := newPlannerToolsServer(t, auth.PlannerScopeWrite, api)

	isError, _ := callTool(t, echoServer, "planner_reschedule_todo", map[string]any{"name": "planner/todos/t1", "date": "2026-12-25", "localDate": "2026-12-20"})
	require.False(t, isError)
	last := api.calls[len(api.calls)-1]
	require.Equal(t, http.MethodPost, last.Method)
	require.Equal(t, "/api/v1/planner/todos/t1:postpone", last.URL)
	require.Equal(t, map[string]any{"date": "2026-12-25", "localDate": "2026-12-20"}, last.Body)

	isError, _ = callTool(t, echoServer, "planner_reschedule_todo", map[string]any{"name": "t1", "date": "2026-12-21", "localDate": "2026-12-20"})
	require.False(t, isError)
	last = api.calls[len(api.calls)-1]
	require.Equal(t, http.MethodPatch, last.Method)
	require.Contains(t, last.URL, "updateMask=date")
	require.Equal(t, map[string]any{"date": "2026-12-21"}, last.Body)

	isError, _ = callTool(t, echoServer, "planner_reschedule_todo", map[string]any{"name": "planner/todos/gone", "date": "2026-12-25", "localDate": "2026-12-20"})
	require.True(t, isError)
}

func TestCompleteTodoRefusesAHabitTodo(t *testing.T) {
	api := &plannerAPI{todos: map[string]map[string]any{
		"/api/v1/planner/todos/plain": {"name": "planner/todos/plain", "date": "2026-12-22"},
		"/api/v1/planner/todos/habit": {"name": "planner/todos/habit", "date": "2026-12-22", "habit": "planner/habits/a"},
	}}
	echoServer := newPlannerToolsServer(t, auth.PlannerScopeWrite, api)

	isError, text := callTool(t, echoServer, "planner_complete_todo", map[string]any{"name": "planner/todos/habit", "localDate": "2026-12-22"})
	require.True(t, isError)
	require.Contains(t, text, "check in")
	for _, call := range api.calls {
		require.Equal(t, http.MethodGet, call.Method, "nothing was changed")
	}

	isError, _ = callTool(t, echoServer, "planner_complete_todo", map[string]any{"name": "planner/todos/plain", "localDate": "2026-12-22"})
	require.False(t, isError)
	last := api.calls[len(api.calls)-1]
	require.Equal(t, http.MethodPatch, last.Method)
	require.Contains(t, last.URL, "updateMask=status")
	require.Equal(t, map[string]any{"status": "DONE"}, last.Body)
}

func TestListToolsPassRepeatedAndHiddenParameters(t *testing.T) {
	api := &plannerAPI{}
	echoServer := newPlannerToolsServer(t, auth.PlannerScopeRead, api)

	isError, _ := callTool(t, echoServer, "planner_get_exercises", map[string]any{"docs": []any{"memos/a", "memos/b"}})
	require.False(t, isError)
	require.Contains(t, api.calls[0].URL, "docs=memos%2Fa&docs=memos%2Fb")

	// includeSummary is not the agent's to ask: the list stays light.
	isError, _ = callTool(t, echoServer, "planner_list_exercises", map[string]any{"includeSummary": true})
	require.True(t, isError)
}
