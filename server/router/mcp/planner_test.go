package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"

	"github.com/usememos/memos/internal/profile"
	"github.com/usememos/memos/server/auth"
)

// resourceStub guards each endpoint with its own token, as the real authorizer binds a token to one resource.
type resourceStub struct {
	stubAuthorizer
	tokens map[string]string // resource path -> accepted token
	scopes map[string]string // resource path -> scope granted
}

func (a *resourceStub) AuthorizeResourceRequest(request *http.Request, path string) (string, string, error) {
	if token := auth.ExtractBearerToken(request.Header.Get("Authorization")); token == "" || token != a.tokens[path] {
		return "", "", http.ErrNoCookie
	}
	return "Bearer internal-token", a.scopes[path], nil
}

func (*resourceStub) ResourceMetadataURLFor(_ *http.Request, path string) string {
	return "https://kb.example.com/.well-known/oauth-protected-resource" + path
}

func newPlannerTestServer(t *testing.T) *echo.Echo {
	t.Helper()
	return newAuthorizedTestService(t, &resourceStub{
		stubAuthorizer: stubAuthorizer{acceptToken: "kb-token", scope: auth.MCPScopeRead},
		tokens:         map[string]string{"/mcp/planner": "planner-token", "/mcp": "kb-token"},
		scopes:         map[string]string{"/mcp/planner": auth.PlannerScopeRead, "/mcp": auth.MCPScopeRead},
	})
}

func rpc(t *testing.T, echoServer *echo.Echo, path, token, method string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{}}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	echoServer.ServeHTTP(recorder, request)
	return recorder
}

func toolNames(t *testing.T, recorder *httptest.ResponseRecorder) []string {
	t.Helper()
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var response struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	names := []string{}
	for _, tool := range response.Result.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestPlannerEndpointChallengesWithItsOwnResourceMetadata(t *testing.T) {
	recorder := rpc(t, newPlannerTestServer(t), "/mcp/planner", "", "tools/list")

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	require.Equal(t, `Bearer resource_metadata="https://kb.example.com/.well-known/oauth-protected-resource/mcp/planner"`,
		recorder.Header().Get("WWW-Authenticate"))
}

func TestEachEndpointOnlyAcceptsItsOwnToken(t *testing.T) {
	echoServer := newPlannerTestServer(t)

	require.Equal(t, http.StatusUnauthorized, rpc(t, echoServer, "/mcp/planner", "kb-token", "tools/list").Code)
	require.Equal(t, http.StatusUnauthorized, rpc(t, echoServer, "/mcp", "planner-token", "tools/list").Code)
}

func TestEachEndpointListsItsOwnTools(t *testing.T) {
	echoServer := newPlannerTestServer(t)

	planner := toolNames(t, rpc(t, echoServer, "/mcp/planner", "planner-token", "tools/list"))
	require.ElementsMatch(t, []string{
		"planner_get_conventions", "planner_get_week_progress", "planner_list_workouts", "planner_list_habits",
		"planner_list_exercises", "planner_get_exercises", "planner_list_todos", "planner_list_todo_changes",
		"planner_get_todo", "planner_create_todo", "planner_reschedule_todo", "planner_complete_todo", "planner_set_planned_workout",
	}, planner)
	for _, name := range planner {
		require.True(t, strings.HasPrefix(name, "planner_"), name)
	}

	knowledge := toolNames(t, rpc(t, echoServer, "/mcp", "kb-token", "tools/list"))
	require.Contains(t, knowledge, "memo_get_memo")
	require.NotContains(t, knowledge, "planner_get_conventions")
}

// The tools/list result stays resident in the model's context, so the planner endpoint's is capped (ADR 0020, 0024).
func TestPlannerToolsStayWithinTheContextBudget(t *testing.T) {
	const budget = 16 * 1024
	recorder := rpc(t, newPlannerTestServer(t), "/mcp/planner", "planner-token", "tools/list")
	require.Equal(t, http.StatusOK, recorder.Code)
	require.LessOrEqual(t, recorder.Body.Len(), budget)
}

func TestPlannerEndpointWorksWithoutAnAuthorizer(t *testing.T) {
	echoServer := echo.New()
	service, err := NewMCPService(&profile.Profile{Version: "test-version"}, echoServer, nil)
	require.NoError(t, err)
	service.RegisterRoutes(echoServer)

	require.Contains(t, toolNames(t, rpc(t, echoServer, "/mcp/planner", "", "tools/list")), "planner_get_conventions")
}

// planner_list_workouts is a read tool: a connection granted only planner:read may call it, and the limit
// the REST description lacks (workout-less check-ins are not listed) is in its description.
func TestPlannerListWorkoutsIsAReadToolWithItsLimitStated(t *testing.T) {
	service, err := NewMCPService(&profile.Profile{Version: "test-version"}, echo.New(), nil)
	require.NoError(t, err)

	operation := service.planner.operationsByTool["planner_list_workouts"]
	require.NotNil(t, operation)
	require.Equal(t, http.MethodGet, operation.Method)
	for name, registered := range service.planner.operationsByTool {
		write := slices.Contains([]string{"planner_create_todo", "planner_reschedule_todo", "planner_complete_todo", "planner_set_planned_workout"}, name)
		require.Equal(t, write, registered.Method != http.MethodGet, name)
	}

	recorder := rpc(t, newPlannerTestServer(t), "/mcp/planner", "planner-token", "tools/list")
	var response struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	found := false
	for _, tool := range response.Result.Tools {
		if tool.Name == "planner_list_workouts" {
			found = true
			require.Contains(t, tool.Description, "only check-ins that carry a workout")
			require.Contains(t, tool.Description, "planner_get_week_progress")
		}
	}
	require.True(t, found)
}
