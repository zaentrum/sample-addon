package api

// What the addon adds to the apps people watch in: the section extends.chino
// of its descriptor of version 2 (chapter 19 of the specification, 19.3;
// "Extending the apps" in the platform docs). It is data. Each contribution
// names a slot, the place an app draws it; the values the slot hands over
// for it; a read at this addon, a route of apps.go; and how the answer is
// shown, in one of the templates the apps draw. portal-api holds the section
// to the rules and limits of schema 1 at install, an admin approves what it
// adds, and portal-api makes the reads and actions it declares, with a pass,
// for the person who asks.
//
// The sample adds one of every kind schema 1 has, so that an app's renderer
// is tried against each and an addon's author sees each written out:
//
//	find      search.group   cards   the titles whose name holds the words typed
//	about     title.section  facts   what the sample knows of a library title
//	more      title.section  cards   the sample's other titles
//	discover  page           rows    two rows: films from the page's read, a series from its own
//	kept      page           list    what the person kept, with an action in each row's menu,
//	                                 and a progress while its copy is on its way
//	title     detail         detail  one title, with the actions keep and let go, and the
//	                                 same progress
//
// Every word here is the addon's own and the apps show it as written:
// headings, badges, statuses, labels, questions and toasts.

type appsSection struct {
	Schema        int            `json:"schema"`
	Pictures      string         `json:"pictures,omitempty"`
	Contributions []contribution `json:"contributions"`
}

type contribution struct {
	Key    string      `json:"key"`
	Slot   string      `json:"slot"`
	Title  string      `json:"title,omitempty"`
	Icon   string      `json:"icon,omitempty"`
	Role   string      `json:"role,omitempty"`
	Params []appsValue `json:"params,omitempty"`
	Read   *appsRead   `json:"read,omitempty"`
	Show   appsShow    `json:"show"`
	Ord    int         `json:"ord,omitempty"`
}

// appsValue is a value a read or an action takes: from what the slot hands
// over, or from the card or the row that opened a page.
type appsValue struct {
	Name   string            `json:"name"`
	In     string            `json:"in,omitempty"`
	Type   string            `json:"type,omitempty"`
	From   string            `json:"from,omitempty"`
	Values map[string]string `json:"values,omitempty"`
}

type appsRead struct {
	Path string `json:"path"`
}

// appsShow maps a read's answer onto a template's fields. A template has the
// fields 19.6 gives it; the others are left empty.
type appsShow struct {
	Template string           `json:"template"`
	Items    string           `json:"items,omitempty"`
	When     *appsWhen        `json:"when,omitempty"`
	Card     *appsCard        `json:"card,omitempty"`
	Facts    []appsFact       `json:"facts,omitempty"`
	Rows     []appsRow        `json:"rows,omitempty"`
	Row      *appsItem        `json:"row,omitempty"`
	Empty    string           `json:"empty,omitempty"`
	Title    string           `json:"title,omitempty"`
	Picture  string           `json:"picture,omitempty"`
	Text     string           `json:"text,omitempty"`
	Status   *appsStatus      `json:"status,omitempty"`
	Progress *appsProgress    `json:"progress,omitempty"`
	Actions  []appsAction     `json:"actions,omitempty"`
	Sections []appsCardsGroup `json:"sections,omitempty"`
}

type appsWhen struct {
	Path string `json:"path"`
	Is   []any  `json:"is,omitempty"`
	Set  *bool  `json:"set,omitempty"`
}

type appsCard struct {
	Title   string     `json:"title,omitempty"`
	Line    string     `json:"line,omitempty"`
	Picture string     `json:"picture,omitempty"`
	Badge   *appsBadge `json:"badge,omitempty"`
	Open    *appsOpen  `json:"open,omitempty"`
}

type appsBadge struct {
	Text   string            `json:"text"`
	Values map[string]string `json:"values,omitempty"`
	Tones  map[string]string `json:"tones,omitempty"`
}

type appsStatus struct {
	Text   string            `json:"text"`
	Values map[string]string `json:"values,omitempty"`
	States map[string]string `json:"states,omitempty"`
}

type appsFact struct {
	Label  string            `json:"label"`
	Text   string            `json:"text,omitempty"`
	Time   string            `json:"time,omitempty"`
	Values map[string]string `json:"values,omitempty"`
	When   *appsWhen         `json:"when,omitempty"`
}

type appsRow struct {
	Title string    `json:"title"`
	Read  *appsRead `json:"read,omitempty"`
	Items string    `json:"items,omitempty"`
	Card  *appsCard `json:"card"`
}

