package api_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"chronos/internal/api"
	"chronos/internal/config"
	"chronos/internal/service"
)

func containsAll(s string, parts ...string) bool {
	return !slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(s, p) })
}

func TestUniverseLifecycle(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	u, root := c.universe("Original", definition(faction("alpha")))
	if u.FactionCount != 1 || u.TimelineCount != 1 || root.CurrentTick != 0 {
		t.Fatalf("universe = %+v, root = %+v", u, root)
	}

	// Editing the definition re-seeds a root that has no history yet.
	var updated universe
	c.do("PATCH", "/api/v1/universes/"+u.ID, obj{"revision": u.Revision,
		"definition": definition(faction("alpha"), faction("beta"))}, 200, &updated)
	if got := c.snapshot(root.ID, 0); len(got.State.Factions) != 2 {
		t.Fatalf("root was not re-seeded: %+v", got.State)
	}
	c.expectError("PATCH", "/api/v1/universes/"+u.ID, obj{"revision": u.Revision, "name": "stale"}, 409, "revision_conflict")

	// Once it has advanced, its history is untouched by edits.
	c.advance(root.ID, 2)
	before := c.timeline(root.ID).Hash
	c.do("PATCH", "/api/v1/universes/"+u.ID, obj{"definition": definition(faction("gamma"))}, 200, nil)
	if c.timeline(root.ID).Hash != before || len(c.snapshot(root.ID, 0).State.Factions) != 2 {
		t.Fatal("editing the universe rewrote history")
	}
	var second timeline
	c.do("POST", "/api/v1/universes/"+u.ID+"/timelines", obj{"name": "Second root"}, 201, &second)
	if got := c.snapshot(second.ID, 0).State.Factions; len(got) != 1 || got[0].Key != "gamma" {
		t.Fatalf("new root = %+v", got)
	}

	var copied universe
	c.do("POST", "/api/v1/universes/"+u.ID+"/duplicate", nil, 201, &copied)
	if copied.Name != "Original (copy)" || copied.TimelineCount != 2 || copied.ID == u.ID {
		t.Fatalf("copy = %+v", copied)
	}
	for _, tl := range c.timelines(copied.ID) {
		c.verifyReplay(tl.ID)
	}

	c.do("POST", "/api/v1/universes/"+u.ID+"/archive", nil, 200, nil)
	c.expectError("POST", "/api/v1/timelines/"+root.ID+"/simulate", obj{"ticks": 1}, 409, "universe_archived")
	c.expectError("PATCH", "/api/v1/universes/"+u.ID, obj{"name": "x"}, 409, "universe_archived")
	var list struct{ Universes []universe }
	c.do("GET", "/api/v1/universes?archived=true", nil, 200, &list)
	if len(list.Universes) != 1 || list.Universes[0].ID != u.ID {
		t.Fatalf("archived = %+v", list.Universes)
	}
	c.do("POST", "/api/v1/universes/"+u.ID+"/restore", nil, 200, nil)
	c.advance(root.ID, 1)

	c.do("DELETE", "/api/v1/universes/"+u.ID, nil, 204, nil)
	c.expectError("GET", "/api/v1/universes/"+u.ID, nil, 404, "not_found")
	c.expectError("GET", "/api/v1/timelines/"+root.ID, nil, 404, "not_found")
}

func TestExportImport(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	def := definition(faction("alpha"), faction("beta"))
	def["events"] = []obj{{"id": "gift", "name": "Gift", "chanceBp": 5000,
		"trigger": obj{"type": "conditional", "once": false,
			"condition": obj{"field": "materials", "faction": "alpha", "operator": "gt", "value": 0}},
		"effects": []obj{{"type": "stability", "faction": "beta", "delta": 1}}}}
	def["params"] = obj{"productionVarianceBp": 1500}
	u, root := c.universe("Source", def)
	c.advance(root.ID, 12)
	child := c.fork(root.ID, 5, "Branch", obj{"seed": 99})
	c.advance(child.ID, 6)

	status, exported, header := c.request("GET", "/api/v1/universes/"+u.ID+"/export", nil, nil)
	if status != 200 || !strings.Contains(header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("export = %d", status)
	}
	for _, secret := range []string{password, "argon2", "a@example.test", u.ID, root.ID} {
		if strings.Contains(string(exported), secret) {
			t.Fatalf("export leaks %q", secret)
		}
	}

	other := e.register("b@example.test")
	var imported universe
	other.do("POST", "/api/v1/universes/import", exported, 201, &imported)
	copies := other.timelines(imported.ID)
	if len(copies) != 2 || copies[0].Hash != c.timeline(root.ID).Hash || copies[1].Hash != c.timeline(child.ID).Hash {
		t.Fatalf("imported timelines = %+v", copies)
	}
	for _, tl := range copies {
		other.verifyReplay(tl.ID)
	}

	mutate := func(fn func(doc map[string]any)) []byte {
		var doc map[string]any
		if err := json.Unmarshal(exported, &doc); err != nil {
			t.Fatal(err)
		}
		fn(doc)
		data, _ := json.Marshal(doc)
		return data
	}
	tl := func(doc map[string]any, i int) map[string]any { return doc["timelines"].([]any)[i].(map[string]any) }
	invalid := map[string][]byte{
		"malformed":     []byte(`{"format": "chronos.universe",`),
		"unknown field": mutate(func(d map[string]any) { d["exec"] = "rm -rf /" }),
		"wrong version": mutate(func(d map[string]any) { d["formatVersion"] = 2 }),
		"negative value": mutate(func(d map[string]any) {
			f := d["universe"].(map[string]any)["definition"].(map[string]any)["factions"].([]any)[0].(map[string]any)
			f["population"] = -5
		}),
		"cycle":          mutate(func(d map[string]any) { tl(d, 0)["parentRef"] = "t2" }),
		"self parent":    mutate(func(d map[string]any) { tl(d, 1)["parentRef"] = "t2" }),
		"missing parent": mutate(func(d map[string]any) { tl(d, 1)["parentRef"] = "t9" }),
		"bad fork tick":  mutate(func(d map[string]any) { tl(d, 1)["forkTick"] = 500 }),
		"tampered state": mutate(func(d map[string]any) {
			snap := tl(d, 0)["snapshots"].([]any)[7].(map[string]any)
			snap["state"].(map[string]any)["factions"].([]any)[0].(map[string]any)["food"] = 123456
		}),
		"missing snapshot": mutate(func(d map[string]any) {
			tl(d, 0)["snapshots"] = tl(d, 0)["snapshots"].([]any)[:5]
		}),
		"forged event log": mutate(func(d map[string]any) { tl(d, 0)["executions"] = []any{} }),
		"no timelines":     mutate(func(d map[string]any) { d["timelines"] = []any{} }),
	}
	var list struct{ Universes []universe }
	for name, body := range invalid {
		status, data, _ := other.request("POST", "/api/v1/universes/import", body, nil)
		if status != 400 && status != 422 {
			t.Errorf("%s: status %d %s", name, status, data)
		}
	}
	other.do("GET", "/api/v1/universes", nil, 200, &list)
	if len(list.Universes) != 1 {
		t.Fatalf("a rejected import left data behind: %+v", list.Universes)
	}
}

func TestImportSizeLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Limits.MaxImportTicks = 3 })
	e.startWorkers(nil)
	c := e.register("a@example.test")
	u, root := c.universe("U", definition(faction("alpha")))
	c.advance(root.ID, 5)
	c.expectError("GET", "/api/v1/universes/"+u.ID+"/export", nil, 429, "export_too_large")
}

func TestComparison(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	beta := faction("beta")
	beta["materials"], beta["population"] = 0, 0
	u, root := c.universe("U", definition(faction("alpha"), beta))
	c.advance(root.ID, 8)
	child := c.fork(root.ID, 4, "Plague", obj{"events": []obj{{"id": "plague", "name": "Plague",
		"trigger": obj{"type": "scheduled", "tick": 6},
		"effects": []obj{{"type": "population", "faction": "alpha", "delta": -60}}}}})
	c.advance(child.ID, 2)

	type row struct {
		Faction, Metric string
		Values          []*int64
		Absolute        []*int64
		Percent         []*float64
	}
	var result struct {
		Timelines []struct {
			Tick           int64
			ExecutionCount int64
		}
		Metrics     []row
		Divergences []struct {
			FirstDivergentTick *int64
			LineageForkTick    *int64
			CommonAncestorID   *string
			OtherEvents        []struct{ EventID string }
			EventsOnlyOther    []string
		}
	}
	c.do("POST", "/api/v1/compare", obj{"timelineIds": []string{root.ID, child.ID}}, 200, &result)
	if result.Timelines[0].Tick != 8 || result.Timelines[1].Tick != 6 || result.Timelines[1].ExecutionCount != 1 {
		t.Fatalf("timelines = %+v", result.Timelines)
	}
	d := result.Divergences[0]
	if d.FirstDivergentTick == nil || *d.FirstDivergentTick != 6 || *d.LineageForkTick != 4 || *d.CommonAncestorID != root.ID {
		t.Fatalf("divergence = %+v", d)
	}
	if len(d.OtherEvents) != 1 || d.OtherEvents[0].EventID != "plague" || !slices.Equal(d.EventsOnlyOther, []string{"plague"}) {
		t.Fatalf("causes = %+v", d)
	}
	for _, m := range result.Metrics {
		if m.Faction == "beta" && m.Metric == "population" {
			if m.Percent[1] != nil || *m.Absolute[1] != 0 {
				t.Fatalf("zero baseline must have no percentage: %+v", m)
			}
		}
	}

	c.expectError("POST", "/api/v1/compare", obj{"timelineIds": []string{root.ID}}, 422, "validation_failed")
	c.expectError("POST", "/api/v1/compare", obj{"timelineIds": []string{root.ID, root.ID}}, 422, "validation_failed")
	_, foreign := c.universe("Other", definition(faction("alpha")))
	c.expectError("POST", "/api/v1/compare", obj{"timelineIds": []string{root.ID, foreign.ID}}, 422, "validation_failed")
	_ = u
}

// The OpenAPI document must describe exactly the routes the router serves.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	data, err := os.ReadFile("../../openapi/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for path, item := range spec.Paths {
		for method := range item {
			if method != "parameters" {
				documented[strings.ToUpper(method)+" "+path] = true
			}
		}
	}
	parameter := regexp.MustCompile(`:(\w+)`)
	router := api.New(service.New(nil, service.DefaultLimits(), 0), config.Config{AuthRatePerMinute: 1}).Router()
	for _, route := range router.Routes() {
		key := route.Method + " " + parameter.ReplaceAllString(route.Path, "{$1}")
		if !documented[key] {
			t.Errorf("undocumented route %s", key)
		}
		delete(documented, key)
	}
	for key := range documented {
		t.Errorf("documented but not served: %s", key)
	}
}
