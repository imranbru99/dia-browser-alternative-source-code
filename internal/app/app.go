package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/imranbru99/dia-browser-alternative-source-code/internal/agent"
	"github.com/imranbru99/dia-browser-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

const (
	perPage  = 10000  // the row number of a passage is page*perPage+position
	maxText  = 900000 // characters kept from one page
	maxTabs  = 100    // tabs in one session
	maxAsked = 12     // tabs in one question
)

const schema = `
CREATE TABLE IF NOT EXISTS pages(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, url TEXT NOT NULL, host TEXT NOT NULL, title TEXT NOT NULL, text TEXT NOT NULL, words INTEGER NOT NULL, shared INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, UNIQUE(workspace_id,user_id,url));
CREATE INDEX IF NOT EXISTS ix_pages ON pages(workspace_id,user_id,updated_at);
CREATE VIRTUAL TABLE IF NOT EXISTS passages USING fts5(text, title, page_id UNINDEXED, tokenize='porter unicode61 remove_diacritics 2');
INSERT INTO passages(passages,rank) VALUES('secure-delete',1);
CREATE TRIGGER IF NOT EXISTS pages_gone AFTER DELETE ON pages BEGIN DELETE FROM passages WHERE rowid BETWEEN old.id*10000 AND old.id*10000+9999; END;
CREATE TABLE IF NOT EXISTS marks(id INTEGER PRIMARY KEY AUTOINCREMENT, page_id INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, text TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_marks ON marks(user_id,page_id);
CREATE TABLE IF NOT EXISTS sessions_saved(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, name TEXT NOT NULL, shared INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS tabs(id INTEGER PRIMARY KEY AUTOINCREMENT, session_id INTEGER NOT NULL REFERENCES sessions_saved(id) ON DELETE CASCADE, url TEXT NOT NULL, title TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS ix_tabs ON tabs(session_id,id);
CREATE TABLE IF NOT EXISTS questions(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, title TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_questions ON questions(workspace_id,user_id,updated_at);
CREATE TABLE IF NOT EXISTS question_pages(question_id INTEGER NOT NULL REFERENCES questions(id) ON DELETE CASCADE, page_id INTEGER NOT NULL, n INTEGER NOT NULL, PRIMARY KEY(question_id,n));
CREATE TABLE IF NOT EXISTS lines(id INTEGER PRIMARY KEY AUTOINCREMENT, question_id INTEGER NOT NULL REFERENCES questions(id) ON DELETE CASCADE, role TEXT NOT NULL, text TEXT NOT NULL, sources TEXT NOT NULL DEFAULT '', engine TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_lines ON lines(question_id,id);
CREATE TABLE IF NOT EXISTS connections(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, name TEXT NOT NULL, hash TEXT NOT NULL UNIQUE, last_used INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
`

type service struct{ a *platform.App }

// Setup registers modules and pages.
func Setup(_ context.Context, a *platform.App) error {
	s := &service{a}
	for _, m := range modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	s.routes()
	s.clipRoutes()
	a.Dashboard = s.desk
	a.Starter = s.starter
	return nil
}

func modules() []*platform.Resource {
	return []*platform.Resource{
		{Key: "skills", Title: "Skills", Singular: "skill", Order: "id", Desc: "Commands you can run on your chosen tabs. Everyone in the workspace can use them.", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "prompt", Label: "Instruction for the language model", Type: "textarea", Required: true},
			{Name: "without_model", Label: "Without a language model", Type: "select", Options: []string{"key_sentences", "compare", "outline", "figures", "search"}, Default: "key_sentences", List: true, Help: "What Casement works out by itself when no model is connected."},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"active", "paused"}, Default: "active", List: true},
		}},
		{Key: "blocked", Title: "Blocked sites", Singular: "blocked site", Write: "manager", Order: "host", Desc: "Pages of these sites, and of everything below them, are never saved by anyone in this workspace.", Fields: []platform.Field{
			{Name: "host", Label: "Site", Type: "text", Required: true, List: true, Help: "For example mail.example.com, without https."},
			{Name: "reason", Label: "Reason", Type: "text", List: true},
		}, Check: func(_ *ctx, r Row) error {
			h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(r.S("host"))), "www.")
			if _, set := r["host"]; set && (strings.ContainsAny(h, "/: \t") || !strings.Contains(h, ".")) {
				return platform.UserError("Write only the name of the site, like mail.example.com.")
			}
			if _, set := r["host"]; set {
				r["host"] = h
			}
			return nil
		}},
	}
}

