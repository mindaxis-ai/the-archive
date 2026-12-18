# 知识库、文档处理状态与 MCP 多知识库共享设计

## 1. 背景与目标

当前藏经阁的文档采用平铺管理：没有知识库分组，导入解析失败时不留记录，MCP 配对也只能授权单份文档的单个版本。本次升级实现三项核心能力：

1. **知识库（Knowledge Base）**：为文档引入知识库归属与管理，检索与问答支持按知识库筛选。
2. **文档三阶段处理状态**：每份文档记录 **解析（Parse）→ 切块（Chunk）→ 向量化（Embed）** 三个阶段的状态与错误信息，失败条目可见且可原地重试。
3. **MCP 多知识库只读共享**：配对炼丹炉时支持勾选一个或多个知识库，动态服务已授权知识库内当前有效的就绪文档。

## 2. 方案对比与选型

- **方案 A（已选定）**：单归属知识库（`knowledge_bases` 表 + `docs.kb_id`）+ `docs` 三阶段状态字段 + MCP 多知识库动态授权。结构简洁、旧库零风险平滑迁移、删除语义清晰。
- **方案 B（未选）**：多对多 `kb_docs` 中间表 + 独立任务流水表 `doc_jobs`。灵活但删除语义（移出 vs 删除）与界面复杂度过高，不适合当前轻量桌面定位。

## 3. 数据模型与平滑迁移（`library.sqlite`）

### 3.1 新增 `knowledge_bases` 表

```sql
CREATE TABLE IF NOT EXISTS knowledge_bases (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created     TEXT NOT NULL,
    updated     TEXT NOT NULL
);
```

- 启动 `openDB` 时幂等确保存在默认知识库（`id = 1`，名称 `默认知识库`）。
- 删除非默认知识库时，将其下文档安全移回 `默认知识库`（不误删用户文档）；默认知识库不可删除，但允许重命名/修改简介。

### 3.2 `docs` 表平滑扩展

通过 `PRAGMA table_info(docs)` 检测并幂等 `ALTER TABLE` 补充字段：

| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `kb_id` | `INTEGER` | `1` | 所属知识库 ID |
| `parse_status` | `TEXT` | `'ok'` | `pending` / `running` / `ok` / `failed` |
| `chunk_status` | `TEXT` | `'ok'` | `pending` / `running` / `ok` / `failed` |
| `embed_status` | `TEXT` | `'pending'` | `pending` / `running` / `ok` / `failed` |
| `last_error` | `TEXT` | `''` | 最近一次失败原因 |

- 已有旧库升级时：历史文档自动归入 `kb_id = 1`，`parse_status = 'ok'`、`chunk_status = 'ok'`。
- `List` 查询改用 `LEFT JOIN blocks`，确保解析/切块失败（0 片段）的文档也能在列表中显示。

## 4. 文档三阶段状态机

```text
导入 / 刷新文件
  ├─ 1. 解析（读取文件、PDF pdftotext、UTF-8 与体积校验）
  │    ├─ 失败 → 保存/更新 docs(parse_status='failed', chunk_status='pending', embed_status='pending', last_error=err)
  │    └─ 成功 → parse_status='ok'
  ├─ 2. 切块（按标题/段落/窗口切片，写入 blocks 与 FTS5 words）
  │    ├─ 失败 → 保存/更新 docs(parse_status='ok', chunk_status='failed', embed_status='pending', last_error=err)
  │    └─ 成功 → chunk_status='ok'，若内容变化产生新版本则重置 embed_status='pending' 并清理旧 vec0 向量
  └─ 3. 向量化（手动触发 Index）
       ├─ 开始 → embed_status='running', last_error=''
       ├─ 全部成功 → embed_status='ok', last_error=''
       └─ 失败 → embed_status='failed', last_error=err（保留已写入批次，重试仅补跑剩余片段）
```

- **检索、问答与 MCP 过滤规则**：仅检索 `parse_status = 'ok' AND chunk_status = 'ok'` 的当前版本片段；`embed_status` 不影响离线关键词/离线混合检索。

## 5. 后端接口设计（Wails Bindings）

- 知识库管理：
  - `ListKBs() ([]KnowledgeBase, error)`（含 `DocCount`、`ReadyCount`、`BlockCount`）
  - `CreateKB(name, description string) (KnowledgeBase, error)`
  - `UpdateKB(id int, name, description string) error`
  - `DeleteKB(id int) error`
- 文档管理：
  - `ImportToKB(kbID int) (Report, error)`（保留 `Import()` 委托 `ImportToKB(1)`）
  - `MoveDoc(docID, kbID int) error`
  - `List(cfg Config)` 返回的 `Document` 增加 `KBID`、`KBName`、`ParseStatus`、`ChunkStatus`、`EmbedStatus`、`LastError`
- 检索与问答：
  - `Search(q, mode string, kbID, docID int, cfg Config)`、`Ask(q, mode string, kbID, docID int, ...)`：支持全库（`kbID=0, docID=0`）、单知识库（`kbID>0, docID=0`）与单文档（`docID>0`）三级范围。
- MCP 多知识库共享（`bridge.go`）：
  - `Pairing` 改为 `{Endpoint, Token string; KBIDs []int; KBNames []string}`
  - `StartBridge(kbIDs []int) (Pairing, error)`：校验至少选择 1 个有效知识库
  - `archive_search`：在已授权 `KBIDs` 内对 `parse_status='ok' AND chunk_status='ok'` 的当前版本文档执行离线混合检索，结果附带 `kb_name`
  - `archive_read`：校验 `evidence_id` 的 HMAC 及所属文档当前是否仍在已授权 `KBIDs` 的有效版本中

## 6. 前端交互设计

- **知识库切换与管理**：主界面头部增加知识库下拉选择（全部知识库 / 具体知识库）与「管理知识库」弹窗（新建、重命名、删除）；导入文档默认归入当前选中的知识库（选「全部」时归入默认知识库）；阅读器支持将文档移动到其他知识库。
- **三阶段状态展示**：每张文档卡片显示 `解析 · 切块 · 向量` 三段状态胶囊（成功绿 / 进行中蓝 / 待处理灰 / 失败红）；失败文档展示错误原因并提供「重试」按钮。
- **炼丹炉配对弹窗**：多选知识库复选框列表（显示各知识库文档数与就绪数），已开启共享时展示当前已授权的知识库标签列表。

## 7. 验证计划

- 单元测试覆盖：旧库平滑迁移、知识库 CRUD、文档三阶段成功/失败与重试、按知识库检索过滤、MCP 多知识库授权与越权拦截。
- 全量执行 `npm run check`、`npm run build`、`go test -tags sqlite_fts5 ./...` 与 `./build.sh`。
