# 0025. planner connector 加只读的 planner_list_workouts

> 2026-12-19。补充 [ADR 0020](0020-mcp-planner-week-progress-read-only.md)（计划在 MCP 上只读）和
> [ADR 0024](0024-planner-connector-and-synced-exercise-library.md)（独立的 planner connector）。

## Context

agent 排健身计划要看历史："最近 30 天练了什么""上次做的哪种 push-up、用多重"。`GetWeekProgress` 只给按周的
打卡计数，不给动作和重量。`ListWorkouts`（`GET /api/v1/planner/workouts`，可按日期、习惯、动作名、`doc`、
`limit` 过滤）有这些，但只有 PAT 能走 HTTP 调：手机和 claude.ai 上的 agent 用不了。

需求文档 §2.5 的工具清单里本来就有 `planner_list_workouts`；这条 ADR 记下它先于其余工具上线，
以及它带来的几个取舍。

## Decision

**planner connector（`/mcp/planner`）加只读工具 `planner_list_workouts`，对应 `PlannerService_ListWorkouts`。**
知识库 MCP（`/mcp`）不加。

- **不违背 ADR 0020 的只读原则**：它只报告事实（做过什么），不写任何东西，也不判断。ADR 0020 要防的是
  agent 替人打卡，这个工具碰不到打卡。
- **scope 不变**：读工具不要求特定 scope，只要 token 是发给 `/mcp/planner` 这个资源的就能调（和 `/mcp` 上
  GET 工具的做法一致）；只有写工具才检查 `planner:write`。所以它不需要新 scope，现有的授权流程不变。
- **已知局限写进工具描述**：它只返回带 `workout` 的打卡。只打勾、没记动作的打卡（比如睡前拉伸）查不到，
  这种用 `planner_get_week_progress` 数。

## 上下文预算

planner connector 的 `tools/list` 上限是 16 KB（需求 §2.5）。实测每个工具的定义大小
（含描述、input schema、output schema）：

| 工具 | 合计 | 其中 output schema |
|---|---|---|
| `planner_get_conventions` | 1.3 KB | 0.5 KB |
| `planner_get_week_progress` | 7.9 KB | 6.7 KB |
| `planner_list_workouts` | 4.7 KB | 3.2 KB |
| 合计 | **13.9 KB** | |

三个工具已经用掉 87%。需求清单里一共 13 个工具（待办、动作库、计划训练的 schema 都不小），**按现在这样
从 OpenAPI 直接生成，16 KB 放不下**。大头是 output schema：MCP 的 `outputSchema` 是可选的，模型调用后
拿到的结果本来就带结构。

**结果（2026-12-19，13 个工具补齐后）**：planner 端点的工具不带 `outputSchema`，描述里写明返回什么；`tools/list` 实测 **12.4 KB**，在预算之内。
下面是当时的分析：补齐工具清单时要先定办法，候选有两个——
1. planner 端点的工具不带 `outputSchema`（预计能省一半以上），描述里写清返回什么；
2. 手写精简的 schema，不用 OpenAPI 生成的。

测试 `TestPlannerToolsStayWithinTheContextBudget` 守着 16 KB，超了会红。

## Consequences

- planner 端点现在 13 个工具，其中 4 个写工具（建待办、改日期、完成待办、设计划训练），写工具要 `planner:write`。
- 工具名由 `plannerToolNames` 映射；描述后追加的说明放在 `plannerToolNotes`。
