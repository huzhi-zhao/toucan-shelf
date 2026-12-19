package mcp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pkg/errors"

	"github.com/usememos/memos/server/auth"
)

// plannerEndpointPath is the planner MCP endpoint: an endpoint of its own, with its own tools and OAuth scopes
// (planner:read, planner:write), served beside the knowledge base's /mcp. See
// docs/dev/requirements/planner-agent-connector.md §2.5 and ADRs 0024 and 0025.
const plannerEndpointPath = "/mcp/planner"

const plannerServerInstructions = `Planner connector: the user's habit plan, todos and exercise library.
Before planning workouts read the conventions (planner_get_conventions) and pick exercises from the library (planner_list_exercises, planner_get_exercises).
Past training: planner_list_workouts. Progress by week: planner_get_week_progress.
Todos belong to the user: create one only for something only they can do, and close or move one only when they ask in this conversation.
A workout plan is set in two steps: planner_set_planned_workout previews it (dryRun defaults to true); show the user and write only after they agree.
Dates are YYYY-MM-DD in the user's calendar; ask for today's date if you do not know it.`

// plannerDerivedTool is a planner tool that is one operation of the OpenAPI spec, with the names and description
// the connector gives it. Its output schema is left out: the planner endpoint's tools/list stays within a
// budget (ADR 0025), and a result is read from its text anyway.
type plannerDerivedTool struct {
	OperationID string
	Name        string
	// Description replaces the operation's own, when the REST text says more than an agent needs.
	Description string
	// Note is appended to the description.
	Note string
	// Hide lists parameters left out of the input schema.
	Hide []string
}

var plannerDerivedTools = []plannerDerivedTool{
	{OperationID: "PlannerService_GetPlannerConventions", Name: "planner_get_conventions",
		Description: "The user's planning rules for a domain (\"workout\"), written for you to follow when planning: how often, which groups, what not to do, equipment limits, the format to use. Read it before planning. NOT_FOUND when none was synced."},
	{OperationID: "PlannerService_GetWeekProgress", Name: "planner_get_week_progress",
		Description: "How the habit plan went, week by week: the week containing `date` and, with `weeks`, the weeks before it. Each habit's check-ins against its weekly goal, the habit todos with their planned workouts and who planned them, and the week's notes. Facts only: whether a week passed is for you to judge."},
	{OperationID: "PlannerService_ListWorkouts", Name: "planner_list_workouts",
		Description: "Check-ins that carry a workout, newest first: what was done last time, how often one trained, how weights changed. Filter by date range, habit, exercise name or guide doc.",
		Note:        "Limit: only check-ins that carry a workout are returned. A check-in that was just ticked, with no exercises recorded (a bedtime stretch, say), is not listed here: use planner_get_week_progress to count those."},
	{OperationID: "PlannerService_ListHabits", Name: "planner_list_habits",
		Description: "The user's habits: title, color and archived state. Which are in use on a day and their weekly goals are in planner_get_week_progress."},
	{OperationID: "PlannerService_ListExercises", Name: "planner_list_exercises",
		Description: "The exercise library, synced from the user's knowledge base: name, aliases, category (strength, stretch, yoga), group, where it can be done (gym, bedroom), equipment, status (selected, preferred, candidate, avoid) and the guide doc. Without the summaries: read those with planner_get_exercises. Filter by category, group, location or status; at most 100 per page, next_page_token continues.",
		Hide:        []string{"includeSummary"}},
	{OperationID: "PlannerService_BatchGetExercises", Name: "planner_get_exercises",
		Description: "Library entries by guide doc (memos/{uid}), at most 20, each with its agent summary: key points, common mistakes, cautions, the starting amount and how to add to it."},
	{OperationID: "PlannerService_ListOpenTodos", Name: "planner_list_todos",
		Description: "Every unfinished todo, dated or not, by date (undated last), habit todos included. A done or cancelled todo is not listed: see planner_list_todo_changes."},
	{OperationID: "PlannerService_ListTodoChanges", Name: "planner_list_todo_changes",
		Description: "Todos created or changed since a time, done and cancelled ones too, and the ones deleted since then. Pass next_updated_since from the result as the next call's updated_since; a change in that very second comes again, so de-duplicate by name."},
}

