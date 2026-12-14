package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type User struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Roles    []string `json:"roles"`
	Password string   `json:"-"`
}
type Guide struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Tags      map[string]string `json:"tags"`
	Non       []string          `json:"non"`
	Relations map[string]string `json:"relations"`
}
type Task struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Guide       string `json:"guide"`
	Status      string `json:"status"`
	Created     string `json:"created"`
}
type Document struct {
	ID           string       `json:"id"`
	Task         string       `json:"task"`
	Title        string       `json:"title"`
	CaseNo       string       `json:"caseNo"`
	Category     string       `json:"category"`
	Original     string       `json:"original"`
	Text         string       `json:"text"`
	Source       string       `json:"source"`
	Confirmed    bool         `json:"confirmed"`
	Annotators   []string     `json:"annotators"`
	Reviewers    []string     `json:"reviewers"`
	Final        string       `json:"final"`
	FileName     string       `json:"fileName,omitempty"`
	FileHash     string       `json:"fileHash,omitempty"`
	TextHash     string       `json:"textHash,omitempty"`
	Extraction   string       `json:"extraction,omitempty"`
	OriginalFile []byte       `json:"-"`
	Progress     *DocProgress `json:"progress,omitempty"`
}
type DocProgress struct {
	Assigned   int  `json:"assigned"`
	Submitted  int  `json:"submitted"`
	InProgress int  `json:"inProgress"`
	Review     bool `json:"review"`
}
type Member struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}
type Element struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Start         int      `json:"start"`
	End           int      `json:"end"`
	Tag           string   `json:"tag"`
	Sub           string   `json:"sub"`
	Note          string   `json:"note"`
	Type          string   `json:"type"`
	Members       []Member `json:"members,omitempty"`
	X             *float64 `json:"x,omitempty"`
	Y             *float64 `json:"y,omitempty"`
	OriginGraph   string   `json:"originGraph,omitempty"`
	OriginElement string   `json:"originElement,omitempty"`
}
type Graph struct {
	ID       string    `json:"id"`
	Document string    `json:"document"`
	Owner    string    `json:"owner"`
	Space    string    `json:"space"`
	Status   string    `json:"status"`
	Revision int       `json:"revision"`
	Text     string    `json:"text"`
	Guide    string    `json:"guide"`
	Elements []Element `json:"elements"`
	Note     string    `json:"note"`
	Updated  string    `json:"updated"`
	Source   string    `json:"source"`
	Origins  []string  `json:"origins,omitempty"`
}
type Practice struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Owner       string       `json:"owner"`
	Standard    string       `json:"standard"`
	Text        string       `json:"text"`
	Guide       string       `json:"guide"`
	Open        bool         `json:"open"`
	Feedback    bool         `json:"feedback"`
	Visible     []string     `json:"visible,omitempty"`
	Evaluations []Evaluation `json:"evaluations,omitempty"`
}
type Evaluation struct {
	Graph   string `json:"graph"`
	Note    string `json:"note"`
	Public  bool   `json:"public"`
	Updated string `json:"updated"`
}
type Audit struct {
	At       string `json:"at"`
	Actor    string `json:"actor"`
	Action   string `json:"action"`
	Resource string `json:"resource"`
}
type State struct {
	Users     []User     `json:"users"`
	Guides    []Guide    `json:"guides"`
	Tasks     []Task     `json:"tasks"`
	Documents []Document `json:"documents"`
	Graphs    []Graph    `json:"graphs"`
	Practices []Practice `json:"practices"`
	Audit     []Audit    `json:"audit"`
}

