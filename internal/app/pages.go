package app

import (
	"encoding/json"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/dia-browser-alternative-source-code/internal/platform"
)

const (
	listed = 40
	minute = time.Minute
)

var unsafeName = regexp.MustCompile(`[^\pL\pN _-]+`)

// find searches titles and texts of the pages a person can see and returns the best passage of each.
func (s *service) find(c *ctx, q string, limit int) ([]Row, error) {
	m := query(q, " ")
	if m == "" {
		return nil, nil
	}
	rs, err := s.a.DB.All(`SELECT p.id,p.title,p.host,p.url,p.shared,p.user_id,p.updated_at,p.words,snippet(passages,0,char(1),char(2),'…',28) AS found FROM passages JOIN pages p ON p.id=passages.page_id WHERE passages MATCH ? AND p.workspace_id=? AND (p.user_id=? OR p.shared=1) ORDER BY bm25(passages,1.0,3.0) LIMIT 400`, m, c.WSID(), c.UID())
	out, seen := []Row{}, map[int64]bool{}
	for _, r := range rs {
		if seen[r.I("id")] || len(out) >= limit {
			continue
		}
		seen[r.I("id")] = true
		r["found"] = template.HTML(strings.NewReplacer("\x01", "<mark>", "\x02", "</mark>").Replace(template.HTMLEscapeString(r.S("found"))))
		out = append(out, r)
	}
	return out, err
}

