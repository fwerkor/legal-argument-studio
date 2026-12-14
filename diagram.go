package main

import (
	"bytes"
	"fmt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
)

type Point struct{ X, Y float64 }
type DiagramNode struct {
	Element Element
	P       Point
	Label   string
	W, H    float64
}
type DiagramEdge struct {
	From, To Point
	Arrow    bool
}
type Diagram struct {
	Nodes                     []DiagramNode
	Edges                     []DiagramEdge
	MinX, MinY, Width, Height float64
}

func diagram(g *Graph) Diagram {
	es, labels := numbered(g)
	nodes := map[string]*DiagramNode{}
	order := []string{}
	adj := map[string][]string{}
	out := map[string][]string{}
	indeg := map[string]int{}
	for _, e := range es {
		if e.Kind == "n" {
			continue
		}
		n := &DiagramNode{Element: e, Label: labels[e.ID], W: 52, H: 36}
		if e.Kind == "r" {
			n.W = 22
			n.H = 22
			n.Label = ""
			if e.Type == "J" || e.Type == "M" {
				n.Label = "+"
			}
			if e.Type == "I" {
				a := []string{}
				for _, v := range e.Members {
					a = append(a, labels[v.ID])
				}
				n.Label = strings.Join(a, "/")
				n.W = math.Max(38, float64(len(n.Label)*8+12))
				n.H = 28
			}
		}
		nodes[e.ID] = n
		order = append(order, e.ID)
	}
	for _, id := range order {
		n := nodes[id]
		for _, m := range n.Element.Members {
			if nodes[m.ID] == nil {
				continue
			}
			adj[id] = append(adj[id], m.ID)
			adj[m.ID] = append(adj[m.ID], id)
			a, b := m.ID, id
			if m.Role == "TARGET" || m.Role == "NORM" {
				a, b = id, m.ID
			}
			out[a] = append(out[a], b)
			indeg[b]++
		}
	}
	visited := map[string]bool{}
	yBase := 65.
	for _, start := range order {
		if visited[start] {
			continue
		}
		comp := []string{start}
		visited[start] = true
		for i := 0; i < len(comp); i++ {
			for _, v := range adj[comp[i]] {
				if !visited[v] {
					visited[v] = true
					comp = append(comp, v)
				}
			}
		}
		in := map[string]bool{}
		for _, v := range comp {
			in[v] = true
		}
		ranks := map[string]int{}
		queue := []string{}
		for _, v := range order {
			if in[v] && indeg[v] == 0 {
				queue = append(queue, v)
			}
		}
		done := map[string]bool{}
		for len(queue) > 0 {
			a := queue[0]
			queue = queue[1:]
			done[a] = true
			for _, b := range out[a] {
				if ranks[b] < ranks[a]+1 {
					ranks[b] = ranks[a] + 1
				}
				indeg[b]--
				if indeg[b] == 0 {
					queue = append(queue, b)
				}
			}
		}
		levels := map[int][]string{}
		maxRank := 0
		for _, v := range order {
			if !in[v] {
				continue
			}
			r := ranks[v]
			if !done[v] {
				r = 0
			}
			levels[r] = append(levels[r], v)
			if r > maxRank {
				maxRank = r
			}
		}
		maxCols := 1
		for _, v := range levels {
			if len(v) > maxCols {
				maxCols = len(v)
			}
		}
		for r := 0; r <= maxRank; r++ {
			l := levels[r]
			for i, v := range l {
				n := nodes[v]
				n.P = Point{70 + float64(maxCols-len(l))*62 + float64(i)*124, yBase + float64(r)*105}
				if n.Element.X != nil {
					n.P.X = *n.Element.X
				}
				if n.Element.Y != nil {
					n.P.Y = *n.Element.Y
				}
			}
		}
		yBase += float64(maxRank+1)*105 + 45
	}
	d := Diagram{MinX: 0, MinY: 0, Width: 320, Height: 220}
	if len(nodes) == 0 {
		return d
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, id := range order {
		n := nodes[id]
		d.Nodes = append(d.Nodes, *n)
		minX = math.Min(minX, n.P.X-n.W/2)
		maxX = math.Max(maxX, n.P.X+n.W/2)
		minY = math.Min(minY, n.P.Y-n.H/2)
		maxY = math.Max(maxY, n.P.Y+n.H/2)
		for _, m := range n.Element.Members {
			q := nodes[m.ID]
			if q == nil {
				continue
			}
			a, b := q, n
			arrow := m.Role == "TARGET" || m.Role == "NORM"
			if arrow {
				a, b = n, q
			}
			v := Point{b.P.X - a.P.X, b.P.Y - a.P.Y}
			l := math.Hypot(v.X, v.Y)
			if l < 1 {
				continue
			}
			ax, ay := a.W/2, a.H/2
			bx, by := b.W/2, b.H/2
			ta := math.Min(ax/math.Max(math.Abs(v.X), .001), ay/math.Max(math.Abs(v.Y), .001))
			tb := math.Min(bx/math.Max(math.Abs(v.X), .001), by/math.Max(math.Abs(v.Y), .001))
			if ta+tb >= 1 {
				continue
			}
			d.Edges = append(d.Edges, DiagramEdge{Point{a.P.X + v.X*ta, a.P.Y + v.Y*ta}, Point{b.P.X - v.X*tb, b.P.Y - v.Y*tb}, arrow})
		}
	}
	d.MinX = minX - 38
	d.MinY = minY - 38
	d.Width = math.Max(320, maxX-minX+76)
	d.Height = math.Max(220, maxY-minY+76)
	return d
}
func graphSVG(g *Graph) string {
	d := diagram(g)
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns='http://www.w3.org/2000/svg' width='%.0f' height='%.0f' viewBox='%g %g %g %g'><rect x='%g' y='%g' width='%g' height='%g' fill='white'/><defs><marker id='a' markerWidth='7' markerHeight='7' refX='7' refY='3.5' orient='auto'><path d='M0 0L7 3.5L0 7Z' fill='#64748b'/></marker></defs>", d.Width, d.Height, d.MinX, d.MinY, d.Width, d.Height, d.MinX, d.MinY, d.Width, d.Height)
	for _, e := range d.Edges {
		marker := ""
		if e.Arrow {
			marker = " marker-end='url(#a)'"
		}
		fmt.Fprintf(&b, "<path d='M%g %gL%g %g' stroke='#64748b' stroke-width='1.5' fill='none'%s/>", e.From.X, e.From.Y, e.To.X, e.To.Y, marker)
	}
	for _, n := range d.Nodes {
		p := n.P
		if n.Element.Kind == "p" || n.Element.Type == "I" {
			fmt.Fprintf(&b, "<rect x='%g' y='%g' width='%g' height='%g' rx='4' fill='white' stroke='#304967' stroke-width='1.5'/>", p.X-n.W/2, p.Y-n.H/2, n.W, n.H)
		} else {
			fill := "white"
			if n.Element.Type == "S" {
				fill = "#304967"
			}
			fmt.Fprintf(&b, "<circle cx='%g' cy='%g' r='11' fill='%s' stroke='#304967' stroke-width='1.5'/>", p.X, p.Y, fill)
		}
		if n.Label != "" {
			fmt.Fprintf(&b, "<text x='%g' y='%g' text-anchor='middle' fill='#24374d' font-family='sans-serif' font-size='15'>%s</text>", p.X, p.Y+5, n.Label)
		}
	}
	b.WriteString("</svg>")
	return b.String()
}
func diagramRaster(g *Graph) ([]byte, []byte, error) {
	d := diagram(g)
	scale := math.Min(2, 2200/math.Max(d.Width, d.Height))
	w, h := int(math.Ceil(d.Width*scale)), int(math.Ceil(d.Height*scale))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	white := color.RGBA{255, 255, 255, 255}
	ink := color.RGBA{48, 73, 103, 255}
	line := color.RGBA{100, 116, 139, 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{white}, image.Point{}, draw.Src)
	pt := func(p Point) image.Point { return image.Pt(int((p.X-d.MinX)*scale), int((p.Y-d.MinY)*scale)) }
	stroke := func(a, b image.Point, c color.RGBA) {
		dx, dy := b.X-a.X, b.Y-a.Y
		n := int(math.Max(math.Abs(float64(dx)), math.Abs(float64(dy))))
		if n < 1 {
			n = 1
		}
		for i := 0; i <= n; i++ {
			x, y := a.X+dx*i/n, a.Y+dy*i/n
			for ox := -1; ox <= 1; ox++ {
				for oy := -1; oy <= 1; oy++ {
					img.SetRGBA(x+ox, y+oy, c)
				}
			}
		}
	}
	for _, e := range d.Edges {
		a, b := pt(e.From), pt(e.To)
		stroke(a, b, line)
		if e.Arrow {
			dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
			l := math.Hypot(dx, dy)
			if l > 0 {
				dx /= l
				dy /= l
				t := math.Max(4, 8*scale)
				stroke(b, image.Pt(int(float64(b.X)-dx*t+dy*t*.5), int(float64(b.Y)-dy*t-dx*t*.5)), line)
				stroke(b, image.Pt(int(float64(b.X)-dx*t-dy*t*.5), int(float64(b.Y)-dy*t+dx*t*.5)), line)
			}
		}
	}
	for _, n := range d.Nodes {
		p := pt(n.P)
		rx, ry := int(n.W*scale/2), int(n.H*scale/2)
		if n.Element.Kind == "p" || n.Element.Type == "I" {
			outer := image.Rect(p.X-rx, p.Y-ry, p.X+rx+1, p.Y+ry+1)
			draw.Draw(img, outer, &image.Uniform{ink}, image.Point{}, draw.Src)
			draw.Draw(img, outer.Inset(2), &image.Uniform{white}, image.Point{}, draw.Src)
		} else {
			r := int(11 * scale)
			for y := -r; y <= r; y++ {
				for x := -r; x <= r; x++ {
					v := x*x + y*y
					if v <= r*r {
						c := white
						if n.Element.Type == "S" || v >= (r-2)*(r-2) {
							c = ink
						}
						img.SetRGBA(p.X+x, p.Y+y, c)
					}
				}
			}
		}
		if n.Label != "" {
			drawer := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: basicfont.Face7x13}
			tw := drawer.MeasureString(n.Label).Round()
			drawer.Dot = fixed.P(p.X-tw/2, p.Y+5)
			drawer.DrawString(n.Label)
		}
	}
	var p, j bytes.Buffer
	if e := png.Encode(&p, img); e != nil {
		return nil, nil, e
	}
	if e := jpeg.Encode(&j, img, &jpeg.Options{Quality: 94}); e != nil {
		return nil, nil, e
	}
	return p.Bytes(), j.Bytes(), nil
}
