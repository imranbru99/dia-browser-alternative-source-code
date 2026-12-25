package app

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/imranbru99/dia-browser-alternative-source-code/extension"
)

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{"https://WWW.Example.com/a?utm_source=x&id=2#part": "https://www.example.com/a?id=2", "http://me:pw@a.org/": "http://a.org/", "javascript:alert(1)": "", "file:///etc/passwd": "", "chrome://settings": "", "https://": ""} {
		if got, _, _ := Address(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if _, h, _ := Address("https://www.example.com:8080/"); h != "example.com" {
		t.Error(h)
	}
}

func TestReadable(t *testing.T) {
	title, s := Readable(`<title> A  page </title><body><nav>Menu</nav><main><h1>Head &amp; more</h1><p>One <b>two</b><br>three</p><ul><li>x</li><li>y</li></ul><script>bad()</script><div hidden>no</div><p style="color:red; DISPLAY : none">no</p><table><tr><td>a</td><td>b</td></tr></table></main><footer>foot</footer>`)
	if title != "A page" || s != "## Head & more\n\nOne two\n\nthree\n\n- x\n\n- y\n\na b" {
		t.Errorf("%q %q", title, s)
	}
}

func TestCopyIsSafe(t *testing.T) {
	tag := regexp.MustCompile(`</?([a-z0-9]+)`)
	for _, s := range []string{`<script>alert(1)</script>`, `# <img src=x onerror=1>`, `- "><svg onload=1>`, `a <b>b</b> & c`} {
		h := string(Copy(s, []Row{{"id": int64(4), "text": `<b>b</b> &`}, {"id": int64(5), "text": "script"}}))
		for _, m := range tag.FindAllStringSubmatch(h, -1) {
			if !strings.Contains("|p|h2|li|ul|mark|", "|"+m[1]+"|") {
				t.Errorf("%q made <%s>", s, m[1])
			}
		}
	}
	if h := string(Copy("one two three\n\ntwo", []Row{{"id": int64(9), "text": "two three\n\ntwo"}})); h != `<p>one <mark data-mark="9">two three</mark></p><p><mark data-mark="9">two</mark></p>` {
		t.Error(h)
	}
}

func TestRichIsSafe(t *testing.T) {
	for _, s := range []string{`<script>x</script>`, `[x](javascript:alert(1))`, `[x](https://a.b/"onmouseover="x)`, "`<img>`"} {
		h := string(Rich(s, 3))
		if strings.Contains(h, "<script") || strings.Contains(h, "<img") || strings.Contains(h, `href="javascript`) || strings.Contains(h, `"onmouse`) {
			t.Error(h)
		}
	}
}

func TestSentences(t *testing.T) {
	ss := Sentences("# No\nThe bridge opened on 3. April and it is long, e.g. for ships. It cost 20 million! Good")
	if len(ss) != 2 || !strings.HasSuffix(ss[0], "ships.") {
		t.Errorf("%q", ss)
	}
}

func TestPassages(t *testing.T) {
	n := 0
	for _, p := range Passages(strings.Repeat("ü", 3000) + "\n\n" + strings.Repeat("Word here. ", 400)) {
		if len(p) > 1200 {
			t.Error(len(p))
		}
		n += strings.Count(p, "ü")
	}
	if n != 3000 {
		t.Error("lost text", n)
	}
}

func TestExtensionManifest(t *testing.T) {
	b, err := extension.FS.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Version     int      `json:"manifest_version"`
		Permissions []string `json:"permissions"`
		Hosts       []string `json:"host_permissions"`
		Icons       map[string]string
		Action      struct {
			Popup string `json:"default_popup"`
		}
		Options struct{ Page string } `json:"options_ui"`
		Scripts []any                 `json:"content_scripts"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != 3 || strings.Join(m.Permissions, ",") != "activeTab,scripting,storage" || len(m.Hosts) > 0 || len(m.Scripts) > 0 {
		t.Error("the extension asks for more than it needs")
	}
	files := []string{m.Action.Popup, m.Options.Page, "popup.js", "options.js", "api.js", "extract.js", "style.css"}
	for _, i := range m.Icons {
		files = append(files, i)
	}
	for _, f := range files {
		if _, err := extension.FS.ReadFile(f); err != nil {
			t.Error(err)
		}
	}
}
