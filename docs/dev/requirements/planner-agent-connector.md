# Planner 独立 MCP connector 与动作库

> 状态：**已开发**（2026-12-19）：动作库、同步接口、planner connector 的 13 个工具都已实现。第 2 节是已经定下的需求，开工前的问题已在 2026-12-18 由用户回答，并入第 2、3 节。
> 实现与本文的出入见 2.5 末尾「实现时的取舍」。同域两个 connector 已在 Claude 里验证可用。
> 2026-12-18 起草。决定和理由见 [ADR 0024](../adr/0024-planner-connector-and-synced-exercise-library.md)。

## 1. 为什么做

- 外部 agent（Claude Duet 这类常驻助手、以后别的 agent）要能**替用户排训练计划、维护待办**。
  现在做不到，因为排计划要的东西分在两处：
  - **候选动作和排法规则在知识库里**：Life 知识库 `Health/Exercises/` 每个动作一篇攻略，
    `健身房动作清单`、`卧室体式库`、`Exercise-每周运动量`、`习惯计划` 里写着练哪几组、每周几次、哪些动作不做、器械限制。
  - **计划和打卡在 app 里**：习惯、习惯待办、计划训练、打卡记录，走 PlannerService。
  - agent 要排一周计划，得先读懂一堆知识库文档，再调 app 接口。知识库 MCP 只有读写文档的工具
    （[ADR 0010](../adr/0010-mcp-tool-whitelist-eight-tools.md)），计划在 MCP 上只读
    （[ADR 0020](../adr/0020-mcp-planner-week-progress-read-only.md)），外部 agent 只能走到一半。
- 做法：**把排计划要用的东西同步进 app**，app 自己对外提供一套完整的 planner MCP。
  - Claude Code（toucan-base 仓库）读知识库，把动作库和排法规则**单向同步**进 app，每个动作附一段写给 agent 看的精简说明。
  - 外部 agent 只连 planner connector：查动作、读规则、看进度、排计划、维护待办，**不用碰知识库**。
  - 知识库仍是动作说明和规则的唯一来源，app 里的是只读副本。

## 2. 已定的需求

### 2.1 范围

| 部分 | 是什么 | 谁写 | 谁读 |
|---|---|---|---|
| 动作库 | 每个动作一条：名称、分组、场地、器械、状态、给 agent 的精简说明、来源文档 | 只有同步接口 | app、planner MCP、bot |
| 排法规则 | 每个领域（先只有"训练"）一段 Markdown：频率、分组、禁做、器械限制、用户水平 | 只有同步接口 | planner MCP |
| 同步接口 | 整份替换动作库和规则，先预览再写 | toucan-base 的同步 skill | — |
| planner connector | 独立的 MCP 端点和授权，工具覆盖待办、习惯与打卡（只读）、动作库、规则、计划训练、每周进度 | — | 外部 agent |

不在范围内的见第 3 节。

### 2.2 动作库

动作库从"带 `kind: exercise` 的文档"（[ADR 0023](../adr/0023-exercise-library-is-documents.md)）
变成**一张由知识库同步来的表**。**文档仍是动作的身份**：

- **主键就是攻略文档的 uid**。`WorkoutExercise.doc`（`memos/{uid}`）不变，已有的打卡和计划不用迁移，
  bot 按 `doc` 查训练（`ListWorkouts?doc=`）照旧。
- **一个用户一套**，按用户归属，和计划的其他表一样。

**字段**（名字以实现为准）：

| 字段 | 说明 | 来源 |
|---|---|---|
| `doc` | `memos/{uid}`，主键 | 攻略文档 |
| `name` | 英文名，和打卡里的动作名一致，例如 `Hip thrust` | 文档标题 |
| `aliases` | 别名列表（中文名、别的叫法），给匹配用 | frontmatter `aliases` |
| `category` | `strength` \| `stretch` \| `yoga` | 文档所在目录（Exercises / Stretches / Yoga） |
| `group` | 腿臀 \| 推 \| 拉 \| 核心；拉伸和瑜伽可以为空 | frontmatter `group` |
| `locations` | 能在哪做：`gym`、`bedroom`，可多选 | `健身房动作清单`、`卧室体式库` |
| `equipment` | 用到的器械，自由文本列表，例如 `dumbbell`、`cable`、`bench`、`mat` | 攻略正文、`健身房器械` |
| `status` | `selected`（已选进当前计划，清单里的 ✅）、`preferred`（首选，⭐）、`candidate`（可选）、`avoid`（暂时不做，带原因） | 清单的标记 |
| `agent_summary` | 写给 agent 看的精简说明：要点、常见错误、禁忌、起始量和怎么加量。纯文本或简单 Markdown，**每条不超过 800 字符** | Claude Code 从攻略正文总结 |
| `source_url` | 知识库里这篇文档的链接，app 上"来自知识库"点开它 | 同步时生成 |
| `content_hash` | 同步方对来源内容算的 hash，没变就不写 | 同步时生成 |
| `sync_time` | 最近一次同步写入的时间 | 服务端 |

