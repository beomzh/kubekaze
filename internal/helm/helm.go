// Package helm reads the state of Helm releases from the metadata of the
// Secrets Helm keeps for them (type helm.sh/release.v1). Only labels and
// timestamps are looked at: the release body holds the chart values, which can
// contain passwords, and is never fetched.
package helm

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Release is one revision of a Helm release.
type Release struct {
	Namespace string    `json:"namespace"`
	Name      string    `json:"name"`
	Revision  int       `json:"revision"`
	Status    string    `json:"status"`
	Updated   time.Time `json:"updated"`
}

// StuckAfter is how long an operation may stay pending before it counts as stuck.
const StuckAfter = 15 * time.Minute

// Issue is a release that needs attention.
type Issue struct {
	Release  Release
	Critical bool
	Detail   string
}

// FromMetadata converts Secret metadata into releases. Objects without the
// labels Helm sets are ignored.
func FromMetadata(items []metav1.PartialObjectMetadata) []Release {
	var out []Release
	for _, it := range items {
		l := it.Labels
		if l["owner"] != "helm" || l["name"] == "" {
			continue
		}
		rev, err := strconv.Atoi(l["version"])
		if err != nil {
			continue
		}
		out = append(out, Release{Namespace: it.Namespace, Name: l["name"], Revision: rev, Status: l["status"], Updated: it.CreationTimestamp.Time})
	}
	return out
}

type key struct{ ns, name string }

// Latest returns the newest revision of every release and the newest one that
// was deployed (or superseded after being deployed), if any.
func Latest(rs []Release) (latest map[key]Release, good map[key]Release) {
	latest, good = map[key]Release{}, map[key]Release{}
	for _, r := range rs {
		k := key{r.Namespace, r.Name}
		if cur, ok := latest[k]; !ok || r.Revision > cur.Revision {
			latest[k] = r
		}
		if r.Status == "deployed" || r.Status == "superseded" {
			if cur, ok := good[k]; !ok || r.Revision > cur.Revision {
				good[k] = r
			}
		}
	}
	return latest, good
}

// Issues returns the releases whose newest revision failed or is stuck, most
// serious first.
func Issues(rs []Release, now time.Time) []Issue {
	latest, good := Latest(rs)
	var out []Issue
	for k, r := range latest {
		g, hasGood := good[k]
		switch r.Status {
		case "failed":
			// a failed first install serves nothing; a failed upgrade leaves the old revision running
			iss := Issue{Release: r, Critical: !hasGood}
			if hasGood {
				iss.Detail = fmt.Sprintf("revision %d failed, revision %d is still the last good one", r.Revision, g.Revision)
			} else {
				iss.Detail = fmt.Sprintf("revision %d failed and there is no successful revision", r.Revision)
			}
			out = append(out, iss)
		case "pending-install", "pending-upgrade", "pending-rollback", "uninstalling":
			if age := now.Sub(r.Updated); age > StuckAfter {
				out = append(out, Issue{Release: r, Detail: fmt.Sprintf("revision %d has been %s for %s (a helm command was probably interrupted)", r.Revision, r.Status, age.Round(time.Minute))})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Critical != out[j].Critical {
			return out[i].Critical
		}
		a, b := out[i].Release, out[j].Release
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		return a.Name < b.Name
	})
	return out
}

// Pick returns the newest revision of the named release, if it is in rs.
func Pick(rs []Release, ns, name string) (Release, bool) {
	latest, _ := Latest(rs)
	r, ok := latest[key{ns, name}]
	return r, ok
}