var starterSkills = [][3]string{
	{"Summarise", "Summarise the pages. Start with the one thing they agree on or are about, then give at most three points per page. Name figures and dates exactly.", "key_sentences"},
	{"Compare", "Compare the pages in a table with one column per page and the most useful criteria as rows. Then say in two sentences where they contradict each other.", "compare"},
	{"Figures and dates", "List every important figure and date of the pages with what it refers to. Keep the units.", "figures"},
	{"Outline", "Give the structure of each page as a short nested list, so that I can decide which part to read.", "outline"},
	{"Explain simply", "Explain the content to somebody who knows nothing about the subject. Avoid jargon, and define each technical word you cannot avoid.", "key_sentences"},
}

func (s *service) starter(ws, owner int64) error {
	for _, k := range starterSkills {
		if _, err := s.a.DB.Insert("skills", Row{"workspace_id": ws, "created_by": owner, "created_at": platform.Now(), "name": k[0], "prompt": k[1], "without_model": k[2], "status": "active"}); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) blockedBy(ws int64, host string) bool {
	return s.a.DB.Int("SELECT COUNT(*) FROM blocked WHERE workspace_id=?1 AND host<>'' AND (?2=host OR substr(?2,-length(host)-1)='.'||host)", ws, host) > 0
}

// save stores a page for one person, or renews the copy they already have.
func (s *service) save(ws Row, user int64, address, title, text string) (id int64, renewed bool, err error) {
	u, host, ok := Address(address)
	if !ok {
		return 0, false, platform.UserError("Only web pages with an http or https address can be saved.")
	}
	if s.blockedBy(ws.I("id"), host) {
		return 0, false, platform.UserError("Your workspace does not save pages of " + host + ".")
	}
	text = strings.TrimSpace(clip(strings.ToValidUTF8(strings.NewReplacer("\r", "", "\x00", "").Replace(text), ""), maxText))
	title = platform.Trunc(200, strings.Join(strings.Fields(strings.ToValidUTF8(title, "")), " "))
	if title == "" {
		title = host
	}
	if text == "" {
		return 0, false, platform.UserError("There is no readable text on this page.")
	}
	db, now := s.a.DB, platform.Now()
	old, err := db.One("SELECT id FROM pages WHERE workspace_id=? AND user_id=? AND url=?", ws.I("id"), user, u)
	if err != nil {
		return 0, false, err
	}
	if lim, set := s.a.PlanOf(ws).Limits["pages"]; old == nil && set && lim >= 0 && db.Int("SELECT COUNT(*) FROM pages WHERE workspace_id=?", ws.I("id")) >= lim {
		return 0, false, platform.UserError(fmt.Sprintf("Your plan includes %d saved pages. Delete some or upgrade.", lim))
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRow("INSERT INTO pages(workspace_id,user_id,url,host,title,text,words,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(workspace_id,user_id,url) DO UPDATE SET title=excluded.title,text=excluded.text,words=excluded.words,updated_at=excluded.updated_at RETURNING id", ws.I("id"), user, u, host, title, text, len(strings.Fields(text)), now, now).Scan(&id); err != nil {
		return 0, false, err
	}
	if _, err := tx.Exec("DELETE FROM passages WHERE rowid BETWEEN ? AND ?", id*perPage, id*perPage+perPage-1); err != nil {
		return 0, false, err
	}
	for i, p := range Passages(text) {
		if i >= perPage-1 {
			break
		}
		if _, err := tx.Exec("INSERT INTO passages(rowid,text,title,page_id) VALUES(?,?,?,?)", id*perPage+int64(i)+1, p, title, id); err != nil {
			return 0, false, err
		}
	}
	return id, old != nil, tx.Commit()
}

// fetch reads a public page from the server.
func (s *service) fetch(x context.Context, ws Row, user int64, address, name string) (int64, error) {
	u, host, ok := Address(address)
	if !ok {
		return 0, platform.UserError("Write a full address, like https://example.com/page.")
	}
	if s.blockedBy(ws.I("id"), host) {
		return 0, platform.UserError("Your workspace does not save pages of " + host + ".")
	}
	x, cancel := context.WithTimeout(x, 20*time.Second)
	defer cancel()
	src, kind, err := agent.FetchRaw(x, u, s.a.Cfg.AllowPrivateNet)
	if err != nil {
		return 0, platform.UserError("This page could not be read from the server. Open it in your browser and use the extension.")
	}
	title, text := name, src
	switch {
	case strings.Contains(kind, "html") || kind == "":
		var t string
		if t, text = Readable(src); t != "" {
			title = t
		}
	case !strings.HasPrefix(kind, "text/"):
		return 0, platform.UserError("Only web pages and plain text can be read.")
	}
	id, _, err := s.save(ws, user, u, title, text)
	return id, err
}

func (s *service) mark(page, user int64, text, note string) error {
	text = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\r", ""))
	if text == "" || len(text) > 6000 {
		return platform.UserError("A highlight needs between 1 and 6,000 characters.")
	}
	if s.a.DB.Int("SELECT COUNT(*) FROM marks WHERE page_id=? AND user_id=? AND text=?", page, user, text) > 0 {
		return nil
	}
	_, err := s.a.DB.Insert("marks", Row{"page_id": page, "user_id": user, "text": text, "note": platform.Trunc(1000, note), "created_at": platform.Now()})
	return err
}

type tab struct{ URL, Title string }

func (s *service) saveTabs(ws Row, user int64, name string, ts []tab) (int64, int, error) {
	good, seen := []tab{}, map[string]bool{}
	for _, t := range ts {
		u, host, ok := Address(t.URL)
		if !ok || seen[u] || len(good) >= maxTabs || s.blockedBy(ws.I("id"), host) {
			continue
		}
		seen[u] = true
		if t.Title = platform.Trunc(200, strings.TrimSpace(t.Title)); t.Title == "" {
			t.Title = host
		}
		good = append(good, tab{u, t.Title})
	}
	if len(good) == 0 {
		return 0, 0, platform.UserError("None of these tabs can be saved.")
	}
	if name = platform.Trunc(100, strings.TrimSpace(name)); name == "" {
		name = good[0].Title
		if len(good) > 1 {
			name = platform.Trunc(70, name) + fmt.Sprintf(" and %d more", len(good)-1)
		}
	}
	id, err := s.a.DB.Insert("sessions_saved", Row{"workspace_id": ws.I("id"), "user_id": user, "name": name, "created_at": platform.Now()})
	for _, t := range good {
		if err != nil {
			break
		}
		_, err = s.a.DB.Insert("tabs", Row{"session_id": id, "url": t.URL, "title": t.Title})
	}
	return id, len(good), err
}

var errGone = errors.New("workspace is missing")

// Seed adds sample records for the demo. The pages are invented and use reserved addresses.
func Seed(a *platform.App, ws, owner int64) error {
	s := &service{a}
	if err := s.starter(ws, owner); err != nil {
		return err
	}
	w, err := a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	if err != nil {
		return err
	}
	if w == nil {
		return errGone
	}
	ids, ts := []int64{}, []tab{}
	for _, p := range samples {
		id, _, err := s.save(w, owner, p[0], p[1], p[2])
		if err != nil {
			return err
		}
		ids, ts = append(ids, id), append(ts, tab{p[0], p[1]})
	}
	if _, err := a.DB.Run("UPDATE pages SET shared=1 WHERE id=?", ids[1]); err != nil {
		return err
	}
	for i, m := range [][2]string{{"In winter the range fell to 61 kilometres with two children and a full box.", "Decides it for us: we need 40 at most"}, {"The box holds 100 kilograms and has three-point belts for two children.", ""}, {"The city pays 30 percent of the price, up to 1,000 euros.", "Apply before buying!"}} {
		if err := s.mark(ids[i], owner, m[0], m[1]); err != nil {
			return err
		}
	}
	if _, _, err := s.saveTabs(w, owner, "Cargo bike for the family", ts[:3]); err != nil {
		return err
	}
	if _, _, err := s.saveTabs(w, owner, "Garden, spring", []tab{{"https://garden.example.org/raised-beds", "Raised beds from old boards"}, {"https://garden.example.org/seed-calendar", "Seed calendar for cold regions"}}); err != nil {
		return err
	}
	if err := a.DB.QueryRow("INSERT INTO blocked(workspace_id,created_by,created_at,host,reason) VALUES(?,?,?,?,?) RETURNING id", ws, owner, platform.Now(), "bank.example.com", "Accounts and statements stay private").Scan(new(int64)); err != nil {
		return err
	}
	q := func(title string, ago int64, pages []int64, pairs ...string) error {
		id, err := a.DB.Insert("questions", Row{"workspace_id": ws, "user_id": owner, "title": title, "created_at": platform.Now() - ago, "updated_at": platform.Now() - ago})
		for i, p := range pages {
			if err == nil {
				_, err = a.DB.Exec("INSERT INTO question_pages(question_id,page_id,n) VALUES(?,?,?)", id, p, i+1)
			}
		}
		ps, _ := a.DB.All("SELECT * FROM pages WHERE workspace_id=?", ws)
		for i := 0; i+1 < len(pairs) && err == nil; i += 2 {
			if _, err = a.DB.Insert("lines", Row{"question_id": id, "role": "you", "text": pairs[i], "created_at": platform.Now() - ago}); err == nil {
				_, err = a.DB.Insert("lines", Row{"question_id": id, "role": "casement", "text": pairs[i+1], "sources": pack(s.hits(ordered(ps, pages), pairs[i], 1)), "engine": "sample", "created_at": platform.Now() - ago})
			}
		}
		return err
	}
	if err := q("Seed calendar", 3*86400, ids[3:4], "When can the beans go outside?", "After the last frost, which the page puts **between 10 and 20 May** for cold regions [1]. Sow them two centimetres deep once the soil has 12 degrees [1]."); err != nil {
		return err
	}
	return q("Which bike fits two children and a hill?", 240, ids[:3], "Which bike fits two children and a steep hill, and what does it cost us in the end?",
		"The **Lark 2** fits best. Its box carries two children with three-point belts and up to 100 kilograms [2], and in the long test it was the only one that climbed the 12 percent hill without a pause [1].\n\n| | Lark 2 |\n| --- | --- |\n| Price | 4,890 euros [2] |\n| City grant | up to 1,000 euros [3] |\n| You pay | **3,890 euros** |\n\nApply for the grant **before you buy**, because later applications are refused [3]. In winter the test measured a range of 61 kilometres [1].")
}

var samples = [][3]string{
	{"https://wheelreview.example.com/long-test/family-cargo-bikes", "Three family cargo bikes after 2,000 kilometres", `## Three family cargo bikes after 2,000 kilometres

We rode three electric cargo bikes with two children, shopping and a lot of rain. The test ran from September to March in a hilly city.

## The hill

The steepest part of our route has a slope of 12 percent. The Lark 2 was the only bike that climbed it without a pause when the box was full. The Mule overheated twice, and the Tern needed help from the rider.

## Range

The makers promise between 80 and 110 kilometres. In summer the Lark 2 reached 84 kilometres. In winter the range fell to 61 kilometres with two children and a full box. The Mule managed 48 kilometres in winter.

## Repairs

The Lark 2 needed new brake pads after 1,400 kilometres, for 38 euros. The Mule lost a spoke. The Tern had no faults at all.

## Our verdict

For hills and two children, take the Lark 2. For flat cities the Tern is lighter, quieter and 900 euros cheaper.`},
	{"https://larkbikes.example.com/lark-2", "Lark 2: technical data and price", `## Lark 2

The Lark 2 is an electric cargo bike with a low box at the front. It costs 4,890 euros with rain cover and lights.

## Technical data

- Motor with 85 newton metres
- Battery with 725 watt hours, removable
- Weight 47 kilograms
- Length 2.52 metres

## Children and luggage

The box holds 100 kilograms and has three-point belts for two children. A third seat costs 210 euros. Children should be at least nine months old and use a baby shell until they can sit alone.

## Delivery and warranty

Delivery takes five weeks. The frame has a warranty of ten years, motor and battery of two years.`},
	{"https://city.example.org/grants/cargo-bikes", "City grant for cargo bikes", `## City grant for cargo bikes

The city supports families and small businesses that buy a cargo bike. The city pays 30 percent of the price, up to 1,000 euros.

## Who can apply

Everyone who has lived in the city for at least six months and has a child under twelve. Only one grant per household is possible within five years.

## How to apply

Send the form and an offer from a shop before you buy. Applications after the purchase are refused. You receive an answer within four weeks and then have three months to buy the bike.

## Deadline

Applications are open until 30 June, or until the budget of 400,000 euros is used up.`},
	{"https://garden.example.org/seed-calendar", "Seed calendar for cold regions", `## Seed calendar for cold regions

The dates are meant for places above 500 metres.

## Indoors

Tomatoes and peppers start on a bright window sill in the first week of March. Keep the soil at 20 degrees.

## Outside

Peas and spinach can go outside at the end of March. Beans wait until the last frost is over, usually between 10 and 20 May. Sow beans two centimetres deep once the soil has 12 degrees.

## Harvest

Expect the first peas in late June and beans from the end of July.`},
}