// plannerRawTool is a planner tool the connector builds its request for by hand: the REST operation takes a
// whole resource, a path the OpenAPI generator cannot express, or rules the agent should not have to know.
type plannerRawTool struct {
	Name        string
	Description string
	Input       jsonSchema
	// Write marks a tool that changes data: it needs planner:write.
	Write bool
	Run   func(ctx context.Context, call plannerCall, args map[string]any) (*sdkmcp.CallToolResult, error)
}

// plannerCall makes the in-process API calls of one tool call, as the caller.
type plannerCall struct {
	adapter       *apiAdapter
	authorization string
	origin        string
}

// do calls the API and returns the decoded result, or a tool error result when the call failed.
func (c plannerCall) do(ctx context.Context, method, path string, query url.Values, body any) (any, *sdkmcp.CallToolResult) {
	status, value, err := c.adapter.do(ctx, method, path, query, body, c.authorization, c.origin)
	if err != nil {
		return nil, newToolErrorResult(err.Error())
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, newToolErrorResult(apiErrorMessage(status, value))
	}
	return value, nil
}

func todoPath(name string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(name), "planner/todos/")
	if id == "" || strings.Contains(id, "/") {
		return "", errors.New("name must be a todo name like planner/todos/{id}")
	}
	return "/api/v1/planner/todos/" + url.PathEscape(id), nil
}

func stringArg(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return strings.TrimSpace(value)
}