type appsItem struct {
	Title    string        `json:"title"`
	Line     string        `json:"line,omitempty"`
	Picture  string        `json:"picture,omitempty"`
	Note     string        `json:"note,omitempty"`
	Status   *appsStatus   `json:"status,omitempty"`
	Time     string        `json:"time,omitempty"`
	Progress *appsProgress `json:"progress,omitempty"`
	Open     *appsOpen     `json:"open,omitempty"`
	Actions  []appsAction  `json:"actions,omitempty"`
}

// appsProgress is how far something on its way is, on a list's row or a page
// for one thing (19.C21): the paths in the answer to its numbers, the
// addon's words after them, its state and where it shows.
type appsProgress struct {
	Share    string             `json:"share,omitempty"`
	Done     string             `json:"done,omitempty"`
	Total    string             `json:"total,omitempty"`
	Episodes *appsEpisodes      `json:"episodes,omitempty"`
	Speed    string             `json:"speed,omitempty"`
	Left     string             `json:"left,omitempty"`
	Text     string             `json:"text,omitempty"`
	State    *appsProgressState `json:"state,omitempty"`
	When     *appsWhen          `json:"when,omitempty"`
}

type appsEpisodes struct {
	Done string `json:"done"`
	Of   string `json:"of"`
}

type appsProgressState struct {
	Text   string            `json:"text"`
	States map[string]string `json:"states"`
}

// appsCardsGroup is a section of cards on a page for one thing.
type appsCardsGroup struct {
	Title string    `json:"title"`
	Items string    `json:"items"`
	When  *appsWhen `json:"when,omitempty"`
	Card  *appsCard `json:"card"`
}

// appsOpen is what a card or a row opens: a library title by the catalog's
// id, else a page for one thing of this addon with every value it takes.
type appsOpen struct {
	Key  string            `json:"key,omitempty"`
	With map[string]string `json:"with,omitempty"`
	Item string            `json:"item,omitempty"`
	Else *appsOpen         `json:"else,omitempty"`
}

type appsAction struct {
	Key     string            `json:"key"`
	Label   string            `json:"label"`
	When    *appsWhen         `json:"when,omitempty"`
	Danger  bool              `json:"danger,omitempty"`
	Params  []appsValue       `json:"params"`
	With    map[string]string `json:"with"`
	Call    appsCall          `json:"call"`
	Confirm *appsConfirm      `json:"confirm,omitempty"`
	Done    *appsDone         `json:"done,omitempty"`
}

type appsCall struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Body   map[string]any `json:"body,omitempty"`
}

type appsConfirm struct {
	Text string `json:"text"`
}

type appsDone struct {
	Toast string `json:"toast"`
}

