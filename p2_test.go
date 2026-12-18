package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEvidence(t *testing.T) {
	a := setup(t)
	if err := a.Examples(); err != nil {
		t.Fatal(err)
	}
	r, e := a.Ask("三审需要哪些材料", "local", 1, Config{}, false, "", "")
	if e != nil || len(r.Claims) == 0 || !strings.Contains(r.Claims[0].Text, "清样") {
		t.Fatal(e, r)
	}
	r, e = a.Ask("海洋潜艇", "local", 1, Config{}, false, "", "")
	if e != nil || len(r.Claims) > 0 {
		t.Fatal(e, r)
	}
	reply := `{"claims":[{"text":"提交清样","citation":1,"quote":"二校清样"},{"text":"伪造","citation":1,"quote":"不存在的引文"},{"text":"越界","citation":99,"quote":"三审"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []map[string]string }
		json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) != 2 || strings.Contains(req.Messages[1]["content"], "银杏") {
			t.Error("unscoped")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": reply}}}})
	}))
	defer server.Close()
	r, e = a.Ask("三审", "local", 1, Config{}, true, server.URL, "test")
	if e != nil || r.Kind != "模型回答" || len(r.Claims) != 1 || r.Warning == "" {
		t.Fatal(e, r)
	}
}

type auth string

func (token auth) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}
func TestBridge(t *testing.T) {
	a := setup(t)
	kb2, e := a.CreateKB("编辑规范", "送审相关")
	if e != nil {
		t.Fatal(e)
	}
	if e := a.storeInKB(kb2.ID, "sample:/"+samples[0][0], []byte(samples[0][1])); e != nil {
		t.Fatal(e)
	}
	if e := a.storeInKB(defaultKBID, "sample:/"+samples[1][0], []byte(samples[1][1])); e != nil {
		t.Fatal(e)
	}
	p, e := a.listen([]int{kb2.ID}, "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer a.StopBridge()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	connect := func() (*mcp.ClientSession, error) {
		return mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: p.Endpoint, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	}
	invoke := func(tool string, args map[string]any) bundle {
		sess, err := connect()
		if err != nil {
			t.Fatal(err)
		}
		defer sess.Close()
		res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			return bundle{Status: "error"}
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out bundle
		if len(raw) > 24<<10 || json.Unmarshal(raw, &out) != nil {
			t.Fatal("invalid payload")
		}
		return out
	}
	if got := invoke("archive_search", map[string]any{"query": "银杏"}); got.Status != "empty" {
		t.Fatal(got)
	}
	got := invoke("archive_search", map[string]any{"query": "三审"})
	if len(got.Evidence) == 0 {
		t.Fatal(got)
	}
	id := got.Evidence[0].ID
	if b, e := a.LocateEvidence(id); e != nil || b.Seq != got.Evidence[0].Seq {
		t.Fatal(e, b)
	}
	read := func(id string) bundle {
		return invoke("archive_read", map[string]any{"evidence_id": id, "neighbors": 1})
	}
	if len(read(id).Evidence) < 2 || read(id+"a").Status != "error" {
		t.Fatal("unexpected read")
	}
	if e = a.storeInKB(kb2.ID, "sample:/"+samples[0][0], []byte("另一个版本")); e != nil || read(id).Status != "error" {
		t.Fatal("stale version")
	}
	a.StopBridge()
	if _, e := a.LocateEvidence(id); e == nil {
		t.Fatal("resolved after revocation")
	}
	if _, e = connect(); e == nil {
		t.Fatal("stopped bridge still accepted connection")
	}
}

// Run the real Furnace client via a temporary Go overlay. No writes in its checkout.
func TestFurnaceClient(t *testing.T) {
	root := os.Getenv("FURNACE_GO")
	if root == "" {
		t.Skip("set FURNACE_GO to alchemy-furnace/backend/go")
	}
	a := setup(t)
	if err := a.Examples(); err != nil {
		t.Fatal(err)
	}
	p, e := a.listen([]int{defaultKBID}, "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer a.StopBridge()
	tmp := t.TempDir()
	source := filepath.Join(tmp, "probe.go")
	err := os.WriteFile(source, []byte(`package agentmcp
import("testing";"os";"context";"encoding/json";"strings")
func TestArchiveProbe(t *testing.T){
 ctx:=context.Background();url,key:=os.Getenv("TEST_ARCHIVE_ENDPOINT"),os.Getenv("TEST_ARCHIVE_TOKEN")
 tools,e:=Discover(ctx,url,key);if e!=nil||len(tools)!=2{t.Fatal(tools,e)}
 t.Log(tools[0].Name,tools[1].Name)
 data,e:=Call(ctx,url,key,"archive_search",map[string]any{"query":"三审"})
 var out struct{Evidence []map[string]any}
 if e!=nil||json.Unmarshal([]byte(data),&out)!=nil||len(out.Evidence)==0{t.Fatal(data,e)}
 body,e:=Call(ctx,url,key,"archive_read",map[string]any{"evidence_id":out.Evidence[0]["evidence_id"],"neighbors":2})
 if e!=nil||!strings.Contains(body,"二校清样"){t.Fatal(body,e)}
 t.Log("cross-session read OK")
}`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(tmp, "overlay.json")
	content, _ := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(root, "internal/agentmcp/archive_probe_test.go"): source}})
	if e = os.WriteFile(overlay, content, 0600); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("go", "test", "-mod=readonly", "-overlay", overlay, "-run", "^TestArchiveProbe$", "-count=1", "-v", "./internal/agentmcp")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TEST_ARCHIVE_TOKEN=", "TEST_ARCHIVE_ENDPOINT="+p.Endpoint)
	buf, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatal(e, string(buf))
	}
	fmt.Print(string(buf))
}
