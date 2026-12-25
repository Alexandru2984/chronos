package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// normalizeDefinition orders a definition and fills derived fields so that the
// same configuration is always stored and exported the same way.
func normalizeDefinition(def sim.Definition) sim.Definition {
	if def.Factions == nil {
		def.Factions = []sim.Faction{}
	}
	if def.Relationships == nil {
		def.Relationships = []sim.Relationship{}
	}
	if def.Rules == nil {
		def.Rules = []sim.Rule{}
	}
	if def.Events == nil {
		def.Events = []sim.Event{}
	}
	for i := range def.Relationships {
		if def.Relationships[i].Status == "" {
			def.Relationships[i].Status = sim.StatusForScore(def.Relationships[i].Score)
		}
	}
	return def
}

func factionKeys(def sim.Definition) []string {
	keys := make([]string, len(def.Factions))
	for i, f := range def.Factions {
		keys[i] = f.Key
	}
	return keys
}

func loadDefinition(ctx context.Context, q querier, universeID uuid.UUID) (sim.Definition, error) {
	def := sim.Definition{Factions: []sim.Faction{}, Relationships: []sim.Relationship{}}
	var params []sim.Params
	params, err := collectJSON[sim.Params](ctx, q, `SELECT rule_params FROM universes WHERE id = $1`, universeID)
	if err != nil {
		return def, err
	}
	if len(params) == 0 {
		return def, errNotFound
	}
	def.Params = params[0]

	rows, err := q.Query(ctx, `SELECT key, name, description, population, food, energy, materials, technology, stability,
		production_food_bp, production_energy_bp, production_materials_bp,
		consumption_food_bp, consumption_energy_bp, consumption_materials_bp
		FROM factions WHERE universe_id = $1 ORDER BY key COLLATE "C"`, universeID)
	if err != nil {
		return def, err
	}
	def.Factions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (sim.Faction, error) {
		var f sim.Faction
		err := row.Scan(&f.Key, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy, &f.Materials,
			&f.Technology, &f.Stability,
			&f.ProductionModifiers.Food, &f.ProductionModifiers.Energy, &f.ProductionModifiers.Materials,
			&f.ConsumptionModifiers.Food, &f.ConsumptionModifiers.Energy, &f.ConsumptionModifiers.Materials)
		return f, err
	})
	if err != nil {
		return def, err
	}

	rows, err = q.Query(ctx, `SELECT source_key, target_key, score, status FROM relationships
		WHERE universe_id = $1 ORDER BY source_key COLLATE "C", target_key COLLATE "C"`, universeID)
	if err != nil {
		return def, err
	}
	def.Relationships, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (sim.Relationship, error) {
		var r sim.Relationship
		err := row.Scan(&r.Source, &r.Target, &r.Score, &r.Status)
		return r, err
	})
	if err != nil {
		return def, err
	}

	def.Rules, err = collectJSON[sim.Rule](ctx, q,
		`SELECT definition FROM universe_rules WHERE universe_id = $1 ORDER BY priority, key COLLATE "C"`, universeID)
	if err != nil {
		return def, err
	}
	def.Events, err = collectJSON[sim.Event](ctx, q,
		`SELECT definition FROM universe_events WHERE universe_id = $1 ORDER BY key COLLATE "C"`, universeID)
	return def, err
}

// saveDefinition replaces the stored initial definition of a universe. The
// definition must already be validated.
func saveDefinition(ctx context.Context, tx pgx.Tx, universeID uuid.UUID, def sim.Definition) error {
	params, err := toJSON(def.Params)
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	batch.Queue(`UPDATE universes SET rule_params = $2 WHERE id = $1`, universeID, params)
	batch.Queue(`DELETE FROM factions WHERE universe_id = $1`, universeID)
	batch.Queue(`DELETE FROM universe_rules WHERE universe_id = $1`, universeID)
	batch.Queue(`DELETE FROM universe_events WHERE universe_id = $1`, universeID)
	for _, f := range def.Factions {
		batch.Queue(`INSERT INTO factions (universe_id, key, name, description, population, food, energy, materials,
			technology, stability, production_food_bp, production_energy_bp, production_materials_bp,
			consumption_food_bp, consumption_energy_bp, consumption_materials_bp)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
			universeID, f.Key, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials,
			f.Technology, f.Stability,
			f.ProductionModifiers.Food, f.ProductionModifiers.Energy, f.ProductionModifiers.Materials,
			f.ConsumptionModifiers.Food, f.ConsumptionModifiers.Energy, f.ConsumptionModifiers.Materials)
	}
	for _, r := range def.Relationships {
		batch.Queue(`INSERT INTO relationships (universe_id, source_key, target_key, score, status) VALUES ($1,$2,$3,$4,$5)`,
			universeID, r.Source, r.Target, r.Score, r.Status)
	}
	for _, r := range def.Rules {
		data, err := toJSON(r)
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO universe_rules (universe_id, key, priority, definition) VALUES ($1,$2,$3,$4)`,
			universeID, r.ID, r.Priority, data)
	}
	for _, e := range def.Events {
		data, err := toJSON(e)
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO universe_events (universe_id, key, kind, definition) VALUES ($1,$2,$3,$4)`,
			universeID, e.ID, e.Trigger.Type, data)
	}
	return tx.SendBatch(ctx, batch).Close()
}
