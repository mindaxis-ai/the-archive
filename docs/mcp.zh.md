# 藏经阁 MCP 接口文档与验收基线

藏经阁提供本机 Streamable HTTP 只读 MCP 服务，供炼丹炉（Alchemy Furnace）等本机客户端发现知识库、定向检索与回读原文证据。

- **默认地址**：`http://127.0.0.1:17831/mcp`（仅监听本机回环地址，无需 Bearer Token；保留 `Host` 与空 `Origin` 校验）。
- **独立共享端点兼容**：`http://127.0.0.1:17831/mcp/<share_id>`（按保存的共享方案限定端点授权范围）。
- **职责边界**：炼丹炉负责 Agent 与知识库绑定关系及调用参数注入；藏经阁负责知识库发现、权限校验、检索召回、去重排序与证据回读。

---

## 一、工具清单（均为只读工具 `readOnlyHint: true`）

### 1. `archive_list_kbs`

获取当前 MCP 端点已授权共享的知识库列表（仅返回稳定的正整数 `id` 与 `name`，已删除 ID 永不复用，重命名后 ID 不变）。

- **请求参数**：`{}`
- **返回结构（`structuredContent`）**：

```json
{
  "libraries": [
    { "id": 1, "name": "中国文学" },
    { "id": 2, "name": "鲁迅全集" }
  ]
}
```

无可用知识库时返回 `{"libraries":[]}`。

---

### 2. `archive_search`

在已授权的知识库范围内执行离线混合检索（BM25 + 字符余弦 + RRF 融合），在检索阶段通过 `kb_docs` 直接完成多知识库过滤、统一排序、跨库同文档去重及父块上下文回溯。

- **Input Schema**：
  - `query` (`string`, 必填)：1–250 字检索词或问题。
  - `kb_ids` (`{"type":"array","items":{"type":"integer"}}`, 可选)：限定检索的知识库 ID 列表。
  - `limit` (`integer`, 可选)：1–8，默认 5。
- **请求示例**：

```json
{
  "query": "鲁迅如何看待人性",
  "kb_ids": [1, 2],
  "limit": 5
}
```

- **返回结构（`structuredContent`）**：

```json
{
  "status": "ok",
  "evidence": [
    {
      "evidence_id": "ev_12_a1b2c3d4e5f6a7b8c9d0",
      "kb_name": "鲁迅全集",
      "title": "luxun.md",
      "version": 1,
      "paragraph": 1,
      "line": 1,
      "quote": "……"
    }
  ]
}
```

`kb_name` 仅包含本次请求 `kb_ids` 范围内的知识库名称，绝不泄露未选中或未授权的知识库名称。

---

### 3. `archive_read`

根据 `archive_search` 返回的 `evidence_id` 回读当前版本原文及相邻段落，回读前强制重新校验 `kb_ids` 权限边界与 HMAC 签名。

- **Input Schema**：
  - `evidence_id` (`string`, 必填)：`ev_<block_id>_<hmac>` 格式证据编号。
  - `kb_ids` (`{"type":"array","items":{"type":"integer"}}`, 可选)：限定回读的知识库 ID 列表。
  - `neighbors` (`integer`, 可选)：0–2，前后各取几段。
- **请求示例**：

```json
{
  "evidence_id": "ev_12_a1b2c3d4e5f6a7b8c9d0",
  "neighbors": 1,
  "kb_ids": [1, 2]
}
```

---

## 二、权限与参数校验规则

| 场景 | 行为 |
| :--- | :--- |
| 未传 `kb_ids` | 兼容旧客户端，在当前端点授权范围内检索/回读 |
| `kb_ids: [1, 2]` | 仅允许访问知识库 `1` 和 `2`，且二者必须均在当前端点授权范围内（只缩不扩） |
| `kb_ids: []` | 拒绝请求，返回 MCP 工具错误，禁止退化为全库检索 |
| 包含 `<=0`、不存在、已删除或未授权的 ID | 拒绝整个请求，返回明确 MCP 工具错误 |
| 跨知识库 `evidence_id` 回读 | 拒绝回读（即使 HMAC 有效，文档不在本次 `kb_ids` 范围内亦拒绝） |
| 授权撤销或知识库被删除 | 后续检索与历史 `evidence_id` 回读立即失效 |

---

## 三、可复现调用示例（curl）

开启藏经阁「炼丹炉」本机 MCP 服务后，可直接执行以下命令验证：

```sh
# 1. 列出 MCP 工具与 schema
curl -s http://127.0.0.1:17831/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'

# 2. 获取已授权知识库列表
curl -s http://127.0.0.1:17831/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"archive_list_kbs","arguments":{}}}'

# 3. 指定多知识库联合检索
curl -s http://127.0.0.1:17831/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"archive_search","arguments":{"query":"三审","kb_ids":[1],"limit":5}}}'
```

---

## 四、功能验收基线（自动化测试对应 `mcp_test.go`）

1. `tools/list` 正确发现 `archive_list_kbs`、`archive_search`、`archive_read` 三个只读工具，且 `archive_search` 与 `archive_read` 均声明标准 `kb_ids` 整数数组 schema。
2. `archive_list_kbs` 仅返回当前端点已授权知识库，重命名后 ID 不变，已删除 ID 永不复用。
3. 无可用共享知识库时 `archive_list_kbs` 返回 `{"libraries":[]}`。
4. 单知识库检索严格限定在该库内。
5. 多知识库联合检索统一排序并返回全局 TopK。
6. 不同知识库含相同关键词时互不越界。
7. 同文档关联多个知识库时检索结果去重，且 `kb_name` 不泄露未选中知识库。
8. 包含未授权知识库 ID 时拒绝整个请求。
9. 空数组 `[]`、非法 ID（`0` / `-1`）、不存在 ID、已删除 ID 均被拒绝。
10. 跨知识库 `evidence_id` 回读被拒绝。
11. 撤销授权或删除知识库后原有 `evidence_id` 无法继续回读。
12. 旧客户端不传 `kb_ids` 及 `/mcp/<id>` 独立共享端点均保持兼容。