- `agent_summary` 由同步方生成，服务端不解析、不改写，只检查长度。
- **同步来的字段在 app 里只读**。要改动作说明，改知识库里的攻略，再同步。

**app**：

- 计划设置里加"动作库"页。顶部三个 tab，按这次练什么分（[ADR 0026](../adr/0026-exercise-library-tabs-by-session.md)），
  由现有字段算出，不另存标签：
  - **健身房**：`locations` 含 `gym`；
  - **室内健身**：`locations` 含 `bedroom`，且 `category = strength`；
  - **睡前助眠**：`locations` 含 `bedroom`，且 `category` 不是 `strength`（拉伸、瑜伽）。

  两处都能做的动作在两个 tab 里都出现。tab 里再按 `category`、`group` 分组列出，显示名称、别名、场地
  （`bedroom` 显示为"室内"）、状态标记；点开看 `agent_summary` 和"在知识库中打开"（`source_url`）。
  页面顶部写"来自知识库，最近同步：<时间>"。
- 动作编辑里的"动作库"选择（2.4.4 §7）改为列这张表，不再按 frontmatter 筛文档。
  `status = avoid` 的动作灰显、排在最后，仍然能选（用户自己选的不拦）。
- 打卡和计划里动作名的链接仍然打开攻略文档（`doc`），行为不变。

**`doc` 的写入校验**（2.4.4 §7 的规则）保留：`doc` 必须是调用者自己的、存在、未归档的文档。
另外**planner connector 写计划训练时**，`doc` 必须在动作库里（第 2.5 节）；app 和 bot 的 REST 写入不加这条，
免得同步晚了一步就写不进打卡。

### 2.3 排法规则

- 每个用户、每个领域一条，领域先只有 `workout`。内容是一段 Markdown，**不超过 4 KB**，写给 agent 看。
- 由同步方从知识库总结，至少包括：
  - 每周练几次、怎么分组、每次多长；
  - 禁做的动作和器械（例如不做深蹲；没有杠铃、深蹲架、腿举机）；
  - 用户水平和起始重量（例如新手、哑铃从 2.3 kg 起）；
  - 健身房和卧室各自什么时候用；
  - 排计划时要遵守的格式（动作名用动作库的 `name`，挂上 `doc`）。
- 同时存 `source_urls`（来源文档链接列表）和 `sync_time`。
- app 上从动作库页右上角的【排法】按钮打开，按 Markdown 渲染的只读页面，不单独做编辑。
- **服务端不按规则校验计划**。规则是给 agent 读的，服务端只校验动作库成员资格和 `status`（第 2.5 节）。

### 2.4 同步接口

一个接口整份替换，toucan-base 的同步 skill 调用：

- `PUT /api/v1/planner/library`（暂名 `SyncPlannerLibrary`），请求体：
  - `exercises[]`：完整的动作列表（字段见 2.2，不含 `sync_time`）；
  - `conventions[]`：`{domain, content, sourceUrls}`；
  - `dryRun`：为 true 时只返回会发生的变化，不写。
- 语义：
  - 按 `doc` 对齐。请求里有、表里没有的新建；`content_hash` 不同的更新；**表里有、请求里没有的删除**。
  - 删除只删动作库里的条目，**不动已有打卡和计划里的 `doc`**（和 ADR 0023 第 3 条一致）。
  - 每个 `doc` 都按 2.2 的规则校验（自己的、存在、未归档），有一个不合法就整份拒绝（400，消息里列出哪些），不部分写入。
  - 整份在一个事务里写。
- 返回：`created[]`、`updated[]`、`deleted[]`（各列 `doc` 和 `name`）、`unchanged` 计数。
- 同一份请求发两次，第二次全是 `unchanged`。
- **谁能调**：现有的 PAT 和登录会话（第 2.6 节）。planner connector 的 token 不行（403）。

### 2.5 planner connector

一套**独立的 MCP 端点**，和知识库 MCP（`/mcp`）分开：

- **端点**：和知识库 MCP 同一个域名、同一套 OAuth 授权流程（路径暂定 `/mcp/planner`），这样 Claude 能像添加 `/mcp` 一样
  把它添加成 connector。外部 agent 单独添加这个 connector，不需要同时连知识库 MCP。
  已验证（2026-12-19）：Claude 的 connector 对同一个授权服务器的两个资源（`/mcp`、`/mcp/planner`）都能添加和使用，不需要子域名。
