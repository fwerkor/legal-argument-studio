package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"strings"
)

type Sheet struct {
	Name string
	Rows [][]string
}

func workbook(sheets []Sheet) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(n, v string) { w, _ := z.Create(n); io.WriteString(w, v) }
	var content, wb, rels strings.Builder
	content.WriteString("<?xml version='1.0'?><Types xmlns='http://schemas.openxmlformats.org/package/2006/content-types'><Default Extension='rels' ContentType='application/vnd.openxmlformats-package.relationships+xml'/><Default Extension='xml' ContentType='application/xml'/><Override PartName='/xl/workbook.xml' ContentType='application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml'/><Override PartName='/xl/styles.xml' ContentType='application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml'/>")
	wb.WriteString("<workbook xmlns='http://schemas.openxmlformats.org/spreadsheetml/2006/main' xmlns:r='http://schemas.openxmlformats.org/officeDocument/2006/relationships'><sheets>")
	rels.WriteString("<Relationships xmlns='http://schemas.openxmlformats.org/package/2006/relationships'>")
	for i, s := range sheets {
		n := i + 1
		fmt.Fprintf(&content, "<Override PartName='/xl/worksheets/sheet%d.xml' ContentType='application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml'/>", n)
		fmt.Fprintf(&wb, "<sheet name='%s' sheetId='%d' r:id='rId%d'/>", html.EscapeString(s.Name), n, n)
		fmt.Fprintf(&rels, "<Relationship Id='rId%d' Type='http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet' Target='worksheets/sheet%d.xml'/>", n, n)
		var x strings.Builder
		x.WriteString("<worksheet xmlns='http://schemas.openxmlformats.org/spreadsheetml/2006/main'><sheetViews><sheetView workbookViewId='0'><pane ySplit='1' topLeftCell='A2' activePane='bottomLeft' state='frozen'/></sheetView></sheetViews><cols><col min='1' max='1' width='9' customWidth='1'/><col min='2' max='2' width='38' customWidth='1'/><col min='3' max='7' width='15' customWidth='1'/><col min='8' max='8' width='75' customWidth='1'/></cols><sheetData>")
		for i, row := range s.Rows {
			fmt.Fprintf(&x, "<row r='%d'>", i+1)
			for j, v := range row {
				style := 0
				if i == 0 {
					style = 1
				}
				fmt.Fprintf(&x, "<c r='%c%d' s='%d' t='inlineStr'><is><t xml:space='preserve'>%s</t></is></c>", 'A'+j, i+1, style, html.EscapeString(v))
			}
			x.WriteString("</row>")
		}
		x.WriteString("</sheetData></worksheet>")
		put(fmt.Sprintf("xl/worksheets/sheet%d.xml", n), x.String())
	}
	content.WriteString("</Types>")
	wb.WriteString("</sheets></workbook>")
	fmt.Fprintf(&rels, "<Relationship Id='rId%d' Type='http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles' Target='styles.xml'/></Relationships>", len(sheets)+1)
	put("[Content_Types].xml", content.String())
	put("_rels/.rels", "<Relationships xmlns='http://schemas.openxmlformats.org/package/2006/relationships'><Relationship Id='rId1' Type='http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument' Target='xl/workbook.xml'/></Relationships>")
	put("xl/workbook.xml", wb.String())
	put("xl/_rels/workbook.xml.rels", rels.String())
	put("xl/styles.xml", "<styleSheet xmlns='http://schemas.openxmlformats.org/spreadsheetml/2006/main'><fonts count='2'><font><sz val='11'/><name val='Calibri'/></font><font><b/><color rgb='FFFFFFFF'/><sz val='11'/><name val='Calibri'/></font></fonts><fills count='3'><fill><patternFill patternType='none'/></fill><fill><patternFill patternType='gray125'/></fill><fill><patternFill patternType='solid'><fgColor rgb='FF304967'/><bgColor indexed='64'/></patternFill></fill></fills><borders count='1'><border/></borders><cellStyleXfs count='1'><xf/></cellStyleXfs><cellXfs count='2'><xf xfId='0' fontId='0' fillId='0' borderId='0'/><xf xfId='0' fontId='1' fillId='2' borderId='0' applyFont='1' applyFill='1'/></cellXfs></styleSheet>")
	z.Close()
	return b.Bytes()
}