func (s *service) routes() {
	a, db := s.a, s.a.DB
	a.Member("POST /app/ask", "viewer", s.askRoute)

	a.Member("GET /app/pages", "viewer", func(c *ctx) error {
		q, scope := c.F("q"), c.F("show")
		n := max(1, Row{"n": c.F("page")}.I("n"))
		d := Row{"Title": "Pages", "Q": q, "Show": scope, "Me": c.UID()}
		var rs []Row
		var err error
		if q != "" {
			rs, err = s.find(c, q, 60)
		} else {
			where, args := visible, []any{c.WSID(), c.UID()}
			switch scope {
			case "mine":
				where, args = "workspace_id=? AND user_id=?", []any{c.WSID(), c.UID()}
			case "shared":
				where, args = "workspace_id=? AND shared=1", []any{c.WSID()}
			}
			total := db.Int("SELECT COUNT(*) FROM pages WHERE "+where, args...)
			rs, err = db.All("SELECT id,title,host,url,shared,user_id,updated_at,words FROM pages WHERE "+where+" ORDER BY updated_at DESC,id DESC LIMIT ? OFFSET ?", append(args, listed, (n-1)*listed)...)
			d["Older"], d["Newer"], d["Next"], d["Prev"] = total > n*listed, n > 1, n+1, n-1
		}
		d["Pages"] = rs
		if err != nil {
			return err
		}
		return c.Render("pages", d)
	})
	a.Member("GET /app/add", "viewer", func(c *ctx) error { return c.Render("add", Row{"Title": "Save a page"}) })
	a.Member("POST /app/add", "viewer", func(c *ctx) error {
		var id int64
		var err error
		if src := c.F("html"); src != "" {
			t, text := Readable(src)
			if c.F("title") != "" {
				t = c.F("title")
			}
			id, _, err = s.save(c.WS, c.UID(), c.F("url"), t, text)
		} else if text := c.F("text"); text != "" {
			id, _, err = s.save(c.WS, c.UID(), c.F("url"), c.F("title"), text)
		} else if !a.Allow("fetch:"+c.WS.S("id"), 60, minute) {
			err = platform.UserError("Too many pages at once. Wait a minute.")
		} else {
			id, err = s.fetch(c.R.Context(), c.WS, c.UID(), c.F("url"), c.F("title"))
		}
		if err == nil && c.F("selection") != "" {
			err = s.mark(id, c.UID(), c.F("selection"), "")
		}
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/pages/%d", id), "Page saved.")
	})
	a.Member("GET /app/pages/{id}", "viewer", func(c *ctx) error {
		p, err := s.page(c, c.ID("id"))
		if err != nil {
			return err
		}
		ms, err := db.All("SELECT * FROM marks WHERE page_id=? AND user_id=? ORDER BY id", p.I("id"), c.UID())
		if err != nil {
			return err
		}
		by, _ := db.One("SELECT name FROM users WHERE id=?", p.I("user_id"))
		return c.Render("page", Row{"Title": p.S("title"), "Page": p, "Marks": ms, "Copy": Copy(p.S("text"), ms), "Mine": p.I("user_id") == c.UID(), "By": by, "Minutes": max(1, p.I("words")/220)})
	})
	a.Member("GET /app/pages/{id}/text", "viewer", func(c *ctx) error {
		p, err := s.page(c, c.ID("id"))
		if err != nil {
			return err
		}
		download(c, p.S("title"), "# "+p.S("title")+"\n\n"+p.S("url")+"\n\n"+p.S("text")+"\n")
		return nil
	})
	a.Member("POST /app/pages/{id}", "viewer", func(c *ctx) error {
		p, err := s.page(c, c.ID("id"))
		if err != nil {
			return err
		}
		id, mine, back := p.I("id"), p.I("user_id") == c.UID(), "/app/pages/"+p.S("id")
		switch do := c.F("do"); do {
		case "share", "unshare":
			if (do == "share" && (!mine || !c.Can("editor"))) || (do == "unshare" && !mine && !c.Can("manager")) {
				return platform.ErrForbidden
			}
			if _, err = db.Run("UPDATE pages SET shared=? WHERE id=?", do == "share", id); err != nil {
				return err
			}
			c.Audit("page."+do, p.S("title"))
			if do == "unshare" && !mine {
				back = "/app/pages"
			}
			return c.Go(back, map[string]string{"share": "Everyone in the workspace can read this page now.", "unshare": "This page is private again."}[do])
		case "renew":
			if !mine {
				return platform.ErrForbidden
			}
			if !a.Allow("fetch:"+c.WS.S("id"), 60, minute) {
				return platform.UserError("Too many pages at once. Wait a minute.")
			}
			if _, err = s.fetch(c.R.Context(), c.WS, c.UID(), p.S("url"), p.S("title")); err != nil {
				return err
			}
			return c.Go(back, "The copy is up to date.")
		case "delete":
			if !mine {
				return platform.ErrForbidden
			}
			if _, err = db.Run("DELETE FROM pages WHERE id=? AND user_id=?", id, c.UID()); err != nil {
				return err
			}
			return c.Go("/app/pages", "Page deleted.")
		}
		return platform.UserError("Unknown action.")
	})
	a.Member("POST /app/pages/{id}/marks", "viewer", func(c *ctx) error {
		p, err := s.page(c, c.ID("id"))
		if err == nil {
			err = s.mark(p.I("id"), c.UID(), c.F("text"), c.F("note"))
		}
		if err != nil {
			return err
		}
		return c.Go("/app/pages/"+p.S("id"), "Highlight saved.")
	})

	a.Member("GET /app/marks", "viewer", func(c *ctx) error {
		q := c.F("q")
		rs, err := s.marks(c, q)
		if err != nil {
			return err
		}
		return c.Render("marks", Row{"Title": "Highlights", "Q": q, "Marks": rs})
	})
	a.Member("GET /app/marks/export", "viewer", func(c *ctx) error {
		rs, err := s.marks(c, "")
		if err != nil {
			return err
		}
		var b strings.Builder
		b.WriteString("# Highlights\n")
		for _, r := range rs {
			b.WriteString("\n> " + strings.ReplaceAll(r.S("text"), "\n", "\n> ") + "\n")
			if r.S("note") != "" {
				b.WriteString("\n" + r.S("note") + "\n")
			}
			b.WriteString("\n" + r.S("title") + ", " + r.S("url") + "\n")
		}
		download(c, "Highlights", b.String())
		return nil
	})
	a.Member("POST /app/marks/{id}", "viewer", func(c *ctx) error {
		var n int64
		var err error
		msg := "Note saved."
		const own = " WHERE id=? AND user_id=? AND page_id IN(SELECT id FROM pages WHERE workspace_id=?)"
		if c.F("do") == "delete" {
			msg = "Highlight removed."
			n, err = db.Changed("DELETE FROM marks"+own, c.ID("id"), c.UID(), c.WSID())
		} else {
			n, err = db.Changed("UPDATE marks SET note=?"+own, platform.Trunc(1000, c.F("note")), c.ID("id"), c.UID(), c.WSID())
		}
		if err == nil && n == 0 {
			err = platform.ErrNotFound
		}
		if err != nil {
			return err
		}
		if p := (Row{"n": c.F("page")}).I("n"); p > 0 {
			return c.Go(fmt.Sprintf("/app/pages/%d", p), msg)
		}
		return c.Go("/app/marks", msg)
	})

	a.Member("GET /app/questions", "viewer", func(c *ctx) error {
		q := c.F("q")
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		rs, err := db.All(`SELECT q.*,(SELECT COUNT(*) FROM question_pages p WHERE p.question_id=q.id) AS tabs FROM questions q WHERE q.user_id=? AND q.workspace_id=? AND (q.title LIKE ? ESCAPE '\' OR EXISTS(SELECT 1 FROM lines l WHERE l.question_id=q.id AND l.text LIKE ? ESCAPE '\')) ORDER BY q.updated_at DESC,q.id DESC LIMIT 200`, c.UID(), c.WSID(), like, like)
		if err != nil {
			return err
		}
		return c.Render("questions", Row{"Title": "Questions", "Q": q, "Questions": rs})
	})
	a.Member("POST /app/questions/{id}/delete", "viewer", func(c *ctx) error {
		q, err := s.question(c, c.ID("id"))
		if err != nil {
			return err
		}
		if _, err = db.Run("DELETE FROM questions WHERE id=?", q.I("id")); err != nil {
			return err
		}
		return c.Go("/app/questions", "Question deleted.")
	})
	s.sessionRoutes()

	a.API("GET /api/v1/pages", "viewer", func(c *ctx) error {
		var rs []Row
		var err error
		if q := c.F("q"); q != "" {
			rs, err = s.find(c, q, 50)
		} else {
			rs, err = db.All("SELECT id,title,url,shared,updated_at,words FROM pages WHERE "+visible+" ORDER BY updated_at DESC,id DESC LIMIT 100", c.WSID(), c.UID())
		}
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, Row{"id": r.I("id"), "title": r.S("title"), "url": r.S("url"), "shared": r.I("shared") == 1, "words": r.I("words"), "updated_at": r.I("updated_at")})
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("GET /api/v1/pages/{id}", "viewer", func(c *ctx) error {
		p, err := s.page(c, c.ID("id"))
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"id": p.I("id"), "title": p.S("title"), "url": p.S("url"), "text": p.S("text"), "shared": p.I("shared") == 1, "updated_at": p.I("updated_at")})
	})
	a.API("POST /api/v1/pages", "editor", func(c *ctx) error {
		var in clipping
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return platform.UserError("Send a JSON object with url, and optionally title and text.")
		}
		var id int64
		var err error
		if in.Text == "" {
			id, err = s.fetch(c.R.Context(), c.WS, c.UID(), in.URL, in.Title)
		} else {
			id, _, err = s.save(c.WS, c.UID(), in.URL, in.Title, in.Text)
		}
		if err != nil {
			return err
		}
		return c.JSON(201, Row{"id": id})
	})
	a.API("POST /api/v1/ask", "editor", func(c *ctx) error {
		var in struct {
			Question string  `json:"question"`
			Pages    []int64 `json:"pages"`
			Skill    int64   `json:"skill"`
			Thread   int64   `json:"thread"`
		}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return platform.UserError("Send a JSON object with question or skill, and pages.")
		}
		text := strings.TrimSpace(in.Question)
		q, ps, skill, err := s.open(c, in.Thread, in.Pages, text, in.Skill)
		if err != nil {
			return err
		}
		l, err := s.answer(c.R.Context(), c, q, ps, text, skill, func(string) {})
		if err != nil {
			return err
		}
		tabs := []Row{}
		for i, p := range ps {
			tabs = append(tabs, Row{"n": i + 1, "page": p.I("id"), "title": p.S("title"), "url": p.S("url")})
		}
		return c.JSON(200, Row{"thread": q.I("id"), "answer": l.S("text"), "engine": l.S("engine"), "tabs": tabs, "passages": unpack(l.S("sources"))})
	})
}

