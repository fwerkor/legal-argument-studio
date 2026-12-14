package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type harness struct {
	t *testing.T
	s *Server
}

func (h harness) call(cookie *http.Cookie, p string, v any, want int) *httptest.ResponseRecorder {
	h.t.Helper()
	b, _ := json.Marshal(v)
	method := "POST"
	if v == nil {
		method = "GET"
	}
	r := httptest.NewRequest(method, "/api/"+p, bytes.NewReader(b))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.s.handler(w, r)
	if w.Code != want {
		h.t.Fatalf("%s: expected %d, got %d (%s)", p, want, w.Code, w.Body.String())
	}
	return w
}
func (h harness) login(u string) *http.Cookie {
	return h.call(nil, "login", map[string]string{"id": u, "password": "demo1234"}, 200).Result().Cookies()[0]
}
func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var x T
	if e := json.Unmarshal(w.Body.Bytes(), &x); e != nil {
		t.Fatal(e)
	}
	return x
}
func TestExtendedWorkflow(t *testing.T) {
	cfg := DBConfig{"sqlite", filepath.Join(t.TempDir(), "studio.db")}
	s, e := openStoreConfig(cfg, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	h := harness{t, s}
	admin := h.login("admin")
	student := h.login("student")
	teacher := h.login("teacher")
	annotator := h.login("annotator")
	reviewer := h.login("reviewer")
	h.call(nil, "login", map[string]string{"id": "admin", "password": "wrong"}, 401)
	h.call(nil, "login", map[string]string{"id": "unknown", "password": "wrong"}, 401)
	// Task lifecycle, immutable guide, malformed and valid document types.
	task := decode[Task](t, h.call(admin, "task/create", map[string]string{"name": "批量测试", "guide": "v1.2"}, 200))
	h.call(annotator, "task/create", map[string]string{"name": "拒绝", "guide": "v1.2"}, 403)
	guide := defaultGuide()
	guide.ID = "v1.3"
	guide.Name = "测试指南"
	h.call(admin, "guide/create", guide, 200)
	bad := guide
	bad.ID = "bad"
	bad.Tags = map[string]string{"SF": "缺少其他标签"}
	h.call(admin, "guide/create", bad, 422)
	h.call(admin, "task/update", map[string]string{"id": task.ID, "name": "更新", "guide": "v1.3"}, 200)
	h.call(admin, "task/activate", map[string]string{"id": task.ID}, 200)
	h.call(admin, "task/update", map[string]string{"id": task.ID, "name": "非法", "guide": "v1.2"}, 422)
	original := []byte("首部\n本院认为，双方应履行合同。😀")
	doc := decode[Document](t, h.call(admin, "document/create", map[string]string{"task": task.ID, "title": "测试文书", "fileName": "test.txt", "category": "民事", "data": base64.StdEncoding.EncodeToString(original)}, 200))
	if doc.Text != "本院认为，双方应履行合同。😀" || doc.FileHash == "" {
		t.Fatal("incorrect extraction")
	}
	h.call(admin, "document/create", map[string]string{"task": task.ID, "fileName": "bad.pdf", "data": base64.StdEncoding.EncodeToString([]byte("not pdf"))}, 422)
	h.call(admin, "document/confirm", map[string]string{"id": doc.ID, "text": doc.Text}, 200)
	h.call(admin, "document/update", map[string]string{"id": doc.ID, "title": "更新名称", "caseNo": "测试001", "category": "民事"}, 200)
	h.call(admin, "document/assign-batch", map[string]any{"task": task.ID, "category": "民事", "annotators": []string{"annotator"}, "reviewers": []string{"reviewer"}}, 200)
	if got := h.call(annotator, "document/original?id="+doc.ID, nil, 200).Body.Bytes(); !bytes.Equal(got, original) {
		t.Fatal("original file differs")
	}
	h.call(student, "document/original?id="+doc.ID, nil, 403)
	// Stable Unicode indices, unclassified draft, permission withdrawal.
	g := decode[Graph](t, h.call(annotator, "graph/open", map[string]string{"document": doc.ID, "space": "research"}, 200))
	g.Elements = []Element{{ID: "a", Kind: "p", Start: 0, End: 4}, {ID: "b", Kind: "p", Start: len([]rune(doc.Text)) - 1, End: len([]rune(doc.Text)), Tag: "SF"}}
	g = decode[Graph](t, h.call(annotator, "graph/save", map[string]any{"id": g.ID, "revision": g.Revision, "elements": g.Elements}, 200))
	h.call(annotator, "graph/submit", map[string]any{"id": g.ID, "revision": g.Revision, "elements": g.Elements}, 422)
	h.call(admin, "document/assign", map[string]any{"id": doc.ID, "annotators": []string{}, "reviewers": []string{"reviewer"}}, 200)
	h.call(annotator, "graph/save", map[string]any{"id": g.ID, "revision": g.Revision, "elements": g.Elements}, 403)
	h.call(admin, "document/assign", map[string]any{"id": doc.ID, "annotators": []string{"annotator", "annotator"}, "reviewers": []string{"reviewer"}}, 200)
	if len(s.state.doc(doc.ID).Annotators) != 1 {
		t.Fatal("duplicate assignment")
	}
	g.Elements[0].Tag = "SF"
	g.Elements = append(g.Elements, Element{ID: "r", Kind: "r", Type: "S", Members: []Member{{"a", "SOURCE"}, {"b", "TARGET"}}})
	g = decode[Graph](t, h.call(annotator, "graph/submit", map[string]any{"id": g.ID, "revision": g.Revision, "elements": g.Elements}, 200))
	review := decode[Graph](t, h.call(reviewer, "graph/open", map[string]string{"document": doc.ID, "space": "review"}, 200))
	review = decode[Graph](t, h.call(reviewer, "graph/adopt", map[string]any{"id": review.ID, "source": g.ID, "revision": review.Revision, "selected": []string{"r"}, "append": true}, 200))
	if len(review.Elements) != 3 || len(review.Origins) != 1 {
		t.Fatal("selected relation dependencies not adopted")
	}
	review = decode[Graph](t, h.call(reviewer, "graph/submit", map[string]any{"id": review.ID, "revision": review.Revision, "elements": review.Elements, "note": "人工确认"}, 200))
	if review.TaskID != task.ID || len(review.Candidates) != 1 || review.Candidates[0] != g.ID {
		t.Fatal("incomplete provenance")
	}
	h.call(admin, "document/rework", map[string]string{"id": doc.ID, "name": "重标轮次"}, 200)
	if s.state.doc(doc.ID).Final != review.ID {
		t.Fatal("rework changed published graph")
	}
	// Teaching text editing and private/public feedback.
	pg := decode[Graph](t, h.call(student, "graph/open", map[string]string{"document": "demo-practice", "space": "practice"}, 200))
	pg = decode[Graph](t, h.call(student, "graph/practice-text", map[string]any{"id": pg.ID, "revision": pg.Revision, "text": "学生独立文本。"}, 200))
	if s.state.practice("demo-practice").Text == pg.Text {
		t.Fatal("standard changed")
	}
	pg = decode[Graph](t, h.call(student, "graph/submit", map[string]any{"id": pg.ID, "revision": pg.Revision, "elements": []Element{{ID: "sp", Kind: "p", Start: 0, End: 2, Tag: "SF"}}}, 200))
	h.call(teacher, "practice/evaluate", map[string]any{"id": "demo-practice", "graph": pg.ID, "note": "私有评语", "public": false}, 200)
	state := h.call(student, "state", nil, 200).Body.String()
	if strings.Contains(state, "私有评语") {
		t.Fatal("private feedback leaked")
	}
	h.call(teacher, "practice/evaluate", map[string]any{"id": "demo-practice", "graph": pg.ID, "note": "公开评语", "public": true}, 200)
	state = h.call(student, "state", nil, 200).Body.String()
	if !strings.Contains(state, "公开评语") {
		t.Fatal("public feedback absent")
	}
	// Queue recovery and durable backup including original binaries, accounts and jobs.
	j := decode[ExportJob](t, h.call(annotator, "export/request", map[string]string{"id": review.ID, "name": "测试/成果"}, 200))
	_, _, _, ok := claimExport(s.db)
	if !ok {
		t.Fatal("lease not claimed")
	}
	if processExport(s.db) {
		t.Fatal("active lease claimed twice")
	}
	if _, e = s.db.Exec("UPDATE export_leases SET expires_at=? WHERE id=?", "2000-01-01T00:00:00.000000000Z", j.ID); e != nil {
		t.Fatal(e)
	}
	if !processExport(s.db) {
		t.Fatal("expired lease not reclaimed")
	}
	archive := filepath.Join(t.TempDir(), "backup.zip")
	if e = backupDatabase(cfg, archive); e != nil {
		t.Fatal(e)
	}
	dst := DBConfig{"sqlite", filepath.Join(t.TempDir(), "restore.db")}
	if e = restoreDatabase(dst, archive); e != nil {
		t.Fatal(e)
	}
	restored, e := openStoreConfig(dst, false)
	if e != nil {
		t.Fatal(e)
	}
	defer restored.db.Close()
	if !bytes.Equal(restored.state.doc(doc.ID).OriginalFile, original) || restored.state.doc(doc.ID).Final != review.ID {
		t.Fatal("backup restore changed document")
	}
	if len(restored.state.graph(review.ID).Candidates) != 1 {
		t.Fatal("backup provenance lost")
	}
	hr := harness{t, restored}
	c := hr.login("annotator")
	hr.call(c, "export/download?id="+j.ID, nil, 200)
	if e = restoreDatabase(dst, archive); e == nil {
		t.Fatal("restore overwrote nonempty db")
	}
	events, e := restored.securityLog()
	if e != nil || len(events) < 5 {
		t.Fatal("audit restore failed", e)
	}
}
func TestFileParsers(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	fmt.Fprint(w, `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>本院认为</w:t></w:r></w:p></w:body></w:document>`)
	z.Close()
	if txt, e := parseFile("case.docx", base64.StdEncoding.EncodeToString(b.Bytes())); e != nil || !strings.Contains(txt, "本院认为") {
		t.Fatal(txt, e)
	}
	// Minimal generated text PDF with xref offsets (no external fonts or binary fixtures).
	b.Reset()
	b.WriteString("%PDF-1.4\n")
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"}
	stream := "BT /F1 12 Tf 50 720 Td (Court reasoning) Tj ET\n"
	objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
	offsets := []int{}
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, v := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", v)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	if txt, e := parseFile("case.pdf", base64.StdEncoding.EncodeToString(b.Bytes())); e != nil || !strings.Contains(txt, "Court reasoning") {
		t.Fatal(txt, e)
	}
	for _, n := range []string{"case.pdf", "case.docx", "case.exe"} {
		if _, e := parseFile(n, base64.StdEncoding.EncodeToString([]byte("invalid"))); e == nil {
			t.Fatal("accepted invalid", n)
		}
	}
}
func TestConcurrentAnnotation(t *testing.T) {
	s, e := openStore(filepath.Join(t.TempDir(), "load.db"), true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	d := s.state.doc("demo-doc")
	d.Text = strings.Repeat(sample+"\n", 30)
	d.Original = d.Text
	// 100 active sessions, twenty distinct annotator drafts; realistic long-text dataset.
	cookies := make([]*http.Cookie, 100)
	graphs := make([]Graph, 20)
	for i := 0; i < 100; i++ {
		u := fmt.Sprintf("load-%03d", i)
		s.state.Users = append(s.state.Users, User{u, u, []string{"ANNOTATOR"}, s.state.Users[0].Password})
		token := id()
		s.sessions[token] = Session{u, time.Now().Add(time.Hour)}
		cookies[i] = &http.Cookie{Name: "session", Value: token}
		if i < 20 {
			d.Annotators = append(d.Annotators, u)
			g := newGraph(d.ID, u, "research", d.Text, "v1.2")
			graphs[i] = g
			s.state.Graphs = append(s.state.Graphs, g)
		}
	}
	if e = s.save(); e != nil {
		t.Fatal(e)
	}
	duration := make([]time.Duration, 20)
	codes := make([]int, 20)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, g := range graphs {
		wg.Add(1)
		go func(i int, g Graph) {
			defer wg.Done()
			b, _ := json.Marshal(map[string]any{"id": g.ID, "revision": g.Revision, "elements": []Element{{ID: "p", Kind: "p", Start: 0, End: 4, Tag: "SF"}}})
			r := httptest.NewRequest("POST", "/api/graph/save", bytes.NewReader(b))
			r.AddCookie(cookies[i])
			w := httptest.NewRecorder()
			<-start
			at := time.Now()
			s.handler(w, r)
			duration[i] = time.Since(at)
			codes[i] = w.Code
		}(i, g)
	}
	close(start)
	wg.Wait()
	for _, c := range codes {
		if c != 200 {
			t.Fatal("concurrent write", c)
		}
	}
	sort.Slice(duration, func(i, j int) bool { return duration[i] < duration[j] })
	t.Logf("100 sessions / 20 simultaneous saves / %d Unicode chars: p95=%s, max=%s", len([]rune(d.Text)), duration[18], duration[19])
	// Timing is reported, rather than made a flaky CI assertion.
}
