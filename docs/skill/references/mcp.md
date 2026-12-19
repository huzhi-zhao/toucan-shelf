# MCP —— 在线通道

通过 HTTP 直接读写知识库，**磁盘上不留任何东西**。典型场景：你在别的代码仓库里干活，
而架构笔记在知识库里——为了看一篇文档把整个库检出来太重，检出到代码仓库里还会和它自己的
git 打架。走 MCP 就像读一个网页。

---

## 1. 工具集（刻意只有 10 个）

服务端**不暴露完整 API**，因为每个工具的 JSON schema 会在整个会话里占着上下文。

| 工具 | 用途 |
|------|------|
| `workspace_list_workspaces` | 有哪些知识库；把显示名解析成 `workspaces/{uid}` |
| `workspace_get_workspace_tree` | 文件夹 / 文档层级 |
| `rag_search` | 混合语义 + 关键词搜索 |
| `memo_list_memos` | 按 filter 列文档 |
| `memo_get_memo` | 读完整内容 |
| `memo_create_memo` | 新建文档 |
| `memo_update_memo` | 覆写文档 |
| `attachment_get_download_url` | 把一个附件换成短期下载链接 |
| `auth_get_current_user` | 令牌属于谁 |
| `planner_get_week_progress` | 计划页按周的习惯进度（只读，见 §8） |

**没有删除工具，这是刻意的。** 评论、reaction、关系、快捷方式也都不暴露——
需要它们请走 memogit 或让用户在网页端处理。附件只开了一个只读的下载口子，见 §7；
计划页只开了一个只读的周进度，见 §8。

## 2. 寻址：三个字段

| 字段 | 值 | 注意 |
|------|-----|------|
| `workspace` | `workspaces/{uid}` | **不是显示名**，先用 `workspace_list_workspaces` 解析 |
| `folder_path` | `"folder a/folder b"` | 斜杠分隔，相对于库根；空串 = 根目录 |
| `title` | `"plan"` | 显示标题，即文件名，**不带扩展名** |

- **文件夹是隐式的**：写到一个不存在的路径，文件夹自己出现在树上。没有建文件夹这一步，
  工具集里也没有文件夹工具。
- **标题不带扩展名**：传 `plan.md` 会得到一篇字面叫 "plan.md" 的文档
  （见 `hierarchy-and-doc-types.md` §3）。

用户可能会从 app 的 **⋯ → 复制 → 复制信息** 粘一段地址块给你（含 workspace 显示名 + uid、
folder_path、title、`memos/uid`）。有它就直接 `memo_get_memo`，不用再解析。

### 子文档：同样的三个字段，folder_path 换成保留路径

要把长内容挂到某篇文档下面（而不是塞进它正文），用 `memo_create_memo`，
`folder_path` 写 `_sub/<父文档uid>`：

| 字段 | 值 |
|------|-----|
| `workspace` | **留空**，服务端按父文档填 |
| `folder_path` | `_sub/gARJgubAwFkdrHCDzoerVv` |
| `title` | `补充说明`（在该父文档下唯一） |

没有专门的工具，也不需要你写 relation——**路径就是绑定**。

**已有的文档**要变成子文档，不用删了重建：用 `memo_update_memo` 把它的 `folder_path`
改成 `_sub/<父文档uid>`，就地挂上，uid、版本历史、评论都保留（同一知识库内，
且它自己没有子文档）。以 `.subdocs` 结尾的文件夹名是保留的，别建也别往里放东西。

**`rag_search` 搜不到子文档**，搜不到不等于不存在：要发现它们，读父文档
（`memo_get_memo`）的 relations，或看父文档正文里的脚注引用
（`/_sub/<uid>/<标题>.md`）。完整规则见 `hierarchy-and-doc-types.md` §3.5。

## 3. **`memo_update_memo` 是全量覆写，不是增量补丁**

这是最容易静默毁掉文档的一条。它替换整个 `content` 字段。

**永远按 读 → 改全文 → 写回 的顺序做**：先 `memo_get_memo` 拿到完整内容，
在完整文本上做修改，再整段写回。用户说"追加一节"，那也是一次对全文的读-改-写，
不是 patch。

可写字段只有六个：`content`、`title`（创作），`folder_path`、`workspace`、`state`、
`pinned`（归档整理）。其余一律被服务端拒绝，其中值得点名的：

