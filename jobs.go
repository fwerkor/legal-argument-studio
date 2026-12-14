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
		inputs = append(inputs, ExportInput{g, *guide, d.Title})
		j.GraphIDs = append(j.GraphIDs, g.ID)
	}
	if len(inputs) == 0 {
		return j, fmt.Errorf("没有获授权的已发布成果")
	}
	if _, e := s.db.Exec("INSERT INTO export_jobs VALUES(?,?,?,?,?,?,?,?,NULL)", j.ID, j.Owner, j.Status, j.Progress, j.Created, j.Filename, asJSON(inputs), ""); e != nil {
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
func processExport(db *Database) bool {
	var jid, raw string
	// Claim via a conditional update, portable to all three engines. No
	// transaction holds a database connection while a file is being rendered.
	e := db.QueryRow("SELECT id,payload FROM export_jobs WHERE status='PENDING' ORDER BY created,id LIMIT 1").Scan(&jid, &raw)
	if e == sql.ErrNoRows {
		return false
	}
	if e != nil {
		log.Printf("export select: %v", e)
		return false
	}
	result, e := db.Exec("UPDATE export_jobs SET status='RUNNING',progress=5,error='' WHERE id=? AND status='PENDING'", jid)
	if e != nil {
		log.Printf("export claim: %v", e)
		return false
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return false
	}
	func() {
		defer func() {
			if v := recover(); v != nil {
				db.Exec("UPDATE export_jobs SET status='FAILED',error=? WHERE id=?", fmt.Sprint(v), jid)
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
				db.Exec("UPDATE export_jobs SET progress=? WHERE id=?", 5+90*(i+1)/len(in), jid)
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
		if _, e := db.Exec("UPDATE export_jobs SET status='SUCCESS',progress=100,result=? WHERE id=?", output, jid); e != nil {
			panic(e)
		}
	}()
	return true
}
func workerLoop(db *Database) {
	if _, e := db.Exec("UPDATE export_jobs SET status='PENDING',progress=0 WHERE status='RUNNING'"); e != nil {
		log.Printf("export recovery: %v", e)
	}
	for {
		if !processExport(db) {
			time.Sleep(350 * time.Millisecond)
		}
	}
}
