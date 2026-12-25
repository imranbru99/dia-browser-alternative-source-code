package app

import (
	"html/template"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// Address checks a web address and removes the fragment and advertising parameters.
func Address(s string) (string, string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(s) > 4000 {
		return "", "", false
	}
	u.Fragment, u.User = "", nil
	u.Host = strings.ToLower(u.Host)
	if u.RawQuery != "" {
		keep := []string{}
		for _, p := range strings.Split(u.RawQuery, "&") {
			k, _, _ := strings.Cut(strings.ToLower(p), "=")
			if !strings.HasPrefix(k, "utm_") && !slices.Contains([]string{"fbclid", "gclid", "msclkid", "mc_cid", "mc_eid", "igshid"}, k) {
				keep = append(keep, p)
			}
		}
		u.RawQuery = strings.Join(keep, "&")
	}
	return u.String(), strings.TrimPrefix(u.Hostname(), "www."), true
}

var hiddenStyle = regexp.MustCompile(`(?i)(display\s*:\s*none|visibility\s*:\s*hidden)`)

// Readable takes title and text from an HTML page and leaves out menus, forms and scripts.
func Readable(src string) (string, string) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", ""
	}
	title, articles := "", []*html.Node{}
	var area, body *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if title == "" && n.FirstChild != nil {
					title = strings.Join(strings.Fields(n.FirstChild.Data), " ")
				}
			case "article":
				articles = append(articles, n)
			case "main":
				area = n
			case "body":
				body = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if len(articles) == 1 {
		area = articles[0]
	}
	if area == nil {
		area = body
	}
	out, line := []string{}, strings.Builder{}
	flush := func(lead string) {
		if t := strings.Join(strings.Fields(line.String()), " "); t != "" {
			out = append(out, lead+t)
		}
		line.Reset()
	}
	skip := " script style noscript template svg nav footer aside form button select textarea iframe canvas video audio dialog head "
	block := " p div section article main blockquote pre figcaption tr dt dd ul ol table header body "
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			line.WriteString(n.Data)
			return
		}
		if n.Type != html.ElementNode || strings.Contains(skip, " "+n.Data+" ") {
			return
		}
		for _, a := range n.Attr {
			if a.Key == "hidden" || (a.Key == "aria-hidden" && a.Val == "true") || (a.Key == "style" && hiddenStyle.MatchString(a.Val)) {
				return
			}
		}
		h := len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6'
		b := strings.Contains(block, " "+n.Data+" ")
		if h || b || n.Data == "li" || n.Data == "br" {
			flush("")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		switch {
		case h:
			flush(strings.Repeat("#", max(2, int(n.Data[1]-'0'))) + " ")
		case n.Data == "li":
			flush("- ")
		case b:
			flush("")
		case n.Data == "td" || n.Data == "th":
			line.WriteByte(' ')
		}
	}
	if area != nil {
		walk(area)
		flush("")
	}
	return title, strings.Join(out, "\n\n")
}

// Passages cuts a text into pieces of about 600 characters at headings, paragraphs or sentence ends.
func Passages(s string) []string {
	const size = 600
	out, cur := []string{}, ""
	flush := func() {
		if t := strings.TrimSpace(cur); t != "" {
			out = append(out, t)
		}
		cur = ""
	}
	for _, p := range strings.Split(s, "\n\n") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		heading := strings.HasPrefix(p, "#") && !strings.Contains(p, "\n")
		if (heading && len(cur) > 120) || (len(cur)+len(p) > size && len(cur) > 200) {
			flush()
		}
		for len(p) > size+300 {
			at := strings.LastIndexAny(p[:size], ".!?\n")
			if at < size/3 {
				if at = strings.LastIndexByte(p[:size], ' '); at < size/3 {
					at = len(clip(p, size)) - 1
				}
			}
			cur += p[:at+1]
			flush()
			p = strings.TrimSpace(p[at+1:])
		}
		cur += p + "\n\n"
	}
	flush()
	return out
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a about after all also am an and any are as at be because been before being both but by can could did do does each even for from get had has have he her here him his how i if in into is it its just like made make many may me more most much must my new no not now of off on one only or other our out over own per please same she should since so some still such than that the their them then there these they this those through to too under until up us use used very was we well were what when where which while who why will with would you your") {
		stop[w] = true
	}
}

