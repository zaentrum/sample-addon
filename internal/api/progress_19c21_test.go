package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// 19.C21: the descriptor of version 2 declares a progress on the sample's
// list's row and on its page for one thing, and nowhere else, naming every
// value a progress has — the share, the size, the episodes, the speed, the
// time left, its own words — with a state of the three a progress has,
// within the limits of schema 1; the row's and the page's status say each
// step of a copy in words.
func TestRC19C21TheSampleDeclaresAProgressOnItsListAndItsPage(t *testing.T) {
	e := newAppsEnv(t)
	rec := e.call(http.MethodGet, "/.well-known/zaentrum-capability-v2.json", "", "")
	var d map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	var on []string
	contributions, _ := at(d, "extends.chino.contributions").([]any)
	for _, c := range contributions {
		key, _ := at(c, "key").(string)
		for _, place := range []string{"show.row", "show"} {
			if p, ok := at(c, place+".progress").(map[string]any); ok {
				on = append(on, key+" "+place)
				status, _ := at(c, place+".status").(map[string]any)
				checkDeclaredProgress(t, key+" "+place, p, status)
			}
		}
	}
	if want := []string{"kept show.row", "title show"}; !reflect.DeepEqual(on, want) {
		t.Errorf("a progress stands on %v, want %v: a list's row and a page for one thing", on, want)
	}
}

// steps are the steps of a copy, as a row and a page give them.
var steps = []string{"COMING", "WAITING", "FAILED", "READY"}

func checkDeclaredProgress(t *testing.T, where string, p, status map[string]any) {
	t.Helper()
	for _, path := range []string{"share", "done", "total", "speed", "left", "episodes.done", "episodes.of"} {
		if v, _ := at(p, path).(string); v == "" || strings.ContainsAny(v, "{} |") {
			t.Errorf("%s: the progress's %s is %q, and it is a path into the answer", where, path, v)
		}
	}
	if text, _ := p["text"].(string); text == "" || utf8.RuneCountInString(text) > 40 {
		t.Errorf("%s: the progress's text is %q: the sample's words, 40 characters at the most", where, text)
	}
	if at(p, "when.path") == nil {
		t.Errorf("%s: the progress says nowhere where it shows", where)
	}
	got := map[any]bool{}
	states, _ := at(p, "state.states").(map[string]any)
	for _, state := range states {
		got[state] = true
	}
	if want := map[any]bool{"active": true, "waiting": true, "failed": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("%s: the progress's states are %v, want each of active, waiting and failed", where, states)
	}
	for _, step := range steps {
		words, _ := at(status, "values."+step).(string)
		if words == "" || utf8.RuneCountInString(words) > 24 || at(status, "states."+step) == nil {
			t.Errorf("%s: the status says nothing of the step %s, or too much: %v", where, step, status)
		}
	}
}

