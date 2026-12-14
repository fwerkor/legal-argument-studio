package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type DBConfig struct {
	Driver string
	DSN    string
}
type Database struct {
	*sql.DB
	dialect string
}
type Transaction struct {
	*sql.Tx
	dialect string
}

func dialectName(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "sqlite", "sqlite3":
		return "sqlite"
	case "mysql":
		return "mysql"
	case "postgresql", "postgres", "pgx":
		return "postgresql"
	default:
		return ""
	}
}
func connectDB(cfg DBConfig) (*Database, error) {
	dialect := dialectName(cfg.Driver)
	if dialect == "" {
		return nil, fmt.Errorf("不支持的数据库：%s", cfg.Driver)
	}
	if cfg.DSN == "" {
		return nil, fmt.Errorf("数据库连接配置不能为空")
	}
	driver := dialect
	if dialect == "postgresql" {
		driver = "pgx"
	}
	if dialect == "sqlite" && !strings.HasPrefix(cfg.DSN, "file:") && cfg.DSN != ":memory:" {
		if e := os.MkdirAll(filepath.Dir(cfg.DSN), 0700); e != nil {
			return nil, e
		}
	}
	db, e := sql.Open(driver, cfg.DSN)
	if e != nil {
		return nil, e
	}
	// A single application process owns the in-memory application state. The export
	// worker can use a separate connection/process, but never changes graph state.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if dialect != "sqlite" {
		db.SetConnMaxLifetime(20 * time.Minute)
	}
	d := &Database{db, dialect}
	if e = db.Ping(); e != nil {
		db.Close()
		return nil, fmt.Errorf("连接 %s 失败: %w", dialect, e)
	}
	if dialect == "sqlite" {
		for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000"} {
			if _, e = db.Exec(q); e != nil {
				db.Close()
				return nil, e
			}
		}
	}
	return d, nil
}

var excluded = regexp.MustCompile(`excluded\.([a-z_]+)`)

func sqlFor(d, q string) string {
	if d == "mysql" {
		q = strings.ReplaceAll(q, "ON CONFLICT(id) DO UPDATE SET", "ON DUPLICATE KEY UPDATE")
		q = excluded.ReplaceAllString(q, "VALUES($1)")
		if strings.HasPrefix(q, "INSERT OR IGNORE INTO original_files") {
			q = strings.Replace(q, "INSERT OR IGNORE", "INSERT", 1) + " ON DUPLICATE KEY UPDATE document_id=VALUES(document_id)"
		}
		if strings.HasPrefix(q, "INSERT OR IGNORE INTO export_leases") {
			q = strings.Replace(q, "INSERT OR IGNORE", "INSERT", 1) + " ON DUPLICATE KEY UPDATE id=VALUES(id)"
		}
		if strings.HasPrefix(q, "INSERT OR IGNORE INTO assignments") {
			q = strings.Replace(q, "INSERT OR IGNORE", "INSERT", 1) + " ON DUPLICATE KEY UPDATE role=VALUES(role)"
		}
	}
	if d == "postgresql" {
		if strings.HasPrefix(q, "INSERT OR IGNORE") {
			q = strings.Replace(q, "INSERT OR IGNORE", "INSERT", 1) + " ON CONFLICT DO NOTHING"
		}
		var b strings.Builder
		n := 0
		for _, c := range q {
			if c == '?' {
				n++
				fmt.Fprintf(&b, "$%d", n)
			} else {
				b.WriteRune(c)
			}
		}
		q = b.String()
	}
	return q
}
func (d *Database) Exec(q string, a ...any) (sql.Result, error) {
	return d.DB.Exec(sqlFor(d.dialect, q), a...)
}
func (d *Database) Query(q string, a ...any) (*sql.Rows, error) {
	return d.DB.Query(sqlFor(d.dialect, q), a...)
}
func (d *Database) QueryRow(q string, a ...any) *sql.Row {
	return d.DB.QueryRow(sqlFor(d.dialect, q), a...)
}
func (d *Database) Begin() (*Transaction, error) {
	t, e := d.DB.Begin()
	if e != nil {
		return nil, e
	}
	return &Transaction{t, d.dialect}, nil
}
func (t *Transaction) Exec(q string, a ...any) (sql.Result, error) {
	return t.Tx.Exec(sqlFor(t.dialect, q), a...)
}
func (t *Transaction) QueryRow(q string, a ...any) *sql.Row {
	return t.Tx.QueryRow(sqlFor(t.dialect, q), a...)
}