// Words returns the meaningful words of a text in small letters.
func Words(s string) []string {
	out := []string{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) }) {
		if utf8.RuneCountInString(w) > 1 && !stop[w] {
			out = append(out, w)
		}
	}
	return out
}

// query turns a question into a full-text search that matches any of its words.
func query(q, join string) string {
	out := []string{}
	for _, w := range Words(q) {
		if w = `"` + w + `"`; !slices.Contains(out, w) && len(out) < 24 {
			out = append(out, w)
		}
	}
	return strings.Join(out, join)
}

var sentenceEnd = regexp.MustCompile(`[.!?…]["”’)]?\s+`)

// Sentences returns the full sentences of the running text, without headings.
func Sentences(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, "\n") {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		p = strings.TrimPrefix(p, "- ")
		for {
			m := sentenceEnd.FindStringIndex(p)
			for m != nil { // “e.g. this” and “3. April” do not end a sentence
				r, _ := utf8.DecodeRuneInString(p[m[1]:])
				if m[0] > 25 && !unicode.IsLower(r) {
					break
				}
				n := sentenceEnd.FindStringIndex(p[m[1]:])
				if n == nil {
					m = nil
				} else {
					m = []int{n[0] + m[1], n[1] + m[1]}
				}
			}
			if m == nil {
				break
			}
			out = append(out, strings.TrimSpace(p[:m[1]]))
			p = p[m[1]:]
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Key picks the n sentences that carry the most frequent words of a text, in their original order.
func Key(s string, n int) []string {
	ss := Sentences(s)
	freq := map[string]int{}
	for _, w := range Words(s) {
		freq[w]++
	}
	type hit struct {
		i int
		v float64
	}
	hs := []hit{}
	for i, x := range ss {
		ws := Words(x)
		if len(ws) < 5 || len(x) > 500 {
			continue
		}
		v := 0.0
		for _, w := range ws {
			v += math.Log(1 + float64(freq[w]))
		}
		v /= math.Sqrt(float64(len(ws)))
		if i < 3 {
			v *= 1.25
		}
		hs = append(hs, hit{i, v})
	}
	slices.SortStableFunc(hs, func(a, b hit) int {
		if a.v > b.v {
			return -1
		}
		return 1
	})
	hs = hs[:min(n, len(hs))]
	slices.SortFunc(hs, func(a, b hit) int { return a.i - b.i })
	out := []string{}
	for _, h := range hs {
		out = append(out, ss[h.i])
	}
	return out
}

var figure = regexp.MustCompile(`\d`)

// Copy renders the saved text of a page with its highlights. Everything is escaped.
func Copy(s string, marks []Row) template.HTML {
	var b strings.Builder
	list := false
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		tag, item := "p", false
		if t := strings.TrimLeft(l, "#"); len(t) < len(l) && strings.HasPrefix(t, " ") {
			tag = "h" + strconv.Itoa(min(5, max(2, len(l)-len(t))))
			l = strings.TrimSpace(t)
		} else if t, ok := strings.CutPrefix(l, "- "); ok {
			l, tag, item = t, "li", true
		}
		if item != list {
			b.WriteString(map[bool]string{true: "<ul>", false: "</ul>"}[item])
			list = item
		}
		b.WriteString("<" + tag + ">" + paint(l, marks) + "</" + tag + ">")
	}
	if list {
		b.WriteString("</ul>")
	}
	return template.HTML(b.String())
}

// paint escapes a line and wraps the marked ranges.
func paint(l string, marks []Row) string {
	own := make([]int64, len(l)+1)
	for _, m := range marks {
		for _, part := range strings.Split(m.S("text"), "\n") {
			part = strings.Join(strings.Fields(strings.TrimLeft(part, "#- ")), " ")
			if len(part) < 2 {
				continue
			}
			if i := strings.Index(l, part); i >= 0 {
				for k := i; k < i+len(part); k++ {
					own[k] = m.I("id")
				}
			}
		}
	}
	var b strings.Builder
	for i := 0; i < len(l); {
		j := i
		for j < len(l) && own[j] == own[i] {
			j++
		}
		t := template.HTMLEscapeString(l[i:j])
		if own[i] > 0 {
			t = `<mark data-mark="` + strconv.FormatInt(own[i], 10) + `">` + t + "</mark>"
		}
		b.WriteString(t)
		i = j
	}
	return b.String()
}