- **`visibility`** —— agent 不该有能力把私有文档变成公开的。
- **时间戳** —— 把 `update_time` 往回改会让 memogit 检出停在陈旧副本上且毫无报错。
- `attachments`、`relations`、`doc_type`、各类评论锚点。

`state` 允许**归档**——这是 agent 唯一能让文档"看起来消失"的方式。它不销毁任何东西、
一键可撤销，但仍要清楚这是个可见的副作用。

## 4. 没有并发检查——这条风险要主动说

**服务端没有锁，也没有冲突检测。** 如果用户在你 `memo_get_memo` 之后、
`memo_update_memo` 之前在网页里保存了一次编辑，**他的编辑会被静默覆盖**。

所以：你要长时间处理某篇文档时，提醒用户在此期间别在网页端编辑同一篇；
把工作**串行化**（他改完你再动，或你改完他再动）。

保护措施只有一半：服务端在 agent 写入前，若当前内容最后是**人**写的，
会先把它快照进版本历史（标记为 **AI 编辑前**）。因此历史里是**每个人类编辑会话一个快照**，
而不是每次 agent 迭代一个。但**同一个 agent 会话已经开着的文档，后续覆盖不再产生快照**——
这就是上面那条提醒存在的原因。

## 5. 使用习惯

1. **先找再读**：`workspace_list_workspaces` → `workspace_get_workspace_tree` →
   `memo_get_memo`；只知道主题时用 `rag_search`。
2. **`rag_search` 的关键词放在 `query` 里**，不要塞进 `filter` 的 `content.contains`——
   那会破坏语义召回。`filter` 是用来收窄候选集的（workspace、tag、可见性、时间、doc_type）。
3. **写之前先把内容给用户看**。写工具本来就会弹确认，但长文档在工具参数对话框里很难审阅。
4. **定制语法照样适用。** 通过 MCP 写入的内容和 memogit 写入的是同一批文档：
   正文默认只写基本 Markdown（callout / `==着色==` / 点击计数器这些装饰语法一概不写，
   见铁律 3）、frontmatter 只认扁平字段、标题里别放标点、`toucan-secret` 的 `id` 别动、
   交互块只在用户明确要求时写且写回契约照旧。见 `markdown-syntax.md` 和
   `blocks-and-views.md`。
   唯一不适用的是 `memogit-id`——那是本地文件专有的，服务器正文里不含它，
   **通过 MCP 写入时不要手写这一行**。

## 6. 已知限制

- **不能用 `@` 提及附加文档**：服务端只发布 tools 不发布 MCP resources。
- **没有"按路径一次取文档"**：每个工具 1:1 映射一个 API 操作，按路径拿文档 = 一次树调用 + 一次 get。
- **`memo_list_memos` 没有文件夹过滤**：`folder_path` 还不在 filter 语法里，
  "列出 architecture/ 下所有文档"要走 workspace tree。
- **没有评论、关系**：在网页端或 memogit 检出里看。
- **附件只能读，而且要用户先点名**：见下面 §7。

## 7. 附件：用户点名，你去下载

MCP 这边**没有列附件的工具**——找哪个附件是用户的事，不是你的事。
（`memo_get_memo` 的返回里确实带 `attachments` 数组，能看到文件名和类型，但没有字节。）

典型流程是用户在 app 里点附件行的 **⋮ → 复制 Markdown 引用**，把
`![spec.pdf](/file/attachments/abc123/spec.pdf)` 贴给你说"读这个"。

拿到之后：

1. **`attachment_get_download_url`**，参数就把用户给你的东西**原样贴进去**。
   资源名 `attachments/{uid}`、`/file/...` 路径、带域名的完整 URL、整段 markdown 引用，
   都认得，不用你先解析。
2. 返回里有 `url`、`filename`、`type`、`size`、`expire_time`。
   **链接是短期的（几分钟），拿到就用。**
3. **用你自己的下载能力把它存成本地文件，然后读那个文件。**
   别试图把字节塞进对话——链接存在的意义就是绕开这件事。

几条边界：

- **只服务能读的格式**：纯文本、PDF、png/jpeg/gif/webp、SVG。
  Office 文件、音视频、EPUB、压缩包一律拒绝，**告诉用户在 app 里自己处理**，别绕。
- **保险柜锁定的附件拒绝**，因为解锁是浏览器会话的事。你会拿到一句明确的提示，转述给用户即可。
- **权限没有任何放宽**：签发时按你的身份查一遍，下载时再查一遍。
  你读不了的文档，它的附件你也拿不到。
