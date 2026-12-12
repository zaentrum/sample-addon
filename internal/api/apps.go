package api

import (
	"container/list"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
)

// What the addon adds to the apps people watch in is read here: the routes
// its contributions name (contributions.go). portal-api calls each of them
// for one person, with a pass of its own and never that person's token
// (pass.go), maps the answer as the contribution's show says, and hands the
// app the template's fields. So each route answers its own JSON, in its own
// words, and the descriptor says how it is shown.
//
// The titles are the reference demo's open titles: the Blender open movies,
// under Creative Commons, and one open series. The sample knows each by the TMDB
// id the catalog has for it, which is how it recognises one on a title's
// page; the words about each are its own.

// picturesPath is where the addon's pictures lie, the section's pictures.
const picturesPath = "/api/apps/pictures/"

// openTitle is one title the sample knows.
type openTitle struct {
	ID       int
	Kind     string // movie or series, as the catalog names kinds
	Title    string
	Year     int
	TMDB     int // the title's TMDB id, of its kind
	Episodes int // a series'
	About    string
	slug     string // its poster's name
}

// openTitles are the reference demo's open titles. The sample's own ids are
// small whole numbers, which a page for one thing takes as an int.
var openTitles = []openTitle{
	{ID: 1, Kind: "movie", Title: "Big Buck Bunny", Year: 2008, TMDB: 10378, slug: "big-buck-bunny",
		About: "A large and gentle rabbit gets even with three rodents who spoil his day in the forest."},
	{ID: 2, Kind: "movie", Title: "Elephants Dream", Year: 2006, TMDB: 9761, slug: "elephants-dream",
		About: "Two men find their way through an endless machine, and see it in two different ways."},
	{ID: 3, Kind: "movie", Title: "Sintel", Year: 2010, TMDB: 45745, slug: "sintel",
		About: "A young woman searches the land for the baby dragon she once cared for."},
	{ID: 4, Kind: "movie", Title: "Tears of Steel", Year: 2012, TMDB: 133701, slug: "tears-of-steel",
		About: "In a future Amsterdam, a group of scientists tries to save the world from an army of robots."},
	{ID: 5, Kind: "movie", Title: "Agent 327: Operation Barbershop", Year: 2017, TMDB: 457784, slug: "agent-327",
		About: "A secret agent follows a clue to a barbershop, and finds more there than a haircut."},
	{ID: 6, Kind: "movie", Title: "HERO", Year: 2018, TMDB: 615324, slug: "hero",
		About: "A steampunk short, drawn in two dimensions inside a three-dimensional tool."},
	{ID: 7, Kind: "movie", Title: "Spring", Year: 2019, TMDB: 593048, slug: "spring",
		About: "A shepherd girl and her dog face ancient spirits to bring the spring back."},
	{ID: 8, Kind: "series", Title: "Pioneer One", Year: 2010, TMDB: 33050, Episodes: 6, slug: "pioneer-one",
		About: "A capsule falls from the sky, and the young man inside it says he grew up on Mars."},
}

func titleByID(id int) (openTitle, bool) {
	for _, t := range openTitles {
		if t.ID == id {
			return t, true
		}
	}
	return openTitle{}, false
}

func titleByTMDB(kind string, tmdb int) (openTitle, bool) {
	for _, t := range openTitles {
		if t.Kind == kind && t.TMDB == tmdb {
			return t, true
		}
	}
	return openTitle{}, false
}