func (s *service) marks(c *ctx, q string) ([]Row, error) {
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
	return s.a.DB.All(`SELECT m.*,p.title,p.url,p.host FROM marks m JOIN pages p ON p.id=m.page_id WHERE m.user_id=? AND p.workspace_id=? AND (p.user_id=m.user_id OR p.shared=1) AND (m.text LIKE ? ESCAPE '\' OR m.note LIKE ? ESCAPE '\' OR p.title LIKE ? ESCAPE '\') ORDER BY m.id DESC LIMIT 500`, c.UID(), c.WSID(), like, like, like)
}

func download(c *ctx, name, body string) {
	name = strings.TrimSpace(unsafeName.ReplaceAllString(name, " "))
	c.W.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	c.W.Header().Set("Content-Disposition", `attachment; filename="`+platform.Trunc(60, name)+`.md"`)
	_, _ = c.W.Write([]byte(body))
}

func (s *service) session(c *ctx) (Row, []Row, error) {
	r, err := s.a.DB.One("SELECT * FROM sessions_saved WHERE id=? AND "+visible, c.ID("id"), c.WSID(), c.UID())
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	// The own copy of a page comes before one that somebody shared.
	ts, err := s.a.DB.All("SELECT t.id,t.url,t.title,COALESCE((SELECT p.id FROM pages p WHERE p.url=t.url AND p.workspace_id=? AND (p.user_id=? OR p.shared=1) ORDER BY p.user_id=? DESC LIMIT 1),0) AS page FROM tabs t WHERE t.session_id=? ORDER BY t.id", c.WSID(), c.UID(), c.UID(), r.I("id"))
	return r, ts, err
}

