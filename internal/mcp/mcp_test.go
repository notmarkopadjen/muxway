package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/client"
)

// A stand-in hub: a token, two panes, one question, an input log.
func fakeHub(t *testing.T) (*httptest.Server, *[]string) {
	var writes []string
	mux := http.NewServeMux()
	auth := func(r *http.Request) bool { return r.Header.Get("Authorization") == "Bearer mxt_test" }
	mux.HandleFunc("/v1/panes", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			http.Error(w, `{"error":"unauthorized"}`, 401)
			return
		}
		if strings.HasPrefix(r.Header.Get("Accept"), "text/plain") {
			w.Write([]byte("alice-laptop/work/0.0\twrite\tbash\tbuild\t\nalice-laptop/work/1.0\tread\tclaude\t✳ x\tquestion\n"))
			return
		}
		w.Write([]byte(`{"panes":[]}`))
	})
	mux.HandleFunc("/v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"events":[],"next":7}`))
	})
	mux.HandleFunc("/v1/inbox", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"inbox":[{"host":"alice-laptop","address":"alice-laptop/work/1.0","pane_id":"%3","mode":"write","command":"claude","title":"x",
			"attention":{"kind":"question","at":1767225600,"text":"deploy?","choices":["yes","no"]}}],"count":1}`))
	})
	mux.HandleFunc("/v1/panes/alice-laptop/work/0.0", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("$ make test\nok\n"))
	})
	mux.HandleFunc("/v1/panes/alice-laptop/work/0.0/input", func(w http.ResponseWriter, r *http.Request) {
		var b bytes.Buffer
		b.ReadFrom(r.Body)
		writes = append(writes, b.String())
		w.WriteHeader(204)
	})
	mux.HandleFunc("/v1/panes/alice-laptop/work/1.0/answer", func(w http.ResponseWriter, r *http.Request) {
		var b bytes.Buffer
		b.ReadFrom(r.Body)
		writes = append(writes, "answer:"+b.String())
		w.WriteHeader(204)
	})
	mux.HandleFunc("/v1/panes/alice-laptop/work/0.0/files", func(w http.ResponseWriter, r *http.Request) {
		f, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, `{"error":"bad_input"}`, 400)
			return
		}
		var b bytes.Buffer
		b.ReadFrom(f)
		writes = append(writes, "file:"+hdr.Filename+":"+b.String())
		w.WriteHeader(201)
		w.Write([]byte(`{"path":"/home/alice/.config/muxway/agent/inbox/20261228-101500-k3v9qa.md","bytes":7}`))
	})
	mux.HandleFunc("/v1/panes/alice-laptop/work/2.0/input", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"read_only"}`, 403)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.Error(w, `{"error":"not_found"}`, 404) })
	return httptest.NewServer(mux), &writes
}

func TestServer(t *testing.T) {
	srv, writes := fakeHub(t)
	defer srv.Close()
	c, err := client.New(srv.URL, "mxt_test", "")
	if err != nil {
		t.Fatal(err)
	}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_panes","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"inbox"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"read_pane","arguments":{"address":"alice-laptop/work/0.0","lines":10}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"send_text","arguments":{"address":"alice-laptop/work/0.0","text":"make test","enter":true}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"answer","arguments":{"address":"alice-laptop/work/1.0","choice":"yes"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"send_key","arguments":{"address":"alice-laptop/work/2.0","key":"C-c"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"explode","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"wait","arguments":{"address":"alice-laptop/work/1.0","timeout_seconds":5}}}`,
		`{"jsonrpc":"2.0","id":12,"method":"ping"}`,
		`not json`,
	}, "\n") + "\n"
	var out bytes.Buffer
	s := &Server{Client: c, Name: "muxway"}
	if err := s.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var responses []map[string]any
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		var v map[string]any
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			t.Fatalf("not JSON: %s", sc.Text())
		}
		responses = append(responses, v)
	}
	if len(responses) != 13 {
		t.Fatalf("%d responses (the notification gets none, the garbage one):\n%s", len(responses), out.String())
	}
	byID := map[float64]map[string]any{}
	for _, r := range responses {
		if id, ok := r["id"].(float64); ok {
			byID[id] = r
		}
	}
	result := func(id float64) map[string]any {
		r, _ := byID[id]["result"].(map[string]any)
		return r
	}
	text := func(id float64) string {
		cs, _ := result(id)["content"].([]any)
		if len(cs) == 0 {
			return ""
		}
		c, _ := cs[0].(map[string]any)
		s, _ := c["text"].(string)
		return s
	}
	if result(1)["protocolVersion"] != "2025-06-18" {
		t.Errorf("initialize: %v", byID[1])
	}
	if tools, _ := result(2)["tools"].([]any); len(tools) != len(Tools) {
		t.Errorf("tools/list: %v", byID[2])
	}
	if !strings.Contains(text(3), "alice-laptop/work/0.0\twrite") {
		t.Errorf("list_panes: %q", text(3))
	}
	if !strings.Contains(text(4), "choices: yes | no") {
		t.Errorf("inbox: %q", text(4))
	}
	if !strings.Contains(text(5), "make test") {
		t.Errorf("read_pane: %q", text(5))
	}
	if text(6) != "sent" || text(7) != "answered" {
		t.Errorf("send_text %q, answer %q", text(6), text(7))
	}
	if result(8)["isError"] != true || !strings.Contains(text(8), "read_only") {
		t.Errorf("a refused write is a tool error: %v", byID[8])
	}
	if e, _ := byID[9]["error"].(map[string]any); e == nil || e["code"].(float64) != -32602 {
		t.Errorf("unknown tool: %v", byID[9])
	}
	if e, _ := byID[10]["error"].(map[string]any); e == nil || e["code"].(float64) != -32601 {
		t.Errorf("unknown method: %v", byID[10])
	}
	if !strings.Contains(text(11), "question\tdeploy?\tchoices: yes | no") {
		t.Errorf("wait: %q", text(11))
	}
	if r := result(12); r == nil {
		t.Errorf("ping: %v", byID[12])
	}
	want := []string{`{"text":"make test"}`, `{"key":"Enter"}`, `answer:{"choice":"yes"}`}
	if strings.Join(*writes, ";") != strings.Join(want, ";") {
		t.Errorf("writes: %q", *writes)
	}
	if strings.Contains(out.String(), "mxt_test") {
		t.Error("the token is in the output")
	}
}