func id() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func now() string { return time.Now().UTC().Format(time.RFC3339) }
func contains(xs []string, x string) bool {
	for _, a := range xs {
		if a == x {
			return true
		}
	}
	return false
}
func (s *State) task(x string) *Task {
	for i := range s.Tasks {
		if s.Tasks[i].ID == x {
			return &s.Tasks[i]
		}
	}
	return nil
}
func (s *State) doc(x string) *Document {
	for i := range s.Documents {
		if s.Documents[i].ID == x {
			return &s.Documents[i]
		}
	}
	return nil
}
func (s *State) graph(x string) *Graph {
	for i := range s.Graphs {
		if s.Graphs[i].ID == x {
			return &s.Graphs[i]
		}
	}
	return nil
}
func (s *State) practice(x string) *Practice {
	for i := range s.Practices {
		if s.Practices[i].ID == x {
			return &s.Practices[i]
		}
	}
	return nil
}
func (s *State) guide(x string) *Guide {
	for i := range s.Guides {
		if s.Guides[i].ID == x {
			return &s.Guides[i]
		}
	}
	return nil
}
func (s *State) user(x string) *User {
	for i := range s.Users {
		if s.Users[i].ID == x {
			return &s.Users[i]
		}
	}
	return nil
}
func role(u *User, r string) bool { return contains(u.Roles, r) }
func (s *State) owner(u *User, t *Task) bool {
	return t != nil && (t.Owner == u.ID || role(u, "ADMIN"))
}
func (s *State) canReadDoc(u *User, d *Document) bool {
	return d != nil && (s.owner(u, s.task(d.Task)) || role(u, "ANNOTATOR") && contains(d.Annotators, u.ID) || role(u, "ADJUDICATOR") && contains(d.Reviewers, u.ID))
}
func (s *State) submittedPractice(p *Practice, u *User) *Graph {
	for i := range s.Graphs {
		g := &s.Graphs[i]
		if g.Document == p.ID && g.Owner == u.ID && g.Space == "practice" && g.Status == "SUBMITTED" {
			return g
		}
	}
	return nil
}
func (p *Practice) allows(u *User) bool {
	return role(u, "STUDENT") && (len(p.Visible) == 0 || contains(p.Visible, u.ID))
}
func (p *Practice) published(g *Graph) bool {
	if g == nil {
		return false
	}
	if p.Feedback {
		return true
	}
	for _, e := range p.Evaluations {
		if e.Graph == g.ID && e.Public {
			return true
		}
	}
	return false
}
func (s *State) canReadGraph(u *User, g *Graph) bool {
	if g == nil {
		return false
	}
	if g.Space == "practice" || g.Space == "standard" {
		p := s.practice(g.Document)
		if p == nil {
			return false
		}
		if g.Owner == u.ID {
			return true
		}
		if g.Space == "practice" {
			return p.Owner == u.ID && g.Status == "SUBMITTED"
		}
		return p.Owner == u.ID || p.published(s.submittedPractice(p, u))
	}
	d := s.doc(g.Document)
	if d == nil {
		return false
	}
	if g.Owner == u.ID {
		return g.Status != "DRAFT" || s.canReadDoc(u, d)
	}
	if g.Status == "FINAL" {
		return s.canReadDoc(u, d)
	}
	return g.Status == "SUBMITTED" && g.Space == "research" && contains(d.Reviewers, u.ID) && role(u, "ADJUDICATOR")
}
func (s *State) canEdit(u *User, g *Graph) bool {
	if g == nil || g.Owner != u.ID || g.Status != "DRAFT" {
		return false
	}
	if g.Space == "practice" || g.Space == "standard" {
		p := s.practice(g.Document)
		return p != nil && ((g.Space == "standard" && !p.Open && p.Owner == u.ID && role(u, "TEACHER")) || (g.Space == "practice" && p.Open && p.allows(u)))
	}
	d := s.doc(g.Document)
	if d == nil || d.Final != "" {
		return false
	}
	t := s.task(d.Task)
	return t != nil && t.Status == "ACTIVE" && ((g.Space == "review" && contains(d.Reviewers, u.ID) && role(u, "ADJUDICATOR")) || (g.Space == "research" && contains(d.Annotators, u.ID) && role(u, "ANNOTATOR")))
}
func validate(g *Graph, guide *Guide, strict bool) error {
	if guide == nil {
		return fmt.Errorf("指南不存在")
	}
	if strict && len(g.Elements) == 0 {
		return fmt.Errorf("正式提交至少需要一个标注图元")
	}
	if len(g.Elements) > 5000 {
		return fmt.Errorf("图元数量超限")
	}
	m := map[string]Element{}
	runes := []rune(g.Text)
	n := len(runes)
	for _, e := range g.Elements {
		if e.ID == "" || m[e.ID].ID != "" {
			return fmt.Errorf("重复或空图元 ID")
		}
		m[e.ID] = e
		for _, v := range []*float64{e.X, e.Y} {
			if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || math.Abs(*v) > 100000) {
				return fmt.Errorf("布局坐标无效：%s", e.ID)
			}
		}
		if e.Kind != "r" && len(e.Members) > 0 {
			return fmt.Errorf("非关系图元不可拥有参与项")
		}
		switch e.Kind {
		case "p", "n":
			if e.Start < 0 || e.End > n || e.Start >= e.End || strings.TrimSpace(string(runes[e.Start:e.End])) == "" {
				return fmt.Errorf("片段区间无效")
			}
			if e.Kind == "n" {
				if !contains(guide.Non, e.Tag) || e.Sub != "" {
					return fmt.Errorf("非命题标签无效")
				}
			} else {
				if e.Tag == "" {
					if strict || e.Sub != "" {
						return fmt.Errorf("存在未分类命题")
					}
				} else if _, ok := guide.Tags[e.Tag]; !ok || strings.Contains(e.Tag, "-") {
					return fmt.Errorf("主标签无效")
				}
				if e.Sub != "" {
					if _, ok := guide.Tags[e.Sub]; !ok || !strings.HasPrefix(e.Sub, e.Tag+"-") {
						return fmt.Errorf("次标签无效")
					}
				}
				if strict && e.Tag == "GM" && e.Sub == "" {
					return fmt.Errorf("GM 需要次标签")
				}
			}
		case "r":
			if _, ok := guide.Relations[e.Type]; !ok || !contains([]string{"S", "A", "J", "M", "I"}, e.Type) {
				return fmt.Errorf("关系类型无效")
			}
		default:
			return fmt.Errorf("图元类别无效")
		}
	}
	signatures := map[string]bool{}
	for _, e := range g.Elements {
		if e.Kind != "r" {
			continue
		}
		roles := map[string]int{}
		seen := map[string]bool{}
		sig := []string{}
		for _, a := range e.Members {
			t, ok := m[a.ID]
			if !ok || t.Kind == "n" || a.ID == e.ID || seen[a.ID] {
				return fmt.Errorf("关系参与项无效或重复")
			}
			seen[a.ID] = true
			roles[a.Role]++
			sig = append(sig, a.Role+":"+a.ID)
			switch e.Type {
			case "I":
				if t.Kind != "p" {
					return fmt.Errorf("同一关系仅接受命题")
				}
			case "J":
				if t.Kind == "r" && t.Type != "M" {
					return fmt.Errorf("组合仅接受命题或匹配关系")
				}
			case "S":
				if a.Role == "SOURCE" && t.Kind == "r" && t.Type != "J" && t.Type != "M" {
					return fmt.Errorf("支持来源必须为命题、组合或匹配")
				}
				if a.Role == "TARGET" && t.Kind != "p" {
					return fmt.Errorf("支持目标必须为命题")
				}
			case "A":
				if a.Role == "SOURCE" && t.Kind == "r" && t.Type != "J" && t.Type != "M" {
					return fmt.Errorf("反对来源必须为命题、组合或匹配")
				}
				if a.Role == "TARGET" && t.Kind == "r" && t.Type != "S" {
					return fmt.Errorf("反对目标必须为命题或支持关系")
				}
			case "M":
				if a.Role == "FACT" && !(t.Kind == "r" && t.Type == "J" || t.Kind == "p" && (t.Tag == "SF" || t.Tag == "SM")) {
					return fmt.Errorf("匹配个别侧需 SF、SM 或组合")
				}
				if a.Role == "NORM" && !(t.Kind == "p" && (t.Tag == "GF" || t.Tag == "GM")) {
					return fmt.Errorf("匹配一般侧需 GF 或 GM")
				}
			}
		}
		switch e.Type {
		case "S", "A":
			if len(e.Members) != 2 || roles["SOURCE"] != 1 || roles["TARGET"] != 1 {
				return fmt.Errorf("方向关系需要一个起点和终点")
			}
		case "M":
			if len(e.Members) != 2 || roles["FACT"] != 1 || roles["NORM"] != 1 {
				return fmt.Errorf("匹配需要个别与一般判断")
			}
		case "J", "I":
			if len(e.Members) < 2 || roles["MEMBER"] != len(e.Members) {
				return fmt.Errorf("组合/同一至少需要两个成员")
			}
		}
		sort.Strings(sig)
		key := e.Type + strings.Join(sig, "|")
		if signatures[key] {
			return fmt.Errorf("重复关系")
		}
		signatures[key] = true
	}
	colors := map[string]int{}
	var dfs func(string) bool
	dfs = func(x string) bool {
		if colors[x] == 1 {
			return false
		}
		if colors[x] == 2 {
			return true
		}
		colors[x] = 1
		for _, a := range m[x].Members {
			if !dfs(a.ID) {
				return false
			}
		}
		colors[x] = 2
		return true
	}
	for k := range m {
		if !dfs(k) {
			return fmt.Errorf("关系引用成环")
		}
	}
	return nil
}
func defaultGuide() Guide {
	return Guide{ID: "v1.2", Name: "法律论证标注指南 · v1.2", Tags: map[string]string{"SF": "个别事实判断", "GF": "一般事实判断", "SM": "个别规范判断", "GM": "一般规范判断", "GM-L": "法律条文", "GM-I": "法律解释", "GM-U": "习惯与行业惯例", "GM-M": "道德与价值观念", "GM-O": "其他规范判断", "SM-C": "合同及合同解释"}, Non: []string{"争议焦点", "态度声明", "总结性陈述", "判决依据", "判决结果", "其他非论证成分"}, Relations: map[string]string{"S": "支持", "A": "反对", "J": "组合", "M": "匹配", "I": "同一"}}
}

