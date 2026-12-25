package app

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/imranbru99/dia-browser-alternative-source-code/extension"
	"github.com/imranbru99/dia-browser-alternative-source-code/internal/platform"
)

const keyMark = "csm_"

// clipRoutes registers what the browser extension calls. A connection key opens nothing else.
func (s *service) clipRoutes() {
	db := s.a.DB
	s.clip("check", func(ws, user Row, _ clipping) (Row, error) {
		return Row{"name": user.S("name"), "workspace": ws.S("name")}, nil
	})
	s.clip("page", func(ws, user Row, in clipping) (Row, error) {
		id, again, err := s.save(ws, user.I("id"), in.URL, in.Title, in.Text)
		if err == nil && strings.TrimSpace(in.Selection) != "" {
			err = s.mark(id, user.I("id"), in.Selection, "")
		}
		return Row{"page": id, "updated": again}, err
	})
	s.clip("session", func(ws, user Row, in clipping) (Row, error) {
		id, n, err := s.saveTabs(ws, user.I("id"), in.Name, in.Tabs)
		return Row{"session": id, "tabs": n}, err
	})

	s.a.Member("GET /app/connect", "viewer", func(c *ctx) error { return s.connect(c, "") })
	s.a.Member("POST /app/connect", "viewer", func(c *ctx) error {
		if db.Int("SELECT COUNT(*) FROM connections WHERE user_id=? AND workspace_id=?", c.UID(), c.WSID()) >= 20 {
			return platform.UserError("You have 20 connections. Remove one that you no longer use.")
		}
		name := platform.Trunc(60, c.F("name"))
		if name == "" {
			name = "My browser"
		}
		key := keyMark + platform.Token(24)
		if _, err := db.Insert("connections", Row{"workspace_id": c.WSID(), "user_id": c.UID(), "name": name, "hash": platform.Hash(key), "created_at": platform.Now()}); err != nil {
			return err
		}
		c.Audit("connection.create", name)
		return s.connect(c, key)
	})
	s.a.Member("POST /app/connect/{id}/remove", "viewer", func(c *ctx) error {
		n, err := db.Changed("DELETE FROM connections WHERE id=? AND user_id=? AND workspace_id=?", c.ID("id"), c.UID(), c.WSID())
		if err != nil {
			return err
		}
		if n == 0 {
			return platform.ErrNotFound
		}
		c.Audit("connection.remove", c.R.PathValue("id"))
		return c.Go("/app/connect", "Connection removed. Its key no longer works.")
	})
	s.a.Public("GET /extension.zip", func(c *ctx) error {
		c.W.Header().Set("Content-Type", "application/zip")
		c.W.Header().Set("Content-Disposition", `attachment; filename="casement-extension.zip"`)
		z := zip.NewWriter(c.W)
		if err := fs.WalkDir(extension.FS, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := extension.FS.ReadFile(p)
			if err != nil {
				return err
			}
			w, err := z.Create("casement-extension/" + p)
			if err == nil {
				_, err = w.Write(b)
			}
			return err
		}); err != nil {
			return err
		}
		return z.Close()
	})
}

func (s *service) connect(c *ctx, key string) error {
	rs, err := s.a.DB.All("SELECT id,name,last_used,created_at FROM connections WHERE user_id=? AND workspace_id=? ORDER BY id DESC", c.UID(), c.WSID())
	if err != nil {
		return err
	}
	if key != "" {
		c.W.Header().Set("Cache-Control", "no-store")
	}
	return c.Render("connect", Row{"Title": "Connect your browser", "Connections": rs, "NewKey": key, "Bookmark": template.URL(bookmark(s.a.Cfg.BaseURL)), "Base": s.a.Cfg.BaseURL})
}

type clipping struct {
	URL, Title, Text, Selection, Name string
	Tabs                              []tab
}

// clip registers one call for connection keys.
func (s *service) clip(name string, h func(ws, user Row, in clipping) (Row, error)) {
	s.a.Mux.HandleFunc("POST /api/v1/clip/"+name, func(w http.ResponseWriter, r *http.Request) {
		say := func(code int, v Row) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(v)
		}
		db := s.a.DB
		var k, ws, user Row
		if key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && strings.HasPrefix(key, keyMark) {
			k, _ = db.One("SELECT * FROM connections WHERE hash=?", platform.Hash(key))
		}
		if k != nil { // the person must still belong to the workspace
			user, _ = db.One("SELECT u.* FROM users u JOIN members m ON m.user_id=u.id WHERE u.id=? AND m.workspace_id=? AND u.status='active'", k.I("user_id"), k.I("workspace_id"))
			ws, _ = db.One("SELECT * FROM workspaces WHERE id=?", k.I("workspace_id"))
		}
		if user == nil || ws == nil {
			say(401, Row{"error": "This connection key is not valid. Create a new one under Connect."})
			return
		}
		if ws.S("status") != "active" {
			say(403, Row{"error": "This workspace is suspended."})
			return
		}
		if !s.a.Allow("clip:"+k.S("id"), 60, time.Minute) {
			say(429, Row{"error": "Too many pages at once. Wait a minute."})
			return
		}
		var in clipping
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			say(400, Row{"error": "The page could not be read. It may be larger than 6 MB."})
			return
		}
		_, _ = db.Run("UPDATE connections SET last_used=? WHERE id=?", platform.Now(), k.I("id"))
		out, err := h(ws, user, in)
		var ue platform.UserError
		switch {
		case errors.As(err, &ue):
			say(422, Row{"error": ue.Error()})
		case err != nil:
			slog.Error("clip", "err", err)
			say(500, Row{"error": "Something went wrong on the server."})
		default:
			say(200, out)
		}
	})
}

// bookmark is the button for browsers without the extension. It opens a form in the app and hands
// it the text of the page. Nothing is stored before the person presses Save there.
func bookmark(base string) string {
	b, _ := json.Marshal(base)
	return `javascript:(()=>{const b=` + string(b) + `,o=new URL(b).origin,w=open(b+'/app/add#'+new URLSearchParams({url:location.href,title:document.title,selection:String(getSelection()).slice(0,5000)}),'_blank');const f=e=>{if(e.source===w&&e.origin===o&&e.data==='casement-ready'){removeEventListener('message',f);w.postMessage({casement:document.documentElement.outerHTML.slice(0,2500000)},o)}};addEventListener('message',f)})()`
}