// 19.C21, 19.12: each title a person keeps plays a copy in a state of its
// own, from the time it was kept: a share known that moves and ends, a share
// not known, one that stalls, one that failed, a show partly there, and
// nothing on its way. The list's row and the title's page give the same; a
// copy that is ready has no progress, and a title nobody kept has neither a
// step nor a progress. Letting a title go and keeping it again plays it from
// the start.
func TestRC19C21EachTitleKeptPlaysAStateOfAProgress(t *testing.T) {
	e := newAppsEnv(t)
	start := time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC)
	clock := start
	e.s.people.now = func() time.Time { return clock }
	mia := e.passFor("user-mia")
	for _, title := range openTitles {
		if rec := e.call(http.MethodPost, "/api/apps/kept", mia, `{"id": `+strconv.Itoa(title.ID)+`}`); rec.Code != http.StatusOK {
			t.Fatalf("keep %s: %d %s", title.Title, rec.Code, rec.Body)
		}
	}
	type state struct {
		step     string
		progress map[string]any // nil: none
	}
	coming, waiting, broke := "COMING", "WAITING", "FAILED"
	ready := state{"READY", nil}
	stalled := state{waiting, map[string]any{"share": 62.0, "done": 992e6, "total": 1.6e9, "words": "waiting for a source"}}
	failed := state{broke, map[string]any{"share": 38.0, "done": 798e6, "total": 2.1e9, "words": "the copy broke off"}}
	at60 := map[string]state{
		"Sintel":          {coming, map[string]any{"share": 32.0, "done": 720e6, "total": 2.2e9, "speed": 12e6, "left": 124.0}},
		"Big Buck Bunny":  {coming, map[string]any{"done": 360e6, "speed": 6e6}},
		"Elephants Dream": stalled, "Tears of Steel": failed,
		"Pioneer One":                     {coming, map[string]any{"share": 50.0, "episodes": 3.0, "of": 6.0}},
		"Agent 327: Operation Barbershop": ready, "HERO": ready, "Spring": ready,
	}
	at200 := map[string]state{
		"Sintel": ready, "Big Buck Bunny": {coming, map[string]any{"done": 1.2e9, "speed": 6e6}},
		"Elephants Dream": stalled, "Tears of Steel": failed,
		"Pioneer One":                     {coming, map[string]any{"share": 66.0, "episodes": 4.0, "of": 6.0}},
		"Agent 327: Operation Barbershop": ready, "HERO": ready, "Spring": ready,
	}
	at400 := map[string]state{
		"Sintel": ready, "Big Buck Bunny": ready, "Elephants Dream": stalled, "Tears of Steel": failed,
		"Pioneer One": ready, "Agent 327: Operation Barbershop": ready, "HERO": ready, "Spring": ready,
	}
	check := func(when string, want map[string]state) {
		t.Helper()
		rows, _ := at(e.read("user-mia", "/api/apps/kept"), "titles").([]any)
		if len(rows) != len(openTitles) {
			t.Fatalf("%s: %d rows kept, want %d", when, len(rows), len(openTitles))
		}
		for _, row := range rows {
			title, _ := at(row, "title").(string)
			w, ok := want[title]
			if !ok {
				t.Errorf("%s: a row %q", when, title)
				continue
			}
			p := numbers(at(row, "progress"))
			if at(row, "step") != w.step || !reflect.DeepEqual(p, w.progress) {
				t.Errorf("%s: %s is %v %v, want %v %v", when, title, at(row, "step"), p, w.step, w.progress)
			}
			id := at(row, "id").(json.Number).String()
			kind := map[string]string{"movie": "movie", "series": "tv"}[at(row, "kind").(string)]
			page := e.read("user-mia", "/api/apps/titles/"+kind+"/"+id)
			if pp := numbers(at(page, "progress")); at(page, "step") != w.step || !reflect.DeepEqual(pp, w.progress) {
				t.Errorf("%s: %s's page is %v %v, want %v %v", when, title, at(page, "step"), pp, w.step, w.progress)
			}
		}
	}
	clock = start.Add(60 * time.Second)
	check("a minute on", at60)
	clock = start.Add(200 * time.Second)
	check("200 seconds on", at200)
	clock = start.Add(400 * time.Second)
	check("400 seconds on", at400)

	// Nobody else kept anything, so nothing is on its way for them.
	page := e.read("user-ben", "/api/apps/titles/movie/3")
	if at(page, "step") != nil || at(page, "progress") != nil {
		t.Errorf("Sintel's page, for someone who didn't keep it: %v %v", at(page, "step"), at(page, "progress"))
	}
	// Kept again, a copy plays from the start.
	e.call(http.MethodPost, "/api/apps/kept/3/remove", mia, "")
	e.call(http.MethodPost, "/api/apps/kept", mia, `{"id": 3}`)
	clock = clock.Add(60 * time.Second)
	if p := numbers(at(e.read("user-mia", "/api/apps/titles/movie/3"), "progress")); p["share"] != 32.0 {
		t.Errorf("Sintel kept again, a minute on: %v", p)
	}
}

// numbers is a progress as read, its numbers as float64; nil where there is
// none.
func numbers(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := map[string]any{}
	for k, x := range m {
		if n, isNumber := x.(json.Number); isNumber {
			f, _ := n.Float64()
			out[k] = f
			continue
		}
		out[k] = x
	}
	return out
}
