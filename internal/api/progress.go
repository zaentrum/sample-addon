package api

import (
	"math"
	"time"
)

// What a title the person kept goes through before it is ready, so that an
// app has a progress to draw in each of the states chapter 19 lists (19.C21,
// 19.6 and 19.12). The sample fetches nothing: keeping a title starts a copy
// of it that it plays from the time the title was kept, the same for every
// person, each title in a state of its own:
//
//	Sintel           a share known: 2.2 GB at 12 MB/s, ready about 3 minutes on
//	Big Buck Bunny   a share not known: the bytes done and the speed, ready 5 minutes on
//	Elephants Dream  stalled: waiting at 62%, no speed and no time left
//	Tears of Steel   failed at 38%
//	Pioneer One      a show partly there: 3 of 6 episodes, one more every 2 minutes
//	the others       nothing on its way: ready at once, no progress
//
// Letting a title go and keeping it again plays its copy from the start. A
// copy that is ready has no progress, and its row's status says kept.

// The steps of a copy, as a row and a page give them; the descriptor writes
// each in words, and maps it to a status's state and a progress's.
const (
	stepComing  = "COMING"
	stepWaiting = "WAITING"
	stepFailed  = "FAILED"
	stepReady   = "READY"
)

// copyProgress is a copy's progress as a row and a page give it: a number
// only where the sample knows it, so that one it doesn't know is missing.
type copyProgress struct {
	Share    *float64 `json:"share,omitempty"`
	Done     *int64   `json:"done,omitempty"`
	Total    *int64   `json:"total,omitempty"`
	Episodes *int     `json:"episodes,omitempty"`
	Of       *int     `json:"of,omitempty"`
	Speed    *int64   `json:"speed,omitempty"`
	Left     *int64   `json:"left,omitempty"`
	Words    string   `json:"words,omitempty"`
}

// The copies the sample plays, by title.
const (
	sintelBytes      = 2_200_000_000
	sintelSpeed      = 12_000_000
	bunnySpeed       = 6_000_000
	bunnyFor         = 5 * time.Minute
	dreamBytes       = 1_600_000_000
	dreamShare       = 62
	steelBytes       = 2_100_000_000
	steelShare       = 38
	pioneerFirst     = 3
	pioneerEvery     = 2 * time.Minute
	pioneerEpisodeOf = 6
)

func ptr[T any](v T) *T { return &v }

// copyOf is the step of the copy of t kept at kept, at now, and its
// progress: none once it is ready.
func copyOf(t openTitle, kept, now time.Time) (string, *copyProgress) {
	since := max(now.Sub(kept), 0)
	switch t.slug {
	case "sintel":
		done := int64(since.Seconds() * sintelSpeed)
		if done >= sintelBytes {
			return stepReady, nil
		}
		return stepComing, &copyProgress{
			Share: ptr(math.Floor(float64(done) * 100 / sintelBytes)),
			Done:  ptr(done), Total: ptr(int64(sintelBytes)), Speed: ptr(int64(sintelSpeed)),
			Left: ptr(int64(math.Ceil(float64(sintelBytes-done) / sintelSpeed)))}
	case "big-buck-bunny":
		if since >= bunnyFor {
			return stepReady, nil
		}
		return stepComing, &copyProgress{Done: ptr(int64(since.Seconds() * bunnySpeed)), Speed: ptr(int64(bunnySpeed))}
	case "elephants-dream":
		return stepWaiting, &copyProgress{Share: ptr(float64(dreamShare)),
			Done: ptr(int64(dreamBytes * dreamShare / 100)), Total: ptr(int64(dreamBytes)), Words: "waiting for a source"}
	case "tears-of-steel":
		return stepFailed, &copyProgress{Share: ptr(float64(steelShare)),
			Done: ptr(int64(steelBytes * steelShare / 100)), Total: ptr(int64(steelBytes)), Words: "the copy broke off"}
	case "pioneer-one":
		there := pioneerFirst + int(since/pioneerEvery)
		if there >= pioneerEpisodeOf {
			return stepReady, nil
		}
		return stepComing, &copyProgress{Share: ptr(math.Floor(float64(there) * 100 / pioneerEpisodeOf)),
			Episodes: ptr(there), Of: ptr(pioneerEpisodeOf)}
	}
	return stepReady, nil
}
