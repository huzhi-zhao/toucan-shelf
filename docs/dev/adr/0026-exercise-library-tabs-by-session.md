# 0026. 动作库页按“这次练什么”分 tab，由场地和类别算出，不打标签

> 2026-12-19。补充 [ADR 0024](0024-planner-connector-and-synced-exercise-library.md)（同步来的动作库）。

## Context

动作库页原来只按 `category`、`group` 分组，一长列。用户排计划时想的是“这次去哪、练什么”：
去健身房；在家练力量（器械只有哑铃等）；睡前在卧室拉伸、做瑜伽助眠。想在顶部用 tab 切换。

两种做法：

1. 给动作打自由标签，tab 按标签分；
2. 固定分类，从已有的 `locations` 和 `category` 算出来。

## Decision

**选 2：三个固定 tab，前端从现有字段算出，不改数据、不改服务端、不改同步。**

| tab | 条件 |
|---|---|
| 健身房 | `locations` 含 `gym` |
| 室内健身 | `locations` 含 `bedroom`，且 `category = strength` |
| 睡前助眠 | `locations` 含 `bedroom`，且 `category` 不是 `strength` |

- 两处都能做的动作在两个 tab 里都出现。tab 内仍按 `category`、`group` 分组。
- 场地 `bedroom` 在页面上显示为“室内”，数据值不变（agent 和同步方都按 `bedroom` 读写）。
- 当前 tab 记在 URL 的 `?tab=` 里，从攻略文档返回时停在原来的 tab。
- 排法规则从页面底部挪到单独的只读页，从导航栏右上角【排法】按钮进，按 Markdown 渲染。

## Consequences

- 标签会慢慢长出同义词（“家里”“卧室”“室内”），agent 排计划时也是按 `category`、`locations` 筛的，
  固定分类和 agent 的口径一致。
- 新的训练场景（比如户外）要加 tab 时，先在同步方加 `locations` 的值，再在
  `web/src/utils/exerciseLibrary.ts` 的 `guideInTab` 里加一条规则。
- 室内做的力量动作（`category = strength`）一律进“室内健身”，不会出现在“睡前助眠”里。
