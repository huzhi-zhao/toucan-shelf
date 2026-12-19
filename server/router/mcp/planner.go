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
}

// plannerToolNames gives the planner tools the names the requirement lists, where the ones derived from the
// operation IDs would be awkward.
var plannerToolNames = map[string]string{
	"PlannerService_GetPlannerConventions": "planner_get_conventions",
}

const plannerServerInstructions = `Planner connector: the user's habit plan, todos and exercise library.
Read the planning conventions (planner_get_conventions) before planning anything.`

func newPlannerEndpoint(registry map[string]*openAPIOperation, adapter *apiAdapter, version string) (*endpoint, error) {
	tools, operations, err := buildTools(registry, plannerOperationIDs, plannerToolNames)
	if err != nil {
		return nil, err
	}
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "memos-planner", Version: version}, &sdkmcp.ServerOptions{
		Instructions: plannerServerInstructions,
	})
	for _, tool := range tools {
		server.AddTool(tool, newMCPToolHandlerFor(adapter, operations[tool.Name], auth.PlannerScopeWrite))
	}
	return &endpoint{path: plannerEndpointPath, operationsByTool: operations, handler: newStreamableHandler(server)}, nil
}
