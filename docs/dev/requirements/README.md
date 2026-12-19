# requirements/ —— 要做什么

常青文档。每篇回答"这块能力要做成什么样、依据是什么"，随系统演进**原地改写**，
不留 v1/v2 痕迹。方案怎么落地属于 [../design/](../design/)，选型取舍属于
[../adr/](../adr/)。

## 建域规则

- **域按用户能感知的能力切**，不按代码包切。
- **准入是"已经有 ≥3 篇"**：只有一两篇的能力就平铺在本目录根下，
  够 3 篇再收进域目录。不预建空目录。
- 一篇只属于一个域。跨域的（比如 memogit 既是 agent 协作又碰存储）
  按**它主要回答谁的问题**归域，另一域在正文里链过去。

## 现有域

| 域 | 覆盖 | 篇数 |
|---|---|---|
| [knowledge-base/](knowledge-base/) | 层级目录、workspace、知识库详情页与书架、文档版本历史、子文档、References 外链、文档图标 | 6（另有 1 篇同域文档暂平铺根下，见下） |
| [views/](views/) | html/pdf/view 三类渲染型文档、gallery view | 2 |
| [editor/](editor/) | calendar 块、sheets 块（已移除）、secret 加密块、受限密钥块、受限内联样式渲染、draw.io 图、粘贴 HTML 转 Markdown | 7 |
| [attachments/](attachments/) | 上传与媒体内联、访问控制与私密附件 | 2 |
| [collaboration/](collaboration/) | memogit 同步、memogit 文档身份、memogit 分发与版本、MCP 协作写作、团队成员与知识库授权、agent 操作手册统一、agent 读附件 | 7 |
| [storage/](storage/) | 数据源、持久化边界、容量与迁移承诺、全站备份、附件对象迁移 | 3 |

## 规划中的域

- `publishing/` —— 对外发布、站点与域名。目前 2 篇
  （[20260823-public-blog-publishing.md](20260823-public-blog-publishing.md)、
  [public-site-front-end.md](public-site-front-end.md)）未满 3 篇准入线，平铺根下。
- `search/` —— RAG 混合检索、FTS。目前唯一一篇（[rag-search.md](../rag-search.md)）
  未满 3 篇准入线，平铺在 `docs/dev/` 顶层而非 `requirements/` 下。

## 文档清单

### knowledge-base/

- [hierarchy-and-workspaces.md](knowledge-base/hierarchy-and-workspaces.md)
  —— 层级目录与 workspace 的组织方式
- [workspace-detail-and-shelf.md](knowledge-base/workspace-detail-and-shelf.md)
  —— 知识库详情页与书架
- [document-versioning.md](knowledge-base/document-versioning.md)
  —— 文档版本历史
- [sub-documents.md](knowledge-base/sub-documents.md)
  —— 子文档与 References 区块：承载主文档的附属长内容、`_sub/` 保留路径寻址、
  正文脚注式引用、MCP/memogit 两通道的读写与级联生命周期
- [url-references.md](knowledge-base/url-references.md)
  —— References 里的外链：URL 卡片与子文档并列、frontmatter `references` 存储与容错、
  「什么时候该打开」备注、需要登录的链接的默认显示、agent 必读规则
- [document-icon.md](knowledge-base/document-icon.md)
  —— 文档图标：系统 emoji 替换类型默认图标、只替换不新增显示位置、存 payload 不进标题

### views/

- [gallery-view.md](views/gallery-view.md) —— gallery 视图布局与配置
- [render-only-doc-types.md](views/render-only-doc-types.md)
  —— html/pdf/view 三类渲染型文档

### editor/

- [calendar-block.md](editor/calendar-block.md) —— calendar 交互块
- [sheets-block.md](editor/sheets-block.md) —— sheets 交互块（已移除，表格需求改用 Google Sheets）
- [secret-block.md](editor/secret-block.md) —— 加密块
- [restricted-secret-block.md](editor/restricted-secret-block.md)
  —— 受限密钥块：服务端时间闸门、延迟解锁与紧急通道、防复制显示