- **只读**。没有上传、替换、删除附件的工具，以后也不会有。用户要删附件、换附件，让他在 app 里做；
  要**加**附件且本地有 memogit 检出，可以用 `memogit attach`，同样必须先征得同意（`attachments.md` §4）。

拿到文件之后怎么判断该不该细读、以及"没读的要主动说出来"，
和 memogit 那边是同一套规矩，见 `attachments.md` §3。

## 8. 计划：每周习惯进度（只读）

> 计划在 MCP 上**只读**：不能建、改、删待办。要把用户本人才能做的事推成 app 待办，见 `user-todos.md` §4：
> 把整理好的条目交给用户自己在 app 里建，或者在 memogit 检出里用 `memogit todo add`。

用户问"这周 / 这个月计划完成得怎样""运动连续几周达标了"，用 `planner_get_week_progress`。
它读的是**令牌主人自己的**计划页（习惯、打卡、习惯待办），不属于任何知识库。

- **`date`**：用户那边的今天，`YYYY-MM-DD`。服务端不换算时区，你按用户所在地算好再传。
- **`weeks`**：往前要几周，1～12，默认 1。返回第一项是 `date` 所在的周，后面依次更早。
  "这个月"就按周数取够，再按 `weekStart` / `weekEnd` 自己截。

返回字段是 camelCase。每周有：

- `weekStart` / `weekEnd`：按用户在计划设置里选的"每周第一天"划分（顶层 `weekStartDay`，1 = 周一 … 7 = 周日），
  和 app 一致，**别自己重新划**。
- `plan`：这周按哪个计划算——周最后一天生效的那个。`replaced` 非空说明这周中途换过计划，
  前几天按的是旧计划，但整周仍按这个计划算。`documents` 是计划关联的文档，**达标规则写在这些文档里**。
- `habits`：每个习惯的 `icon`、`label`、`weeklyGoal`（没设目标就没有这个字段）、`checkInCount`
  和逐日的 `checkIns`（带备注；`todo` 非空表示是完成习惯待办带出的打卡）。`inPlan: false` 的是
  不在本周计划里、但这周打过卡的习惯。
  每条打卡还有 `source`：`MANUAL` 用户在 app 里点的、`TODO` 完成待办带出的、`AGENT` bot 打的；
  有训练记录的带 `workout`：`durationMinutes` 总时长和 `exercises`（`name`、`equipment`、`weightKg`、
  `reps` 每组次数、`durationMinutes`、`settings`、`note`，没填的字段不出现）。
  `rating` 是这次的评分，1–5，`0` 表示没评分。
- `habitTodos`：本周的习惯待办和状态（`ACTIVE` / `DONE` / `FAILED` / `CANCELLED`，按 `date` 当今天算）。
- `notes`：本周的备忘（`date`、`content`，按日期排）。用户常在这里记"病""旅行 到 某天"这类原因，
  计划文档可能规定这些情况怎么算，判断时一并看。
- `containsDate`、`daysLeft`：今天在不在这周、这周还剩几天（含今天）。

**它只给事实，不下结论。** 及格、达标怎么算写在计划关联的文档里，而且随计划版本变：
要下结论，先用 `memo_get_memo` 读 `plan.documents` 里的文档，按里面的规则判断，并说明依据。
文档标题为空表示你读不到它，就只报数字，别自己编规则。

## 9. planner connector（`/mcp/planner`）

计划不在上面的知识库 MCP 里（只有 §8 的 `planner_get_week_progress`）。**排训练计划、维护待办**要用另一个 connector：
同一个域名的 `/mcp/planner`，单独添加，OAuth 授权时申请 `planner:read` / `planner:write`，和 `/mcp` 的 token 互不通用。

- 读：`planner_get_conventions`（排法规则，排计划前先读）、`planner_list_exercises` / `planner_get_exercises`（动作库）、
  `planner_list_workouts`（做过的训练）、`planner_get_week_progress`、`planner_list_habits`、`planner_list_todos`、
  `planner_get_todo`、`planner_list_todo_changes`。
- 写：`planner_set_planned_workout`（**默认只预览**，`dryRun: false` 才写；动作要带动作库里的 `doc`，不能选"暂不做"的，
  用户在 app 里排的计划不覆盖）、`planner_create_todo`（只建只有用户本人能做的事，先问用户）、
  `planner_reschedule_todo`、`planner_complete_todo`（后两个只在用户当场要求时才调）。
- 没有：打卡、删除或取消待办、改习惯。
