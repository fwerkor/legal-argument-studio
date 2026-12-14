package main

import (
	"archive/zip"
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS

type Session struct {
	User  string
	Until time.Time
}
type Server struct {
	mu        sync.Mutex
	db        *Database
	state     State
	persisted State
	sessions  map[string]Session
}

func hash(p, s string) string {
	v, _ := pbkdf2.Key(sha256.New, p, []byte(s), 120000, 32)
	return hex.EncodeToString(v)
}
func password(p string) string { s := id(); return s + ":" + hash(p, s) }
func check(p, stored string) bool {
	a, b, ok := strings.Cut(stored, ":")
	return ok && subtle.ConstantTimeCompare([]byte(hash(p, a)), []byte(b)) == 1
}
func newGraph(doc, owner, space, text, guide string) Graph {
	return Graph{ID: id(), Document: doc, Owner: owner, Space: space, Status: "DRAFT", Text: text, Guide: guide, Elements: []Element{}, Updated: now()}
}

const sample = "本院认为，本案的争议焦点为劳务报酬的支付责任。\n原告已按照双方约定完成劳务，被告尚欠劳务报酬一万一千元。双方约定劳务完成后支付报酬。依法成立的合同，对当事人具有法律约束力。当事人应当按照约定全面履行自己的义务。\n因此，被告应当向原告支付尚欠的劳务报酬。被告关于无需支付报酬的主张，缺乏事实依据，本院不予支持。\n综上，依照相关法律规定，判决被告支付原告劳务报酬一万一千元。"

func seed() State {
	g := defaultGuide()
	p := password("demo1234")
	u := []User{{"admin", "项目负责人", []string{"ADMIN", "CREATOR", "ANNOTATOR", "ADJUDICATOR", "TEACHER"}, p}, {"annotator", "标注者 A", []string{"ANNOTATOR"}, p}, {"annotator2", "标注者 B", []string{"ANNOTATOR"}, p}, {"reviewer", "裁定者", []string{"ADJUDICATOR"}, p}, {"teacher", "教师", []string{"TEACHER"}, p}, {"student", "学生", []string{"STUDENT"}, p}}
	t := Task{"demo-task", "民事裁判理由标注", "教学演示 · 劳务合同纠纷（虚构示例）", "admin", g.ID, "ACTIVE", now()}
	d := Document{ID: "demo-doc", Task: t.ID, Title: "劳务合同纠纷 · 示例案例", CaseNo: "演示案例 001", Category: "民事", Original: sample, Text: sample, Source: "虚构教学示例", Confirmed: true, Annotators: []string{"admin", "annotator", "annotator2"}, Reviewers: []string{"admin", "reviewer"}}
	d.TextHash = fmt.Sprintf("%x", sha256.Sum256([]byte(d.Text)))
	d.Extraction = "演示文本已确认"
	a := newGraph(d.ID, "admin", "research", sample, g.ID)
	parts := []struct{ txt, tag, sub string }{{"原告已按照双方约定完成劳务", "SF", ""}, {"被告尚欠劳务报酬一万一千元", "SF", ""}, {"双方约定劳务完成后支付报酬", "SM", "SM-C"}, {"依法成立的合同，对当事人具有法律约束力", "GM", "GM-L"}, {"当事人应当按照约定全面履行自己的义务", "GM", "GM-L"}, {"被告应当向原告支付尚欠的劳务报酬", "SM", ""}}
	for i, x := range parts {
		start := len([]rune(sample[:strings.Index(sample, x.txt)]))
		a.Elements = append(a.Elements, Element{ID: fmt.Sprintf("p%d", i+1), Kind: "p", Start: start, End: start + len([]rune(x.txt)), Tag: x.tag, Sub: x.sub})
	}
	a.Elements = append(a.Elements, Element{ID: "j1", Kind: "r", Type: "J", Members: []Member{{"p1", "MEMBER"}, {"p2", "MEMBER"}}}, Element{ID: "s1", Kind: "r", Type: "S", Members: []Member{{"j1", "SOURCE"}, {"p6", "TARGET"}}}, Element{ID: "s2", Kind: "r", Type: "S", Members: []Member{{"p5", "SOURCE"}, {"p6", "TARGET"}}})
	b := newGraph(d.ID, "annotator", "research", sample, g.ID)
	b.Elements = append([]Element(nil), a.Elements...)
	b.Status = "SUBMITTED"
	c := newGraph(d.ID, "annotator2", "research", sample, g.ID)
	c.Elements = append([]Element(nil), a.Elements[:6]...)
	c.Elements = append(c.Elements, Element{ID: "s3", Kind: "r", Type: "S", Members: []Member{{"p2", "SOURCE"}, {"p6", "TARGET"}}})
	c.Status = "SUBMITTED"
	pr := Practice{ID: "demo-practice", Name: "入门练习：识别事实与规范", Owner: "teacher", Text: sample, Guide: g.ID, Open: true, Feedback: false}
	std := newGraph(pr.ID, "teacher", "standard", sample, g.ID)
	std.Elements = append([]Element(nil), a.Elements...)
	std.Status = "FINAL"
	pr.Standard = std.ID
	return State{Users: u, Guides: []Guide{g}, Tasks: []Task{t}, Documents: []Document{d}, Graphs: []Graph{a, b, c, std}, Practices: []Practice{pr}, Audit: []Audit{}}
}
func clone(s State) State {
	b, _ := json.Marshal(s)
	var c State
	json.Unmarshal(b, &c)
	for i := range c.Users {
		c.Users[i].Password = s.Users[i].Password
	}
	for i := range c.Documents {
		c.Documents[i].OriginalFile = s.Documents[i].OriginalFile
	}
	return c
}

type apiError struct {
	Status  int
	Message string
}

func fail(status int, m string) { panic(apiError{status, m}) }
func require(ok bool, m string) {
	if !ok {
		fail(403, m)
	}
}
func valid(ok bool, m string) {
	if !ok {
		fail(422, m)
	}
}
func read(r *http.Request, v any) {
	if e := json.NewDecoder(io.LimitReader(r.Body, 12<<20)).Decode(v); e != nil {
		fail(400, "请求格式不正确")
	}
}
func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
func (s *Server) handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.state
	var backup State
	mut := false
	actor := ""
	defer func() {
		if v := recover(); v != nil {
			if mut {
				s.state = backup
			}
			if e, ok := v.(apiError); ok {
				if actor != "" && (e.Status == 403 || e.Status == 422 || e.Status == 409) {
					_ = s.security(actor, strings.TrimPrefix(r.URL.Path, "/api/")+"/denied", "request")
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(e.Status)
				send(w, map[string]string{"error": e.Message})
			} else {
				log.Printf("api error: %v", v)
				w.WriteHeader(500)
				send(w, map[string]string{"error": "服务器操作失败"})
			}
		}
	}()
	p := strings.TrimPrefix(r.URL.Path, "/api/")
	if p == "health" {
		send(w, map[string]any{"status": "ok", "demo": s.isDemo(), "database": s.db.dialect})
		return
	}
	if r.Method == "POST" && p == "login" {
		var in struct{ ID, Password string }
		read(r, &in)
		u := st.user(in.ID)
		if u == nil || !check(in.Password, u.Password) {
			actor := "anonymous"
			if u != nil {
				actor = u.ID
			}
			s.security(actor, "login/denied", "session")
			fail(401, "账号或密码不正确")
		}
		if e := s.security(u.ID, "login/success", "session"); e != nil {
			fail(500, "无法保存登录审计")
		}
		tok := id() + id()
		s.sessions[tok] = Session{u.ID, time.Now().Add(12 * time.Hour)}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 43200})
		send(w, u)
		return
	}
	c, e := r.Cookie("session")
	if e != nil {
		fail(401, "请先登录")
	}
	ss, ok := s.sessions[c.Value]
	if !ok || time.Now().After(ss.Until) {
		fail(401, "会话已过期")
	}
	u := st.user(ss.User)
	if u == nil {
		fail(401, "用户不存在")
	}
	actor = u.ID
	if p == "logout" && r.Method == "POST" {
		if e := s.security(u.ID, "logout/success", "session"); e != nil {
			fail(500, "无法保存退出审计")
		}
		delete(s.sessions, c.Value)
		http.SetCookie(w, &http.Cookie{Name: "session", Path: "/", MaxAge: -1})
		send(w, map[string]bool{"ok": true})
		return
	}
	if p == "state" && r.Method == "GET" {
		out := State{Users: []User{}, Guides: st.Guides, Tasks: []Task{}, Documents: []Document{}, Graphs: []Graph{}, Practices: []Practice{}, Audit: []Audit{}}
		for _, x := range st.Users {
			if role(u, "ADMIN") || role(u, "CREATOR") || role(u, "TEACHER") && role(&x, "STUDENT") || x.ID == u.ID {
				out.Users = append(out.Users, x)
			}
		}
		for _, d := range st.Documents {
			if st.canReadDoc(u, &d) {
				p := &DocProgress{Assigned: len(d.Annotators)}
				for _, g := range st.Graphs {
					if g.Document != d.ID {
						continue
					}
					if g.Space == "research" && g.Status == "SUBMITTED" {
						p.Submitted++
					}
					if g.Space == "research" && g.Status == "DRAFT" {
						p.InProgress++
					}
					if g.Space == "review" && g.Status == "DRAFT" {
						p.Review = true
					}
				}
				d.Progress = p
				out.Documents = append(out.Documents, d)
			}
		}
		for _, t := range st.Tasks {
			visible := st.owner(u, &t)
			for _, d := range out.Documents {
				if d.Task == t.ID {
					visible = true
				}
			}
			if visible {
				out.Tasks = append(out.Tasks, t)
			}
		}
		for _, g := range st.Graphs {
			if st.canReadGraph(u, &g) {
				st.annotateProvenance(&g)
				out.Graphs = append(out.Graphs, g)
			}
		}
		for _, p := range st.Practices {
			mine := st.submittedPractice(&p, u)
			has := false
			for _, g := range st.Graphs {
				if g.Owner == u.ID && g.Document == p.ID && g.Space == "practice" {
					has = true
				}
			}
			if p.Owner == u.ID || has || p.Open && p.allows(u) {
				if p.Owner != u.ID {
					if !p.published(mine) {
						p.Standard = ""
					}
					ev := []Evaluation{}
					for _, x := range p.Evaluations {
						if mine != nil && x.Graph == mine.ID && x.Public {
							ev = append(ev, x)
						}
					}
					p.Evaluations = ev
					p.Visible = nil
				}
				out.Practices = append(out.Practices, p)
			}
		}
		if role(u, "ADMIN") {
			out.Audit = append([]Audit{}, st.Audit...)
			sec, e := s.securityLog()
			if e != nil {
				fail(500, "无法读取审计记录")
			}
			out.Audit = append(out.Audit, sec...)
			sort.SliceStable(out.Audit, func(i, j int) bool { return out.Audit[i].At < out.Audit[j].At })
		}
		jobs, e := s.exportJobs(u)
		if e != nil {
			fail(500, "无法读取导出记录")
		}
		names := map[string]string{}
		addName := func(id string) {
			if a := st.user(id); a != nil {
				names[id] = a.Name
			}
		}
		for _, g := range out.Graphs {
			addName(g.Owner)
		}
		for _, t := range out.Tasks {
			addName(t.Owner)
		}
		for _, p := range out.Practices {
			addName(p.Owner)
		}
		for _, d := range out.Documents {
			for _, id := range d.Annotators {
				addName(id)
			}
			for _, id := range d.Reviewers {
				addName(id)
			}
		}
		send(w, map[string]any{"me": u, "data": out, "jobs": jobs, "database": s.db.dialect, "demo": s.isDemo(), "names": names})
		return
	}
	if p == "export/jobs" && r.Method == "GET" {
		jobs, e := s.exportJobs(u)
		if e != nil {
			fail(500, "无法读取导出记录")
		}
		send(w, jobs)
		return
	}
	if p == "export/download" && r.Method == "GET" {
		name, b, ids, e := s.exportDownload(u, r.URL.Query().Get("id"))
		if e != nil {
			fail(403, e.Error())
		}
		backup := clone(*st)
		for _, v := range ids {
			st.Audit = append(st.Audit, Audit{now(), u.ID, "download", v})
		}
		if e = s.save(); e != nil {
			s.state = backup
			fail(500, "保存下载审计失败")
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Write(b)
		return
	}
	if p == "document/original" && r.Method == "GET" {
		d := st.doc(r.URL.Query().Get("id"))
		require(st.canReadDoc(u, d), "无文书权限")
		valid(len(d.OriginalFile) > 0, "没有原始文件")
		w.Header().Set("Content-Type", "application/octet-stream")
		if e := s.security(u.ID, "original/download", d.ID); e != nil {
			fail(500, "无法保存原件下载审计")
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.FileName}))
		w.Write(d.OriginalFile)
		return
	}
	if r.Method != "POST" {
		fail(405, "不支持的方法")
	}
	backup = clone(*st)
	mut = true
	var result any = map[string]bool{"ok": true}
	resource := ""
	switch p {
	case "task/create":
		require(role(u, "CREATOR") || role(u, "ADMIN"), "没有任务创建权限")
		var x Task
		read(r, &x)
		valid(strings.TrimSpace(x.Name) != "" && st.guide(x.Guide) != nil, "任务名称和指南必填")
		x.ID = id()
		x.Owner = u.ID
		x.Status = "DRAFT"
		x.Created = now()
		st.Tasks = append(st.Tasks, x)
		result = x
		resource = x.ID
	case "task/update":
		var x struct{ ID, Name, Description, Guide string }
		read(r, &x)
		t := st.task(x.ID)
		require(st.owner(u, t), "无任务权限")
		valid(t.Status == "DRAFT" && strings.TrimSpace(x.Name) != "" && st.guide(x.Guide) != nil, "仅任务草稿可修改指南")
		t.Name = x.Name
		t.Description = x.Description
		t.Guide = x.Guide
		resource = t.ID
	case "task/seal":
		var x struct{ ID string }
		read(r, &x)
		t := st.task(x.ID)
		require(st.owner(u, t), "无任务权限")
		valid(t.Status == "ACTIVE", "任务未启动")
		for _, d := range st.Documents {
			if d.Task == t.ID {
				valid(d.Final != "", "仍有文书尚未发布")
			}
		}
		t.Status = "SEALED"
		resource = t.ID
	case "task/activate":
		var x struct{ ID string }
		read(r, &x)
		t := st.task(x.ID)
		require(st.owner(u, t), "无任务权限")
		valid(t.Status == "DRAFT", "仅草稿可启动")
		t.Status = "ACTIVE"
		resource = t.ID
	case "guide/create":
		require(role(u, "CREATOR") || role(u, "ADMIN"), "无指南配置权限")
		var x Guide
		read(r, &x)
		valid(st.guide(x.ID) == nil, "版本标识需唯一")
		if len(x.Definitions) == 0 {
			x.Definitions = defaultDefinitions()
		}
		if e := validateGuide(&x); e != nil {
			fail(422, e.Error())
		}
		st.Guides = append(st.Guides, x)
		result = x
		resource = x.ID
	case "user/create":
		require(role(u, "ADMIN"), "仅管理员可管理账户")
		var x struct {
			ID, Name, Password string
			Roles              []string
		}
		read(r, &x)
		valid(accountID.MatchString(x.ID) && strings.TrimSpace(x.Name) != "" && len(x.Password) >= 8 && st.user(x.ID) == nil, "账号须为 1–64 位字母、数字、点、下划线或连字符；密码至少8字符")
		for _, v := range x.Roles {
			valid(contains([]string{"CREATOR", "ANNOTATOR", "ADJUDICATOR", "TEACHER", "STUDENT"}, v), "角色无效")
		}
		if x.Roles == nil {
			x.Roles = []string{}
		}
		st.Users = append(st.Users, User{x.ID, x.Name, x.Roles, password(x.Password)})
		resource = x.ID
	case "user/update":
		require(role(u, "ADMIN"), "仅管理员可管理账户")
		var x struct {
			ID, Name, Password string
			Roles              []string
		}
		read(r, &x)
		a := st.user(x.ID)
		valid(a != nil && strings.TrimSpace(x.Name) != "", "账户不存在或名称为空")
		for _, r := range x.Roles {
			valid(contains([]string{"ADMIN", "CREATOR", "ANNOTATOR", "ADJUDICATOR", "TEACHER", "STUDENT"}, r), "非法角色")
		}
		if role(a, "ADMIN") && !contains(x.Roles, "ADMIN") {
			n := 0
			for _, v := range st.Users {
				if role(&v, "ADMIN") {
					n++
				}
			}
			valid(n > 1, "不能移除最后一位管理员")
		}
		a.Name = x.Name
		a.Roles = x.Roles
		if a.Roles == nil {
			a.Roles = []string{}
		}
		if x.Password != "" {
			valid(len(x.Password) >= 8, "密码至少8字符")
			a.Password = password(x.Password)
		}
		resource = a.ID
	case "document/create":
		var input struct {
			Document
			Data string
		}
		read(r, &input)
		d := input.Document
		d.FileHash = ""
		d.TextHash = ""
		d.Extraction = ""
		d.OriginalFile = nil
		d.Progress = nil
		if input.Data == "" {
			d.FileName = ""
		}
		t := st.task(d.Task)
		require(st.owner(u, t), "无导入权限")
		if input.Data != "" {
			d.FileName = filepath.Base(d.FileName)
			valid(d.FileName != "." && d.FileName != "", "文件名必填")
			b, e := base64.StdEncoding.DecodeString(input.Data)
			valid(e == nil && len(b) <= 8<<20, "文件编码或大小无效")
			text, e := parseFile(d.FileName, input.Data)
			if e != nil {
				fail(422, e.Error())
			}
			d.Original = text
			d.OriginalFile = b
			d.FileHash = fmt.Sprintf("%x", sha256.Sum256(b))
			if d.Title == "" {
				d.Title = d.FileName
			}
			if d.Source == "" {
				d.Source = d.FileName
			}
		}
		valid(t.Status != "SEALED" && strings.TrimSpace(d.Title) != "" && strings.TrimSpace(d.Original) != "", "名称及原文必填")
		d.ID = id()
		d.Original = strings.ReplaceAll(d.Original, "\r\n", "\n")
		d.Text = d.Original
		d.Extraction = "需要人工定位"
		for _, marker := range []string{"本院认为", "裁判理由", "法院认为"} {
			if i := strings.Index(d.Text, marker); i >= 0 {
				d.Text = d.Text[i:]
				d.Extraction = "已定位：" + marker
				break
			}
		}
		d.Confirmed = false
		d.Annotators = []string{}
		d.Reviewers = []string{}
		d.Final = ""
		st.Documents = append(st.Documents, d)
		result = d
		resource = d.ID
	case "document/update":
		var x struct{ ID, Title, CaseNo, Category string }
		read(r, &x)
		d := st.doc(x.ID)
		require(d != nil && st.owner(u, st.task(d.Task)), "无文书管理权限")
		valid(d.Final == "" && st.task(d.Task).Status != "SEALED" && strings.TrimSpace(x.Title) != "", "已发布或名称为空")
		d.Title = x.Title
		d.CaseNo = x.CaseNo
		d.Category = x.Category
		resource = d.ID
	case "document/rework":
		var x struct{ ID, Name string }
		read(r, &x)
		d := st.doc(x.ID)
		require(d != nil && st.owner(u, st.task(d.Task)), "无重标权限")
		valid(d.Final != "", "仅发布文书可新建重标任务")
		src := st.graph(d.Final)
		t := Task{ID: id(), Name: strings.TrimSpace(x.Name), Description: "重标来源：" + d.ID, Owner: u.ID, Guide: src.Guide, Status: "DRAFT", Created: now()}
		if t.Name == "" {
			t.Name = d.Title + " · 重标"
		}
		nd := *d
		nd.ID = id()
		nd.Task = t.ID
		nd.Final = ""
		nd.Annotators = []string{}
		nd.Reviewers = []string{}
		nd.Source = "重标：" + d.ID + " / " + src.ID
		nd.Progress = nil
		st.Tasks = append(st.Tasks, t)
		st.Documents = append(st.Documents, nd)
		result = nd
		resource = nd.ID
	case "document/confirm":
		var x struct{ ID, Text string }
		read(r, &x)
		d := st.doc(x.ID)
		require(d != nil && st.owner(u, st.task(d.Task)), "无确认权限")
		valid(!d.Confirmed && strings.TrimSpace(x.Text) != "", "已确认或文本为空")
		d.Text = strings.ReplaceAll(x.Text, "\r\n", "\n")
		d.Confirmed = true
		d.TextHash = fmt.Sprintf("%x", sha256.Sum256([]byte(d.Text)))
		resource = d.ID
	case "document/assign-batch":
		var x struct {
			Task, Category             string
			IDs, Annotators, Reviewers []string
			Append                     bool
		}
		read(r, &x)
		t := st.task(x.Task)
		require(st.owner(u, t), "无任务权限")
		valid(t.Status != "SEALED", "任务已封存")
		for _, v := range x.Annotators {
			a := st.user(v)
			valid(a != nil && role(a, "ANNOTATOR"), "标注角色无效")
		}
		for _, v := range x.Reviewers {
			a := st.user(v)
			valid(a != nil && role(a, "ADJUDICATOR"), "裁定角色无效")
		}
		count := 0
		for i := range st.Documents {
			d := &st.Documents[i]
			if d.Task != t.ID || d.Final != "" || !d.Confirmed || (x.Category != "" && d.Category != x.Category) || (len(x.IDs) > 0 && !contains(x.IDs, d.ID)) {
				continue
			}
			if !x.Append {
				d.Annotators = []string{}
				d.Reviewers = []string{}
			}
			for _, v := range x.Annotators {
				if !contains(d.Annotators, v) {
					d.Annotators = append(d.Annotators, v)
				}
			}
			for _, v := range x.Reviewers {
				if !contains(d.Reviewers, v) {
					d.Reviewers = append(d.Reviewers, v)
				}
			}
			count++
		}
		valid(count > 0, "没有符合条件的文书")
		result = map[string]int{"count": count}
		resource = t.ID
	case "document/assign":
		var x struct {
			ID                    string
			Annotators, Reviewers []string
		}
		read(r, &x)
		d := st.doc(x.ID)
		require(d != nil && st.owner(u, st.task(d.Task)), "无分配权限")
		valid(d.Confirmed && d.Final == "" && st.task(d.Task).Status != "SEALED", "文书未确认或已发布/封存")
		for _, v := range x.Annotators {
			a := st.user(v)
			valid(a != nil && role(a, "ANNOTATOR"), "标注者角色无效")
		}
		for _, v := range x.Reviewers {
			a := st.user(v)
			valid(a != nil && role(a, "ADJUDICATOR"), "裁定者角色无效")
		}
		d.Annotators = uniqueStrings(x.Annotators)
		d.Reviewers = uniqueStrings(x.Reviewers)
		resource = d.ID
	case "graph/open":
		var x struct{ Document, Space string }
		read(r, &x)
		var g Graph
		switch x.Space {
		case "research", "review":
			d := st.doc(x.Document)
			require(d != nil && d.Confirmed && d.Final == "" && st.task(d.Task).Status == "ACTIVE", "文书不可编辑")
			if x.Space == "research" {
				require(contains(d.Annotators, u.ID) && role(u, "ANNOTATOR"), "未分配文书")
			} else {
				require(contains(d.Reviewers, u.ID) && role(u, "ADJUDICATOR"), "未分配裁定")
				found := false
				for _, a := range st.Graphs {
					if a.Document == d.ID && a.Space == "research" && a.Status == "SUBMITTED" {
						found = true
					}
				}
				valid(found, "尚无候选提交")
			}
			g = newGraph(d.ID, u.ID, x.Space, d.Text, st.task(d.Task).Guide)
		case "practice", "standard":
			p := st.practice(x.Document)
			require(p != nil, "练习不存在")
			require(x.Space == "practice" && p.Open && p.allows(u) || x.Space == "standard" && p.Owner == u.ID && !p.Open && p.Standard == "", "无教学编辑权限")
			g = newGraph(p.ID, u.ID, x.Space, p.Text, p.Guide)
		default:
			fail(422, "工作空间无效")
		}
		for _, a := range st.Graphs {
			if a.Document == g.Document && a.Owner == u.ID && a.Space == g.Space && a.Status != "FINAL" {
				result = a
				resource = a.ID
				g.ID = ""
				break
			}
		}
		if g.ID != "" {
			st.annotateProvenance(&g)
			st.Graphs = append(st.Graphs, g)
			result = g
			resource = g.ID
		}
	case "graph/save", "graph/submit":
		var x struct {
			ID       string
			Revision int
			Elements []Element
			Note     string
		}
		read(r, &x)
		g := st.graph(x.ID)
		require(st.canEdit(u, g), "草稿不可编辑")
		if g.Revision != x.Revision {
			fail(409, "版本冲突：请重新加载后重试")
		}
		orig := map[string]Element{}
		for _, e := range g.Elements {
			orig[e.ID] = e
		}
		for i := range x.Elements {
			e := &x.Elements[i]
			e.OriginGraph = orig[e.ID].OriginGraph
			e.OriginElement = orig[e.ID].OriginElement
		}
		g.Elements = x.Elements
		if g.Elements == nil {
			g.Elements = []Element{}
		}
		g.Note = x.Note
		strict := p == "graph/submit"
		if e := validate(g, st.guide(g.Guide), strict); e != nil {
			fail(422, e.Error())
		}
		g.Revision++
		g.Updated = now()
		if strict {
			if g.Space == "review" {
				d := st.doc(g.Document)
				valid(d.Final == "", "该文书已发布")
				g.Status = "FINAL"
				d.Final = g.ID
				st.annotateProvenance(g)
			} else if g.Space == "standard" {
				a := st.practice(g.Document)
				g.Status = "FINAL"
				a.Standard = g.ID
			} else {
				g.Status = "SUBMITTED"
			}
		}
		result = g
		resource = g.ID
	case "graph/practice-text":
		var x struct {
			ID, Text string
			Revision int
		}
		read(r, &x)
		g := st.graph(x.ID)
		require(st.canEdit(u, g) && g.Space == "practice", "仅学生练习文本可修改")
		if g.Revision != x.Revision {
			fail(409, "版本冲突")
		}
		valid(strings.TrimSpace(x.Text) != "" && len(x.Text) < 2<<20, "文本为空或过长")
		g.Text = strings.ReplaceAll(x.Text, "\r\n", "\n")
		g.Elements = []Element{}
		g.Revision++
		g.Updated = now()
		result = g
		resource = g.ID
	case "graph/adopt":
		var x struct {
			ID, Source string
			Revision   int
			Selected   []string
			Append     bool
		}
		read(r, &x)
		g := st.graph(x.ID)
		a := st.graph(x.Source)
		require(st.canEdit(u, g) && g.Space == "review" && a != nil && a.Document == g.Document && a.Status == "SUBMITTED" && a.Space == "research", "不能采用该候选")
		if g.Revision != x.Revision {
			fail(409, "版本冲突")
		}
		if e := adoptElements(g, a, x.Selected, !x.Append); e != nil {
			fail(422, e.Error())
		}
		if e := validate(g, st.guide(g.Guide), false); e != nil {
			fail(422, e.Error())
		}
		g.Revision++
		g.Updated = now()
		result = g
		resource = g.ID
	case "practice/create":
		require(role(u, "TEACHER"), "无教学管理权限")
		var in struct {
			Practice
			Source string
		}
		read(r, &in)
		x := in.Practice
		var src *Graph
		if in.Source != "" {
			src = st.graph(in.Source)
			require(st.canReadGraph(u, src) && src.Status == "FINAL" && src.Space == "review", "不可复制该成果")
			x.Text = src.Text
			x.Guide = src.Guide
		}

		valid(strings.TrimSpace(x.Name) != "" && strings.TrimSpace(x.Text) != "" && st.guide(x.Guide) != nil, "练习信息不完整")
		x.ID = id()
		x.Owner = u.ID
		x.Open = false
		x.Feedback = false
		x.Standard = ""
		x.Evaluations = []Evaluation{}
		x.Visible = []string{}
		if src != nil {
			g := newGraph(x.ID, u.ID, "standard", src.Text, src.Guide)
			g.Elements = copyElements(src.Elements)
			g.Source = src.ID
			g.Status = "FINAL"
			x.Standard = g.ID
			st.Graphs = append(st.Graphs, g)
		}
		st.Practices = append(st.Practices, x)
		result = x
		resource = x.ID
	case "practice/evaluate":
		var x struct {
			ID, Graph, Note string
			Public          bool
		}
		read(r, &x)
		p := st.practice(x.ID)
		g := st.graph(x.Graph)
		require(p != nil && p.Owner == u.ID && g != nil && g.Document == p.ID && g.Space == "practice" && g.Status == "SUBMITTED", "无评价权限")
		v := Evaluation{Graph: g.ID, Note: x.Note, Public: x.Public, Updated: now()}
		found := false
		for i := range p.Evaluations {
			if p.Evaluations[i].Graph == g.ID {
				p.Evaluations[i] = v
				found = true
			}
		}
		if !found {
			p.Evaluations = append(p.Evaluations, v)
		}
		resource = g.ID
	case "practice/settings":
		var x struct {
			ID      string
			Visible []string
			Open    bool
		}
		read(r, &x)
		p := st.practice(x.ID)
		require(p != nil && p.Owner == u.ID, "无教学管理权限")
		for _, v := range x.Visible {
			a := st.user(v)
			valid(a != nil && role(a, "STUDENT"), "可见账户需为学生")
		}
		valid(!x.Open || p.Standard != "", "先提交标准答案")
		p.Visible = x.Visible
		p.Open = x.Open
		resource = p.ID
	case "practice/open", "practice/feedback":
		var x struct{ ID string }
		read(r, &x)
		a := st.practice(x.ID)
		require(a != nil && a.Owner == u.ID, "无教学管理权限")
		valid(a.Standard != "", "需先提交标准答案")
		if p == "practice/open" {
			a.Open = true
		} else {
			valid(a.Open, "练习尚未开放")
			a.Feedback = true
		}
		resource = a.ID
	case "export/request":
		var x struct{ ID, Task, Name string }
		read(r, &x)
		j, e := s.queueExport(u, x.ID, x.Task, x.Name)
		if e != nil {
			fail(422, e.Error())
		}
		mut = false
		send(w, j)
		return
	case "export":
		var x struct{ ID string }
		read(r, &x)
		g := st.graph(x.ID)
		require(st.canReadGraph(u, g) && g.Status == "FINAL" && g.Space == "review", "仅可导出获授权科研最终成果")
		snap := *g
		st.annotateProvenance(&snap)
		b, e := makeExport(&snap, st.guide(g.Guide))
		if e != nil {
			fail(500, "导出失败")
		}
		st.Audit = append(st.Audit, Audit{now(), u.ID, "download", g.ID})
		if e = s.save(); e != nil {
			fail(500, "保存审计失败")
		}
		mut = false
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=argument-export.zip")
		w.Write(b)
		return
	case "import/bundle":
		require(role(u, "CREATOR") || role(u, "ADMIN"), "无再导入权限")
		var x struct{ Data string }
		read(r, &x)
		g, guide, e := readBundle(x.Data)
		if e != nil {
			fail(422, e.Error())
		}
		if guide.ID == "v1.2" && len(guide.Definitions) == 0 {
			guide.Definitions = defaultDefinitions()
		}
		existing := st.guide(guide.ID)
		if existing != nil {
			a, _ := json.Marshal(existing)
			b, _ := json.Marshal(guide)
			valid(bytes.Equal(a, b), "相同指南版本的定义不一致")
		} else {
			st.Guides = append(st.Guides, *guide)
		}
		t := Task{ID: id(), Name: "再导入论证成果", Description: "从不可变成果导入的隔离新任务", Owner: u.ID, Guide: guide.ID, Status: "ACTIVE", Created: now()}
		d := Document{ID: id(), Task: t.ID, Title: "再导入文书", Original: g.Text, Text: g.Text, Source: "结构化成果：" + g.ID, Confirmed: true, Annotators: []string{u.ID}, Reviewers: []string{}}
		if !role(u, "ANNOTATOR") {
			d.Annotators = []string{}
		}
		ng := newGraph(d.ID, u.ID, "research", g.Text, guide.ID)
		ng.Elements = copyElements(g.Elements)
		ng.Source = g.ID
		ng.Origins = []string{g.ID}
		ng.TaskID = t.ID
		ng.DocumentTitle = d.Title
		d.TextHash = fmt.Sprintf("%x", sha256.Sum256([]byte(d.Text)))
		if !role(u, "ANNOTATOR") {
			ng.Space = "review"
			ng.Status = "FINAL"
			d.Final = ng.ID
		}
		st.Tasks = append(st.Tasks, t)
		st.Documents = append(st.Documents, d)
		st.Graphs = append(st.Graphs, ng)
		result = ng
		resource = ng.ID
	case "import/parse":
		var x struct{ Name, Data string }
		read(r, &x)
		t, e := parseFile(x.Name, x.Data)
		if e != nil {
			fail(422, e.Error())
		}
		mut = false
		send(w, map[string]string{"text": t})
		return
	default:
		fail(404, "接口不存在")
	}
	st.Audit = append(st.Audit, Audit{now(), u.ID, p, resource})
	if e := s.save(); e != nil {
		log.Println(e)
		fail(500, "持久化失败，变更已回滚")
	}
	mut = false
	send(w, result)
}
func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "监听地址")
	db := flag.String("db", envDefault("LEGALSTUDIO_DB", "data/studio.db"), "SQLite 数据库文件")
	driver := flag.String("db-driver", envDefault("LEGALSTUDIO_DB_DRIVER", "sqlite"), "sqlite / mysql / postgresql")
	dsn := flag.String("dsn", os.Getenv("LEGALSTUDIO_DSN"), "数据库连接字符串（推荐环境变量 LEGALSTUDIO_DSN）")
	demo := flag.Bool("demo", false, "初始化演示数据")
	worker := flag.Bool("worker", false, "仅运行独立导出执行进程")
	external := flag.Bool("external-worker", false, "使用独立导出执行进程")
	backupPath := flag.String("backup", "", "停服后备份数据库到指定文件")
	restorePath := flag.String("restore", "", "从备份恢复到空数据库")
	flag.Parse()
	cfg := DBConfig{*driver, *dsn}
	if dialectName(*driver) == "sqlite" && cfg.DSN == "" {
		cfg.DSN = *db
	}
	if *backupPath != "" || *restorePath != "" {
		if *backupPath != "" && *restorePath != "" {
			log.Fatal("backup 与 restore 不可同时指定")
		}
		if *backupPath != "" {
			if e := backupDatabase(cfg, *backupPath); e != nil {
				log.Fatal(e)
			}
		} else {
			if e := restoreDatabase(cfg, *restorePath); e != nil {
				log.Fatal(e)
			}
		}
		log.Println("完成")
		return
	}
	if *worker {
		d, e := connectDB(cfg)
		if e != nil {
			log.Fatal(e)
		}
		defer d.Close()
		if e = d.migrate(); e != nil {
			log.Fatal(e)
		}
		workerLoop(d)
		return
	}
	s, e := openStoreConfig(cfg, *demo)
	if e != nil {
		log.Fatal(e)
	}
	if !*external {
		go workerLoop(s.db)
	}
	web, _ := fs.Sub(assets, "web")
	m := http.NewServeMux()
	m.HandleFunc("/api/", s.handler)
	m.Handle("/", http.FileServer(http.FS(web)))
	log.Printf("Legal Argument Studio: http://%s", *addr)
	log.Fatal((&http.Server{Addr: *addr, Handler: m, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second}).ListenAndServe())
}

var _ = bytes.NewReader
var _ = zip.NewReader
var _ = xml.Unmarshal

func envDefault(k, f string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return f
}

var accountID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func uniqueStrings(a []string) []string {
	r := []string{}
	seen := map[string]bool{}
	for _, v := range a {
		if !seen[v] {
			seen[v] = true
			r = append(r, v)
		}
	}
	return r
}
func (s *Server) isDemo() bool { return s.state.task("demo-task") != nil }
func (s *Server) security(actor, action, resource string) error {
	_, e := s.db.Exec("INSERT INTO security_events VALUES(?,?,?,?,?)", id(), now(), actor, action, resource)
	return e
}
func (s *Server) securityLog() ([]Audit, error) {
	out := []Audit{}
	e := rowsEach(s.db, "SELECT at,actor_id,action,resource FROM security_events ORDER BY at,id", func(r *sql.Rows) error {
		var a Audit
		if e := r.Scan(&a.At, &a.Actor, &a.Action, &a.Resource); e != nil {
			return e
		}
		out = append(out, a)
		return nil
	})
	return out, e
}