// appsSectionDoc is extends.chino as the sample declares it.
//
// A page's icon is a name of the portal's palette, which is also a lucide
// name (chapter 19, 19.3.1): any other name shows the puzzle. Neither is a
// mark the apps use for something of their own — a bookmark is the
// watchlist's.
func appsSectionDoc() *appsSection {
	// A card of a title opens the app's own title page where the library
	// holds it and its page handed the catalog's id to the sample, and the
	// sample's page for it otherwise.
	opens := func() *appsOpen {
		return &appsOpen{Item: "{libraryId}",
			Else: &appsOpen{Key: "title", With: map[string]string{"kind": "{kind}", "id": "{id}"}}}
	}
	// A title the person kept says so: in a badge on its card. Its page and
	// its row say where its copy stands, and how far it is while it is on its
	// way (progress.go): every state of a progress chapter 19 lists.
	card := func() *appsCard {
		return &appsCard{Title: "{title}", Line: "{year}", Picture: "{poster}",
			Badge: &appsBadge{Text: "{state}", Values: map[string]string{"KEPT": "kept"}, Tones: map[string]string{"KEPT": "green"}},
			Open:  opens()}
	}
	kept := func() *appsStatus {
		return &appsStatus{Text: "{step}",
			Values: map[string]string{stepComing: "on its way", stepWaiting: "waiting", stepFailed: "failed", stepReady: "kept"},
			States: map[string]string{stepComing: "information", stepWaiting: "warning", stepFailed: "error", stepReady: "success"}}
	}
	yes := true
	progress := func() *appsProgress {
		return &appsProgress{Share: "progress.share", Done: "progress.done", Total: "progress.total",
			Episodes: &appsEpisodes{Done: "progress.episodes", Of: "progress.of"},
			Speed:    "progress.speed", Left: "progress.left", Text: "{progress.words}",
			State: &appsProgressState{Text: "{step}",
				States: map[string]string{stepComing: "active", stepWaiting: "waiting", stepFailed: "failed"}},
			When: &appsWhen{Path: "progress", Set: &yes}}
	}
	kind := appsFact{Label: "kind", Text: "{kind}", Values: map[string]string{"movie": "film", "series": "series"}}
	episodes := appsFact{Label: "episodes", Text: "{episodes}", When: &appsWhen{Path: "kind", Is: []any{"series"}}}
	keep := appsAction{Key: "keep", Label: "keep", When: &appsWhen{Path: "canKeep", Is: []any{true}},
		Params: []appsValue{{Name: "id", In: "body", Type: "int"}}, With: map[string]string{"id": "{id}"},
		Call: appsCall{Method: "POST", Path: "/api/apps/kept", Body: map[string]any{"id": "{id}"}},
		Done: &appsDone{Toast: "Kept {title}"}}
	letGo := appsAction{Key: "let-go", Label: "let go", Danger: true, When: &appsWhen{Path: "state", Is: []any{"KEPT"}},
		Params: []appsValue{{Name: "id", In: "path", Type: "int"}}, With: map[string]string{"id": "{id}"},
		Call:    appsCall{Method: "POST", Path: "/api/apps/kept/{id}/remove"},
		Confirm: &appsConfirm{Text: "Let go of {title}? It leaves the titles you kept."},
		Done:    &appsDone{Toast: "Let go of {title}"}}

	return &appsSection{Schema: 1, Pictures: picturesPath, Contributions: []contribution{
		{Key: "find", Slot: "search.group", Title: "open titles",
			Params: []appsValue{{Name: "q", In: "query", From: "search.words"}},
			Read:   &appsRead{Path: "/api/apps/search"},
			Show:   appsShow{Template: "cards", Items: "titles", Card: card()}},
		{Key: "about", Slot: "title.section", Title: "about this open title", Ord: 10,
			Params: []appsValue{
				{Name: "kind", In: "path", From: "title.kind"},
				{Name: "tmdb", In: "path", Type: "int", From: "title.tmdb"},
				{Name: "id", In: "query", From: "title.id"}},
			Read: &appsRead{Path: "/api/apps/library/{kind}/{tmdb}"},
			Show: appsShow{Template: "facts", Facts: []appsFact{
				{Label: "year", Text: "{year}"}, kind, episodes,
				{Label: "kept", Time: "{keptAt}", When: &appsWhen{Path: "keptAt", Set: &yes}}}}},
		{Key: "more", Slot: "title.section", Title: "more open titles", Ord: 20,
			Params: []appsValue{
				{Name: "kind", In: "path", From: "title.kind"},
				{Name: "tmdb", In: "path", Type: "int", From: "title.tmdb"}},
			Read: &appsRead{Path: "/api/apps/library/{kind}/{tmdb}/more"},
			Show: appsShow{Template: "cards", Items: "titles", Card: card()}},
		{Key: "discover", Slot: "page", Title: "discover", Icon: "globe", Ord: 10,
			Read: &appsRead{Path: "/api/apps/discover"},
			Show: appsShow{Template: "rows", Empty: "Nothing to discover yet.", Rows: []appsRow{
				{Title: "short films", Items: "films", Card: card()},
				{Title: "a series", Read: &appsRead{Path: "/api/apps/discover/series"}, Items: "titles",
					Card: &appsCard{Title: "{title}", Line: "{year}", Picture: "{poster}",
						Badge: &appsBadge{Text: "{length}"}, Open: opens()}}}}},
		{Key: "kept", Slot: "page", Title: "kept", Icon: "list-video", Ord: 20,
			Read: &appsRead{Path: "/api/apps/kept"},
			Show: appsShow{Template: "list", Items: "titles", Empty: "Keep a title on its page, and it is listed here.",
				Row: &appsItem{Title: "{title}", Line: "{year}", Picture: "{poster}", Note: "{about}",
					Status: kept(), Time: "{keptAt}", Progress: progress(), Open: opens(), Actions: []appsAction{letGo}}}},
		{Key: "title", Slot: "detail",
			Params: []appsValue{
				{Name: "kind", In: "path", Values: map[string]string{"movie": "movie", "series": "tv"}},
				{Name: "id", In: "path", Type: "int"}},
			Read: &appsRead{Path: "/api/apps/titles/{kind}/{id}"},
			Show: appsShow{Template: "detail", Title: "{title}", Picture: "{poster}",
				Facts: []appsFact{{Label: "year", Text: "{year}"}, kind, episodes},
				Text:  "{about}", Status: kept(), Progress: progress(), Actions: []appsAction{keep, letGo},
				Sections: []appsCardsGroup{
					{Title: "more open titles", Items: "others", Card: card()},
					{Title: "also kept", Items: "alsoKept", When: &appsWhen{Path: "alsoKept", Set: &yes}, Card: card()}}}},
	}}
}
