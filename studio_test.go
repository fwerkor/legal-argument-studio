package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDomainRules(t *testing.T) {
	s := seed()
	g := s.Graphs[0]
	guide := &s.Guides[0]
	if e := validate(&g, guide, true); e != nil {
		t.Fatal(e)
	}
	tests := []struct {
		name string
		edit func(*Graph)
	}{
		{"wrong contract tag", func(g *Graph) { g.Elements[2].Tag = "GM"; g.Elements[2].Sub = "GM-C" }},
		{"unclassified", func(g *Graph) { g.Elements[0].Tag = "" }},
		{"out of range", func(g *Graph) { g.Elements[0].End = 99999 }},
		{"duplicate", func(g *Graph) { g.Elements = append(g.Elements, g.Elements[0]) }},
		{"dangling reference", func(g *Graph) { g.Elements[6].Members[0].ID = "missing" }},
		{"duplicate relation", func(g *Graph) { e := g.Elements[6]; e.ID = "new"; g.Elements = append(g.Elements, e) }},
		{"cycle", func(g *Graph) {
			g.Elements = append(g.Elements, Element{ID: "x", Kind: "r", Type: "J", Members: []Member{{"y", "MEMBER"}, {"p1", "MEMBER"}}}, Element{ID: "y", Kind: "r", Type: "M", Members: []Member{{"x", "FACT"}, {"p4", "NORM"}}})
		}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			g := clone(s).Graphs[0]
			c.edit(&g)
			if e := validate(&g, guide, true); e == nil {
				t.Fatal("accepted invalid graph")
			}
		})
	}
	c := copyElements(g.Elements)
	g.Elements = c
	if e := validate(&g, guide, true); e != nil {
		t.Fatal(e)
	}
	if c[0].ID == s.Graphs[0].Elements[0].ID {
		t.Fatal("source ID reused")
	}
}
func TestWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "studio.db")
	cfg := DBConfig{"sqlite", path}
	if dsn := os.Getenv("LEGALSTUDIO_TEST_DSN"); dsn != "" {
		cfg = DBConfig{os.Getenv("LEGALSTUDIO_TEST_DRIVER"), dsn}
	}
	s, e := openStoreConfig(cfg, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	req := func(cookie *http.Cookie, p string, v any, want int) *httptest.ResponseRecorder {
		t.Helper()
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
		s.handler(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d != %d: %s", p, w.Code, want, w.Body.String())
		}
		return w
	}
	login := func(user string) *http.Cookie {
		return req(nil, "login", map[string]string{"id": user, "password": "demo1234"}, 200).Result().Cookies()[0]
	}
	a := login("admin")
	b := login("annotator")
	r := login("reviewer")
	student := login("student")
	teacher := login("teacher")
	req(nil, "state", nil, 401)
	var st struct{ Data State }
	json.Unmarshal(req(b, "state", nil, 200).Body.Bytes(), &st)
	for _, g := range st.Data.Graphs {
		if g.Owner != "annotator" {
			t.Fatal("leaked graph", g.Owner)
		}
	}
	mine := s.state.Graphs[0]
	req(b, "graph/save", map[string]any{"id": mine.ID, "revision": 0, "elements": mine.Elements}, 403)
	w := req(a, "graph/save", map[string]any{"id": mine.ID, "revision": 0, "elements": mine.Elements}, 200)
	var saved Graph
	json.Unmarshal(w.Body.Bytes(), &saved)
	req(a, "graph/save", map[string]any{"id": mine.ID, "revision": 0, "elements": mine.Elements}, 409)
	req(a, "graph/submit", map[string]any{"id": mine.ID, "revision": saved.Revision, "elements": saved.Elements}, 200)
	req(a, "graph/save", map[string]any{"id": mine.ID, "revision": saved.Revision + 1, "elements": saved.Elements}, 403)
	var review Graph
	json.Unmarshal(req(r, "graph/open", map[string]string{"document": "demo-doc", "space": "review"}, 200).Body.Bytes(), &review)
	json.Unmarshal(req(r, "graph/adopt", map[string]any{"id": review.ID, "source": mine.ID, "revision": review.Revision}, 200).Body.Bytes(), &review)
	if review.Elements[0].ID == mine.Elements[0].ID {
		t.Fatal("adopt did not remap")
	}
	json.Unmarshal(req(r, "graph/submit", map[string]any{"id": review.ID, "revision": review.Revision, "elements": review.Elements}, 200).Body.Bytes(), &review)
	if review.Status != "FINAL" {
		t.Fatal("not final")
	}
	req(r, "graph/save", map[string]any{"id": review.ID, "revision": review.Revision, "elements": review.Elements}, 403)
	var job ExportJob
	json.Unmarshal(req(b, "export/request", map[string]string{"id": review.ID, "name": "中文成果"}, 200).Body.Bytes(), &job)
	if !processExport(s.db) {
		t.Fatal("export worker did not claim pending job")
	}
	jobs, e := s.exportJobs(s.state.user("annotator"))
	if e != nil || len(jobs) != 1 || jobs[0].Status != "SUCCESS" {
		t.Fatalf("unexpected jobs: %+v %v", jobs, e)
	}
	req(student, "export/download?id="+job.ID, nil, 403)
	w = req(b, "export/download?id="+job.ID, nil, 200)
	z, e := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if e != nil || len(z.File) < 6 {
		t.Fatal("invalid export", e)
	}
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, ".png") || strings.HasSuffix(f.Name, ".jpg") {
			if f.UncompressedSize64 == 0 {
				t.Fatal("empty image")
			}
		}
	}
	req(a, "import/bundle", map[string]string{"data": base64.StdEncoding.EncodeToString(w.Body.Bytes())}, 200)
	json.Unmarshal(req(student, "state", nil, 200).Body.Bytes(), &st)
	if len(st.Data.Graphs) != 0 {
		t.Fatal("student sees hidden standard")
	}
	var pg Graph
	json.Unmarshal(req(student, "graph/open", map[string]string{"document": "demo-practice", "space": "practice"}, 200).Body.Bytes(), &pg)
	req(student, "graph/submit", map[string]any{"id": pg.ID, "revision": 0, "elements": []Element{{ID: "p", Kind: "p", Start: 0, End: 4, Tag: "SF"}}}, 200)
	req(teacher, "practice/feedback", map[string]string{"id": "demo-practice"}, 200)
	json.Unmarshal(req(student, "state", nil, 200).Body.Bytes(), &st)
	if len(st.Data.Graphs) != 2 {
		t.Fatal("feedback unavailable")
	}
	s2, e := openStoreConfig(cfg, false)
	if e != nil {
		t.Fatal(e)
	}
	defer s2.db.Close()
	if s2.state.doc("demo-doc").Final != review.ID {
		t.Fatal("final not persisted")
	}
}