- **授权**：和 `/mcp` 一样走 OAuth（同一套授权服务器和登录），但用自己的 scope：
  - `planner:read`：所有读工具；
  - `planner:write`：待办和计划训练的写工具。
  - 知识库的 `mcp:read` / `mcp:write` 在这个端点上无效，反过来也一样。
- **工具清单**：独立的白名单，不进知识库 MCP 的 `curatedOperationIDs`。下表是全部工具，名字以实现为准：

| 组 | 工具 | 读/写 | 对应 REST | 说明 |
|---|---|---|---|---|
| 待办 | `planner_list_todos` | 读 | ListOpenTodos | 列全部未完成的待办（含习惯待办）；已完成、已取消的用 `planner_list_todo_changes` 查 |
| | `planner_get_todo` | 读 | GetTodo | |
| | `planner_list_todo_changes` | 读 | ListTodoChanges | `updatedSince` 增量，给要同步结果的 agent |
| | `planner_create_todo` | 写 | CreateTodo | 来源记为 `AGENT` |
| | `planner_reschedule_todo` | 写 | UpdateTodo / PostponeTodo | 改日期；往后挪按"延期"记，延期次数照旧累计 |
| | `planner_complete_todo` | 写 | UpdateTodo | 只在用户在会话里明确要求时才关；工具描述写明 app 待办主要由用户手动处理；**习惯待办拒绝**（完成它等于打卡） |
| 习惯与打卡 | `planner_list_habits` | 读 | ListHabits | 当前版本的习惯和每周目标 |
| | `planner_list_workouts` | 读 | ListWorkouts | 按日期、习惯、动作、`doc` 查训练记录，最新的在前。只返回带 workout 的打卡，只打勾的查不到（用 week progress）。**已先上线**，见 [ADR 0025](../adr/0025-planner-connector-list-workouts.md) |
| 动作库 | `planner_list_exercises` | 读 | ListExercises | 按 `category`、`group`、`location`、`status` 过滤；返回不含 `agent_summary`，省上下文 |
| | `planner_get_exercises` | 读 | BatchGetExercises | 按 `doc` 批量取，含 `agent_summary`，一次最多 20 个 |
| 规则 | `planner_get_conventions` | 读 | GetPlannerConventions | 按领域取排法规则 |
| 计划训练 | `planner_set_planned_workout` | 写 | SetPlannedWorkout | 见下 |
| 进度 | `planner_get_week_progress` | 读 | GetWeekProgress | 和知识库 MCP 上的同名工具同一份实现 |

- **实现时的取舍**（2026-12-19）：
  - **工具不带 `outputSchema`**：13 个工具的 `tools/list` 实测 12.4 KB，在 16 KB 之内；带上从 OpenAPI 生成的 output schema 放不下（ADR 0025）。每个工具的描述里写明返回什么。
  - **"用户在 app 上排的计划，agent 不能覆盖"原先只是约定**：ADR 0022 只记录计划来源（`plannedWorkoutSource`），服务端没有拦。
    现在 `SetPlannedWorkout` 加了 `strict` 参数，planner 工具永远带上它：计划来源是 `MANUAL` 的那天，agent 的写入被拒绝。bot 走的 REST 不带 `strict`，行为不变。
  - **`dryRun` 和 `strict` 都在 REST 上**（`SetPlannedWorkoutRequest.dry_run` / `strict`）：响应带 `action`（create / set / replace / clear / none）、`previous`、`planned`、`problems`。
    dry run 时能检查出来的拒绝原因放进 `problems`，不报错；正式写入报 400。
  - 待办的读、改走手写请求：OpenAPI 生成器对 `{name=planner/todos/*}` 这类路径生成的路径不对，`GetTodo`、`UpdateTodo` 不在生成的接口表里。
- **不给的**：打卡（`SetCheckIn`、`DeleteCheckIn`，打卡是 KPI，由本人或用户在会话里报给 bot 打）；
  删除、取消待办（用户自己到 app 里删）；改习惯；同步接口；备忘。
- **计划训练先预览再确认**：
  - `planner_set_planned_workout` 有 `dryRun` 参数，**默认 true**。dry run 返回这次会新建还是覆盖、覆盖前后的计划、
    校验结果，不写库。
  - agent 把预览给用户看，用户同意后用 `dryRun: false` 再调一次才写。工具描述里写明这个流程。
  - 写入语义和 REST 的 SetPlannedWorkout 一样（按习惯和日期 upsert、幂等、空训练即清空、没有习惯待办就新建），
    来源规则按 [ADR 0022](../adr/0022-bot-plans-workouts-on-habit-todos.md)：用户在 app 上排的计划，agent 不能覆盖。
  - 额外校验（只在这个工具上）：每个动作都要带 `doc`，`doc` 要在动作库里，`status` 不能是 `avoid`。
    不满足时 dry run 照样返回，但带上错误；正式写入返回 400。
