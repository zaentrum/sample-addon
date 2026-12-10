package api

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-jose/go-jose/v4"
)

// appsEnv is the sample with a stand-in for portal-api's keys, and passes of
// it for whom a test names.
type appsEnv struct {
	t   *testing.T
	s   *Server
	h   http.Handler
	key *ecdsa.PrivateKey
	now time.Time
}

func newAppsEnv(t *testing.T) *appsEnv {
	t.Helper()
	p := newPortal(t)
	s := New(Config{AddonKey: "sample", PortalAPIURL: p.srv.URL})
	now := time.Unix(1_800_000_000, 0)
	s.pass.now = func() time.Time { return now }
	return &appsEnv{t: t, s: s, h: s.Handler(), key: p.keys[0], now: now}
}

// passFor is a pass for the sample, naming sub.
func (e *appsEnv) passFor(sub string) string {
	return passOf(e.t, e.key, kid(e.key), jose.ES256, claimsAt(e.now, map[string]any{"sub": sub}))
}

// call makes a call portal-api would make, with bearer ("" for none).
func (e *appsEnv) call(method, target, bearer, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

// read is a read for sub, decoded as portal-api decodes it.
func (e *appsEnv) read(sub, target string) any {
	e.t.Helper()
	rec := e.call(http.MethodGet, target, e.passFor(sub), "")
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET %s: %d %s", target, rec.Code, rec.Body)
	}
	dec := json.NewDecoder(rec.Body)
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		e.t.Fatalf("GET %s answered no JSON: %v", target, err)
	}
	return v
}

// at is the value at a dotted path, as a contribution's show names one.
func at(v any, path string) any {
	if path == "" {
		return v
	}
	for _, name := range strings.Split(path, ".") {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = obj[name]
	}
	return v
}