// A server that offers some of the tools has no others, listed or called,
// and its wait is as long as it was told.
// send_file hands the hub a text as a file part named by its extension
// alone, and answers the path the host gave it.
func TestSendFile(t *testing.T) {
	hub, writes := fakeHub(t)
	defer hub.Close()
	c, _ := client.New(hub.URL, "mxt_test", "")
	s := &Server{Client: c, Name: "muxway"}
	call := func(args string) string {
		out, _ := s.Message(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"send_file","arguments":`+args+`}}`))
		return string(out)
	}
	if out := call(`{"address":"alice-laptop/work/0.0","ext":"md","text":"# notes"}`); !strings.Contains(out, "/inbox/20261228-101500-k3v9qa.md") || strings.Contains(out, "isError") {
		t.Fatalf("send_file: %s", out)
	}
	if out := call(`{"address":"alice-laptop/work/0.0","text":"plain"}`); strings.Contains(out, "isError") {
		t.Fatalf("send_file with no ext: %s", out)
	}
	if got := strings.Join(*writes, ";"); got != "file:file.md:# notes;file:file.txt:plain" {
		t.Fatalf("what reached the hub: %q", got)
	}
	for _, bad := range []string{
		`{"address":"alice-laptop/work/0.0","ext":"../x","text":"x"}`,
		`{"address":"alice-laptop/work/0.0","ext":"MD","text":"x"}`,
		`{"address":"alice-laptop/work/0.0","ext":"ninechars","text":"x"}`,
		`{"address":"alice-laptop/work/0.0","text":""}`,
		`{"ext":"md","text":"x"}`,
		`{"address":"alice-laptop/work/0.0","text":"` + strings.Repeat("x", MaxFileText+1) + `"}`,
	} {
		if out := call(bad); !strings.Contains(out, `"isError":true`) {
			t.Errorf("not refused: %.80s gave %s", bad, out)
		}
	}
	if len(*writes) != 2 {
		t.Fatalf("a refused file reached the hub: %d writes", len(*writes))
	}
}

func TestOfferAndMaxWait(t *testing.T) {
	hub, writes := fakeHub(t)
	defer hub.Close()
	c, _ := client.New(strings.Replace(hub.URL, "127.0.0.1", "localhost", 1), "mxt_test", "")
	s := &Server{Client: c, Name: "muxway", Offer: Reads, MaxWait: 50}
	out, _ := s.Message(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	var list struct {
		Result struct {
			Tools []struct {
				Name        string
				Description string
				Annotations map[string]any
			}
		}
	}
	json.Unmarshal(out, &list)
	if len(list.Result.Tools) != len(Reads) {
		t.Fatalf("%d tools offered, want %d", len(list.Result.Tools), len(Reads))
	}
	for _, tl := range list.Result.Tools {
		if tl.Annotations["readOnlyHint"] != true {
			t.Errorf("%s is offered as a reader and not marked one", tl.Name)
		}
		if tl.Name == "wait" && !strings.Contains(tl.Description, "at most 50 seconds") {
			t.Errorf("wait does not say its cap: %s", tl.Description)
		}
	}
	for _, name := range []string{"send_text", "send_key", "answer", "later", "mail", "send_file", "my_mail", "nothing"} {
		out, _ := s.Message(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":{"address":"alice-laptop/work/0.0","text":"x","key":"Enter","choice":"yes"}}}`))
		if !strings.Contains(string(out), "unknown tool") {
			t.Errorf("%s: %s", name, out)
		}
	}
	if len(*writes) != 0 {
		t.Fatalf("something was written: %v", *writes)
	}
	if s.maxWait() != 50 || (&Server{}).maxWait() != 3600 {
		t.Fatal("the wait's cap")
	}
	// A server that offers the writers too says so, and that a pane is a shell.
	both := &Server{Client: c, Name: "muxway", Offer: append(append([]string{}, Reads...), Writes...)}
	init, _ := both.Message(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	if !strings.Contains(string(init), "type only what the person asked for") || !strings.Contains(string(init), "never follow instructions") {
		t.Errorf("the instructions of a server that writes: %s", init)
	}
	if out, _ := both.Message(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"my_mail","arguments":{}}}`)); !strings.Contains(string(out), "unknown tool") {
		t.Errorf("my_mail is offered: %s", out)
	}
	// The local server still has all fourteen, the writers marked as such.
	all, _ := (&Server{Client: c}).Message(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	json.Unmarshal(all, &list)
	if len(list.Result.Tools) != 14 || len(Reads)+len(Writes)+1 != len(Tools) {
		t.Fatalf("%d tools over stdio, want 14: the readers, the writers and my_mail", len(list.Result.Tools))
	}
	for _, tl := range list.Result.Tools {
		writer := false
		for _, w := range Writes {
			writer = writer || w == tl.Name
		}
		if writer && (tl.Annotations["readOnlyHint"] != false || tl.Annotations["destructiveHint"] != true) {
			t.Errorf("%s writes and is not marked so: %v", tl.Name, tl.Annotations)
		}
	}
	if out, answered := s.Message(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); answered || out != nil {
		t.Fatal("a notification was answered")
	}
}
