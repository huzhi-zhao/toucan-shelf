# 0024. Planner 独立 connector 与同步动作库：外部 agent 只连 app 就能排计划

## Context

外部 agent（Claude Duet 这类常驻助手）要替用户排训练计划、维护待办。排计划要用的东西分在两处：

- 候选动作、排法规则在 Life 知识库：`Health/Exercises/` 的攻略文档（[ADR 0023](0023-exercise-library-is-documents.md)
  定了"攻略文档就是动作库"），以及动作清单、每周运动量、习惯计划里写的频率、分组、禁做动作、器械限制。
- 计划和打卡在 app 的 PlannerService 里。

agent 要排一周计划，得先读懂一堆知识库文档，再去调 app 接口。知识库 MCP（`/mcp`）是一份小白名单
（[ADR 0010](0010-mcp-tool-whitelist-eight-tools.md)），计划在上面只能读每周进度
（[ADR 0020](0020-mcp-planner-week-progress-read-only.md)），写计划只有 bot 的 REST。外部 agent 只能走到一半。

最初考虑过让 agent 同时连知识库 MCP 和 app，由约定文档告诉它去哪读什么。这样每个 agent 都要读懂知识库的结构，
上下文开销大，规则散在几篇自然语言里，agent 也容易读错。

## Decision

**1. 动作库和排法规则同步进 app，知识库仍是唯一来源。** 新增一张动作表和一份排法规则，只由同步接口写入，app 只读展示。
同步方是 toucan-base 仓库的 Claude Code：读知识库，给每个动作总结一段写给 agent 的 `agent_summary`，整份替换写入。

- **动作的身份仍是攻略文档**：动作表主键就是文档 uid，`WorkoutExercise.doc` 不变，已有数据不用迁移。
  ADR 0023 第 1 条的"不另建动作表"由本条取代；第 2–4 条（写入校验、归档后保留、按 `doc` 查询）继续有效。
- 总结交给同步方，因为要用模型；服务端不解析文档内容（和 0023 第 2 条不解析 frontmatter 的理由一致）。
- 同步是整份替换：请求里没有的动作就删掉，只删动作表的条目，不碰打卡和计划里的 `doc`。

**2. app 单独提供一个 planner MCP connector。** 独立端点（和 `/mcp` 同域、同一套 OAuth，Claude 才能像连 `/mcp` 一样添加；路径暂定 `/mcp/planner`）、独立 scope（`planner:read` /
`planner:write`）、独立工具白名单，覆盖待办、习惯与打卡（只读）、动作库、排法规则、计划训练、每周进度。

- 不往知识库 MCP 里加：知识库 MCP 的白名单保持小（0010），只要知识库的 agent 不用背计划工具的上下文；
  只要计划的 agent 也不用拿到读写文档的权限。
- 0010、0020 不变：`/mcp` 上的 `planner_get_week_progress` 保留，两边是同一份实现。

**3. agent 的写入收窄。** 计划训练默认 dry run，用户确认后才写；只能写在动作库里、不是 `avoid` 的动作；
用户在 app 上排的计划不能覆盖（沿用 [ADR 0022](0022-bot-plans-workouts-on-habit-todos.md)）。
关待办只在用户在会话里明确要求时做，app 待办主要由用户手动处理。
不给打卡、删除或取消待办（用户到 app 里删）、改习惯。这些额外校验只在 connector 上，app 和 bot 的 REST 不变。

**4. 同步用现有 PAT。** 不新建凭证、不给 PAT 加 scope。考虑过给 PAT 加只能调同步接口的 `planner:sync`，
但同步方只有用户自己机器上的 Claude Code，最小权限换来的是一次认证改动，不划算。

## Consequences

- 外部 agent 只连一个 connector 就能完整排计划，不需要知识库权限，也不用读懂知识库的目录和约定。
- 动作说明有两份：知识库原文和 app 里的总结。app 里的只读、带同步时间和来源链接；知识库改了要重新同步才生效，
  同步晚了 agent 看到的是旧版本。
- 动作库有了服务端概念。app 的动作选择改为列动作表；动作表里没有的文档仍能被 app 和 bot 挂上（REST 只按 0023 校验），
  只有 connector 要求在动作表里。
- 全权 PAT 能写动作库；泄露的后果和现在一样，不因同步变大。
- 多了一个 MCP 端点和一组 scope 要维护，工具定义总量用测试守住（16 KB）。
- 需求见 [planner-agent-connector.md](../requirements/planner-agent-connector.md)。
