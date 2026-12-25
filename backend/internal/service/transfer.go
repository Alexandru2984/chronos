package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// Export format identifiers.
const (
	DocumentFormat  = "chronos.universe"
	DocumentVersion = 1
)

// Document is the portable form of a universe. It holds no database ids,
// accounts or credentials.
type Document struct {
	Format        string             `json:"format"`
	FormatVersion int                `json:"formatVersion"`
	Universe      DocumentUniverse   `json:"universe"`
	Timelines     []DocumentTimeline `json:"timelines"`
}

// DocumentUniverse is the exported universe definition.
type DocumentUniverse struct {
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Seed          int64          `json:"seed"`
	SchemaVersion int            `json:"schemaVersion"`
	Definition    sim.Definition `json:"definition"`
}

// DocumentTimeline is an exported timeline with its history.
type DocumentTimeline struct {
	Ref         string                 `json:"ref"`
	ParentRef   *string                `json:"parentRef"`
	ForkTick    int64                  `json:"forkTick"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Status      string                 `json:"status"`
	Customized  bool                   `json:"customized"`
	Seed        int64                  `json:"seed"`
	CurrentTick int64                  `json:"currentTick"`
	Params      sim.Params             `json:"params"`
	Rules       []sim.Rule             `json:"rules"`
	Factions    map[string]FactionMeta `json:"factions"`
	Events      []sim.TimelineEvent    `json:"events"`
	Executions  []sim.Execution        `json:"executions"`
	Snapshots   []DocumentSnapshot     `json:"snapshots"`
}

// DocumentSnapshot is one exported tick.
type DocumentSnapshot struct {
	Tick  int64     `json:"tick"`
	Hash  string    `json:"hash"`
	State sim.State `json:"state"`
}

// Export returns a universe with all timelines and history.
func (s *Service) Export(ctx context.Context, userID, universeID uuid.UUID) (doc Document, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		u, err := getUniverse(ctx, tx, userID, universeID)
		if err != nil {
			return err
		}
		var total int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(current_tick), 0) FROM timelines WHERE universe_id = $1`, universeID).
			Scan(&total); err != nil {
			return err
		}
		if total > s.Limits.MaxImportTicks {
			return fail(KindLimit, "export_too_large",
				"the universe holds %d ticks of history; the transfer limit is %d", total, s.Limits.MaxImportTicks)
		}
		doc = Document{Format: DocumentFormat, FormatVersion: DocumentVersion, Universe: DocumentUniverse{
			Name: u.Name, Description: u.Description, Seed: u.Seed, SchemaVersion: u.SchemaVersion, Definition: *u.Definition,
		}}

		// Creation order lists every parent before its children.
		rows, err := tx.Query(ctx, `SELECT id, parent_id, customized FROM timelines WHERE universe_id = $1 ORDER BY created_at, id`, universeID)
		if err != nil {
			return err
		}
		type node struct {
			ID         uuid.UUID
			Parent     *uuid.UUID
			Customized bool
		}
		nodes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[node])
		if err != nil {
			return err
		}
		refs := map[uuid.UUID]string{}
		for i, n := range nodes {
			refs[n.ID] = fmt.Sprintf("t%d", i+1)
		}
		for _, n := range nodes {
			t, err := getTimeline(ctx, tx, n.ID)
			if err != nil {
				return err
			}
			d := DocumentTimeline{
				Ref: refs[n.ID], ForkTick: t.ForkTick, Name: t.Name, Description: t.Description, Status: t.Status,
				Customized: n.Customized, Seed: t.Seed, CurrentTick: t.CurrentTick, Params: t.Params, Rules: t.Rules,
				Factions: t.Factions,
			}
			if n.Parent != nil {
				ref := refs[*n.Parent]
				d.ParentRef = &ref
			}
			if d.Events, err = loadTimelineEvents(ctx, tx, n.ID); err != nil {
				return err
			}
			if d.Executions, err = loadExecutions(ctx, tx, n.ID, 0, t.CurrentTick, int(s.Limits.MaxImportTicks)*sim.MaxEvents); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT tick, hash, state FROM snapshots WHERE timeline_id = $1 ORDER BY tick`, n.ID)
			if err != nil {
				return err
			}
			d.Snapshots, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (DocumentSnapshot, error) {
				var snap DocumentSnapshot
				var data string
				if err := row.Scan(&snap.Tick, &snap.Hash, &data); err != nil {
					return snap, err
				}
				state, err := sim.DecodeState([]byte(data))
				snap.State = state
				return snap, err
			})
			if err != nil {
				return err
			}
			doc.Timelines = append(doc.Timelines, d)
		}
		return nil
	})
	return doc, err
}

func badDocument(field, format string, args ...any) error {
	return invalidField(field, fmt.Sprintf(format, args...))
}

// orderTimelines returns parents before children and rejects duplicate,
// missing and cyclic references.
func orderTimelines(timelines []DocumentTimeline) ([]int, error) {
	index := map[string]int{}
	for i, t := range timelines {
		if !sim.ValidKey(t.Ref) {
			return nil, badDocument(fmt.Sprintf("timelines[%d].ref", i), "is not a valid reference")
		}
		if _, ok := index[t.Ref]; ok {
			return nil, badDocument(fmt.Sprintf("timelines[%d].ref", i), "duplicate reference %q", t.Ref)
		}
		index[t.Ref] = i
	}
	children := map[string][]int{}
	var order []int
	for i, t := range timelines {
		if t.ParentRef == nil {
			order = append(order, i)
			continue
		}
		if _, ok := index[*t.ParentRef]; !ok {
			return nil, badDocument(fmt.Sprintf("timelines[%d].parentRef", i), "unknown reference %q", *t.ParentRef)
		}
		children[*t.ParentRef] = append(children[*t.ParentRef], i)
	}
	for next := 0; next < len(order); next++ {
		order = append(order, children[timelines[order[next]].Ref]...)
	}
	if len(order) != len(timelines) {
		return nil, badDocument("timelines", "timeline references form a cycle")
	}
	return order, nil
}

// verifyDocument validates a document and proves that its history is what the
// engine produces from its initial states and configuration.
func (s *Service) verifyDocument(ctx context.Context, doc *Document) ([]int, error) {
	if doc.Format != DocumentFormat || doc.FormatVersion != DocumentVersion {
		return nil, badDocument("format", "expected %s version %d", DocumentFormat, DocumentVersion)
	}
	u := &doc.Universe
	name, err := checkTitle(u.Name, u.Description)
	if err != nil {
		return nil, err
	}
	u.Name = name
	if u.SchemaVersion != sim.SchemaVersion {
		return nil, badDocument("universe.schemaVersion", "unsupported schema version %d", u.SchemaVersion)
	}
	if err := checkSeed(u.Seed); err != nil {
		return nil, err
	}
	u.Definition = normalizeDefinition(u.Definition)
	if err := sim.ValidateDefinition(u.Definition); err != nil {
		return nil, validation(err)
	}
	if len(doc.Timelines) == 0 || len(doc.Timelines) > s.Limits.MaxTimelinesPerUniverse {
		return nil, badDocument("timelines", "must contain 1 to %d timelines", s.Limits.MaxTimelinesPerUniverse)
	}
	var total int64
	for i, t := range doc.Timelines {
		if t.CurrentTick < 0 || t.CurrentTick > s.Limits.MaxTimelineTick {
			return nil, badDocument(fmt.Sprintf("timelines[%d].currentTick", i), "is out of range")
		}
		total += t.CurrentTick
	}
	if total > s.Limits.MaxImportTicks {
		return nil, badDocument("timelines", "more than %d ticks of history", s.Limits.MaxImportTicks)
	}
	order, err := orderTimelines(doc.Timelines)
	if err != nil {
		return nil, err
	}

	lineages := map[string][]segment{}
	for _, i := range order {
		t := &doc.Timelines[i]
		field := fmt.Sprintf("timelines[%d]", i)
		name, err := checkTitle(t.Name, t.Description)
		if err != nil {
			return nil, badDocument(field+".name", "invalid name or description")
		}
		t.Name = name
		if t.Status != "active" && t.Status != "archived" {
			return nil, badDocument(field+".status", "must be active or archived")
		}
		if err := checkSeed(t.Seed); err != nil {
			return nil, badDocument(field+".seed", "is out of range")
		}
		var parent []segment
		if t.ParentRef == nil {
			if t.ForkTick != 0 {
				return nil, badDocument(field+".forkTick", "a root timeline forks at tick 0")
			}
		} else {
			parent = lineages[*t.ParentRef]
			p := doc.Timelines[slices.IndexFunc(doc.Timelines, func(c DocumentTimeline) bool { return c.Ref == *t.ParentRef })]
			if t.ForkTick < 0 || t.ForkTick > p.CurrentTick || t.ForkTick > t.CurrentTick {
				return nil, badDocument(field+".forkTick", "is not a committed tick of the parent")
			}
		}
		if int64(len(t.Snapshots)) != t.CurrentTick+1 {
			return nil, badDocument(field+".snapshots", "expected one snapshot for each tick from 0 to %d", t.CurrentTick)
		}

		initial := t.Snapshots[0].State
		if err := sim.ValidateState(initial); err != nil {
			return nil, badDocument(field+".snapshots[0]", "%s", err.Error())
		}
		if initial.Tick != 0 || len(initial.Fired) != 0 || len(initial.Latched) != 0 {
			return nil, badDocument(field+".snapshots[0]", "is not an initial state")
		}
		keys := make([]string, len(initial.Factions))
		for j, f := range initial.Factions {
			keys[j] = f.Key
			if _, ok := t.Factions[f.Key]; !ok {
				return nil, badDocument(field+".factions", "no description of faction %q", f.Key)
			}
		}
		if len(t.Factions) != len(keys) {
			return nil, badDocument(field+".factions", "does not match the initial state")
		}
		for key, meta := range t.Factions {
			if n := utf8.RuneCountInString(meta.Name); n > 100 || utf8.RuneCountInString(meta.Description) > 2000 ||
				strings.ContainsRune(meta.Name+meta.Description, 0) {
				return nil, badDocument(field+".factions."+key, "name or description is too long")
			}
		}
		if err := sim.ValidateRules(t.Params, t.Rules, keys); err != nil {
			return nil, validation(err)
		}
		if len(t.Events) > sim.MaxEvents {
			return nil, badDocument(field+".events", "too many events")
		}
		seen := map[string]bool{}
		for j, e := range t.Events {
			eventField := fmt.Sprintf("%s.events[%d]", field, j)
			if err := sim.ValidateEvent(e.Event, keys); err != nil {
				return nil, validation(err)
			}
			if seen[e.ID] {
				return nil, badDocument(eventField+".id", "duplicate event id %q", e.ID)
			}
			seen[e.ID] = true
			if e.ActiveFrom < 1 || e.ActiveFrom > sim.MaxQuantity || (e.RetiredAfter != nil && *e.RetiredAfter < 0) {
				return nil, badDocument(eventField, "invalid activation window")
			}
		}

		lineage := append(slices.Clone(parent), segment{forkTick: t.ForkTick,
			config: sim.Config{Seed: t.Seed, Params: t.Params, Rules: t.Rules, Events: t.Events}})
		lineages[t.Ref] = lineage

		check := func(state sim.State) error {
			declared := t.Snapshots[state.Tick]
			_, hash, err := state.Encode()
			if err != nil {
				return err
			}
			_, declaredHash, err := declared.State.Encode()
			if err != nil {
				return err
			}
			if declared.Tick != state.Tick || declared.Hash != hash || declaredHash != hash {
				return badDocument(fmt.Sprintf("%s.snapshots[%d]", field, state.Tick),
					"does not match the history produced by the simulation engine")
			}
			return nil
		}
		if err := check(initial); err != nil {
			return nil, err
		}
		var executions []sim.Execution
		if _, err := replayLineage(ctx, lineage, initial, t.CurrentTick, func(state sim.State, x []sim.Execution) error {
			executions = append(executions, x...)
			return check(state)
		}); err != nil {
			return nil, err
		}
		if len(executions) != len(t.Executions) || len(onlyIn(t.Executions, executions)) != 0 {
			return nil, badDocument(field+".executions", "does not match the history produced by the simulation engine")
		}
		// Persist what the engine computed, not what the document claims.
		t.Executions = executions
	}
	return order, nil
}

// Import validates a document and stores it as a new universe, atomically.
func (s *Service) Import(ctx context.Context, userID uuid.UUID, doc Document) (u Universe, err error) {
	select {
	case s.importing <- struct{}{}:
		defer func() { <-s.importing }()
	case <-ctx.Done():
		return u, ctx.Err()
	}
	order, err := s.verifyDocument(ctx, &doc)
	if err != nil {
		return u, err
	}
	universeID := uuid.New()
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := s.checkUniverseQuota(ctx, tx, userID); err != nil {
			return err
		}
		if err := insertUniverse(ctx, tx, universeID, userID, doc.Universe.Name, doc.Universe.Description,
			doc.Universe.Seed, doc.Universe.Definition); err != nil {
			return err
		}
		ids := map[string]uuid.UUID{}
		for n, i := range order {
			t := doc.Timelines[i]
			id := uuid.New()
			ids[t.Ref] = id
			row := timelineRow{
				ID: id, UniverseID: universeID, ForkTick: t.ForkTick, Name: t.Name, Description: t.Description,
				Seed: t.Seed, Params: t.Params, Factions: t.Factions, CurrentTick: t.CurrentTick,
				Status: t.Status, Customized: t.Customized,
			}
			if t.ParentRef != nil {
				parent := ids[*t.ParentRef]
				row.ParentID = &parent
			}
			if err := insertTimelineRow(ctx, tx, row); err != nil {
				return err
			}
			// now() is constant within a transaction; keep the listing order.
			if _, err := tx.Exec(ctx, `UPDATE timelines SET created_at = now() + $2 * interval '1 microsecond' WHERE id = $1`, id, n); err != nil {
				return err
			}
			batch := &pgx.Batch{}
			if err := queueRules(batch, id, t.Rules); err != nil {
				return err
			}
			for _, e := range t.Events {
				if err := queueEvent(batch, id, e); err != nil {
					return err
				}
			}
			for _, snap := range t.Snapshots {
				if err := queueSnapshot(batch, id, snap.State); err != nil {
					return err
				}
			}
			if err := queueExecutions(batch, id, t.Executions); err != nil {
				return err
			}
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return err
			}
		}
		u, err = getUniverse(ctx, tx, userID, universeID)
		return err
	})
	return u, err
}

// Duplicate copies a universe with its timelines into a new one.
func (s *Service) Duplicate(ctx context.Context, userID, universeID uuid.UUID) (Universe, error) {
	a, err := universeAccess(ctx, s.pool, userID, universeID)
	if err != nil {
		return Universe{}, err
	}
	if err := a.requireOwner(); err != nil {
		return Universe{}, err
	}
	doc, err := s.Export(ctx, userID, universeID)
	if err != nil {
		return Universe{}, err
	}
	const suffix = " (copy)"
	if runes := []rune(doc.Universe.Name); len(runes)+len(suffix) > 100 {
		doc.Universe.Name = string(runes[:100-len(suffix)])
	}
	doc.Universe.Name += suffix
	return s.Import(ctx, userID, doc)
}
