# sample-addon — the reference addon for zaentrum

The smallest thing that plugs into every seam the
[zaentrum](https://github.com/zaentrum/zaentrum) platform exposes. It exists
to be copied: a real addon has more behaviour, but not more *kinds* of
integration than this one.

| Seam | What this addon does | Where |
|---|---|---|
| **UI slot** | Declares one button for chino's `search.empty` slot; the platform creates the row when an admin installs the addon | `internal/api/capability.go` (`ui.slots`) |
| **Hosted console** | A React module the portal mounts in-page, served by this binary; declared with `ui.console` so the platform places a tile | `web/`, `internal/api/api.go` (`/embed/`) |
| **CLI capability** | Declares two commands and a check, so `zae sample hello` exists wherever it runs | `internal/api/capability.go` |
| **Its own API** | One endpoint that asks for no role; one that validates the user's bearer against the instance's issuer. Through the portal's proxy both need a signed-in user | `internal/api/api.go` |
| **Notices** | The console's **Send Me a Notice** tells the signed-in person something; the bell in the portal's header shows it, and so do the apps | `web/src/Console.tsx` (`sendNotice`) |
| **The pass** | Every route under `/api/apps/` takes the pass portal-api signs for a call it makes for what an addon adds to the apps, never a person's token, and checks it | `internal/api/pass.go` |
| **What it adds to the apps** | A group in search, two sections on a title's page, a page with rows, a page with a list and a page for one thing with actions: one of every slot and template, declared in the descriptor of version 2 | `internal/api/contributions.go`, `internal/api/apps.go` |

One document — the capability manifest — declares all of it, in two versions
side by side: `/.well-known/zaentrum-capability.json` (version 1) and
`/.well-known/zaentrum-capability-v2.json` (version 2, the same and what it
adds to the apps). The addon holds
no credentials: an admin adds it in the portal's settings by its in-cluster
address, and the platform pulls the manifest and creates what it declares. Its
one write to the platform is a notice its console posts with the signed-in
person's own bearer, which reaches that person and nobody else.

## Notices

`sendNotice` in the console posts `{addon, title, body, link}` to the portal's
`POST /api/portal/me/notices` with the bearer the shell handed the console: a
notice to the person whose bearer it is, from this addon, with a link back to
the console. The portal's API is what comes before `/apps/` in `apiBase`, and
the addon's key what follows it. The title is at most 80 characters, the body
at most 280, both plain text; the link is a path on the instance.

That is the one way to post a notice without a credential, and why it reaches
nobody else: the body names no person. An addon that tells someone something
later — when their title is ready — posts with its service account instead,
`POST /api/portal/notices {sub, title, body, link?, itemId?}`, where `sub` is
the person's token subject, which its API reads from the bearer it validates
when they call it. The service account is a confidential client named after
the addon, with the `zaentrum-addon` role; the platform docs, *Extend it →
Notices* and *Addon identity*, say how to make one.

The platform-side contracts are documented canonically under
**[Extend it](https://github.com/zaentrum/zaentrum/wiki/extending)** in the
zaentrum docs. This repo shows one honest implementation of each.

## The pass

What an addon adds to the apps — a search group, a section on a title's page,
a page of its own — is read at the addon by the platform's portal-api, for the
person who asks. That call carries no token of the person's: it carries a pass
portal-api signs for that one call, a JSON Web Token, ES256, naming `iss` (the
platform's public origin, then `/api/portal`), `aud` (the addon's key), `sub`
(the person's subject, the one a notice is posted to), `role` (`user` or
`admin`), `iat` and `exp`, 60 seconds apart, and nothing else.

`internal/api/pass.go` checks it, and is what to copy:

1. the signature, ES256 alone, against the JWK Set portal-api answers at
   `/api/portal/pass/keys` (`PORTAL_API_URL`, by default `http://portal-api`,
   the platform's Service), read again when a pass names a key the set doesn't
   hold — after portal-api's key is replaced — at most once in ten seconds,
   and at the latest five minutes after it was read; exactly what the latest
   read answers is kept, so a key portal-api dropped is not trusted, and a
   read that fails is no read;
2. that `aud` is the addon's own key (`ADDON_KEY`): a pass for another addon
   is refused;
3. that `exp` has not passed, give or take five seconds between the clocks;
4. told the platform's address (`PLATFORM_URL`), that `iss` is it followed by
   `/api/portal`.

A refused call is answered `401` with one fixed sentence; why is the addon's
own. A pass's `admin` is the platform's admin role, which a person may hold
in any app they sign in to: decide in your own API what it may do there.

Every route under `/api/apps/` takes a pass and nothing else: the reads and
actions the contributions below name, the pictures, and `GET /api/apps/hello`,
which answers whom the pass names. `pass` is checked by one middleware on the
whole group (`appsRoutes` in `internal/api/apps.go`), so a route added there
can't forget it.

## What it adds to the apps

The descriptor of version 2 declares `extends.chino`, schema 1
(`internal/api/contributions.go`): one contribution to every slot and in
every template the apps draw, so that an app's renderer is tried against
each, and an addon's author sees each written out. The apps put the addon's
name, as the portal has it for its app, before each title: *Sample addon ·
open titles*.

| Key | Slot | Template | Reads | What it shows |
|---|---|---|---|---|
| `find` | `search.group` | `cards` | `GET /api/apps/search?q=` | **open titles**: the titles whose name holds the words typed; a badge where the person kept one |
| `about` | `title.section` | `facts` | `GET /api/apps/library/{kind}/{tmdb}?id=` | **about this open title**: its year, its kind, a series' episodes, and when the person kept it; nothing, so no section, for a title it doesn't know |
| `more` | `title.section` | `cards` | `GET /api/apps/library/{kind}/{tmdb}/more` | **more open titles**: the others |
| `discover` | `page` (icon `globe`) | `rows` | `GET /api/apps/discover`, and for its second row `GET /api/apps/discover/series` | **discover**: *short films* from the page's own read, *a series* from a read of its own, its badge *6 episodes* |
| `kept` | `page` (icon `list-video`) | `list` | `GET /api/apps/kept` | **kept**: what the person kept, latest first, each row with a status, a time, a progress while its copy is on its way, and **let go** in its menu; its empty sentence where there is none |
| `title` | `detail` | `detail` | `GET /api/apps/titles/{kind}/{id}` | a page for one title: its poster, facts, text, status and progress; **keep**, or **let go**, which asks first and is a danger button; then *more open titles* and, where there are any, *also kept* |

The actions are POSTs: **keep**, `POST /api/apps/kept` with `{"id": 3}`, and
**let go**, `POST /api/apps/kept/{id}/remove`. Each answers the title, whose
name its toast says: *Kept Sintel*.

- **The titles** are the reference demo's open titles: Big Buck Bunny,
  Elephants Dream, Sintel, Tears of Steel, Agent 327: Operation Barbershop,
  HERO and Spring, the Blender open movies, under Creative Commons, and the
  open series Pioneer One. The sentence about each is the sample's own.
- **On a title's page** the sample recognises a library title by its kind and
  its TMDB id, which the page hands over (`title.kind`, `title.tmdb`); a
  title it doesn't know gets an empty answer, and the app leaves the section
  out. The page hands over the catalog's id too (`title.id`): the sample
  keeps it for that person, for an hour from the page's last read, and
  meanwhile a card of that title opens the app's own title page for them
  (`open.item`), where any other card opens the sample's page for it
  (`open.else`). A catalog that is reset gives its titles new ids, which the
  sample can't see, so the hour bounds how long a card can lead to an id
  that is gone.
- **What a person did** — what they kept and the catalog's ids their title
  pages handed over — is kept in memory, by the subject the pass names, for
  that person alone, and a restart forgets it. One replica runs
  ([deploy/](deploy/)).
- **The pictures** are posters the addon draws itself
  (`internal/api/pictures.go`), under `pictures`, `/api/apps/pictures/`:
  PNGs two wide and three high, of a sky, a sun and hills in each title's
  colours. They are the addon's own work, under its licence, MPL-2.0. The
  app fetches them from portal-api, which fetches them here with a pass.
- **The pages' icons** are names of the portal's palette that are lucide
  names too, `globe` and `list-video`: any other name shows the puzzle
  (chapter 19, 19.3.1).
- **Two sections on a title's page** take two of the three places an app
  shows there, across all addons, those of the addons installed first. Where
  another addon needs a place, an admin switches one of the sample's off.
- **Nothing is for admins only**, so a viewer's account, such as the one the
  stores' reviewers use, sees every contribution.

A platform before version 2 never reads the descriptor of version 2: it
reads the one of version 1 beside it, which declares nothing for the apps,
and installs the addon as before.

### A progress, in every state

A list's row and a page for one thing can show how far something on its way
is: a progress (change 19.C21 of chapter 19). The sample declares one on the
row of **kept** and on the page of a title (`progress()` in
`internal/api/contributions.go`). It fetches nothing: keeping a title starts a
copy of it, which the sample plays from the moment it was kept, each title in
one of the states chapter 19 lists (`internal/api/progress.go`). To see them
all, keep these titles on their pages and open **kept**:

| Keep | State | The row's status | The progress the sample answers |
|---|---|---|---|
| Sintel | a share known | on its way | the share, the bytes done of 2.2 GB, 12 MB/s and the seconds left; ready about 3 minutes on |
| Big Buck Bunny | a share not known | on its way | the bytes done and the speed, no share and no total; ready 5 minutes on |
| Elephants Dream | stalled | waiting | 62% of 1.6 GB, no speed and no time left, *waiting for a source* |
| Tears of Steel | failed | failed | 38% of 2.1 GB, *the copy broke off* |
| Pioneer One | a show partly there | on its way | 3 of 6 episodes, one more every 2 minutes; ready 6 minutes on |
| Agent 327, HERO or Spring | nothing on its way | kept | none |

The step is the row's status, in the sample's words (`step`: `COMING`,
`WAITING`, `FAILED`, `READY`), and the progress's state, active, waiting or
failed, is named by the same value. Once a copy is ready the answer has no
`progress`, and the bar goes. Stalled and failed stay as they are, for as long
as one likes to record them. **let go** and **keep** again play a title's copy
from the start. The clock is the one the sample runs on, the same for every
person; what one person kept is theirs alone.

The answer's numbers are bytes, bytes a second and seconds, and a share from
0 to 100; a value the sample doesn't know is missing, never 0. portal-api
passes them on as numbers, and the app writes the value line in the person's
language: "62% · 1.4 of 2.2 GB · 12 MB/s · about 4 minutes left". A portal-api
without 19.C21 drops the progress and shows the rest as before.

## Try it against a running instance

```
$ zae discover --url https://<instance>
sample (addon)
  zae sample hello               say hello (no role needed; the portal asks for a sign-in)
  zae sample echo                echo a JSON body back (requires a signed-in user)
  check: system

$ zae login --url https://<instance>
$ zae sample hello --url https://<instance>
{"hello":"from the sample addon","addon":"sample","version":"…"}
```

Every addon command goes through the portal's proxy, which turns away a
request without a signed-in user's bearer (401, `zae` exit 5). The addon's
console bundle (`/embed/`) and its descriptor (`/.well-known/`) are the only
paths the proxy serves without one.

## What to copy, and what to change

- **`web/vite.embed.config.ts`** *is* the console hosting contract. Copy it
  verbatim; change `name`. Your module must export a **named** `Console`
  taking `{ apiBase, token, onUnauthorized }` (see `web/src/Console.tsx`).
  React and react-dom are shared with the shell at `^18.3.0`.
- **`internal/api/capability.go`** — declare only real routes;
  `capability_test.go` walks the router and fails the build on drift. Keep
  that test. Ten curated commands beat eighty generated ones. Serve version 1
  beside version 2 for as long as older platforms run your addon.
- **`internal/api/contributions.go`** — what your addon adds to the apps, as
  data. `show` maps your own API's answer onto a template: answer in your own
  words and let the descriptor say how they are shown. A declared text is
  held to its field's limit as it is written, placeholders and all: where
  the words are longer, as *6 episodes* in a badge of 12, the answer carries
  them. `contributions_9_test.go` calls every read with a pass and checks
  each answers what its template names.
- **`ui` in the manifest** — the app's title and icon, whether it has a
  console, and its slot rows. Slot URLs are portal-relative; the platform
  absolutises them on install. `capability_test.go` checks the section is
  installable (a declared console is actually in the binary, every row has a
  slot and a label).
- **`deploy/`** — the install unit. One value is yours (`OIDC_ISSUER`);
  everything else is generic. No Secret.

The console uses plain CSS on purpose: a reference should not hand you a
design-system dependency. [acquire](https://github.com/laedeli/acquire) is
the full-size example with the platform's design system.

## Develop

```sh
go run .                          # API + descriptor on :8080 (no console yet)
cd web && npm install && npm run dev   # console standalone, proxies /api → :8080
cd web && npm run build && go build .  # bake the console into the binary
```

`go test ./...` covers route-reality for the descriptor, the public surface,
that the manifest's `ui` section is installable, the pass's check, and what
the addon adds to the apps: every call it declares takes the pass, every read
answers what its template names, and the section has every slot and template
within the limits of schema 1; and each title kept plays its state of a
progress at the time the test sets (`progress_19c21_test.go`).

## Honest status

| | |
|---|---|
| Slot button, console, descriptor, open + authenticated endpoints | ✅ |
| Install from the portal's settings (app, tile, slot row created by the platform) | ✅ — one action, no identity, removable by key |
| A notice to the signed-in person, from the console | ✅ — with their own bearer, to them only |
| A notice to someone else, or later | not here — it takes a service account, which this addon does not hold |
| The pass checked on a read for the apps | ✅ — on every route under `/api/apps/` |
| What it adds to the apps: a group in search, two sections on a title's page, two pages and a page for one thing | ✅ declared and served — portal-api reads it from the first release after `v0.6.5`; no app draws it yet |
| A progress on the list's row and the title's page, in every state chapter 19 lists | ✅ declared and served — portal-api takes it from its first release with 19.C21; no app draws it yet |
| Events on the bus | none — this addon emits nothing, and its descriptor says so |

## License

[MPL-2.0](./LICENSE), like the platform.