func (s *service) sessionRoutes() {
	a, db := s.a, s.a.DB
	a.Member("GET /app/sessions", "viewer", func(c *ctx) error {
		rs, err := db.All("SELECT s.*,u.name AS by_name,(SELECT COUNT(*) FROM tabs t WHERE t.session_id=s.id) AS n,(SELECT GROUP_CONCAT(title,char(10)) FROM (SELECT title FROM tabs t WHERE t.session_id=s.id ORDER BY t.id LIMIT 4)) AS titles FROM sessions_saved s JOIN users u ON u.id=s.user_id WHERE s.workspace_id=? AND (s.user_id=? OR s.shared=1) ORDER BY s.id DESC LIMIT 200", c.WSID(), c.UID())
		if err != nil {
			return err
		}
		return c.Render("sessions", Row{"Title": "Sessions", "Sessions": rs, "Me": c.UID()})
	})
	a.Member("POST /app/sessions", "viewer", func(c *ctx) error {
		ts := []tab{}
		for _, l := range strings.Split(c.F("urls"), "\n") {
			for _, w := range strings.Fields(l) {
				if strings.HasPrefix(w, "http://") || strings.HasPrefix(w, "https://") {
					ts = append(ts, tab{URL: w})
				}
			}
		}
		id, _, err := s.saveTabs(c.WS, c.UID(), c.F("name"), ts)
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/sessions/%d", id), "Session saved.")
	})
	a.Member("GET /app/sessions/{id}", "viewer", func(c *ctx) error {
		r, ts, err := s.session(c)
		if err != nil {
			return err
		}
		saved := 0
		for _, t := range ts {
			_, host, _ := Address(t.S("url"))
			t["host"] = host
			if t.I("page") > 0 {
				saved++
			}
		}
		return c.Render("session", Row{"Title": r.S("name"), "Session": r, "Tabs": ts, "Saved": saved, "Mine": r.I("user_id") == c.UID()})
	})
	a.Member("POST /app/sessions/{id}", "viewer", func(c *ctx) error {
		r, ts, err := s.session(c)
		if err != nil {
			return err
		}
		id, back, mine := r.I("id"), "/app/sessions/"+r.S("id"), r.I("user_id") == c.UID()
		do := c.F("do")
		if do == "read" {
			return s.readTabs(c, ts, back)
		}
		if !mine && (do != "unshare" || !c.Can("manager")) {
			return platform.ErrForbidden
		}
		switch do {
		case "share", "unshare":
			if do == "share" && !c.Can("editor") {
				return platform.ErrForbidden
			}
			if _, err = db.Run("UPDATE sessions_saved SET shared=? WHERE id=?", do == "share", id); err != nil {
				return err
			}
			c.Audit("session."+do, r.S("name"))
			if !mine {
				back = "/app/sessions"
			}
			return c.Go(back, map[string]string{"share": "Everyone in the workspace can open this session now.", "unshare": "This session is private again."}[do])
		case "rename":
			if c.F("name") == "" {
				return platform.UserError("Write a name.")
			}
			if _, err = db.Run("UPDATE sessions_saved SET name=? WHERE id=?", platform.Trunc(100, c.F("name")), id); err != nil {
				return err
			}
			return c.Go(back, "Name saved.")
		case "drop":
			if _, err = db.Run("DELETE FROM tabs WHERE id=? AND session_id=?", Row{"n": c.F("tab")}.I("n"), id); err != nil {
				return err
			}
			return c.Go(back, "Tab removed from the session.")
		case "delete":
			if _, err = db.Run("DELETE FROM sessions_saved WHERE id=?", id); err != nil {
				return err
			}
			return c.Go("/app/sessions", "Session deleted. Saved pages stay.")
		}
		return platform.UserError("Unknown action.")
	})
}

// readTabs fetches the tabs of a session that have no copy yet, a few at a time.
func (s *service) readTabs(c *ctx, ts []Row, back string) error {
	if !s.a.Allow("read:"+c.WS.S("id"), 10, minute) {
		return platform.UserError("Too many pages at once. Wait a minute.")
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	gate, good, bad := make(chan struct{}, 4), 0, 0
	for _, t := range ts {
		if t.I("page") > 0 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- struct{}{}
			defer func() { <-gate }()
			_, err := s.fetch(c.R.Context(), c.WS, c.UID(), t.S("url"), t.S("title"))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				bad++
			} else {
				good++
			}
		}()
	}
	wg.Wait()
	msg := fmt.Sprintf("Pages read: %d.", good)
	if bad > 0 {
		msg += fmt.Sprintf(" Not readable from the server: %d. Open those in your browser and save them with the extension.", bad)
	}
	return c.Go(back, msg)
}
