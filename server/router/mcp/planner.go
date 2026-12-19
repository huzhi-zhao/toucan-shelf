package mcp

import (
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usememos/memos/server/auth"
)

// plannerEndpointPath is the planner MCP endpoint: an endpoint of its own, with its own tools and OAuth scopes
// (planner:read, planner:write), served beside the knowledge base's /mcp. See
// docs/dev/requirements/planner-agent-connector.md §2.5 and ADR 0024.
const plannerEndpointPath = "/mcp/planner"

// plannerOperationIDs is the planner endpoint's tool allowlist, separate from the knowledge base's
// curatedOperationIDs. Keep it small: the tools/list result stays resident in the model's context.
var plannerOperationIDs = []string{
	"PlannerService_GetPlannerConventions",
	"PlannerService_GetWeekProgress",
	"PlannerService_ListWorkouts",
}

// plannerToolNames gives the planner tools the names the requirement lists, where the ones derived from the
// operation IDs would be awkward.
var plannerToolNames = map[string]string{
	"PlannerService_GetPlannerConventions": "planner_get_conventions",
	"PlannerService_ListWorkouts":          "planner_list_workouts",
}

// plannerToolNotes is text appended to a tool's description: what the REST description does not say about
// the tool as an agent meets it.
var plannerToolNotes = map[string]string{
	"PlannerService_ListWorkouts": "\n\nLimit: only check-ins that carry a workout are returned. A check-in that was just ticked, " +
		"with no exercises recorded (a bedtime stretch, say), is not listed here: use planner_get_week_progress to count those.",
}

const plannerServerInstructions = `Planner connector: the user's habit plan, todos and exercise library.
Read the planning conventions (planner_get_conventions) before planning anything.
Past training: planner_list_workouts lists workouts done, newest first, filtered by habit, exercise name or guide doc.`

func newPlannerEndpoint(registry map[string]*openAPIOperation, adapter *apiAdapter, version string) (*endpoint, error) {
	tools, operations, err := buildTools(registry, plannerOperationIDs, plannerToolNames)
	if err != nil {
		return nil, err
	}
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "memos-planner", Version: version}, &sdkmcp.ServerOptions{
		Instructions: plannerServerInstructions,
	})
	for operationID, note := range plannerToolNotes {
		for _, tool := range tools {
			if registered := operations[tool.Name]; registered.OperationID == operationID {
				tool.Description += note
			}
		}
	}
	for _, tool := range tools {
		server.AddTool(tool, newMCPToolHandlerFor(adapter, operations[tool.Name], auth.PlannerScopeWrite))
	}
	return &endpoint{path: plannerEndpointPath, operationsByTool: operations, handler: newStreamableHandler(server)}, nil
}
