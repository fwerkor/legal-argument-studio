package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"time"
	"unicode"
)

type ExportInput struct {
	Graph Graph  `json:"graph"`
	Guide Guide  `json:"guide"`
	Title string `json:"title"`
}
type ExportJob struct {
	ID       string   `json:"id"`
	Owner    string   `json:"owner"`
	Status   string   `json:"status"`
	Progress int      `json:"progress"`
	Created  string   `json:"created"`
	Filename string   `json:"filename"`
	Error    string   `json:"error"`
	GraphIDs []string `json:"graphIds"`
}

func safeName(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimSuffix(v, ".zip")
	r := []rune{}
	for _, c := range v {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune(" -_（）()", c) {
			r = append(r, c)
		} else {
			r = append(r, '_')
		}
		if len(r) >= 70 {
			break
		}
	}
	x := strings.TrimSpace(string(r))
	if x == "" {
		x = "论证成果"
	}
	return x
}
func (s *Server) queueExport(u *User, graph, task, name string) (ExportJob, error) {
	j := ExportJob{ID: id(), Owner: u.ID, Status: "PENDING", Progress: 0, Created: now(), Filename: safeName(name) + ".zip", GraphIDs: []string{}}
	inputs := []ExportInput{}
	for _, g := range s.state.Graphs {
		if g.Status != "FINAL" || g.Space != "review" {
			continue
		}
		d := s.state.doc(g.Document)
		if d == nil {
			continue
		}
		if !(graph != "" && g.ID == graph || graph == "" && task != "" && d.Task == task) {
			continue
		}
		if !s.state.canReadGraph(u, &g) {
			continue
		}
		guide := s.state.guide(g.Guide)
		if guide == nil {
			return j, fmt.Errorf("指南缺失")
		}
		s.state.annotateProvenance(&g)
		inputs = append(inputs, ExportInput{g, *guide, d.Title})
		j.GraphIDs = append(j.GraphIDs, g.ID)
	}
	if len(inputs) == 0 {
		return j, fmt.Errorf("没有获授权的已发布成果")
	}
	s.state.Audit = append(s.state.Audit, Audit{now(), u.ID, "export/request", j.ID})
	if e := s.saveWith(func(tx *Transaction) error {
		if _, e := tx.Exec("INSERT INTO export_jobs VALUES(?,?,?,?,?,?,?,?,NULL)", j.ID, j.Owner, j.Status, j.Progress, j.Created, j.Filename, asJSON(inputs), ""); e != nil {
			return e
		}
		_, e := tx.Exec("INSERT INTO export_leases VALUES(?,?,?,?)", j.ID, "", "", 0)
		return e
	}); e != nil {
		return j, e
	}
	return j, nil
}
func (s *Server) exportJobs(u *User) ([]ExportJob, error) {
	rows, e := s.db.Query("SELECT id,owner_id,status,progress,created,filename,payload,error FROM export_jobs WHERE owner_id=? ORDER BY created DESC,id DESC", u.ID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []ExportJob{}
	for rows.Next() {
		var j ExportJob
		var raw string
		if e = rows.Scan(&j.ID, &j.Owner, &j.Status, &j.Progress, &j.Created, &j.Filename, &raw, &j.Error); e != nil {
			return nil, e
		}
		var in []ExportInput
		if e = json.Unmarshal([]byte(raw), &in); e != nil {
			return nil, e
		}
		allowed := true
		for _, x := range in {
			g := s.state.graph(x.Graph.ID)
			if !s.state.canReadGraph(u, g) {
				allowed = false
				break
			}
			j.GraphIDs = append(j.GraphIDs, x.Graph.ID)
		}
		if allowed {
			out = append(out, j)
		}
	}
	return out, rows.Err()
}
func (s *Server) exportDownload(u *User, id string) (string, []byte, []string, error) {
	var name, status, raw string
	var blob []byte
	if e := s.db.QueryRow("SELECT filename,status,payload,result FROM export_jobs WHERE id=? AND owner_id=?", id, u.ID).Scan(&name, &status, &raw, &blob); e != nil {
		return "", nil, nil, fmt.Errorf("成果作业不存在或不可见")
	}
	if status != "SUCCESS" {
		return "", nil, nil, fmt.Errorf("成果尚未生成")
	}
	var in []ExportInput
	if e := json.Unmarshal([]byte(raw), &in); e != nil {
		return "", nil, nil, e
	}
	ids := []string{}
	for _, x := range in {
		g := s.state.graph(x.Graph.ID)
		if !s.state.canReadGraph(u, g) || g.Status != "FINAL" {
			return "", nil, nil, fmt.Errorf("成果权限已变化")
		}
		ids = append(ids, g.ID)
	}
	return name, blob, ids, nil
}

const leaseDuration = 2 * time.Minute

func leaseTime() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z") }
func leaseDeadline() string {
	return time.Now().UTC().Add(leaseDuration).Format("2006-01-02T15:04:05.000000000Z")
}
func claimExport(db *Database) (jid, raw, token string, ok bool) {
	// Recover jobs left RUNNING by older versions or expired workers.
	e := db.QueryRow("SELECT j.id,j.payload FROM export_jobs j LEFT JOIN export_leases l ON l.id=j.id WHERE j.status='PENDING' OR (j.status='RUNNING' AND (l.id IS NULL OR l.expires_at<?)) ORDER BY j.created,j.id LIMIT 1", leaseTime()).Scan(&jid, &raw)
	if e == sql.ErrNoRows {
		return
	}
	if e != nil {
		log.Printf("export select: %v", e)
		return
	}
	tx, e := db.Begin()
	if e != nil {
		return
	}
	defer tx.Rollback()
	// The same job may be selected by another worker. The lease row is the CAS.
	if _, e = tx.Exec("INSERT OR IGNORE INTO export_leases VALUES(?,?,?,?)", jid, "", "", 0); e != nil {
		log.Printf("export lease: %v", e)
		return
	}
	token = id()
	r, e := tx.Exec("UPDATE export_leases SET token=?,expires_at=?,attempts=attempts+1 WHERE id=? AND (token='' OR expires_at<?)", token, leaseDeadline(), jid, leaseTime())
	if e != nil {
		return
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		return
	}
	var attempts int
	if e = tx.QueryRow("SELECT attempts FROM export_leases WHERE id=?", jid).Scan(&attempts); e != nil {
		return
	}
	if attempts > 3 {
		_, e = tx.Exec("UPDATE export_jobs SET status='FAILED',error='导出执行超时，已达到重试上限' WHERE id=? AND status IN ('PENDING','RUNNING')", jid)
		if e == nil {
			_ = tx.Commit()
		}
		return
	}
	var status string
	if e = tx.QueryRow("SELECT status FROM export_jobs WHERE id=?", jid).Scan(&status); e != nil || status != "PENDING" && status != "RUNNING" {
		return
	}
	if _, e = tx.Exec("UPDATE export_jobs SET status='RUNNING',progress=5,error='' WHERE id=?", jid); e != nil {
		return
	}
	if e = tx.Commit(); e != nil {
		return
	}
	ok = true
	return
}
func processExport(db *Database) bool {
	jid, raw, token, ok := claimExport(db)
	if !ok {
		return false
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				_, _ = db.Exec("UPDATE export_leases SET expires_at=? WHERE id=? AND token=?", leaseDeadline(), jid, token)
			}
		}
	}()
	finish := func(status string, progress int, errorText string, output []byte) error {
		tx, e := db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		result, e := tx.Exec("UPDATE export_leases SET token='',expires_at='' WHERE id=? AND token=?", jid, token)
		if e != nil {
			return e
		}
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return fmt.Errorf("export lease lost")
		}
		if _, e = tx.Exec("UPDATE export_jobs SET status=?,progress=?,error=?,result=? WHERE id=?", status, progress, errorText, output, jid); e != nil {
			return e
		}
		return tx.Commit()
	}
	func() {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("export failed: %v", v)
				_ = finish("FAILED", 0, "成果生成失败，可重新发起导出", nil)
			}
		}()
		var in []ExportInput
		if e := json.Unmarshal([]byte(raw), &in); e != nil {
			panic(e)
		}
		if len(in) == 0 {
			panic("没有待导出图")
		}
		var output []byte
		if len(in) == 1 {
			b, e := makeExport(&in[0].Graph, &in[0].Guide)
			if e != nil {
				panic(e)
			}
			output = b
		} else {
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			for i, x := range in {
				b, e := makeExport(&x.Graph, &x.Guide)
				if e != nil {
					panic(e)
				}
				f, e := z.Create(fmt.Sprintf("%03d-%s.zip", i+1, safeName(x.Title)))
				if e != nil {
					panic(e)
				}
				if _, e = f.Write(b); e != nil {
					panic(e)
				}
				db.Exec("UPDATE export_jobs SET progress=? WHERE id=? AND EXISTS(SELECT 1 FROM export_leases WHERE id=? AND token=?)", 5+90*(i+1)/len(in), jid, jid, token)
			}
			f, e := z.Create("manifest.json")
			if e != nil {
				panic(e)
			}
			ids := []map[string]string{}
			for _, x := range in {
				ids = append(ids, map[string]string{"graph": x.Graph.ID, "document": x.Graph.Document, "guide": x.Guide.ID, "title": x.Title})
			}
			io.WriteString(f, asJSON(ids))
			if e = z.Close(); e != nil {
				panic(e)
			}
			output = buf.Bytes()
		}
		if e := finish("SUCCESS", 100, "", output); e != nil {
			panic(e)
		}
	}()
	return true
}
func workerLoop(db *Database) {

	for {
		if !processExport(db) {
			time.Sleep(350 * time.Millisecond)
		}
	}
}