func schemaObject(required []string, properties map[string]any) jsonSchema {
	return jsonSchema{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

func stringProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

const (
	todoNameDescription  = "The todo's name, planner/todos/{id}."
	localDateDescription = "The user's today, YYYY-MM-DD."
)

var plannerRawTools = []plannerRawTool{
	{
		Name:        "planner_get_todo",
		Description: "One todo: title, date, status, note, importance, who made it, linked documents. A deleted todo is NOT_FOUND.",
		Input:       schemaObject([]string{"name"}, map[string]any{"name": stringProp(todoNameDescription)}),
		Run: func(ctx context.Context, call plannerCall, args map[string]any) (*sdkmcp.CallToolResult, error) {
			path, err := todoPath(stringArg(args, "name"))
			if err != nil {
				return newToolErrorResult(err.Error()), nil
			}
			value, failed := call.do(ctx, http.MethodGet, path, nil, nil)
			if failed != nil {
				return failed, nil
			}
			return newStructuredToolResult(value)
		},
	},
	{
		Name: "planner_create_todo",
		Description: "Add a todo for the user, marked as made by an agent. Only for something only the user can do (sign, pay, call, decide) and only after they agreed; check planner_list_todos first so it is not a duplicate. " +
			"title is one action, without reasons or dates; date is the day to start on (a deadline goes in note); note takes basic Markdown.",
		Input: schemaObject([]string{"title", "localDate"}, map[string]any{
			"title":     stringProp("One action, at most 200 characters."),
			"date":      stringProp("The day to start on, YYYY-MM-DD; leave out for none. Not before today."),
			"note":      stringProp("Deadline, reason, source. Basic Markdown."),
			"important": map[string]any{"type": "boolean", "description": "Only when the consequence is irreversible or costly."},
			"memos":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Linked documents, memos/{uid}."},
			"localDate": stringProp(localDateDescription),
		}),
		Write: true,
		Run: func(ctx context.Context, call plannerCall, args map[string]any) (*sdkmcp.CallToolResult, error) {
			body := map[string]any{}
			for _, key := range []string{"title", "date", "note", "important", "memos"} {
				if value, ok := args[key]; ok {
					body[key] = value
				}
			}
			value, failed := call.do(ctx, http.MethodPost, "/api/v1/planner/todos", url.Values{"localDate": {stringArg(args, "localDate")}}, body)
			if failed != nil {
				return failed, nil
			}
			return newStructuredToolResult(value)
		},
	},
	{
		Name: "planner_reschedule_todo",
		Description: "Move an unfinished todo to another date, only when the user asks. Moving it later counts as a postponement (the original date and the count are kept); moving it earlier corrects the date. " +
			"A habit todo keeps its date and can only be postponed.",
		Input: schemaObject([]string{"name", "date", "localDate"}, map[string]any{
			"name":      stringProp(todoNameDescription),
			"date":      stringProp("The new date, YYYY-MM-DD, not before today."),
			"localDate": stringProp(localDateDescription),
		}),
		Write: true,
		Run: func(ctx context.Context, call plannerCall, args map[string]any) (*sdkmcp.CallToolResult, error) {
			path, err := todoPath(stringArg(args, "name"))
			if err != nil {
				return newToolErrorResult(err.Error()), nil
			}
			date, localDate := stringArg(args, "date"), stringArg(args, "localDate")
			current, failed := call.do(ctx, http.MethodGet, path, nil, nil)
			if failed != nil {
				return failed, nil
			}
			todo, _ := current.(map[string]any)
			if date > stringOf(todo["date"]) && stringOf(todo["date"]) != "" {
				value, failed := call.do(ctx, http.MethodPost, path+":postpone", nil, map[string]any{"date": date, "localDate": localDate})
				if failed != nil {
					return failed, nil
				}
				return newStructuredToolResult(value)
			}
			value, failed := call.do(ctx, http.MethodPatch, path,
				url.Values{"updateMask": {"date"}, "localDate": {localDate}}, map[string]any{"date": date})
			if failed != nil {
				return failed, nil
			}
			return newStructuredToolResult(value)
		},
	},
	{
		Name: "planner_complete_todo",
		Description: "Mark a todo done, ONLY when the user says in this conversation that they did it. Todos are mainly handled by the user in the app. " +
			"A habit todo is refused: completing it is a check-in, which only the user makes. There is no tool to cancel or delete a todo.",
		Input: schemaObject([]string{"name", "localDate"}, map[string]any{
			"name":      stringProp(todoNameDescription),
			"localDate": stringProp(localDateDescription),
		}),
		Write: true,
		Run: func(ctx context.Context, call plannerCall, args map[string]any) (*sdkmcp.CallToolResult, error) {
			path, err := todoPath(stringArg(args, "name"))
			if err != nil {
				return newToolErrorResult(err.Error()), nil
			}
			current, failed := call.do(ctx, http.MethodGet, path, nil, nil)
			if failed != nil {
				return failed, nil
			}
			if todo, _ := current.(map[string]any); stringOf(todo["habit"]) != "" {
				return newToolErrorResult("this is a habit todo: completing it would check in the habit, which only the user does"), nil
			}
			value, failed := call.do(ctx, http.MethodPatch, path,
				url.Values{"updateMask": {"status"}, "localDate": {stringArg(args, "localDate")}}, map[string]any{"status": "DONE"})
			if failed != nil {
				return failed, nil
			}
			return newStructuredToolResult(value)
		},
	},
	{
		Name: "planner_set_planned_workout",
		Description: "Plan the workout of a habit on a day (on that day's habit todo; one is made if there is none), replacing any plan it had; an empty workout clears it. " +
			"dryRun defaults to TRUE: it only reports what would happen (action, the plan before and after, problems) and writes nothing. Show that to the user and, once they agree, call again with dryRun false. " +
			"Every exercise needs `doc`, its library guide (planner_list_exercises), and one marked avoid is refused. A plan the user set in the app is not overwritten. The day is today or later.",
		Input: schemaObject([]string{"habit", "date", "localDate"}, map[string]any{
			"habit":     stringProp("The habit, planner/habits/{id} (planner_list_habits)."),
			"date":      stringProp("The day, YYYY-MM-DD."),
			"localDate": stringProp(localDateDescription),
			"dryRun":    map[string]any{"type": "boolean", "description": "Default true: preview only. Pass false to write."},
			"workout": map[string]any{
				"type":        "object",
				"description": "The whole plan. Leave out or send no exercises to clear.",
				"properties": map[string]any{
					"durationMinutes": map[string]any{"type": "number", "description": "The session's length."},
					"exercises": map[string]any{
						"type": "array", "maxItems": 30,
						"items": schemaObject([]string{"name", "doc"}, map[string]any{
							"name":            stringProp("The library name, as planner_list_exercises gives it."),
							"doc":             stringProp("The guide, memos/{uid}."),
							"reps":            map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Repetitions of each set."},
							"weightKg":        map[string]any{"type": "number", "description": "Kilograms."},
							"durationMinutes": map[string]any{"type": "number"},
							"equipment":       stringProp("Equipment used."),
							"settings":        stringProp("Machine settings."),
							"intensity":       stringProp("How hard, e.g. RPE 7."),
							"note":            stringProp("A note."),
						}),
					},
				},
				"additionalProperties": false,
			},
		}),
		Write: true,
		Run: func(ctx context.Context, call plannerCall, args map[string]any) (*sdkmcp.CallToolResult, error) {
			dryRun := true
			if value, ok := args["dryRun"].(bool); ok {
				dryRun = value
			}
			body := map[string]any{
				"habit": stringArg(args, "habit"), "date": stringArg(args, "date"), "localDate": stringArg(args, "localDate"),
				// The connector's own rules, which the agent cannot switch off.
				"dryRun": dryRun, "strict": true,
			}
			if workout, ok := args["workout"]; ok {
				body["workout"] = workout
			}
			value, failed := call.do(ctx, http.MethodPost, "/api/v1/planner/plannedWorkouts", nil, body)
			if failed != nil {
				return failed, nil
			}
			return newStructuredToolResult(value)
		},
	},
}

func stringOf(value any) string {
	text, _ := value.(string)
	return text
}

// plannerEndpointTools builds the planner endpoint's tools and registers them on server.
func newPlannerEndpoint(registry map[string]*openAPIOperation, adapter *apiAdapter, version string) (*endpoint, error) {
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "ToucanApp Planner", Version: version}, &sdkmcp.ServerOptions{
		Instructions: plannerServerInstructions,
	})
	operations := map[string]*registeredOperation{}

	for _, derived := range plannerDerivedTools {
		operation, ok := registry[derived.OperationID]
		if !ok {
			return nil, errors.Errorf("planner OpenAPI operation %q not found", derived.OperationID)
		}
		tool, registered := buildToolFromOperation(operation)
		tool.Name, registered.ToolName = derived.Name, derived.Name
		tool.Title = titleFromToolName(derived.Name)
		tool.Annotations = annotationsForOperation(operation, tool.Title)
		tool.OutputSchema = nil
		if derived.Description != "" {
			tool.Description = derived.Description
		}
		tool.Description += derived.Note
		if schema, ok := tool.InputSchema.(jsonSchema); ok {
			for _, name := range derived.Hide {
				delete(schema["properties"].(map[string]any), name)
			}
		}
		if _, exists := operations[tool.Name]; exists {
			return nil, errors.Errorf("duplicate MCP tool name %q", tool.Name)
		}
		operations[tool.Name] = registered
		server.AddTool(tool, newMCPToolHandlerFor(adapter, registered, auth.PlannerScopeWrite))
	}

	for _, raw := range plannerRawTools {
		if _, exists := operations[raw.Name]; exists {
			return nil, errors.Errorf("duplicate MCP tool name %q", raw.Name)
		}
		method := http.MethodGet
		if raw.Write {
			method = http.MethodPost
		}
		title := titleFromToolName(raw.Name)
		tool := &sdkmcp.Tool{Name: raw.Name, Title: title, Description: raw.Description, InputSchema: raw.Input, Annotations: annotationsForMethod(method, title)}
		operations[raw.Name] = &registeredOperation{ToolName: raw.Name, Method: method, InputSchema: raw.Input}
		server.AddTool(tool, newPlannerRawHandler(adapter, raw))
	}
	return &endpoint{path: plannerEndpointPath, operationsByTool: operations, handler: newStreamableHandler(server)}, nil
}

// newPlannerRawHandler runs a hand-built tool: the arguments are checked against its schema, a write needs
// planner:write on an OAuth session, and the API calls go out as the caller.
func newPlannerRawHandler(adapter *apiAdapter, raw plannerRawTool) sdkmcp.ToolHandler {
	return func(ctx context.Context, request *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		arguments, err := decodeToolArguments(request)
		if err != nil {
			return newToolErrorResult(err.Error()), nil
		}
		if err := validateToolArguments(raw.Input, arguments); err != nil {
			return newToolErrorResult(err.Error()), nil
		}
		authorization, scope, origin := "", "", ""
		if request.Extra != nil {
			authorization = request.Extra.Header.Get("Authorization")
			scope = request.Extra.Header.Get(scopeHeader)
			origin = request.Extra.Header.Get(originHeader)
		}
		if raw.Write && scope != "" && !hasScope(scope, auth.PlannerScopeWrite) {
			return newToolErrorResult("this connection was not granted the " + auth.PlannerScopeWrite + " scope"), nil
		}
		return raw.Run(ctx, plannerCall{adapter: adapter, authorization: authorization, origin: origin}, arguments)
	}
}
