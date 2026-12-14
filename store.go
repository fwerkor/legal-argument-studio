package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
)

const schema = `
PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=5000;
CREATE TABLE IF NOT EXISTS accounts(id TEXT PRIMARY KEY, name TEXT NOT NULL, roles TEXT NOT NULL, password_hash TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS guidelines(id TEXT PRIMARY KEY, name TEXT NOT NULL, tags TEXT NOT NULL, nonpropositions TEXT NOT NULL, relations TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS guideline_details(id TEXT PRIMARY KEY, definitions TEXT NOT NULL, FOREIGN KEY(id) REFERENCES guidelines(id));
CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES accounts(id), guide_id TEXT NOT NULL REFERENCES guidelines(id), name TEXT NOT NULL, description TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('DRAFT','ACTIVE','SEALED')), created TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS documents(id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id), title TEXT NOT NULL, case_no TEXT NOT NULL, category TEXT NOT NULL, original_text TEXT NOT NULL, working_text TEXT NOT NULL, source TEXT NOT NULL, confirmed INTEGER NOT NULL, final_graph_id TEXT NOT NULL, metadata TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS original_files(document_id TEXT PRIMARY KEY REFERENCES documents(id), data BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS assignments(document_id TEXT NOT NULL REFERENCES documents(id), user_id TEXT NOT NULL REFERENCES accounts(id), role TEXT NOT NULL CHECK(role IN ('ANNOTATOR','ADJUDICATOR')), PRIMARY KEY(document_id,user_id,role));
CREATE TABLE IF NOT EXISTS practices(id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES accounts(id), guide_id TEXT NOT NULL REFERENCES guidelines(id), name TEXT NOT NULL, standard_id TEXT NOT NULL, text TEXT NOT NULL, open INTEGER NOT NULL, feedback INTEGER NOT NULL, metadata TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS graph_versions(id TEXT PRIMARY KEY, document_id TEXT REFERENCES documents(id), practice_id TEXT REFERENCES practices(id), owner_id TEXT NOT NULL REFERENCES accounts(id), guide_id TEXT NOT NULL REFERENCES guidelines(id), space TEXT NOT NULL CHECK(space IN ('research','review','practice','standard')), status TEXT NOT NULL CHECK(status IN ('DRAFT','SUBMITTED','FINAL')), revision INTEGER NOT NULL, text TEXT NOT NULL, note TEXT NOT NULL, updated TEXT NOT NULL, source_graph_id TEXT NOT NULL, metadata TEXT NOT NULL, CHECK((document_id IS NULL) != (practice_id IS NULL)));
CREATE UNIQUE INDEX IF NOT EXISTS graph_personal ON graph_versions(COALESCE(document_id,practice_id),owner_id,space);
CREATE UNIQUE INDEX IF NOT EXISTS graph_final ON graph_versions(document_id) WHERE space='review' AND status='FINAL';
CREATE INDEX IF NOT EXISTS graph_doc ON graph_versions(document_id,status);
CREATE TABLE IF NOT EXISTS argument_elements(graph_id TEXT NOT NULL REFERENCES graph_versions(id) ON DELETE CASCADE, id TEXT NOT NULL, ordinal INTEGER NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('p','n','r')), start_idx INTEGER NOT NULL, end_idx INTEGER NOT NULL, tag TEXT NOT NULL, sub_tag TEXT NOT NULL, note TEXT NOT NULL, relation_type TEXT NOT NULL, x REAL, y REAL, metadata TEXT NOT NULL, PRIMARY KEY(graph_id,id));
CREATE TABLE IF NOT EXISTS relation_members(graph_id TEXT NOT NULL, relation_id TEXT NOT NULL, target_id TEXT NOT NULL, role TEXT NOT NULL, ordinal INTEGER NOT NULL, PRIMARY KEY(graph_id,relation_id,target_id), FOREIGN KEY(graph_id,relation_id) REFERENCES argument_elements(graph_id,id) ON DELETE CASCADE, FOREIGN KEY(graph_id,target_id) REFERENCES argument_elements(graph_id,id) ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS members_target ON relation_members(graph_id,target_id);
CREATE TABLE IF NOT EXISTS audit_log(seq INTEGER PRIMARY KEY, at TEXT NOT NULL, actor_id TEXT NOT NULL REFERENCES accounts(id), action TEXT NOT NULL, resource TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS security_events(id TEXT PRIMARY KEY, at TEXT NOT NULL, actor_id TEXT NOT NULL, action TEXT NOT NULL, resource TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS export_jobs(id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES accounts(id), status TEXT NOT NULL, progress INTEGER NOT NULL, created TEXT NOT NULL, filename TEXT NOT NULL, payload TEXT NOT NULL, error TEXT NOT NULL, result BLOB);
CREATE TABLE IF NOT EXISTS export_leases(id TEXT PRIMARY KEY, token TEXT NOT NULL, expires_at TEXT NOT NULL, attempts INTEGER NOT NULL, FOREIGN KEY(id) REFERENCES export_jobs(id) ON DELETE CASCADE);
`

