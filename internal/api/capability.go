package api

import "net/http"

// The capability descriptor: how this addon extends the zae CLI without zae
// ever compiling in its name. The platform's portal aggregates this document
// from every running service; zae renders what it finds. Install the addon
// and `zae sample hello` exists on that instance; remove it and it is gone.
//
// Contract: capability schema v1 — see the platform docs, "The CLI contract".
// The descriptor of version 2 is served beside it, at its own path: the same
// document, and what the addon adds to the apps (capabilityDocV2).
// Two self-imposed rules a real addon should copy:
//   - every command here must be a REAL route: capability_test.go walks the
//     router and fails the build on drift;
//   - paths are service-relative; the caller reaches them through whatever
//     front door it has (the portal's proxy, from outside).

type capCommand struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	Role    string `json:"role,omitempty"`
}

type capCheck struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// capUI is what the addon contributes to the portal and the product apps.
// The platform reads it when an admin installs the addon in settings and
// creates the app, the tile and the slot rows itself — the addon never
// writes to a registry and needs no identity to appear.
type capUI struct {
	App     capApp    `json:"app"`
	Console bool      `json:"console"`
	Slots   []capSlot `json:"slots"`
}

type capApp struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

// capSlot is one contribution to a product slot. URLs are relative to the
// portal: the addon does not know where it is installed; the platform
// absolutises them at install time.
type capSlot struct {
	Key   string `json:"key"`
	Slot  string `json:"slot"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
	URL   string `json:"url"`
	Ord   int    `json:"ord"`
}

type capability struct {
	// CapabilityVersion is 2 in the descriptor of version 2, and left out of
	// the one of version 1, which names none.
	CapabilityVersion int          `json:"capabilityVersion,omitempty"`
	Service           string       `json:"service"`
	Kind              string       `json:"kind"`
	Version           string       `json:"version,omitempty"`
	Commands          []capCommand `json:"commands"`
	Checks            []capCheck   `json:"checks"`
	Topics            []string     `json:"topics"`
	UI                *capUI       `json:"ui,omitempty"`
	// Extends is what the addon adds to the platform's products, by
	// product: a descriptor of version 2 alone declares it
	// (contributions.go).
	Extends *capExtends `json:"extends,omitempty"`
}

type capExtends struct {
	Chino *appsSection `json:"chino,omitempty"`
}

func (s *Server) capabilityDoc() capability {
	return capability{
		// The service name doubles as the portal app key the proxy uses
		// (/api/portal/apps/<key>/…), so the two must agree — or set
		// "proxyKey" in the descriptor when they cannot.
		Service: s.cfg.AddonKey,
		Kind:    "addon",
		Version: s.cfg.Version,
		Commands: []capCommand{
			{Name: "hello", Summary: "say hello (no role needed; the portal asks for a sign-in)", Method: "GET", Path: "/api/hello"},
			{Name: "echo", Summary: "echo a JSON body back (requires a signed-in user)", Method: "POST", Path: "/api/echo", Role: "user"},
		},
		Checks: []capCheck{
			{Name: "system", Path: "/api/health/system"},
		},
		// No topics: this addon emits no events, and a descriptor must not
		// claim what the service does not do.
		Topics: []string{},
		UI: &capUI{
			App: capApp{
				Title:       "Sample addon",
				Description: "the reference addon — one button, one console, two commands, a notice",
				Icon:        "puzzle",
			},
			// The console is served from this binary at /embed/; the platform
			// hosts it at /portal/app/<service> and places a tile for it.
			Console: true,
			Slots: []capSlot{{
				Key:   "search-hint",
				Slot:  "search.empty",
				Kind:  "link",
				Label: "Try the sample addon",
				Icon:  "puzzle",
				URL:   "/portal/app/" + s.cfg.AddonKey + "?q={q}",
				Ord:   90,
			}},
		},
	}
}

// capabilityDocV2 is the descriptor of version 2: the one of version 1, and
// what the addon adds to the apps. A platform from the first release after
// v0.6.5 reads it at its own path first; an older one never reads it, and
// reads the one of version 1 beside it, which is served as it always was.
// Its commands are version 1's, which version 2 takes as they are.
func (s *Server) capabilityDocV2() capability {
	d := s.capabilityDoc()
	d.CapabilityVersion = 2
	d.Extends = &capExtends{Chino: appsSectionDoc()}
	return d
}

func (s *Server) capability(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.capabilityDoc())
}

func (s *Server) capabilityV2(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.capabilityDocV2())
}