- [inline-style-rendering.md](editor/inline-style-rendering.md) —— 受限内联 style 渲染
- [drawio-diagram.md](editor/drawio-diagram.md) —— draw.io 图：带内嵌源码的 SVG 附件
- [html-paste-to-markdown.md](editor/html-paste-to-markdown.md) —— 粘贴 HTML 自动转 Markdown

### attachments/

- [upload-and-inline-media.md](attachments/upload-and-inline-media.md)
  —— 上传与媒体内联
- [access-control-and-private-files.md](attachments/access-control-and-private-files.md)
  —— 访问控制与私密附件

### collaboration/

- [memogit-sync.md](collaboration/memogit-sync.md) —— memogit 同步
- [memogit-doc-identity.md](collaboration/memogit-doc-identity.md)
  —— memogit 文档身份与移动语义
- [memogit-distribution.md](collaboration/memogit-distribution.md)
  —— memogit 分发与版本：下游依赖、版本号、构建命令、版本偏差踩过的坑
- [mcp-authoring.md](collaboration/mcp-authoring.md) —— MCP 协作写作
- [workspace-member-access.md](collaboration/workspace-member-access.md)
  —— 团队成员与知识库授权
- [agent-manual-unification.md](collaboration/agent-manual-unification.md)
  —— agent 操作手册统一到 `docs/skill/`：南瓜书与 MCP serverInstructions 的归并
- [agent-attachment-reading.md](collaboration/agent-attachment-reading.md)
  —— agent 读附件：memogit 本地清单与 MCP 短期下载令牌

### storage/

- [sqlite-as-sole-datasource.md](storage/sqlite-as-sole-datasource.md)
  —— 以 SQLite 为唯一数据源：为什么不上 postgres、三驱动的维护成本、
  sqlite 的容量边界与复评触发条件
- [backup.md](storage/backup.md) —— 全站 SQLite 数据库备份
- [20260826-attachment-object-migration.md](storage/20260826-attachment-object-migration.md)
  —— 附件对象迁移：换桶/换根路径不改 URL、旧附件归入知识库目录、
  存储后端不可中途切换
- [external-resource-roots.md](storage/external-resource-roots.md)
  —— 外部资源根：索引 NAS 上已存在的文件、只读边界、能力分层与扫描策略

### 根下平铺（同域文档不足 3 篇或跨域，暂不收进目录）

- [cross-reference-repair-on-move-rename.md](cross-reference-repair-on-move-rename.md)
  —— 知识库内文档引用在移动/重命名/删除时的完整性维护（`knowledge-base` 域相关）
- [document-reference-forms.md](document-reference-forms.md)
  —— 文档引用的路径表达形式：库根相对/文档相对/库限定跨库/UID 四种形式、
  `[]()` 与 `![[]]` 与 `![]()` 的语法边界、跨库权限三态（同上域）
- [20260823-public-blog-publishing.md](20260823-public-blog-publishing.md)
  —— 对外发布：单篇文档发布到对外站点、与"分享"的边界、站点模型与可见性检查
  （未来若增至 3 篇可独立成 `publishing/` 域）
- [public-site-front-end.md](public-site-front-end.md)
  —— 对外站点的门面：外壳/编排/皮肤三层、导航树、首页块、主题与站点语言
  （同上，`publishing` 域）
- [mobile-reader.md](mobile-reader.md)
  —— 手机端阅读：手机 Safari 只读端、独立子域名同源转发、书架/目录/搜索/阅读、
  复杂块占位、与 web 共用渲染器；§11 记二期候选（最近编辑着色、常用视图只读预览）
- [mobile-phase3.md](mobile-phase3.md)
  —— 手机端三期：最近编辑着色、收藏阅读、浏览知识库待办、视图与布局的手机端支持评估、"我的"页面自定义项目
- [planner-and-check-in.md](planner-and-check-in.md)
  —— 计划与打卡工具（二期，已开发）：打卡 / 待办 / 备忘三种记录，日历加待办清单，
  手机端 PWA、个人数据独立成表，从 calendar 块迁移；项目成败的关键指标
- [planner-agent-connector.md](planner-agent-connector.md)
  —— Planner 独立 MCP connector 与动作库（未开发）：知识库单向同步动作库和排法规则进 app，
  外部 agent 只连 planner connector 就能查动作、排计划、维护待办
