package resources

import (
	"slices"
	"strings"
	"testing"
)

// testRun builds a finished run from its nodes, "name: status", and its
// links, "from kind to".
func testRun(nodes, links []string) (*dag, map[int64]string) {
	d := &dag{nodes: map[int64]*wfNode{}, own: map[int64]map[string]any{}}
	ids, names := map[string]int64{}, map[int64]string{}
	for i, s := range nodes {
		name, status, _ := strings.Cut(s, ": ")
		id := int64(i + 1)
		n := &wfNode{id: id, ujt: 1, children: map[string][]int64{}, iters: map[int]wfIter{}}
		if items, ok := strings.CutPrefix(status, "loop"); ok {
			n.expanded = true
			for idx, st := range strings.Fields(items) {
				n.items = append(n.items, idx)
				if st != "-" {
					n.iters[idx] = wfIter{job: 100*id + int64(idx), status: st}
				}
			}
			n.settleLoop()
		} else if status == "skipped" {
			n.dnr = true
		} else if status != "-" {
			n.job, n.jobStatus = 100*id, status
		}
		d.nodes[id], ids[name], names[id] = n, id, name
		d.order = append(d.order, id)
	}
	for _, s := range links {
		f := strings.Fields(s)
		from, to := d.nodes[ids[f[0]]], d.nodes[ids[f[2]]]
		from.children[f[1]] = append(from.children[f[1]], to.id)
		to.parents = append(to.parents, from.id)
	}
	return d, names
}

func TestResumePlan(t *testing.T) {
	for name, tc := range map[string]struct {
		nodes, links  []string
		keep, stopped string
		passed        []int64
	}{
		"the step that failed and what follows": {
			nodes: []string{"build: successful", "deploy: failed", "check: skipped"},
			links: []string{"build success deploy", "deploy success check"},
			keep:  "build", stopped: "deploy", passed: []int64{200, 100},
		},
		"another branch that succeeded": {
			nodes: []string{"a: successful", "b: failed", "after-a: successful"},
			links: []string{"a success after-a"},
			keep:  "a after-a", stopped: "b", passed: []int64{200},
		},
		"a failure that its failure path took over": {
			nodes: []string{"deploy: failed", "rollback: successful", "report: failed"},
			links: []string{"deploy failure rollback", "rollback success report"},
			keep:  "deploy rollback", stopped: "report", passed: []int64{300, 200, 100},
		},
		"a failure that an always path took over": {
			nodes: []string{"lint: failed", "build: successful", "deploy: error"},
			links: []string{"lint always build", "build success deploy"},
			keep:  "lint build", stopped: "deploy", passed: []int64{300, 200, 100},
		},
		"a step that ran though one before it failed": {
			nodes: []string{"a: successful", "b: failed", "c: successful"},
			links: []string{"a success c", "b success c"},
			keep:  "a", stopped: "b", passed: []int64{200, 100},
		},
		"a convergence that wasn't reached": {
			nodes: []string{"a: successful", "b: failed", "join: skipped"},
			links: []string{"a success join", "b success join"},
			keep:  "a", stopped: "b", passed: []int64{200, 100},
		},
		"canceled with the workflow, before its failure path": {
			nodes: []string{"a: canceled", "on-fail: -", "later: -"},
			links: []string{"a failure on-fail", "a success later"},
			keep:  "", stopped: "a", passed: []int64{100},
		},
		"canceled alone: its failure path ran": {
			nodes: []string{"a: canceled", "on-fail: failed"},
			links: []string{"a failure on-fail"},
			keep:  "a", stopped: "on-fail", passed: []int64{200, 100},
		},
		"skipped by its condition": {
			nodes: []string{"a: successful", "only-prod: skipped", "b: failed"},
			links: []string{"a success only-prod", "a success b"},
			keep:  "a only-prod", stopped: "b", passed: []int64{300, 100},
		},
		"a loop with a failed item": {
			nodes: []string{"hosts: loop successful failed successful", "after: skipped"},
			links: []string{"hosts success after"},
			keep:  "", stopped: "hosts", passed: []int64{100, 101, 102},
		},
		"a loop canceled before its last items": {
			nodes: []string{"hosts: loop successful canceled - -", "after: -"},
			links: []string{"hosts always after"},
			keep:  "", stopped: "hosts", passed: []int64{100, 101},
		},
		"a loop canceled on its last item": {
			nodes: []string{"hosts: loop successful canceled", "after: -"},
			links: []string{"hosts always after"},
			keep:  "", stopped: "hosts", passed: []int64{100, 101},
		},
		"a loop that succeeded": {
			nodes: []string{"hosts: loop successful successful", "none: loop", "b: failed"},
			links: []string{"hosts success b", "none success b"},
			keep:  "hosts none", stopped: "b", passed: []int64{300, 100, 101},
		},
		"nothing had run": {
			nodes: []string{"a: -", "b: -"},
			links: []string{"a success b"},
		},
		"nothing left to run": {
			nodes: []string{"a: failed", "b: successful"},
			links: []string{"a failure b"},
			keep:  "a b",
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, names := testRun(tc.nodes, tc.links)
			p := d.resume()
			named := func(ids []int64) string {
				var out []string
				for _, id := range ids {
					out = append(out, names[id])
				}
				return strings.Join(out, " ")
			}
			slices.Sort(p.keep)
			if got := named(p.keep); got != tc.keep {
				t.Errorf("keeps %q, want %q", got, tc.keep)
			}
			if got := named(p.stopped); got != tc.stopped {
				t.Errorf("stopped at %q, want %q", got, tc.stopped)
			}
			if !slices.Equal(p.passed, tc.passed) {
				t.Errorf("passed %v, want %v", p.passed, tc.passed)
			}
		})
	}
}

// A resumed loop starts the items that have no job, wherever they are.
func TestLoopWithMissingItems(t *testing.T) {
	d, _ := testRun([]string{"hosts: loop successful - successful"}, nil)
	n := d.nodes[1]
	if n.jobStatus != "running" || d.done() {
		t.Fatalf("a loop with an item to run is %q", n.jobStatus)
	}
	n.iters[1] = wfIter{job: 7, status: "successful"}
	if n.settleLoop(); n.jobStatus != "successful" {
		t.Fatalf("a finished loop is %q", n.jobStatus)
	}
	if got := n.jobIDs(); !slices.Equal(got, []int64{100, 7, 102}) {
		t.Fatalf("jobs in item order: %v", got)
	}
}
