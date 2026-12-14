package main

import (
	"archive/zip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type BackupJob struct {
	ID, Owner, Status, Created, Filename, Payload, Error string
	Progress                                             int
	Result                                               []byte
}
type BackupSecurity struct{ ID, At, Actor, Action, Resource string }
type BackupData struct {
	Format    string
	State     State
	Passwords map[string]string
	Originals map[string][]byte
	Jobs      []BackupJob
	Security  []BackupSecurity
}

func backupDatabase(cfg DBConfig, path string) error {
	db, e := connectDB(cfg)
	if e != nil {
		return e
	}
	defer db.Close()
	if e = db.migrate(); e != nil {
		return e
	}
	s := &Server{db: db}
	if e = s.load(); e != nil {
		return e
	}
	if len(s.state.Users) == 0 {
		return fmt.Errorf("数据库未初始化")
	}
	x := BackupData{Format: "legalstudio-backup/v1", State: s.state, Passwords: map[string]string{}, Originals: map[string][]byte{}}
	for _, u := range s.state.Users {
		x.Passwords[u.ID] = u.Password
	}
	for _, d := range s.state.Documents {
		if len(d.OriginalFile) > 0 {
			x.Originals[d.ID] = d.OriginalFile
		}
	}
	if e = rowsEach(db, "SELECT id,owner_id,status,progress,created,filename,payload,error,result FROM export_jobs ORDER BY id", func(r *sql.Rows) error {
		var v BackupJob
		if e := r.Scan(&v.ID, &v.Owner, &v.Status, &v.Progress, &v.Created, &v.Filename, &v.Payload, &v.Error, &v.Result); e != nil {
			return e
		}
		if v.Status == "RUNNING" {
			v.Status = "PENDING"
			v.Progress = 0
			v.Result = nil
		}
		x.Jobs = append(x.Jobs, v)
		return nil
	}); e != nil {
		return e
	}
	if e = rowsEach(db, "SELECT id,at,actor_id,action,resource FROM security_events ORDER BY id", func(r *sql.Rows) error {
		var v BackupSecurity
		if e := r.Scan(&v.ID, &v.At, &v.Actor, &v.Action, &v.Resource); e != nil {
			return e
		}
		x.Security = append(x.Security, v)
		return nil
	}); e != nil {
		return e
	}
	// Stop both application and export worker before taking a logical backup.
	// No archive contains the live DSN or plaintext passwords.
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	z := zip.NewWriter(f)
	w, e := z.Create("backup.json")
	if e != nil {
		return e
	}
	h := sha256.New()
	if e = json.NewEncoder(io.MultiWriter(w, h)).Encode(x); e != nil {
		return e
	}
	m, e := z.Create("sha256.txt")
	if e != nil {
		return e
	}
	if _, e = io.WriteString(m, hex.EncodeToString(h.Sum(nil))); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	ok = true
	return nil
}
func restoreDatabase(cfg DBConfig, path string) error {
	z, e := zip.OpenReader(path)
	if e != nil {
		return e
	}
	defer z.Close()
	var x BackupData
	digest := ""
	actual := ""
	found := false
	for _, f := range z.File {
		switch f.Name {
		case "backup.json":
			if found {
				return fmt.Errorf("重复备份条目")
			}
			found = true
			r, e := f.Open()
			if e != nil {
				return e
			}
			h := sha256.New()
			d := json.NewDecoder(io.TeeReader(r, h))
			e = d.Decode(&x)
			if e == nil {
				_, e = io.Copy(io.Discard, io.TeeReader(r, h))
			}
			r.Close()
			if e != nil {
				return e
			}
			actual = hex.EncodeToString(h.Sum(nil))
		case "sha256.txt":
			r, e := f.Open()
			if e != nil {
				return e
			}
			b, e := io.ReadAll(io.LimitReader(r, 100))
			r.Close()
			if e != nil {
				return e
			}
			digest = string(b)
		}
	}
	if !found || digest != actual || x.Format != "legalstudio-backup/v1" || len(x.State.Users) == 0 {
		return fmt.Errorf("备份版本或校验摘要不匹配")
	}
	for i := range x.State.Users {
		u := &x.State.Users[i]
		u.Password = x.Passwords[u.ID]
		if u.Password == "" {
			return fmt.Errorf("备份账户缺少认证记录")
		}
	}
	for i := range x.State.Documents {
		d := &x.State.Documents[i]
		d.OriginalFile = x.Originals[d.ID]
		if d.FileHash != "" && d.FileHash != fmt.Sprintf("%x", sha256.Sum256(d.OriginalFile)) {
			return fmt.Errorf("原始文件校验失败: %s", d.ID)
		}
	}
	for i := range x.State.Graphs {
		g := &x.State.Graphs[i]
		if e = validate(g, x.State.guide(g.Guide), g.Status != "DRAFT"); e != nil {
			return fmt.Errorf("图 %s: %w", g.ID, e)
		}
	}
	db, e := connectDB(cfg)
	if e != nil {
		return e
	}
	defer db.Close()
	if e = db.migrate(); e != nil {
		return e
	}
	for _, table := range []string{"accounts", "guidelines", "tasks", "documents", "graph_versions", "practices", "export_jobs", "security_events"} {
		var n int
		if e = db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return fmt.Errorf("只允许恢复到空数据库，现有数据未修改")
		}
	}
	s := &Server{db: db, state: x.State}
	return s.saveWith(func(tx *Transaction) error {
		for _, j := range x.Jobs {
			if _, e := tx.Exec("INSERT INTO export_jobs VALUES(?,?,?,?,?,?,?,?,?)", j.ID, j.Owner, j.Status, j.Progress, j.Created, j.Filename, j.Payload, j.Error, j.Result); e != nil {
				return e
			}
			if _, e := tx.Exec("INSERT INTO export_leases VALUES(?,?,?,?)", j.ID, "", "", 0); e != nil {
				return e
			}
		}
		for _, v := range x.Security {
			if _, e := tx.Exec("INSERT INTO security_events VALUES(?,?,?,?,?)", v.ID, v.At, v.Actor, v.Action, v.Resource); e != nil {
				return e
			}
		}
		return nil
	})
}
