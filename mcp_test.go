package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func dialMCP(t *testing.T, ctx context.Context, endpoint string) *mcp.ClientSession {
	t.Helper()
	sess, err := mcp.NewClient(&mcp.Implementation{Name: "furnace-test-client", Version: "1.0.0"}, nil).Connect(
		ctx,
		&mcp.StreamableClientTransport{
			Endpoint:             endpoint,
			DisableStandaloneSSE: true,
			MaxRetries:           -1,
		},
		nil,
	)
	if err != nil {
		t.Fatalf("connect MCP %s failed: %v", endpoint, err)
	}
	return sess
}

func callMCPJSON[T any](t *testing.T, ctx context.Context, endpoint, tool string, args map[string]any) (T, bool) {
	t.Helper()
	var zero T
	sess := dialMCP(t, ctx, endpoint)
	defer sess.Close()
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return zero, true
	}
	if res.IsError {
		return zero, true
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structuredContent failed: %v", err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal structuredContent (%s) failed: %v", string(raw), err)
	}
	return out, false
}

func TestMCPToolsListAndSchema(t *testing.T) {
	a := setup(t)
	p, err := a.listen(nil, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopBridge()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sess := dialMCP(t, ctx, p.Endpoint)
	defer sess.Close()

	listRes, err := sess.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("tools/list failed: %v", err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range listRes.Tools {
		byName[tool.Name] = tool
	}
	for _, want := range []string{"archive_list_kbs", "archive_search", "archive_read"} {
		tool, ok := byName[want]
		if !ok {
			t.Fatalf("missing tool %q in tools/list", want)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("tool %q must be marked readOnlyHint=true", want)
		}
	}

	// 验证 archive_search 和 archive_read 的 inputSchema.properties.kb_ids 精确结构
	for _, name := range []string{"archive_search", "archive_read"} {
		raw, err := json.Marshal(byName[name].InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]struct {
				Type  string `json:"type"`
				Items struct {
					Type string `json:"type"`
				} `json:"items"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("unmarshal inputSchema for %s failed: %v (raw=%s)", name, err, string(raw))
		}
		prop, ok := schema.Properties["kb_ids"]
		if !ok || prop.Type != "array" || prop.Items.Type != "integer" {
			t.Fatalf("tool %s has unexpected kb_ids schema: %+v (raw=%s)", name, prop, string(raw))
		}
	}
}

func TestMCPMultiKBFullAcceptance(t *testing.T) {
	a := setup(t)
	kbLit, err := a.CreateKB("中国文学", "文学总库")
	if err != nil {
		t.Fatal(err)
	}
	kbLuxun, err := a.CreateKB("鲁迅全集", "鲁迅作品")
	if err != nil {
		t.Fatal(err)
	}
	kbSecret, err := a.CreateKB("私密资料", "未授权测试库")
	if err != nil {
		t.Fatal(err)
	}
	kbToDelete, err := a.CreateKB("临时草稿", "用于测试删除后 ID 失效")
	if err != nil {
		t.Fatal(err)
	}

	// 文档 1：仅在《中国文学》
	if err := a.storeInKB(kbLit.ID, "tangshi.md", []byte("唐诗赏析：月落乌啼霜满天，江南秋夜意境。")); err != nil {
		t.Fatal(err)
	}
	// 文档 2：仅在《鲁迅全集》（与文档 1 共享关键词“人性”，也与私密库共享关键词“人性”）
	if err := a.storeInKB(kbLuxun.ID, "luxun.md", []byte("鲁迅谈人性：狂人日记揭示礼教吃人的社会人性。\n\n相邻段落：铁屋子里的呐喊唤醒沉睡者。")); err != nil {
		t.Fatal(err)
	}
	// 文档 3：同时关联《中国文学》《鲁迅全集》《私密资料》三库（用于验证去重与不泄露未选中的知识库名）
	if err := a.storeInKB(kbLit.ID, "shared.md", []byte("共享文章：阿Q精神胜利法剖析人性弱点。")); err != nil {
		t.Fatal(err)
	}
	docs, _ := a.List(Config{})
	var sharedDocID int
	for _, d := range docs {
		if d.Name == "shared.md" {
			sharedDocID = d.ID
		}
	}
	if err := a.SetDocKBs(sharedDocID, []int{kbLit.ID, kbLuxun.ID, kbSecret.ID}); err != nil {
		t.Fatal(err)
	}
	// 文档 4：仅在未授权的《私密资料》
	if err := a.storeInKB(kbSecret.ID, "secret.md", []byte("绝密内容：内部人性评估报告与机密薪资方案。")); err != nil {
		t.Fatal(err)
	}

	// 删除 kbToDelete，并创建新库验证 ID 不复用
	deletedID := kbToDelete.ID
	if err := a.DeleteKB(deletedID); err != nil {
		t.Fatal(err)
	}
	kbNew, err := a.CreateKB("新知识库", "")
	if err != nil {
		t.Fatal(err)
	}
	if kbNew.ID <= deletedID {
		t.Fatalf("deleted KB ID %d was reused by %d", deletedID, kbNew.ID)
	}

	// 启动 MCP：端点仅授权《中国文学》和《鲁迅全集》（不授权《私密资料》和《默认知识库》）
	p, err := a.listen([]int{kbLit.ID, kbLuxun.ID}, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopBridge()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 1. 正常获取共享知识库列表（只包含授权的 2 个库，且重命名后 ID 不变）
	kbsRes, isErr := callMCPJSON[kbListResult](t, ctx, p.Endpoint, "archive_list_kbs", map[string]any{})
	if isErr || len(kbsRes.Libraries) != 2 {
		t.Fatalf("expected 2 authorized KBs, got %+v isErr=%v", kbsRes, isErr)
	}
	if err := a.UpdateKB(kbLit.ID, "中国文学精选", "重命名测试"); err != nil {
		t.Fatal(err)
	}
	kbsRenamed, isErr := callMCPJSON[kbListResult](t, ctx, p.Endpoint, "archive_list_kbs", map[string]any{})
	if isErr || kbsRenamed.Libraries[0].ID != kbLit.ID || kbsRenamed.Libraries[0].Name != "中国文学精选" {
		t.Fatalf("expected stable ID after rename, got %+v", kbsRenamed)
	}

	// 2. 单知识库检索（仅 kbLit，不应命中仅在 kbLuxun 的“狂人日记”，且不泄露未选中库名）
	singleRes, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_search", map[string]any{
		"query":  "唐诗赏析",
		"kb_ids": []int{kbLit.ID},
		"limit":  5,
	})
	if isErr || singleRes.Status != "ok" || len(singleRes.Evidence) != 1 || singleRes.Evidence[0].Title != "tangshi.md" {
		t.Fatalf("single KB search failed: %+v isErr=%v", singleRes, isErr)
	}
	crossMiss, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_search", map[string]any{
		"query":  "狂人日记",
		"kb_ids": []int{kbLit.ID},
		"limit":  5,
	})
	if isErr || crossMiss.Status != "empty" {
		t.Fatalf("expected empty for luxun-only query in kbLit, got %+v isErr=%v", crossMiss, isErr)
	}

	// 3. 多知识库联合检索 + 同文档跨库去重 + 不泄露未选中的《私密资料》名称与内容
	jointRes, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_search", map[string]any{
		"query":  "人性",
		"kb_ids": []int{kbLit.ID, kbLuxun.ID},
		"limit":  5,
	})
	if isErr || jointRes.Status != "ok" {
		t.Fatalf("joint KB search failed: %+v isErr=%v", jointRes, isErr)
	}
	sharedCount := 0
	var luxunEvID string
	for _, ev := range jointRes.Evidence {
		if strings.Contains(ev.KBName, "私密资料") || ev.Title == "secret.md" {
			t.Fatalf("leaked unauthorized KB name or doc: %+v", ev)
		}
		if ev.Title == "shared.md" {
			sharedCount++
		}
		if ev.Title == "luxun.md" {
			luxunEvID = ev.ID
		}
	}
	if sharedCount != 1 {
		t.Fatalf("expected shared.md deduplicated to 1 hit, got %d in %+v", sharedCount, jointRes.Evidence)
	}
	if luxunEvID == "" {
		t.Fatalf("expected luxun.md evidence_id in joint search, got %+v", jointRes.Evidence)
	}

	// 4. 跨知识库 evidence_id 回读被拒绝（luxunEvID 属于 kbLuxun，用 kb_ids=[kbLit] 回读必须失败）
	if _, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_read", map[string]any{
		"evidence_id": luxunEvID,
		"neighbors":   1,
		"kb_ids":      []int{kbLit.ID},
	}); !isErr {
		t.Fatalf("cross-KB archive_read must be rejected")
	}
	// 用正确的 kb_ids=[kbLuxun] 回读应成功
	readOK, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_read", map[string]any{
		"evidence_id": luxunEvID,
		"neighbors":   1,
		"kb_ids":      []int{kbLuxun.ID},
	})
	if isErr || len(readOK.Evidence) < 2 {
		t.Fatalf("archive_read with authorized kb_ids failed: %+v isErr=%v", readOK, isErr)
	}

	// 5. 未授权、空数组、非法 ID、不存在 ID、已删除 ID 全部拒绝
	badCases := [][]int{
		{},
		{0},
		{-1},
		{99999},
		{deletedID},
		{kbSecret.ID},
		{kbLit.ID, kbSecret.ID},
	}
	for _, bad := range badCases {
		if _, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_search", map[string]any{
			"query":  "人性",
			"kb_ids": bad,
		}); !isErr {
			t.Fatalf("archive_search must reject kb_ids=%v", bad)
		}
		if _, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_read", map[string]any{
			"evidence_id": luxunEvID,
			"kb_ids":      bad,
		}); !isErr {
			t.Fatalf("archive_read must reject kb_ids=%v", bad)
		}
	}

	// 6. 旧客户端不传 kb_ids 仍然在当前端点授权范围内正常工作
	legacyRes, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_search", map[string]any{
		"query": "人性",
	})
	if isErr || legacyRes.Status != "ok" || len(legacyRes.Evidence) == 0 {
		t.Fatalf("legacy archive_search without kb_ids failed: %+v isErr=%v", legacyRes, isErr)
	}
	if _, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_read", map[string]any{
		"evidence_id": luxunEvID,
		"neighbors":   0,
	}); isErr {
		t.Fatalf("legacy archive_read without kb_ids failed")
	}

	// 7. 撤销单个知识库授权（删除 kbLuxun）后，原有 luxunEvID 无法继续回读
	if err := a.DeleteKB(kbLuxun.ID); err != nil {
		t.Fatal(err)
	}
	if _, isErr := callMCPJSON[bundle](t, ctx, p.Endpoint, "archive_read", map[string]any{
		"evidence_id": luxunEvID,
		"neighbors":   0,
	}); !isErr {
		t.Fatalf("revoked KB evidence_id must fail archive_read")
	}
}

func TestMCPShareEmptyLibrariesAndCompatibility(t *testing.T) {
	a := setup(t)
	kbTmp, err := a.CreateKB("将删除的库", "")
	if err != nil {
		t.Fatal(err)
	}
	share, err := a.SaveMCPShare("临时共享端点", []int{kbTmp.ID})
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.listen(nil, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer a.StopBridge()

	shareEndpoint := p.Endpoint + "/" + jsonNumber(share.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 删除该共享端点唯一关联的知识库后，archive_list_kbs 应返回 {"libraries":[]}（非 null），且检索被拒绝
	if err := a.DeleteKB(kbTmp.ID); err != nil {
		t.Fatal(err)
	}
	kbsRes, isErr := callMCPJSON[kbListResult](t, ctx, shareEndpoint, "archive_list_kbs", map[string]any{})
	if isErr || kbsRes.Libraries == nil || len(kbsRes.Libraries) != 0 {
		t.Fatalf("expected empty non-nil libraries slice, got %+v isErr=%v", kbsRes, isErr)
	}
	if _, isErr := callMCPJSON[bundle](t, ctx, shareEndpoint, "archive_search", map[string]any{
		"query": "任意内容",
	}); !isErr {
		t.Fatalf("expected search rejected on empty share endpoint")
	}
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