var inlineFK = regexp.MustCompile(`([a-z_]+) TEXT( NOT NULL)? REFERENCES ([a-z_]+)\(id\)( ON DELETE CASCADE)?`)
var keyText = regexp.MustCompile(`\b(id|owner_id|guide_id|task_id|document_id|practice_id|graph_id|relation_id|target_id|user_id|actor_id|role|status|space|kind) TEXT\b`)

func schemaFor(d string) []string {
	var out []string
	for _, s := range strings.Split(schema, ";") {
		q := strings.TrimSpace(s)
		if q == "" || strings.HasPrefix(q, "PRAGMA") {
			continue
		}
		if d == "postgresql" {
			q = strings.ReplaceAll(q, " BLOB", " BYTEA")
			for _, k := range []string{"confirmed", "open", "feedback"} {
				q = strings.ReplaceAll(q, k+" INTEGER", k+" BOOLEAN")
			}
			q = strings.ReplaceAll(q, " REAL", " DOUBLE PRECISION")
		}
		if d == "mysql" {
			if strings.HasPrefix(q, "CREATE INDEX") || strings.HasPrefix(q, "CREATE UNIQUE INDEX") {
				continue
			}
			// MySQL requires table-level foreign keys, indexable key columns, and
			// generated nullable keys for the conditional uniqueness constraint.
			var fks []string
			q = inlineFK.ReplaceAllStringFunc(q, func(m string) string {
				v := inlineFK.FindStringSubmatch(m)
				fks = append(fks, "FOREIGN KEY("+v[1]+") REFERENCES "+v[3]+"(id)"+v[4])
				return v[1] + " TEXT" + v[2]
			})
			q = keyText.ReplaceAllString(q, "$1 VARCHAR(128)")
			q = strings.ReplaceAll(q, " TEXT", " LONGTEXT")
			q = strings.ReplaceAll(q, " BLOB", " LONGBLOB")
			q = strings.ReplaceAll(q, " REAL", " DOUBLE")
			q = strings.ReplaceAll(q, "CHECK((document_id IS NULL) != (practice_id IS NULL))", "CHECK((document_id IS NULL) <> (practice_id IS NULL))")
			if strings.HasPrefix(q, "CREATE TABLE IF NOT EXISTS graph_versions(") {
				fks = append(fks, "final_document_key VARCHAR(128) GENERATED ALWAYS AS (CASE WHEN space='review' AND status='FINAL' THEN document_id ELSE NULL END) STORED", "UNIQUE KEY graph_final(final_document_key)", "UNIQUE KEY graph_personal_doc(document_id,owner_id,space)", "UNIQUE KEY graph_personal_practice(practice_id,owner_id,space)", "KEY graph_doc(document_id,status)")
			}
			if strings.HasPrefix(q, "CREATE TABLE IF NOT EXISTS relation_members(") {
				fks = append(fks, "KEY members_target(graph_id,target_id)")
			}
			if len(fks) > 0 {
				q = strings.TrimSuffix(q, ")") + ", " + strings.Join(fks, ", ") + ")"
			}
			q += " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
		}
		out = append(out, q)
	}
	return out
}
func (d *Database) migrate() error {
	for _, q := range schemaFor(d.dialect) {
		if _, e := d.Exec(q); e != nil {
			return fmt.Errorf("初始化 %s schema: %w (%.100s)", d.dialect, e, q)
		}
	}
	return nil
}