// filledPath is a declared path, its values given in the words a slot or a
// card gives them: mapped as their values say, a path's placeholder filled,
// a query's value added.
func filledPath(path string, params []appsValue, given map[string]string) string {
	q := url.Values{}
	for _, p := range params {
		v, ok := given[p.Name]
		if !ok {
			continue
		}
		if sent, mapped := p.Values[v]; mapped {
			v = sent
		}
		if p.In == "query" {
			q.Set(p.Name, v)
			continue
		}
		path = strings.ReplaceAll(path, "{"+p.Name+"}", url.PathEscape(v))
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return path
}

// handed is what each slot hands over in the tests: the words "s", and the
// library's Sintel, a movie of TMDB id 45745, by a catalog id of its own.
var handed = map[string]string{"search.words": "s", "title.kind": "movie", "title.tmdb": "45745", "title.id": "lib-sintel"}

// givenFor are the values a contribution's read is given: from what its slot
// hands over, or, for a page for one thing, from a card that opens Sintel's.
func givenFor(c contribution) map[string]string {
	out := map[string]string{}
	for _, p := range c.Params {
		if p.From != "" {
			out[p.Name] = handed[p.From]
		}
	}
	if c.Slot == "detail" {
		out["kind"], out["id"] = "movie", "3"
	}
	return out
}

// declaredCalls are the calls the section declares, filled: every read, a
// row's read, every action's call, and a picture.
func declaredCalls() (calls []struct{ method, path, body string }) {
	add := func(method, path, body string) {
		calls = append(calls, struct{ method, path, body string }{method, path, body})
	}
	for _, c := range appsSectionDoc().Contributions {
		if c.Read != nil {
			add(http.MethodGet, filledPath(c.Read.Path, c.Params, givenFor(c)), "")
		}
		for _, r := range c.Show.Rows {
			if r.Read != nil {
				add(http.MethodGet, r.Read.Path, "")
			}
		}
		actions := c.Show.Actions
		if c.Show.Row != nil {
			actions = append(actions, c.Show.Row.Actions...)
		}
		for _, a := range actions {
			body := ""
			if a.Call.Body != nil {
				body = `{"id": 3}`
			}
			add(a.Call.Method, filledPath(a.Call.Path, a.Params, map[string]string{"id": "3"}), body)
		}
	}
	add(http.MethodGet, picturesPath+"sintel.png", "")
	return calls
}

// sample-addon #9: the descriptor of version 2 is served at its own path,
// beside the one of version 1, which is served as it always was — no
// capabilityVersion, no extends — for an older platform. Both declare the
// same commands, checks and ui.
func TestIssue9TheDescriptorOfVersion2IsServedBesideVersion1(t *testing.T) {
	e := newAppsEnv(t)
	get := func(path string) map[string]any {
		rec := e.call(http.MethodGet, path, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		var d map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	v1, v2 := get("/.well-known/zaentrum-capability.json"), get("/.well-known/zaentrum-capability-v2.json")
	if _, ok := v1["capabilityVersion"]; ok {
		t.Errorf("the descriptor of version 1 names a version: %v", v1["capabilityVersion"])
	}
	if _, ok := v1["extends"]; ok {
		t.Error("the descriptor of version 1 declares extends, which only version 2 has")
	}
	if v2["capabilityVersion"] != float64(2) || v2["service"] != "sample" || v2["kind"] != "addon" {
		t.Errorf("the descriptor of version 2 names itself %v %v %v", v2["capabilityVersion"], v2["service"], v2["kind"])
	}
	if chino, _ := at(v2, "extends.chino").(map[string]any); chino == nil || chino["schema"] != float64(1) || chino["pictures"] != picturesPath {
		t.Errorf("extends.chino is %v", at(v2, "extends"))
	}
	for _, part := range []string{"commands", "checks", "topics", "ui"} {
		a, _ := json.Marshal(v1[part])
		b, _ := json.Marshal(v2[part])
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between the versions:\n%s\n%s", part, a, b)
		}
	}
}

// sample-addon #9: the sample is what an app's renderer is tried against, so
// it adds one of every slot and template schema 1 has, within the limits of
// schema 1 (chapter 19, 19.3.5) — portal-api holds the section to them at
// install, and this keeps a later change from leaving one. It holds the
// section to part of portal-api's rules only: the slots' templates, the
// counts, the texts' lengths and what an open names. Key shapes, value names,
// the apps' own words and the rest are portal-api's, and are tried with its
// own code by hand (AGENTS.md).
func TestIssue9TheSectionHasEverySlotAndTemplateWithinItsLimits(t *testing.T) {
	sec := appsSectionDoc()
	if sec.Schema != 1 || sec.Pictures != picturesPath {
		t.Fatalf("schema %d, pictures %q", sec.Schema, sec.Pictures)
	}
	has := map[string]bool{}
	bySlot := map[string]int{}
	keys := map[string]bool{}
	details := map[string]contribution{}
	for _, c := range sec.Contributions {
		has[c.Slot+" "+c.Show.Template] = true
		bySlot[c.Slot]++
		if keys[c.Key] {
			t.Errorf("two contributions have the key %q", c.Key)
		}
		keys[c.Key] = true
		if c.Slot == "detail" {
			details[c.Key] = c
		}
	}
	for _, want := range []string{"search.group cards", "title.section facts", "title.section cards", "page rows", "page list", "detail detail"} {
		if !has[want] {
			t.Errorf("no contribution to %s", want)
		}
	}
	for slot, most := range map[string]int{"search.group": 1, "title.section": 2, "page": 2, "detail": 4} {
		if bySlot[slot] > most {
			t.Errorf("%d contributions to %s, and %d at the most", bySlot[slot], slot, most)
		}
	}
	if n := len(sec.Contributions); n > 9 {
		t.Errorf("%d contributions, and 9 at the most", n)
	}

	long := func(what, s string, most int) {
		if n := utf8.RuneCountInString(s); n > most {
			t.Errorf("%s %q has %d characters, and %d at the most", what, s, n, most)
		}
	}
	words := func(what string, m map[string]string, most int) {
		for _, w := range m {
			long(what, w, most)
		}
	}
	// A declared text is held to its field's limit as it is written,
	// placeholders and all.
	status := func(s *appsStatus) {
		if s != nil {
			long("a status", s.Text, 24)
			words("a status", s.Values, 24)
		}
	}
	facts := func(fs []appsFact, most int) {
		if len(fs) > 6 {
			t.Errorf("%d facts, and 6 at the most", len(fs))
		}
		for _, f := range fs {
			long("a fact's label", f.Label, 24)
			long("a fact's text", f.Text, most)
			words("a fact's text", f.Values, most)
		}
	}
	var opens []*appsOpen
	card := func(c *appsCard) {
		if c == nil {
			return
		}
		long("a card's title", c.Title, 80)
		long("a card's line", c.Line, 40)
		if c.Badge != nil {
			long("a badge", c.Badge.Text, 12)
			words("a badge", c.Badge.Values, 12)
		}
		opens = append(opens, c.Open)
	}
	actions := func(as []appsAction) {
		if len(as) > 3 {
			t.Errorf("%d actions, and 3 at the most", len(as))
		}
		for _, a := range as {
			long("an action's label", a.Label, 24)
			if a.Confirm != nil {
				long("a question", a.Confirm.Text, 200)
			}
			if a.Done != nil {
				long("a toast", a.Done.Toast, 120)
			}
			if a.Call.Method != http.MethodPost {
				t.Errorf("the action %q calls with %s: an action is a POST", a.Key, a.Call.Method)
			}
		}
	}
	for _, c := range sec.Contributions {
		long("a title", c.Title, 40)
		if c.Slot != "detail" && strings.TrimSpace(c.Title) == "" {
			t.Errorf("%q goes to %s and has no title", c.Key, c.Slot)
		}
		s := c.Show
		long("an empty", s.Empty, 120)
		if len(s.Rows) > 6 || len(s.Sections) > 4 {
			t.Errorf("%q: %d rows, %d sections", c.Key, len(s.Rows), len(s.Sections))
		}
		if s.Template == "detail" {
			long("a page's title", s.Title, 120)
			long("a page's text", s.Text, 600)
			facts(s.Facts, 40)
		} else {
			facts(s.Facts, 80)
		}
		card(s.Card)
		for _, r := range s.Rows {
			long("a row's title", r.Title, 40)
			card(r.Card)
		}
		for _, g := range s.Sections {
			long("a section's title", g.Title, 40)
			card(g.Card)
		}
		if s.Row != nil {
			long("a row's title", s.Row.Title, 80)
			long("a row's line", s.Row.Line, 40)
			long("a row's note", s.Row.Note, 80)
			opens = append(opens, s.Row.Open)
			actions(s.Row.Actions)
			status(s.Row.Status)
		}
		status(s.Status)
		actions(s.Actions)
	}
	// Every open names a page for one thing of the sample, with every value
	// it takes.
	for _, o := range opens {
		for ; o != nil; o = o.Else {
			if o.Key == "" {
				continue
			}
			d, ok := details[o.Key]
			if !ok {
				t.Errorf("an open names %q, which is no page for one thing of the sample", o.Key)
				continue
			}
			for _, p := range d.Params {
				if _, ok := o.With[p.Name]; !ok {
					t.Errorf("an open of %q leaves out %q", o.Key, p.Name)
				}
			}
		}
	}
}

// sample-addon #9: every call the section declares — each read, a row's
// read, each action's call and a picture — is a route of the sample, and
// takes a pass of this addon's and nothing else, as /api/apps/hello does: no
// pass, a pass for another addon, a token of another kind are refused, 401.
func TestIssue9EveryCallTheSectionDeclaresTakesThePass(t *testing.T) {
	e := newAppsEnv(t)
	other := passOf(t, e.key, kid(e.key), jose.ES256, claimsAt(e.now, map[string]any{"aud": "requests"}))
	for _, c := range declaredCalls() {
		if !strings.HasPrefix(c.path, "/api/apps/") {
			t.Errorf("%s %s is not under /api/apps/, where every route takes the pass", c.method, c.path)
		}
		for name, bearer := range map[string]string{"no pass": "", "another addon's": other, "not a pass": "not-a-token"} {
			if rec := e.call(c.method, c.path, bearer, c.body); rec.Code != http.StatusUnauthorized ||
				strings.TrimSpace(rec.Body.String()) != passRefused {
				t.Errorf("%s %s with %s: %d %s", c.method, c.path, name, rec.Code, rec.Body)
			}
		}
		if rec := e.call(c.method, c.path, e.passFor("user-mia"), c.body); rec.Code != http.StatusOK {
			t.Errorf("%s %s with a pass: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

// inText is a place in a declared text where a value goes.
var inText = regexp.MustCompile(`\{([^{}|]+)(?:\|[^{}]*)?\}`)

// optional are the values a title has only where it is so: what the person
// kept and when, and the catalog's id of a title whose page handed it over.
var optional = map[string]bool{"state": true, "keptAt": true, "libraryId": true}

// texts are the declared texts of a card.
func (c *appsCard) texts() []string {
	out := []string{c.Title, c.Line, c.Picture}
	if c.Badge != nil {
		out = append(out, c.Badge.Text)
	}
	for o := c.Open; o != nil; o = o.Else {
		out = append(out, o.Item)
		for _, w := range o.With {
			out = append(out, w)
		}
	}
	return out
}

// sample-addon #9: each read answers what its template needs: the rows where
// items says, something in them, and in every row a value for every place a
// declared text names, but for those a title has only where it is so; every
// picture a path under the section's pictures, served as a PNG two wide and
// three high, of 2 MiB at the most. A page with rows has both: one from the
// page's read, one from a read of its own.
func TestIssue9EachReadAnswersWhatItsTemplateNeeds(t *testing.T) {
	e := newAppsEnv(t)
	pictures := map[string]bool{}
	rowsHold := func(where string, rows any, texts []string) {
		list, ok := rows.([]any)
		if !ok || len(list) == 0 {
			t.Errorf("%s: no rows, or none in them: %v", where, rows)
			return
		}
		for _, row := range list {
			for _, text := range texts {
				for _, m := range inText.FindAllStringSubmatch(text, -1) {
					if v := at(row, m[1]); v == nil && !optional[m[1]] {
						t.Errorf("%s: a row has no %q: %v", where, m[1], row)
					}
				}
			}
			if p, ok := at(row, "poster").(string); ok {
				pictures[p] = true
			}
		}
	}
	for _, c := range appsSectionDoc().Contributions {
		var answer any
		if c.Read != nil {
			answer = e.read("user-mia", filledPath(c.Read.Path, c.Params, givenFor(c)))
		}
		s := c.Show
		switch s.Template {
		case "cards":
			rowsHold(c.Key, at(answer, s.Items), s.Card.texts())
		case "list":
			// A person who kept nothing is answered an empty list, and the
			// app says the page's empty sentence; with a title kept, the list
			// has a row of it.
			if list, _ := at(answer, s.Items).([]any); list == nil || len(list) != 0 {
				t.Errorf("%s: a person who kept nothing is answered %v", c.Key, answer)
			}
			if rec := e.call(http.MethodPost, "/api/apps/kept", e.passFor("user-kim"), `{"id": 8}`); rec.Code != http.StatusOK {
				t.Fatalf("keep: %d", rec.Code)
			}
			row := []string{s.Row.Title, s.Row.Line, s.Row.Picture, s.Row.Note, s.Row.Status.Text, s.Row.Time}
			for _, a := range s.Row.Actions {
				for _, w := range a.With {
					row = append(row, w)
				}
			}
			kept := e.read("user-kim", filledPath(c.Read.Path, nil, nil))
			rowsHold(c.Key, at(kept, s.Items), row)
			if list, _ := at(kept, s.Items).([]any); len(list) != 1 || at(list[0], "keptAt") == nil || at(list[0], "state") != "KEPT" {
				t.Errorf("%s: what Kim kept: %v", c.Key, kept)
			}
		case "rows":
			for _, r := range s.Rows {
				v := answer
				if r.Read != nil {
					v = e.read("user-mia", r.Read.Path)
				}
				rowsHold(c.Key+" · "+r.Title, at(v, r.Items), r.Card.texts())
			}
		case "facts":
			for _, f := range s.Facts {
				for _, m := range inText.FindAllStringSubmatch(f.Text+f.Time, -1) {
					when := f.When == nil || (len(f.When.Is) > 0 && slices.Contains(f.When.Is, at(answer, f.When.Path)))
					if at(answer, m[1]) == nil && !optional[m[1]] && when {
						t.Errorf("%s: the fact %q has no %q: %v", c.Key, f.Label, m[1], answer)
					}
				}
			}
		case "detail":
			for _, text := range []string{s.Title, s.Picture, s.Text} {
				for _, m := range inText.FindAllStringSubmatch(text, -1) {
					if at(answer, m[1]) == nil {
						t.Errorf("%s: no %q: %v", c.Key, m[1], answer)
					}
				}
			}
			pictures[at(answer, "poster").(string)] = true
			rowsHold(c.Key+" · "+s.Sections[0].Title, at(answer, s.Sections[0].Items), s.Sections[0].Card.texts())
			if a := at(answer, "canKeep"); a != true {
				t.Errorf("%s: a title nobody kept offers no keep: %v", c.Key, a)
			}
		}
	}
	if len(pictures) != len(openTitles) {
		t.Errorf("the reads name %d pictures, and there are %d titles", len(pictures), len(openTitles))
	}
	for p := range pictures {
		if !strings.HasPrefix(p, picturesPath) {
			t.Errorf("the picture %q is no path under %q", p, picturesPath)
			continue
		}
		rec := e.call(http.MethodGet, p, e.passFor("user-mia"), "")
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.Len() > 2<<20 {
			t.Errorf("%s: %d %s, %d bytes", p, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
			continue
		}
		img, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if b := img.Bounds(); b.Dx()*3 != b.Dy()*2 {
			t.Errorf("%s is %dx%d, and a poster is two wide and three high", p, b.Dx(), b.Dy())
		}
	}
	if rec := e.call(http.MethodGet, picturesPath+"another.png", e.passFor("user-mia"), ""); rec.Code != http.StatusNotFound {
		t.Errorf("a picture the sample has none of: %d", rec.Code)
	}
}

// sample-addon #9: the action keep keeps a title for the person the pass
// names, and let go lets it go. What the person kept shows in what they are
// answered next — a badge, a status, a fact with its time, a row of the list
// with its action — and in nobody else's. A title the sample doesn't know is
// refused.
func TestIssue9KeepAndLetGoAreThePersonsOwn(t *testing.T) {
	e := newAppsEnv(t)
	mia := e.passFor("user-mia")
	if rec := e.call(http.MethodPost, "/api/apps/kept", mia, `{"id": 3}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"Sintel"`) {
		t.Fatalf("keep: %d %s", rec.Code, rec.Body)
	}
	kept, _ := at(e.read("user-mia", "/api/apps/kept"), "titles").([]any)
	if len(kept) != 1 || at(kept[0], "title") != "Sintel" || at(kept[0], "state") != "KEPT" {
		t.Fatalf("what Mia kept: %v", kept)
	}
	if _, err := time.Parse(time.RFC3339, at(kept[0], "keptAt").(string)); err != nil {
		t.Errorf("keptAt: %v", err)
	}
	page := e.read("user-mia", "/api/apps/titles/movie/3")
	if at(page, "state") != "KEPT" || at(page, "canKeep") != false {
		t.Errorf("Sintel's page, kept: %v %v", at(page, "state"), at(page, "canKeep"))
	}
	if facts := e.read("user-mia", "/api/apps/library/movie/45745"); at(facts, "keptAt") == nil {
		t.Errorf("the section says nothing of when: %v", facts)
	}
	found, _ := at(e.read("user-mia", "/api/apps/search?q=sin"), "titles").([]any)
	if len(found) != 1 || at(found[0], "state") != "KEPT" {
		t.Errorf("a search, kept: %v", found)
	}
	if others, _ := at(e.read("user-ben", "/api/apps/kept"), "titles").([]any); len(others) != 0 {
		t.Errorf("Ben is answered what Mia kept: %v", others)
	}

	if rec := e.call(http.MethodPost, "/api/apps/kept/3/remove", mia, ""); rec.Code != http.StatusOK {
		t.Errorf("let go: %d %s", rec.Code, rec.Body)
	}
	if kept, _ := at(e.read("user-mia", "/api/apps/kept"), "titles").([]any); len(kept) != 0 {
		t.Errorf("after let go: %v", kept)
	}
	for _, c := range []struct{ path, body string }{{"/api/apps/kept", `{"id": 99}`}, {"/api/apps/kept/99/remove", ""}} {
		if rec := e.call(http.MethodPost, c.path, mia, c.body); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s %s: %d", c.path, c.body, rec.Code)
		}
	}
	for _, body := range []string{`not json`, `{"id": 3} {"id": 4}`, `{"id": 3} trailing`, `{"id": "3"}`} {
		if rec := e.call(http.MethodPost, "/api/apps/kept", mia, body); rec.Code != http.StatusBadRequest {
			t.Errorf("the body %s: %d", body, rec.Code)
		}
	}
	// A number is written as portal-api writes one: no sign, no leading zero.
	for _, p := range []string{"/api/apps/titles/tv/3", "/api/apps/titles/movie/8", "/api/apps/titles/movie/99", "/api/apps/titles/movie/three",
		"/api/apps/titles/movie/+3", "/api/apps/titles/movie/03", "/api/apps/titles/movie/-1"} {
		if rec := e.call(http.MethodGet, p, mia, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d", p, rec.Code)
		}
	}
	for _, p := range []string{"/api/apps/kept/+3/remove", "/api/apps/kept/03/remove"} {
		if rec := e.call(http.MethodPost, p, mia, ""); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s: %d", p, rec.Code)
		}
	}
	// Words are 200 characters at the most, as portal-api hands them over.
	for n, want := range map[int]int{200: http.StatusOK, 201: http.StatusBadRequest} {
		if rec := e.call(http.MethodGet, "/api/apps/search?q="+strings.Repeat("%C3%A9", n), mia, ""); rec.Code != want {
			t.Errorf("%d characters of words: %d", n, rec.Code)
		}
	}
}

// sample-addon #9: on a library title's page the sample says what it knows
// of the title, found by the kind and the TMDB id the page hands over; of a
// title it doesn't know it says nothing, and the section is left out. The
// catalog's id the page hands over is kept for that person alone: a card of
// that title opens the app's own title page for them, and the sample's page
// for anyone else.
func TestIssue9ATitlesPageSaysWhatTheSampleKnows(t *testing.T) {
	e := newAppsEnv(t)
	if v := e.read("user-mia", "/api/apps/library/movie/1"); len(v.(map[string]any)) != 0 {
		t.Errorf("a title the sample doesn't know: %v", v)
	}
	if v := e.read("user-mia", "/api/apps/library/series/45745"); len(v.(map[string]any)) != 0 {
		t.Errorf("Sintel's id, as a series: %v", v)
	}
	if v := e.read("user-mia", "/api/apps/library/movie/+45745"); len(v.(map[string]any)) != 0 {
		t.Errorf("Sintel's id with a sign: %v", v)
	}
	if v := e.read("user-mia", "/api/apps/library/series/33050"); at(v, "title") != "Pioneer One" || at(v, "episodes") == nil {
		t.Errorf("Pioneer One: %v", v)
	}
	more, _ := at(e.read("user-mia", "/api/apps/library/movie/45745/more"), "titles").([]any)
	if len(more) != len(openTitles)-1 || slices.ContainsFunc(more, func(r any) bool { return at(r, "title") == "Sintel" }) {
		t.Errorf("more on Sintel's page: %d titles", len(more))
	}

	if v := e.read("user-mia", "/api/apps/library/movie/45745?id=lib-sintel"); at(v, "title") != "Sintel" || at(v, "year") == nil {
		t.Fatalf("Sintel: %v", v)
	}
	for sub, want := range map[string]any{"user-mia": "lib-sintel", "user-ben": nil} {
		found, _ := at(e.read(sub, "/api/apps/search?q=sintel"), "titles").([]any)
		if len(found) != 1 || at(found[0], "libraryId") != want {
			t.Errorf("%s finds %v", sub, found)
		}
	}
}

// sample-addon #9, after the review: a catalog's id a title's page handed
// over is kept for an hour, and each read of that page keeps it again. A
// reset catalog gives its titles new ids, which the sample can't see; once
// the old id lapses, a card of the title opens the sample's own page again,
// as it does before any page handed one over. An id the sample doesn't keep
// drops the one it kept.
func TestIssue9ACatalogIDAPageHandedOverLapsesAfterAnHour(t *testing.T) {
	e := newAppsEnv(t)
	clock := e.now
	e.s.people.now = func() time.Time { return clock }
	handed := func() any {
		t.Helper()
		found, _ := at(e.read("user-mia", "/api/apps/search?q=sintel"), "titles").([]any)
		if len(found) != 1 {
			t.Fatalf("a search for Sintel: %v", found)
		}
		return at(found[0], "libraryId")
	}

	e.read("user-mia", "/api/apps/library/movie/45745?id=lib-sintel")
	clock = clock.Add(59 * time.Minute)
	if id := handed(); id != "lib-sintel" {
		t.Fatalf("59 minutes on: %v", id)
	}
	e.read("user-mia", "/api/apps/library/movie/45745?id=lib-sintel")
	clock = clock.Add(59 * time.Minute)
	if id := handed(); id != "lib-sintel" {
		t.Errorf("59 minutes after the page was read again: %v", id)
	}
	clock = clock.Add(time.Minute)
	if id := handed(); id != nil {
		t.Errorf("an hour after the page was read last: %v", id)
	}
	// Without the id the card opens what its open names otherwise: the
	// sample's own page for one title.
	if o := appsSectionDoc().Contributions[0].Show.Card.Open; o == nil || o.Item != "{libraryId}" || o.Else == nil || o.Else.Key != "title" {
		t.Errorf("a card opens %+v", o)
	}

	e.read("user-mia", "/api/apps/library/movie/45745?id=lib-sintel-2")
	if id := handed(); id != "lib-sintel-2" {
		t.Errorf("after the catalog's reset: %v", id)
	}
	for _, id := range []string{"%1B%5B31m", "lib%E2%80%AEsintel", "lib+sintel", strings.Repeat("a", 65), ""} {
		e.read("user-mia", "/api/apps/library/movie/45745?id=lib-sintel")
		if v := e.read("user-mia", "/api/apps/library/movie/45745?id="+id); at(v, "libraryId") != nil {
			t.Errorf("the id %q is kept: %v", id, at(v, "libraryId"))
		}
		if got := handed(); got != nil {
			t.Errorf("after the id %q, the one before stays: %v", id, got)
		}
	}
}

// sample-addon #9, after the review: a read keeps nothing for a person the
// sample keeps nothing for — only a keep, and a title's page that hands an id
// over, do — and past the most people it keeps, the one seen longest ago is
// forgotten, whatever they kept.
func TestIssue9AReadKeepsNobodyAndTheLongestUnseenIsForgotten(t *testing.T) {
	e := newAppsEnv(t)
	e.s.people.most = 2
	for _, p := range []string{"/api/apps/search?q=sin", "/api/apps/library/movie/45745", "/api/apps/library/movie/45745/more",
		"/api/apps/discover", "/api/apps/discover/series", "/api/apps/kept", "/api/apps/titles/movie/3"} {
		e.read("user-kim", p)
	}
	if rec := e.call(http.MethodPost, "/api/apps/kept/3/remove", e.passFor("user-kim"), ""); rec.Code != http.StatusOK {
		t.Errorf("let go of what nobody kept: %d", rec.Code)
	}
	if n := len(e.s.people.all); n != 0 {
		t.Fatalf("reads keep %d people", n)
	}

	keep := func(sub string, id int) {
		t.Helper()
		if rec := e.call(http.MethodPost, "/api/apps/kept", e.passFor(sub), `{"id": `+strconv.Itoa(id)+`}`); rec.Code != http.StatusOK {
			t.Fatalf("%s keeps %d: %d", sub, id, rec.Code)
		}
	}
	kept := func(sub string) int {
		t.Helper()
		titles, _ := at(e.read(sub, "/api/apps/kept"), "titles").([]any)
		return len(titles)
	}
	keep("user-mia", 3)
	keep("user-ben", 1)
	kept("user-mia") // Mia is seen after Ben
	keep("user-kim", 2)
	if n := len(e.s.people.all); n != 2 {
		t.Errorf("%d people kept, and 2 at the most", n)
	}
	if kept("user-ben") != 0 || kept("user-mia") != 1 || kept("user-kim") != 1 {
		t.Errorf("Ben, seen longest ago, is not the one forgotten: Ben %d, Mia %d, Kim %d", kept("user-ben"), kept("user-mia"), kept("user-kim"))
	}
}

// sample-addon #9, after the review: a page's icon is a name of the portal's
// palette (chapter 19, 19.3.1) — any other name shows the puzzle — and the
// sample uses one that is also a lucide name, so it shows under either
// reading. The palette is copied from zaentrum-portal, src/lib/icons.tsx: the
// keys of MAP, which ICON_CHOICES offers (main at 9dbabd6); its glyph:
// names are the platform's own marks.
func TestIssue9APagesIconIsANameOfThePortalsPalette(t *testing.T) {
	palette := []string{
		"library", "radar", "download", "tv", "music", "clapperboard", "settings", "layout-grid", "server", "boxes",
		"globe", "wrench", "file-text", "image", "list-video", "users", "gauge", "database", "puzzle",
	}
	for _, c := range appsSectionDoc().Contributions {
		switch {
		case c.Slot == "page" && !slices.Contains(palette, c.Icon):
			t.Errorf("the page %s has the icon %q, no name of the portal's palette", c.Key, c.Icon)
		case c.Slot == "page" && c.Icon == "puzzle":
			t.Errorf("the page %s has the puzzle, the icon of an addon that names none", c.Key)
		case c.Slot != "page" && c.Icon != "":
			t.Errorf("%s, a %s, has an icon: only a page shows one", c.Key, c.Slot)
		}
	}
}