- **上下文预算**：工具定义总量（`tools/list` 的 JSON）**不超过 16 KB**，加测试守住，和 ADR 0020 的做法一样。
  **注意**：已上线的 3 个工具实测 13.9 KB，直接用 OpenAPI 生成的 schema 放不下全部 13 个，补齐清单前要先定办法（见 ADR 0025「上下文预算」）。
  单个读工具的返回默认分页，`planner_list_exercises` 一页最多 100 条。
- **知识库 MCP 不变**：`/mcp` 的白名单和 `planner_get_week_progress` 都保留（ADR 0010、0020 不动），
  已经连着知识库 MCP 的 Claude Code 不受影响。

### 2.6 凭证与权限

- **同步方**（toucan-base 里的 Claude Code）：用现有的 PAT 调同步接口，**不新建 PAT、不改 PAT 的权限模型**。
  代价是全权 PAT 能写动作库；调用方只有用户自己机器上的 Claude Code，可以接受。
- **外部 agent**：走 planner connector 的 OAuth，拿 `planner:read` / `planner:write`。授权流程和 `/mcp` 是同一套，
  只是多两个 scope；实现时按仓库规则再跟用户确认一次这处认证改动。
- **bot**（toucan-base 的口语 bot）：继续用现有的全权 PAT 调 REST，不变。

### 2.7 验收

- 同步 skill 跑一次，动作库页列出知识库里全部动作，名称、分组、场地、状态和知识库一致；再跑一次全是 `unchanged`。
- 在知识库里删一篇攻略后同步，动作库少一条，已有打卡里这个动作的 `doc` 和链接不变。
- 在 Claude 的 connector 设置里只添加 planner connector（不加知识库 MCP），让 agent "按规则排下周的健身计划"：
  它能读到规则和动作库，给出预览，用户确认后写进习惯待办；app 上看到来源是 agent 的计划。
- agent 想覆盖用户在 app 上排的计划、写不在动作库里的动作、写 `avoid` 的动作，都被拒绝并说明原因。
- 用 planner connector 的 token 调知识库 `/mcp`、调同步接口，都是 403；知识库 MCP 的 token 调 `/mcp/planner` 也是 403。
- 用现有 PAT 调同步接口成功。
- `tools/list` 测试守住 16 KB 上限。

## 3. 不做

- **app 里编辑动作库和规则**：来源只有知识库，两处都能改就会分叉。
- **服务端按规则校验计划**（频率、分组、恢复间隔）：规则是自然语言，让 agent 去遵守，服务端只管能机器检查的部分。
- **app 端自动从知识库拉**：同步由 Claude Code 发起，总结 `agent_summary` 要用模型，服务端不做。
- **知识库 MCP 加计划写工具**：写工具只在 planner connector 上，知识库 MCP 的白名单保持小。
- **agent 打卡、删除或取消待办、改习惯**：app 待办主要由用户手动操作，删除和取消用户自己到 app 里做。
- **把 `locations`、`status` 挪进攻略 frontmatter**：目前没有必要，同步 skill 照旧从 `健身房动作清单`（⭐ / ✅）
  和 `卧室体式库` 解析。以后的方向是让 agent 把知识库里的非结构化文档转成 app 里的结构化数据来维护。
- **多人共享动作库**：仍然一个用户一套。

## 4. 还要回答的问题

暂无。原来的 5 个问题已在 2026-12-18 由用户回答：同步用现有 PAT（2.6）；agent 只在用户明确要求时关待办（2.5）；
不给取消工具（2.5、第 3 节）；connector 和 `/mcp` 同域同 OAuth（2.5）；frontmatter 不挪（第 3 节）。

## 5. 相关文档

- [planner-and-check-in.md](planner-and-check-in.md)：2.4.4 §7（动作库关联攻略文档）、2.4.5（计划训练）、
  "待办同步给 agent"、2.7 P4 候选第 2 条（本篇接替它）。
- ADR：[0010](../adr/0010-mcp-tool-whitelist-eight-tools.md)、[0020](../adr/0020-mcp-planner-week-progress-read-only.md)、
  [0022](../adr/0022-bot-plans-workouts-on-habit-todos.md)、[0023](../adr/0023-exercise-library-is-documents.md)、
  [0024](../adr/0024-planner-connector-and-synced-exercise-library.md)。
- 用户手册：[10-mcp-agent-access.md](../../manual/10-mcp-agent-access.md)（上线后加 planner connector 一节）。
- 同步方：toucan-base 仓库 `.claude/skills/sync-exercise-library/`。