// titleRow is a title as every read answers it. What the person did with it
// is there only where it is so: a text whose values are all missing is left
// out, and so are a badge, a status and a fact.
type titleRow struct {
	ID       int    `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Year     int    `json:"year"`
	Poster   string `json:"poster"`
	About    string `json:"about"`
	Episodes int    `json:"episodes,omitempty"`
	// Length is a series' length in words, "6 episodes": a badge's text is
	// held to 12 characters as it is declared, so the answer carries the
	// words.
	Length string `json:"length,omitempty"`
	// State is KEPT where the person kept it; keptAt when, in RFC 3339.
	State  string `json:"state,omitempty"`
	KeptAt string `json:"keptAt,omitempty"`
	// Step is where the copy of a kept title stands, and Progress how far it
	// is while it is on its way (progress.go).
	Step     string        `json:"step,omitempty"`
	Progress *copyProgress `json:"progress,omitempty"`
	// CanKeep offers the action keep, where it is not kept yet.
	CanKeep bool `json:"canKeep"`
	// LibraryID is the catalog's id of the title, where the library holds it
	// and its page handed it to the sample for this person: a card of it
	// opens the app's own title page, not the sample's.
	LibraryID string `json:"libraryId,omitempty"`
}

// people is what the sample keeps for each person a pass names, in memory:
// what they kept, and the catalog's ids of the titles whose pages handed
// them over. It is the sample's alone, and a restart forgets it; one replica
// runs (deploy/).
type people struct {
	mu    sync.Mutex
	all   map[string]*list.Element // of *person, by the pass's subject
	order *list.List               // the person seen last at the front
	most  int                      // people kept at the most: maxPeople
	now   func() time.Time
}

type person struct {
	sub     string
	kept    map[int]time.Time
	library map[int]handedID
	// seen is when the call that holds the person began.
	seen time.Time
}

// handedID is a catalog's id a title's page handed over, and when.
type handedID struct {
	id string
	at time.Time
}

// maxPeople bounds what is kept: past it, the person seen longest ago is
// forgotten.
const maxPeople = 10000

// libraryIDLife is how long a catalog's id a title's page handed over is
// kept. Every read of that page keeps it again. A catalog that is reset
// gives its titles new ids, which the sample can't see: the old one lapses
// within the hour, and a card of the title opens the sample's own page
// again until the page hands the new one over.
const libraryIDLife = time.Hour

func newPeople() *people {
	return &people{all: map[string]*list.Element{}, order: list.New(), most: maxPeople, now: time.Now}
}

// with runs f on what is kept for sub, under the lock, after it drops each
// id handed over libraryIDLife ago or longer. Only a call that keeps
// something — a keep, a title's page that hands an id over — makes a person
// kept: a read of someone the sample keeps nothing for runs f on an empty
// person, kept nowhere. Past most people, the person seen longest ago is
// forgotten.
func (p *people) with(sub string, keeps bool, f func(*person)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	e := p.all[sub]
	switch {
	case e != nil:
		p.order.MoveToFront(e)
	case keeps:
		if p.order.Len() >= p.most {
			delete(p.all, p.order.Remove(p.order.Back()).(*person).sub)
		}
		e = p.order.PushFront(&person{sub: sub, kept: map[int]time.Time{}, library: map[int]handedID{}})
		p.all[sub] = e
	default:
		f(&person{sub: sub, seen: now})
		return
	}
	me := e.Value.(*person)
	me.seen = now
	for id, h := range me.library {
		if now.Sub(h.at) >= libraryIDLife {
			delete(me.library, id)
		}
	}
	f(me)
}

// row is a title as sub sees it.
func (me *person) row(t openTitle) titleRow {
	r := titleRow{ID: t.ID, Kind: t.Kind, Title: t.Title, Year: t.Year, Poster: picturesPath + t.slug + ".png",
		About: t.About, Episodes: t.Episodes, CanKeep: true, LibraryID: me.library[t.ID].id}
	if t.Episodes > 0 {
		r.Length = strconv.Itoa(t.Episodes) + " episodes"
	}
	if at, ok := me.kept[t.ID]; ok {
		r.State, r.KeptAt, r.CanKeep = "KEPT", at.UTC().Format(time.RFC3339), false
		r.Step, r.Progress = copyOf(t, at, me.seen)
	}
	return r
}

// rows are the titles keep says, as sub sees them.
func (s *Server) rows(sub string, keep func(openTitle) bool) []titleRow {
	out := []titleRow{}
	s.people.with(sub, false, func(me *person) {
		for _, t := range openTitles {
			if keep(t) {
				out = append(out, me.row(t))
			}
		}
	})
	return out
}

// appsRoutes are the routes a contribution names. Every one takes a pass of
// this addon's and nothing else: a call portal-api makes for the apps
// carries no token of the person's.
func (s *Server) appsRoutes(r chi.Router) {
	r.Use(func(next http.Handler) http.Handler { return s.requirePass(next.ServeHTTP) })
	r.Get("/hello", s.appsHello)
	r.Get("/search", s.appsSearch)
	r.Get("/library/{kind}/{tmdb}", s.appsLibraryTitle)
	r.Get("/library/{kind}/{tmdb}/more", s.appsLibraryMore)
	r.Get("/discover", s.appsDiscover)
	r.Get("/discover/series", s.appsDiscoverSeries)
	r.Get("/kept", s.appsKept)
	r.Get("/titles/{kind}/{id}", s.appsTitle)
	r.Post("/kept", s.appsKeep)
	r.Post("/kept/{id}/remove", s.appsLetGo)
	r.Get("/pictures/{name}", s.appsPicture)
}

// maxWords is how many characters of words a search hands over at the most,
// as portal-api hands them.
const maxWords = 200

// appsSearch is the group in search: the titles whose name holds the words
// typed, as the slot hands them over.
func (s *Server) appsSearch(w http.ResponseWriter, r *http.Request) {
	words := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if utf8.RuneCountInString(words) > maxWords {
		http.Error(w, "the words are 200 characters at the most", http.StatusBadRequest)
		return
	}
	rows := s.rows(passFrom(r.Context()).Subject, func(t openTitle) bool {
		return words != "" && strings.Contains(strings.ToLower(t.Title), words)
	})
	writeJSON(w, http.StatusOK, map[string]any{"titles": rows})
}

// wholeNumber is s as a whole number, written as portal-api writes one: digits
// only, with no sign and no leading zero. false where s is none.
func wholeNumber(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0 && strconv.Itoa(n) == s
}

// catalogID says whether id is a catalog's id the sample keeps: 64
// characters at the most, each of them visible ASCII.
func catalogID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < '!' || id[i] > '~' {
			return false
		}
	}
	return true
}

// libraryTitle is the title of the library a title's page shows, by the kind
// and the TMDB id its page hands over.
func libraryTitle(r *http.Request) (openTitle, bool) {
	tmdb, ok := wholeNumber(chi.URLParam(r, "tmdb"))
	if !ok {
		return openTitle{}, false
	}
	return titleByTMDB(chi.URLParam(r, "kind"), tmdb)
}

// appsLibraryTitle is the section of facts on a library title's page: what
// the sample knows of the title, where it is one of its own, and nothing
// otherwise — a section with nothing in it is left out. The catalog's id the
// page hands over is kept for the person, so that a card of the title opens
// the app's own page for the next hour (libraryIDLife), and each read of the
// page keeps it again. An id the sample doesn't keep, or none, drops the one
// it kept: what the page handed over last is what counts.
func (s *Server) appsLibraryTitle(w http.ResponseWriter, r *http.Request) {
	t, ok := libraryTitle(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	keeps := catalogID(id)
	var row titleRow
	s.people.with(passFrom(r.Context()).Subject, keeps, func(me *person) {
		if keeps {
			me.library[t.ID] = handedID{id: id, at: me.seen}
		} else {
			delete(me.library, t.ID)
		}
		row = me.row(t)
	})
	writeJSON(w, http.StatusOK, row)
}

// appsLibraryMore is the section of cards on a library title's page: the
// sample's other titles.
func (s *Server) appsLibraryMore(w http.ResponseWriter, r *http.Request) {
	this, _ := libraryTitle(r)
	rows := s.rows(passFrom(r.Context()).Subject, func(t openTitle) bool { return t.ID != this.ID })
	writeJSON(w, http.StatusOK, map[string]any{"titles": rows})
}

// appsDiscover is the page with rows: its own read answers the first row,
// the films, newest first; the second row reads a route of its own.
func (s *Server) appsDiscover(w http.ResponseWriter, r *http.Request) {
	rows := s.rows(passFrom(r.Context()).Subject, func(t openTitle) bool { return t.Kind == "movie" })
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Year > rows[j].Year })
	writeJSON(w, http.StatusOK, map[string]any{"films": rows})
}

// appsDiscoverSeries is the page's second row, read on its own.
func (s *Server) appsDiscoverSeries(w http.ResponseWriter, r *http.Request) {
	rows := s.rows(passFrom(r.Context()).Subject, func(t openTitle) bool { return t.Kind == "series" })
	writeJSON(w, http.StatusOK, map[string]any{"titles": rows})
}

// appsKept is the page with a list: what the person kept, the latest first.
func (s *Server) appsKept(w http.ResponseWriter, r *http.Request) {
	rows := []titleRow{}
	s.people.with(passFrom(r.Context()).Subject, false, func(me *person) {
		kept := slices.DeleteFunc(slices.Clone(openTitles), func(t openTitle) bool { _, ok := me.kept[t.ID]; return !ok })
		sort.SliceStable(kept, func(i, j int) bool { return me.kept[kept[i].ID].After(me.kept[kept[j].ID]) })
		for _, t := range kept {
			rows = append(rows, me.row(t))
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"titles": rows})
}

// detailKinds are the kinds of the page for one thing, as its path names
// them: the descriptor maps the kind a card gives onto these.
var detailKinds = map[string]string{"movie": "movie", "tv": "series"}

// appsTitle is the page for one thing: a title, with the sample's other
// titles and what else the person kept.
func (s *Server) appsTitle(w http.ResponseWriter, r *http.Request) {
	id, whole := wholeNumber(chi.URLParam(r, "id"))
	t, ok := titleByID(id)
	if !whole || !ok || detailKinds[chi.URLParam(r, "kind")] != t.Kind {
		http.NotFound(w, r)
		return
	}
	var out struct {
		titleRow
		Others   []titleRow `json:"others"`
		AlsoKept []titleRow `json:"alsoKept"`
	}
	s.people.with(passFrom(r.Context()).Subject, false, func(me *person) {
		out.titleRow = me.row(t)
		out.Others, out.AlsoKept = []titleRow{}, []titleRow{}
		for _, o := range openTitles {
			if o.ID == t.ID {
				continue
			}
			row := me.row(o)
			out.Others = append(out.Others, row)
			if row.State == "KEPT" {
				out.AlsoKept = append(out.AlsoKept, row)
			}
		}
	})
	writeJSON(w, http.StatusOK, out)
}

// appsKeep is the action keep: the body names the title, {"id": 3}, and is
// nothing more.
func (s *Server) appsKeep(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID int `json:"id"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	if err := dec.Decode(&body); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "the body names a title: {\"id\": 3}", http.StatusBadRequest)
		return
	}
	s.keep(w, r, body.ID, true)
}

