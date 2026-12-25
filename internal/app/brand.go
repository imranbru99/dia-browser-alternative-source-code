// Package app contains the product modules.
package app

import "github.com/imranbru99/dia-browser-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Casement", Tagline: "Ask your open tabs",
	Description: "Casement is a self-hosted companion for the browser you already use. Send pages, highlights and tab sets to your own server, then ask questions across them and get answers that name the tab they come from.",
	Repo:        "https://github.com/imranbru99/dia-browser-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "chat", Title: "Ask several tabs at once", Text: "Choose up to twelve saved pages and ask one question. Every statement carries the number of its tab."},
		{Icon: "bolt", Title: "Skills", Text: "Summarise, compare, list the figures or write your own command. The built-in ones also work without a language model."},
		{Icon: "folder", Title: "Tab sessions", Text: "Save the tabs of a window under a name, close them, and open the whole set again when you need it."},
		{Icon: "book", Title: "Readable copies", Text: "The text of a page without menus and banners. It stays available when the original changes or disappears."},
		{Icon: "file", Title: "Highlights", Text: "Mark a passage in the browser or in the saved copy, add a note, and find it again later."},
		{Icon: "search", Title: "Search what you read", Text: "Full-text search over everything you chose to save, not just over titles and addresses."},
	},
	FAQ: []platform.QA{
		{Q: "Is Casement a browser?", A: "No. It works beside Chrome, Edge, Brave and other browsers of that family through a small extension, and beside any other browser through a bookmark button."},
		{Q: "Does it record my browsing?", A: "No. A page is sent only when you press a button. The extension has no access to pages in the background."},
		{Q: "What can the extension do on my account?", A: "Its key can add pages, highlights and tab sets. It cannot read, change or delete anything. You can remove a key at any time."},
		{Q: "Do I need a language model?", A: "For freely written answers, yes. Connect any endpoint that follows the OpenAI format. Without one, Casement finds matching passages, picks key sentences, compares pages and lists figures."},
		{Q: "Who sees my pages?", A: "Only you, until you share a page or session with your workspace. The person who runs the server can reach the database, and a connected model provider receives the text of the tabs you ask about."},
		{Q: "Is this the Dia browser?", A: "No. It is an independent project with its own code and has no connection to Dia or The Browser Company."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Pane", Blurb: "For your own reading.", Limits: map[string]int64{"questions": 200, "seats": 2, "pages": 300}, Perks: []string{"200 questions a month", "300 saved pages", "2 seats"}},
		{Key: "team", Name: "Window", Blurb: "For people who research together.", Price: 1900, Limits: map[string]int64{"questions": 8000, "seats": 15, "pages": 20000}, Perks: []string{"8,000 questions a month", "20,000 saved pages", "15 seats"}},
		{Key: "org", Name: "Facade", Blurb: "For newsrooms, agencies and faculties.", Price: 9900, Limits: map[string]int64{"questions": -1, "seats": -1, "pages": -1}, Perks: []string{"Unlimited questions", "Unlimited pages", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/pages", Label: "Pages", Icon: "book", Min: "viewer"}, {Href: "/app/sessions", Label: "Sessions", Icon: "folder", Min: "viewer"}, {Href: "/app/marks", Label: "Highlights", Icon: "file", Min: "viewer"}, {Href: "/app/questions", Label: "Questions", Icon: "clock", Min: "viewer"}, {Href: "/app/skills", Label: "Skills", Icon: "bolt", Min: "viewer"}, {Href: "/app/blocked", Label: "Blocked sites", Icon: "shield", Min: "viewer"}, {Href: "/app/connect", Label: "Connect", Icon: "plug", Min: "viewer"},
	},
	Metrics: map[string]string{"questions": "questions"},
	Post: platform.Post{Title: "Close the tabs, keep the pages", Summary: "Why forty open tabs are a poor memory.",
		Body: "An open tab is a promise to read something later. After the first ten, nobody remembers what the promises were.\n\nGo through the row once and ask of each tab whether you would look for it again next month. If yes, keep the page with a highlight on the sentence that mattered. If no, close it. The highlight is the useful part, because it tells you later why the page was worth keeping.\n\nCasement keeps a readable copy, so the page is still there when the site changes. It saves only what you decide to save."},
	About:     []string{"Most of us read ten tabs to answer one question, and remember none of them a week later.", "Casement keeps the few pages you decide to keep, on a server that belongs to you, and leaves your browser alone."},
	DocsIntro: "Save pages from other tools and ask questions across them.",
}