func copyElements(src []Element) []Element {
	out := append([]Element{}, src...)
	ids := map[string]string{}
	for i := range out {
		ids[out[i].ID] = id()
		out[i].ID = ids[out[i].ID]
	}
	for i := range out {
		out[i].Members = append([]Member(nil), out[i].Members...)
		for j := range out[i].Members {
			out[i].Members[j].ID = ids[out[i].Members[j].ID]
		}
	}
	return out
}

func adoptElements(g, a *Graph, selected []string, replace bool) error {
	if replace {
		g.Elements = []Element{}
		g.Origins = []string{}
	}
	want := map[string]bool{}
	for _, x := range selected {
		want[x] = true
	}
	all := map[string]Element{}
	for _, e := range a.Elements {
		all[e.ID] = e
	}
	if len(selected) == 0 {
		for k := range all {
			want[k] = true
		}
	} else {
		var walk func(string) error
		walk = func(x string) error {
			e, ok := all[x]
			if !ok {
				return fmt.Errorf("候选图元不存在")
			}
			for _, m := range e.Members {
				if !want[m.ID] {
					want[m.ID] = true
					if e := walk(m.ID); e != nil {
						return e
					}
				}
			}
			return nil
		}
		for _, x := range selected {
			if e := walk(x); e != nil {
				return e
			}
		}
	}
	mapped := map[string]string{}
	for _, e := range g.Elements {
		if e.OriginGraph == a.ID && e.OriginElement != "" {
			mapped[e.OriginElement] = e.ID
		}
	}
	for _, e := range a.Elements {
		if want[e.ID] && mapped[e.ID] == "" {
			mapped[e.ID] = id()
		}
	}
	existing := map[string]bool{}
	for _, e := range g.Elements {
		existing[e.ID] = true
	}
	for _, e := range a.Elements {
		if !want[e.ID] || existing[mapped[e.ID]] {
			continue
		}
		old := e.ID
		e.ID = mapped[old]
		e.OriginGraph = a.ID
		e.OriginElement = old
		e.Members = append([]Member(nil), e.Members...)
		for i := range e.Members {
			e.Members[i].ID = mapped[e.Members[i].ID]
		}
		g.Elements = append(g.Elements, e)
	}
	if !contains(g.Origins, a.ID) {
		g.Origins = append(g.Origins, a.ID)
	}
	g.Source = a.ID
	return nil
}