// appsLetGo is the action let go: the path names the title.
func (s *Server) appsLetGo(w http.ResponseWriter, r *http.Request) {
	id, ok := wholeNumber(chi.URLParam(r, "id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.keep(w, r, id, false)
}

// keep keeps a title for the person the pass names, or lets it go, and
// answers the title: its done sentence names it. A title the sample doesn't
// know is refused, which the app says as "refused".
func (s *Server) keep(w http.ResponseWriter, r *http.Request, id int, keep bool) {
	t, ok := titleByID(id)
	if !ok {
		http.Error(w, "no such title", http.StatusNotFound)
		return
	}
	var row titleRow
	s.people.with(passFrom(r.Context()).Subject, keep, func(me *person) {
		switch _, kept := me.kept[t.ID]; {
		case keep && !kept:
			me.kept[t.ID] = me.seen
		case !keep:
			delete(me.kept, t.ID)
		}
		row = me.row(t)
	})
	writeJSON(w, http.StatusOK, row)
}

// appsPicture serves a title's poster, which the addon makes itself
// (pictures.go). portal-api fetches it with a pass, and hands the app an
// address of its own for it.
func (s *Server) appsPicture(w http.ResponseWriter, r *http.Request) {
	png, ok := poster(chi.URLParam(r, "name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	_, _ = w.Write(png)
}