func asJSON(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return string(b)
}
func rowsEach(db *Database, q string, fn func(*sql.Rows) error) error {
	rows, e := db.Query(q)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		if e = fn(rows); e != nil {
			return e
		}
	}
	return rows.Err()
}
func openStore(path string, demo bool) (*Server, error) {
	return openStoreConfig(DBConfig{"sqlite", path}, demo)
}
func openStoreConfig(cfg DBConfig, demo bool) (*Server, error) {
	db, e := connectDB(cfg)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			db.Close()
		}
	}()
	if e = db.migrate(); e != nil {
		return nil, e
	}
	s := &Server{db: db, sessions: map[string]Session{}}
	if e = s.load(); e != nil {
		return nil, e
	}
	if len(s.state.Users) == 0 {
		var old int
		if db.dialect == "sqlite" {
			if e = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='records'").Scan(&old); e != nil {
				return nil, e
			}
		}
		if old > 0 {
			if e = s.loadLegacy(); e != nil {
				return nil, e
			}
		}
		if len(s.state.Users) == 0 {
			if demo {
				s.state = seed()
			} else {
				p := os.Getenv("LEGALSTUDIO_ADMIN_PASSWORD")
				if len(p) < 12 {
					return nil, errors.New("首次启动请设置 LEGALSTUDIO_ADMIN_PASSWORD（至少12字符），或使用 -demo")
				}
				s.state = State{Users: []User{{"admin", "管理员", []string{"ADMIN", "CREATOR", "ANNOTATOR", "ADJUDICATOR", "TEACHER", "STUDENT"}, password(p)}}, Guides: []Guide{defaultGuide()}}
			}
		}
		if e = s.save(); e != nil {
			return nil, e
		}
		if old > 0 {
			if _, e = db.Exec("DROP TABLE IF EXISTS records; DROP TABLE IF EXISTS passwords"); e != nil {
				return nil, e
			}
		}
	} else {
		s.persisted = clone(s.state)
	}
	ok = true
	return s, nil
}
func (s *Server) loadLegacy() error {
	st := &s.state
	if e := rowsEach(s.db, "SELECT kind,value FROM records ORDER BY rowid", func(r *sql.Rows) error {
		var k, b string
		if e := r.Scan(&k, &b); e != nil {
			return e
		}
		switch k {
		case "user":
			var x User
			e := json.Unmarshal([]byte(b), &x)
			st.Users = append(st.Users, x)
			return e
		case "guide":
			var x Guide
			e := json.Unmarshal([]byte(b), &x)
			st.Guides = append(st.Guides, x)
			return e
		case "task":
			var x Task
			e := json.Unmarshal([]byte(b), &x)
			st.Tasks = append(st.Tasks, x)
			return e
		case "document":
			var x Document
			e := json.Unmarshal([]byte(b), &x)
			st.Documents = append(st.Documents, x)
			return e
		case "graph":
			var x Graph
			e := json.Unmarshal([]byte(b), &x)
			st.Graphs = append(st.Graphs, x)
			return e
		case "practice":
			var x Practice
			e := json.Unmarshal([]byte(b), &x)
			st.Practices = append(st.Practices, x)
			return e
		case "audit":
			var x Audit
			e := json.Unmarshal([]byte(b), &x)
			st.Audit = append(st.Audit, x)
			return e
		}
		return fmt.Errorf("unknown legacy record %s", k)
	}); e != nil {
		return e
	}
	return rowsEach(s.db, "SELECT id,hash FROM passwords", func(r *sql.Rows) error {
		var k, h string
		if e := r.Scan(&k, &h); e != nil {
			return e
		}
		if u := st.user(k); u != nil {
			u.Password = h
		}
		return nil
	})
}
func (s *Server) load() error {
	st := &s.state
	db := s.db
	loads := []struct {
		q  string
		fn func(*sql.Rows) error
	}{
		{"SELECT id,name,roles,password_hash FROM accounts ORDER BY id", func(r *sql.Rows) error {
			var x User
			var roles string
			if e := r.Scan(&x.ID, &x.Name, &roles, &x.Password); e != nil {
				return e
			}
			if e := json.Unmarshal([]byte(roles), &x.Roles); e != nil {
				return e
			}
			st.Users = append(st.Users, x)
			return nil
		}},
		{"SELECT id,name,tags,nonpropositions,relations FROM guidelines ORDER BY id", func(r *sql.Rows) error {
			var x Guide
			var a, b, c string
			if e := r.Scan(&x.ID, &x.Name, &a, &b, &c); e != nil {
				return e
			}
			for _, p := range []struct {
				v string
				t any
			}{{a, &x.Tags}, {b, &x.Non}, {c, &x.Relations}} {
				if e := json.Unmarshal([]byte(p.v), p.t); e != nil {
					return e
				}
			}
			st.Guides = append(st.Guides, x)
			return nil
		}},
		{"SELECT id,definitions FROM guideline_details ORDER BY id", func(r *sql.Rows) error {
			var id, v string
			if e := r.Scan(&id, &v); e != nil {
				return e
			}
			g := st.guide(id)
			if g == nil {
				return fmt.Errorf("missing guide")
			}
			return json.Unmarshal([]byte(v), &g.Definitions)
		}},
		{"SELECT id,owner_id,guide_id,name,description,status,created FROM tasks ORDER BY created,id", func(r *sql.Rows) error {
			var x Task
			if e := r.Scan(&x.ID, &x.Owner, &x.Guide, &x.Name, &x.Description, &x.Status, &x.Created); e != nil {
				return e
			}
			st.Tasks = append(st.Tasks, x)
			return nil
		}},
		{"SELECT id,task_id,title,case_no,category,original_text,working_text,source,confirmed,final_graph_id,metadata FROM documents ORDER BY id", func(r *sql.Rows) error {
			var x Document
			var m string
			if e := r.Scan(&x.ID, &x.Task, &x.Title, &x.CaseNo, &x.Category, &x.Original, &x.Text, &x.Source, &x.Confirmed, &x.Final, &m); e != nil {
				return e
			}
			if e := json.Unmarshal([]byte(m), &x); e != nil {
				return e
			}
			x.Annotators = []string{}
			x.Reviewers = []string{}
			st.Documents = append(st.Documents, x)
			return nil
		}},
		{"SELECT document_id,data FROM original_files", func(r *sql.Rows) error {
			var d string
			var b []byte
			if e := r.Scan(&d, &b); e != nil {
				return e
			}
			st.doc(d).OriginalFile = b
			return nil
		}},
		{"SELECT document_id,user_id,role FROM assignments ORDER BY document_id,user_id,role", func(r *sql.Rows) error {
			var d, u, k string
			if e := r.Scan(&d, &u, &k); e != nil {
				return e
			}
			x := st.doc(d)
			if x == nil {
				return fmt.Errorf("missing document")
			}
			if k == "ANNOTATOR" {
				x.Annotators = append(x.Annotators, u)
			} else {
				x.Reviewers = append(x.Reviewers, u)
			}
			return nil
		}},
		{"SELECT id,owner_id,guide_id,name,standard_id,text,open,feedback,metadata FROM practices ORDER BY id", func(r *sql.Rows) error {
			var x Practice
			var m string
			if e := r.Scan(&x.ID, &x.Owner, &x.Guide, &x.Name, &x.Standard, &x.Text, &x.Open, &x.Feedback, &m); e != nil {
				return e
			}
			if e := json.Unmarshal([]byte(m), &x); e != nil {
				return e
			}
			st.Practices = append(st.Practices, x)
			return nil
		}},
		{"SELECT id,COALESCE(document_id,practice_id),owner_id,guide_id,space,status,revision,text,note,updated,source_graph_id,metadata FROM graph_versions ORDER BY updated,id", func(r *sql.Rows) error {
			var x Graph
			var m string
			if e := r.Scan(&x.ID, &x.Document, &x.Owner, &x.Guide, &x.Space, &x.Status, &x.Revision, &x.Text, &x.Note, &x.Updated, &x.Source, &m); e != nil {
				return e
			}
			if e := json.Unmarshal([]byte(m), &x); e != nil {
				return e
			}
			x.Elements = []Element{}
			st.Graphs = append(st.Graphs, x)
			return nil
		}},
		{"SELECT graph_id,id,kind,start_idx,end_idx,tag,sub_tag,note,relation_type,x,y,metadata FROM argument_elements ORDER BY graph_id,ordinal", func(r *sql.Rows) error {
			var g, m string
			var x Element
			if e := r.Scan(&g, &x.ID, &x.Kind, &x.Start, &x.End, &x.Tag, &x.Sub, &x.Note, &x.Type, &x.X, &x.Y, &m); e != nil {
				return e
			}
			if e := json.Unmarshal([]byte(m), &x); e != nil {
				return e
			}
			z := st.graph(g)
			if z == nil {
				return fmt.Errorf("missing graph")
			}
			z.Elements = append(z.Elements, x)
			return nil
		}},
		{"SELECT graph_id,relation_id,target_id,role FROM relation_members ORDER BY graph_id,relation_id,ordinal", func(r *sql.Rows) error {
			var g, rel string
			var x Member
			if e := r.Scan(&g, &rel, &x.ID, &x.Role); e != nil {
				return e
			}
			z := st.graph(g)
			for i := range z.Elements {
				if z.Elements[i].ID == rel {
					z.Elements[i].Members = append(z.Elements[i].Members, x)
					return nil
				}
			}
			return fmt.Errorf("missing relation")
		}},
		{"SELECT at,actor_id,action,resource FROM audit_log ORDER BY seq", func(r *sql.Rows) error {
			var x Audit
			if e := r.Scan(&x.At, &x.Actor, &x.Action, &x.Resource); e != nil {
				return e
			}
			st.Audit = append(st.Audit, x)
			return nil
		}},
	}
	for _, l := range loads {
		if e := rowsEach(db, l.q, l.fn); e != nil {
			return e
		}
	}
	for i := range st.Guides {
		g := &st.Guides[i]
		if g.ID == "v1.2" && len(g.Definitions) == 0 {
			g.Definitions = defaultDefinitions()
		}
	}
	return nil
}
func (s *Server) save() error { return s.saveWith(nil) }
func (s *Server) saveWith(extra func(*Transaction) error) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	exec := func(q string, a ...any) error { _, e := tx.Exec(q, a...); return e }
	prev := &s.persisted
	for _, x := range s.state.Users {
		if v := prev.user(x.ID); v != nil && reflect.DeepEqual(*v, x) {
			continue
		}
		if e = exec("INSERT INTO accounts VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,roles=excluded.roles,password_hash=excluded.password_hash", x.ID, x.Name, asJSON(x.Roles), x.Password); e != nil {
			return e
		}
	}
	for _, x := range s.state.Guides {
		if prev.guide(x.ID) != nil {
			continue
		}
		if e = exec("INSERT INTO guidelines VALUES(?,?,?,?,?)", x.ID, x.Name, asJSON(x.Tags), asJSON(x.Non), asJSON(x.Relations)); e != nil {
			return e
		}
		if len(x.Definitions) > 0 {
			if e = exec("INSERT INTO guideline_details VALUES(?,?)", x.ID, asJSON(x.Definitions)); e != nil {
				return e
			}
		}
	}
	for _, x := range s.state.Tasks {
		if v := prev.task(x.ID); v != nil && reflect.DeepEqual(*v, x) {
			continue
		}
		if e = exec("INSERT INTO tasks VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET guide_id=excluded.guide_id,name=excluded.name,description=excluded.description,status=excluded.status", x.ID, x.Owner, x.Guide, x.Name, x.Description, x.Status, x.Created); e != nil {
			return e
		}
	}
	for _, x := range s.state.Documents {
		if v := prev.doc(x.ID); v != nil && reflect.DeepEqual(*v, x) {
			continue
		}
		if e = exec("INSERT INTO documents VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title,case_no=excluded.case_no,category=excluded.category,working_text=excluded.working_text,confirmed=excluded.confirmed,final_graph_id=excluded.final_graph_id,metadata=excluded.metadata", x.ID, x.Task, x.Title, x.CaseNo, x.Category, x.Original, x.Text, x.Source, x.Confirmed, x.Final, asJSON(documentMeta(x))); e != nil {
			return e
		}
		if len(x.OriginalFile) > 0 {
			if e = exec("INSERT OR IGNORE INTO original_files VALUES(?,?)", x.ID, x.OriginalFile); e != nil {
				return e
			}
		}
		if e = exec("DELETE FROM assignments WHERE document_id=?", x.ID); e != nil {
			return e
		}
		for _, a := range []struct {
			role  string
			users []string
		}{{"ANNOTATOR", x.Annotators}, {"ADJUDICATOR", x.Reviewers}} {
			for _, u := range a.users {
				if e = exec("INSERT OR IGNORE INTO assignments VALUES(?,?,?)", x.ID, u, a.role); e != nil {
					return e
				}
			}
		}
	}
	for _, x := range s.state.Practices {
		if v := prev.practice(x.ID); v != nil && reflect.DeepEqual(*v, x) {
			continue
		}
		if e = exec("INSERT INTO practices VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET standard_id=excluded.standard_id,open=excluded.open,feedback=excluded.feedback,metadata=excluded.metadata", x.ID, x.Owner, x.Guide, x.Name, x.Standard, x.Text, x.Open, x.Feedback, asJSON(practiceMeta(x))); e != nil {
			return e
		}
	}
	for _, x := range s.state.Graphs {
		if v := prev.graph(x.ID); v != nil && reflect.DeepEqual(*v, x) {
			continue
		}
		var d, p any
		if x.Space == "research" || x.Space == "review" {
			d = x.Document
		} else {
			p = x.Document
		}
		if old := prev.graph(x.ID); old != nil {
			if old.Status != "DRAFT" {
				return fmt.Errorf("不可修改冻结图版本")
			}
			result, e := tx.Exec("UPDATE graph_versions SET status=?,revision=?,text=?,note=?,updated=?,source_graph_id=?,metadata=? WHERE id=? AND revision=? AND status='DRAFT'", x.Status, x.Revision, x.Text, x.Note, x.Updated, x.Source, asJSON(graphMeta(x)), x.ID, old.Revision)
			if e != nil {
				return e
			}
			if n, e := result.RowsAffected(); e != nil || n != 1 {
				return fmt.Errorf("图版本已发生并发变更")
			}
		} else if e = exec("INSERT INTO graph_versions(id,document_id,practice_id,owner_id,guide_id,space,status,revision,text,note,updated,source_graph_id,metadata) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", x.ID, d, p, x.Owner, x.Guide, x.Space, x.Status, x.Revision, x.Text, x.Note, x.Updated, x.Source, asJSON(graphMeta(x))); e != nil {
			return e
		}
		if e = exec("DELETE FROM argument_elements WHERE graph_id=?", x.ID); e != nil {
			return e
		}
		for i, y := range x.Elements {
			if e = exec("INSERT INTO argument_elements VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", x.ID, y.ID, i, y.Kind, y.Start, y.End, y.Tag, y.Sub, y.Note, y.Type, y.X, y.Y, asJSON(elementMeta(y))); e != nil {
				return e
			}
		}
		for _, y := range x.Elements {
			for i, m := range y.Members {
				if e = exec("INSERT INTO relation_members VALUES(?,?,?,?,?)", x.ID, y.ID, m.ID, m.Role, i); e != nil {
					return e
				}
			}
		}
	}
	for i := len(prev.Audit); i < len(s.state.Audit); i++ {
		x := s.state.Audit[i]
		if e = exec("INSERT INTO audit_log VALUES(?,?,?,?,?)", i, x.At, x.Actor, x.Action, x.Resource); e != nil {
			return e
		}
	}
	if extra != nil {
		if e = extra(tx); e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.persisted = clone(s.state)
	return nil
}
func documentMeta(x Document) any {
	return map[string]any{"fileName": x.FileName, "fileHash": x.FileHash, "textHash": x.TextHash, "extraction": x.Extraction}
}
func practiceMeta(x Practice) any {
	return map[string]any{"visible": x.Visible, "evaluations": x.Evaluations}
}
func graphMeta(x Graph) any {
	return map[string]any{"origins": x.Origins, "taskId": x.TaskID, "documentTitle": x.DocumentTitle, "candidates": x.Candidates}
}
func elementMeta(x Element) any {
	return map[string]any{"originGraph": x.OriginGraph, "originElement": x.OriginElement}
}
