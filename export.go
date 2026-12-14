package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"github.com/ledongthuc/pdf"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

func parseFile(name, data string) (string, error) {
	b, e := base64.StdEncoding.DecodeString(data)
	if e != nil || len(b) > 8<<20 {
		return "", fmt.Errorf("文件过大或编码错误")
	}
	var text string
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt":
		if !utf8.Valid(b) || bytes.ContainsRune(b, 0) {
			return "", fmt.Errorf("请使用 UTF-8 文本")
		}
		text = strings.TrimPrefix(string(b), "\uFEFF")
	case ".docx":
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return "", fmt.Errorf("Word 文件损坏")
		}
		for _, f := range z.File {
			if f.Name == "word/document.xml" {
				if f.UncompressedSize64 > 16<<20 {
					return "", fmt.Errorf("Word 文档解压后过大")
				}
				r, e := f.Open()
				if e != nil {
					return "", e
				}
				d := xml.NewDecoder(io.LimitReader(r, 16<<20))
				var out strings.Builder
				for {
					t, e := d.Token()
					if e == io.EOF {
						break
					}
					if e != nil {
						r.Close()
						return "", e
					}
					switch v := t.(type) {
					case xml.StartElement:
						if v.Name.Local == "t" {
							var a string
							if e = d.DecodeElement(&a, &v); e != nil {
								r.Close()
								return "", e
							}
							out.WriteString(a)
						}
					case xml.EndElement:
						if v.Name.Local == "p" {
							out.WriteByte(10)
						}
					}
				}
				r.Close()
				text = out.String()
				break
			}
		}
	case ".pdf":
		if !bytes.HasPrefix(b, []byte("%PDF-")) {
			return "", fmt.Errorf("PDF 文件签名无效")
		}
		r, e := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return "", fmt.Errorf("PDF 解析失败：%v", e)
		}
		if r.NumPage() > 1000 {
			return "", fmt.Errorf("PDF 页数超限")
		}
		stream, e := r.GetPlainText()
		if e != nil {
			return "", fmt.Errorf("PDF 文本提取失败：%v", e)
		}
		t, e := io.ReadAll(io.LimitReader(stream, 8<<20))
		if e != nil {
			return "", e
		}
		text = string(t)
	default:
		return "", fmt.Errorf("仅支持 TXT、DOCX 和 PDF")
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("未找到可提取文本，请人工录入")
	}
	return text, nil
}
func numbered(g *Graph) ([]Element, map[string]string) {
	a := []Element{}
	for _, e := range g.Elements {
		if e.Kind != "r" {
			a = append(a, e)
		}
	}
	sort.SliceStable(a, func(i, j int) bool {
		if a[i].Start != a[j].Start {
			return a[i].Start < a[j].Start
		}
		if a[i].End != a[j].End {
			return a[i].End < a[j].End
		}
		return a[i].ID < a[j].ID
	})
	m := map[string]string{}
	p, n, r := 0, 0, 0
	for _, e := range a {
		if e.Kind == "p" {
			p++
			m[e.ID] = fmt.Sprint(p)
		} else {
			n++
			m[e.ID] = fmt.Sprintf("N%d", n)
		}
	}
	for _, e := range g.Elements {
		if e.Kind == "r" {
			r++
			m[e.ID] = fmt.Sprintf("R%d", r)
			a = append(a, e)
		}
	}
	return a, m
}
func makeExport(g *Graph, guide *Guide) ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(n string, v []byte) error {
		w, e := z.Create(n)
		if e != nil {
			return e
		}
		_, e = w.Write(v)
		return e
	}
	data, e := json.MarshalIndent(map[string]any{"schema": "legalstudio/v1", "graph": g, "guide": guide, "exportedAt": now(), "textDigest": fmt.Sprintf("%x", sha256.Sum256([]byte(g.Text)))}, "", "  ")
	if e != nil {
		return nil, e
	}
	if e = put("annotation.json", data); e != nil {
		return nil, e
	}
	if e = put("guideline.json", []byte(asJSON(guide))); e != nil {
		return nil, e
	}
	if e = put("manifest.json", []byte(asJSON(map[string]any{"schema": "legalstudio/v1", "taskId": g.TaskID, "documentId": g.Document, "documentTitle": g.DocumentTitle, "graphId": g.ID, "guideVersion": g.Guide, "adjudicator": g.Owner, "candidateIds": g.Candidates, "adoptedOrigins": g.Origins, "source": g.Source, "formats": []string{"json", "xlsx", "png", "jpg", "svg"}, "exportedAt": now()}))); e != nil {
		return nil, e
	}
	es, labels := numbered(g)
	heads := []string{"序号", "ID", "类别", "标签", "次标签", "起点", "终点", "原文/关系"}
	sheets := []Sheet{{"命题", [][]string{heads}}, {"非命题", [][]string{heads}}, {"论证关系", [][]string{heads}}}
	r := []rune(g.Text)
	for _, a := range es {
		row := []string{labels[a.ID], a.ID, a.Kind, a.Tag, a.Sub, fmt.Sprint(a.Start), fmt.Sprint(a.End), ""}
		if a.Kind == "r" {
			row[3] = a.Type
			var ms []string
			for _, m := range a.Members {
				ms = append(ms, m.Role+":"+labels[m.ID])
			}
			row[7] = strings.Join(ms, ", ")
		} else {
			row[7] = string(r[a.Start:a.End])
		}
		i := 0
		if a.Kind == "n" {
			i = 1
		} else if a.Kind == "r" {
			i = 2
		}
		sheets[i].Rows = append(sheets[i].Rows, row)
	}
	png, jpg, e := diagramRaster(g)
	if e != nil {
		return nil, e
	}
	for n, v := range map[string][]byte{"annotation.xlsx": workbook(sheets), "diagram.svg": []byte(graphSVG(g)), "diagram.png": png, "diagram.jpg": jpg, "working-text.txt": []byte(g.Text)} {
		if e = put(n, v); e != nil {
			return nil, e
		}
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func readBundle(data string) (*Graph, *Guide, error) {
	b, e := base64.StdEncoding.DecodeString(data)
	if e != nil || len(b) > 8<<20 {
		return nil, nil, fmt.Errorf("成果包无效或过大")
	}
	if len(b) > 2 && string(b[:2]) == "PK" {
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return nil, nil, e
		}
		found := false
		for _, f := range z.File {
			if f.Name == "annotation.json" {
				r, e := f.Open()
				if e != nil {
					return nil, nil, e
				}
				b, e = io.ReadAll(io.LimitReader(r, 12<<20))
				r.Close()
				if e != nil {
					return nil, nil, e
				}
				found = true
				break
			}
		}
		if !found {
			return nil, nil, fmt.Errorf("缺少 annotation.json")
		}
	}
	var v struct {
		Schema     string
		Graph      Graph
		Guide      Guide
		TextDigest string
	}
	if e = json.Unmarshal(b, &v); e != nil {
		return nil, nil, fmt.Errorf("成果结构不合法")
	}
	if v.Schema != "legalstudio/v1" || v.Graph.Status != "FINAL" || v.Guide.ID == "" || v.Graph.Guide != v.Guide.ID || v.TextDigest != fmt.Sprintf("%x", sha256.Sum256([]byte(v.Graph.Text))) {
		return nil, nil, fmt.Errorf("成果版本、指南或文本摘要不一致")
	}
	if e = validateGuide(&v.Guide); e != nil {
		return nil, nil, e
	}
	if e = validate(&v.Graph, &v.Guide, true); e != nil {
		return nil, nil, e
	}
	return &v.Graph, &v.Guide, nil
}
