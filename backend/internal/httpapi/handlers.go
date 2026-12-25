package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chronos-lab/chronos/backend/internal/auth"
	"github.com/chronos-lab/chronos/backend/internal/simulation"
	"github.com/chronos-lab/chronos/backend/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
)

type registerReq struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

func (s *Server) register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	req.Email = auth.NormalizeEmail(req.Email)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if err := auth.ValidateEmail(req.Email); err != nil { errJSON(c,400,"bad_request",err.Error()); return }
	if req.DisplayName == "" || len(req.DisplayName) > 100 { errJSON(c,400,"bad_request","display_name is required (max 100 chars)"); return }
	pwHash, err := auth.HashPassword(req.Password)
	if err != nil { errJSON(c,400,"bad_request",err.Error()); return }
	user, err := s.Store.CreateUser(c.Request.Context(), req.Email, req.DisplayName, pwHash)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { errJSON(c,409,"conflict","email already registered"); return }
		errJSON(c,500,"internal","could not create user"); return
	}
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil { errJSON(c,500,"internal","could not create session"); return }
	if _, err := s.Store.CreateSession(c.Request.Context(), user.ID, tokenHash, time.Now().Add(7*24*time.Hour)); err != nil { errJSON(c,500,"internal","could not create session"); return }
	setSessionCookie(c, token)
	c.JSON(201, gin.H{"user": user, "token": token})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	req.Email = auth.NormalizeEmail(req.Email)
	user, err := s.Store.GetUserByEmail(c.Request.Context(), req.Email)
	if err != nil || !auth.CheckPassword(user.PasswordHash, req.Password) {
		errJSON(c,401,"unauthorized","invalid email or password"); return
	}
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil { errJSON(c,500,"internal","could not create session"); return }
	if _, err := s.Store.CreateSession(c.Request.Context(), user.ID, tokenHash, time.Now().Add(7*24*time.Hour)); err != nil { errJSON(c,500,"internal","could not create session"); return }
	setSessionCookie(c, token)
	c.JSON(200, gin.H{"user": user, "token": token})
}

func (s *Server) logout(c *gin.Context) {
	token, _ := c.Get("session_token")
	if tok, ok := token.(string); ok && tok != "" {
		_ = s.Store.DeleteSessionByTokenHash(c.Request.Context(), auth.HashToken(tok))
	}
	clearSessionCookie(c)
	c.JSON(200, gin.H{"status":"ok"})
}

func (s *Server) me(c *gin.Context) { c.JSON(200, gin.H{"user": currentUser(c)}) }

// --- Universes ---

type universePayload struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Seed         *int64          `json:"seed"`
	InitialState json.RawMessage `json:"initial_state"`
	Rules        json.RawMessage `json:"rules"`
}

func defaultInitialState() json.RawMessage {
	st := simulation.State{Tick:0, Factions: []simulation.Faction{
		{ID:"faction-a", Name:"Faction A", Population:100, Food:100, Energy:100, Materials:100, Technology:10, Stability:500, FoodProdBp:10000, FoodConsBp:10000, EnergyProdBp:10000, EnergyConsBp:10000, MaterialsProdBp:10000},
	}}
	b,_ := json.Marshal(st)
	return b
}

func defaultRulesJSON() json.RawMessage {
	wrapper := map[string]any{"base": simulation.DefaultRules(), "conditional": []any{}}
	b,_ := json.Marshal(wrapper)
	return b
}

func normalizeRulesJSON(in json.RawMessage) (json.RawMessage, error) {
	if len(in) == 0 || string(in) == "null" || string(in) == "{}" { return defaultRulesJSON(), nil }
	// accept either wrapper {base,conditional} or plain base rules
	var wrapper struct {
		Base        *simulation.Rules            `json:"base"`
		Conditional []simulation.ConditionalRule `json:"conditional"`
	}
	if err := json.Unmarshal(in, &wrapper); err == nil && wrapper.Base != nil {
		if err := wrapper.Base.Validate(); err != nil { return nil, err }
		for _, cr := range wrapper.Conditional { if err := cr.Validate(); err != nil { return nil, err } }
		b,_ := json.Marshal(map[string]any{"base": wrapper.Base, "conditional": wrapper.Conditional})
		return b, nil
	}
	var base simulation.Rules
	if err := json.Unmarshal(in, &base); err == nil {
		// detect zero-value
		if base.MaterialsProdDivPop == 0 && base.FoodProdPerPop == 0 && base.EnergyProdPerPop == 0 {
			base = simulation.DefaultRules()
		}
		if err := base.Validate(); err != nil { return nil, err }
		b,_ := json.Marshal(map[string]any{"base": base, "conditional": []any{}})
		return b, nil
	}
	return nil, fmt.Errorf("invalid rules format")
}

func validateInitialState(in json.RawMessage) (json.RawMessage, error) {
	if len(in) == 0 || string(in) == "null" || string(in) == "{}" { return defaultInitialState(), nil }
	var st simulation.State
	if err := json.Unmarshal(in, &st); err != nil { return nil, fmt.Errorf("invalid initial_state: %w", err) }
	st.Tick = 0
	ids := map[string]bool{}
	for i := range st.Factions {
		f := &st.Factions[i]
		f.ID = strings.TrimSpace(f.ID)
		f.Name = strings.TrimSpace(f.Name)
		if f.ID == "" || f.Name == "" { return nil, fmt.Errorf("faction id and name are required") }
		if ids[f.ID] { return nil, fmt.Errorf("duplicate faction id: %s", f.ID) }
		ids[f.ID] = true
		if f.Population < 0 || f.Food < 0 || f.Energy < 0 || f.Materials < 0 { return nil, fmt.Errorf("faction %s: resources and population must be >= 0", f.ID) }
		if f.Technology < 0 || f.Technology > 1000 { return nil, fmt.Errorf("faction %s: technology must be 0-1000", f.ID) }
		if f.Stability < 0 || f.Stability > 1000 { return nil, fmt.Errorf("faction %s: stability must be 0-1000", f.ID) }
		if f.FoodProdBp == 0 { f.FoodProdBp = 10000 }
		if f.FoodConsBp == 0 { f.FoodConsBp = 10000 }
		if f.EnergyProdBp == 0 { f.EnergyProdBp = 10000 }
		if f.EnergyConsBp == 0 { f.EnergyConsBp = 10000 }
		if f.MaterialsProdBp == 0 { f.MaterialsProdBp = 10000 }
	}
	for _, r := range st.Relationships {
		if !ids[r.SourceFactionID] || !ids[r.TargetFactionID] { return nil, fmt.Errorf("relationship references unknown faction") }
		if r.Score < -100 || r.Score > 100 { return nil, fmt.Errorf("relationship score must be -100..100") }
	}
	b,_ := json.Marshal(st)
	return b, nil
}

func (s *Server) createUniverse(c *gin.Context) {
	user := currentUser(c)
	var req universePayload
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" { errJSON(c,400,"bad_request","name is required"); return }
	seed := int64(1)
	if req.Seed != nil { seed = *req.Seed }
	initial, err := validateInitialState(req.InitialState)
	if err != nil { errJSON(c,400,"bad_request",err.Error()); return }
	rules, err := normalizeRulesJSON(req.Rules)
	if err != nil { errJSON(c,400,"bad_request",err.Error()); return }

	u, err := s.Store.CreateUniverse(c.Request.Context(), user.ID, req.Name, strings.TrimSpace(req.Description), seed, initial, rules)
	if err != nil { errJSON(c,500,"internal","could not create universe"); return }

	// create root timeline + snapshot
	tl, err := s.Store.CreateTimeline(c.Request.Context(), u.ID, nil, 0, "Root Timeline", "Initial timeline", seed, rules)
	if err != nil { errJSON(c,500,"internal","could not create root timeline"); return }
	// snapshot at tick 0
	var st simulation.State
	_ = json.Unmarshal(initial, &st)
	st.Tick = 0
	stateJSON, _ := json.Marshal(st)
	hash, err := st.Hash()
	if err != nil { errJSON(c,500,"internal","could not hash state"); return }
	if _, err := s.Store.CreateSnapshot(c.Request.Context(), tl.ID, 0, stateJSON, hash); err != nil { errJSON(c,500,"internal","could not create initial snapshot"); return }

	c.JSON(201, gin.H{"universe": u, "root_timeline": tl})
}

func (s *Server) listUniverses(c *gin.Context) {
	user := currentUser(c)
	items, err := s.Store.ListUniverses(c.Request.Context(), user.ID)
	if err != nil { errJSON(c,500,"internal","could not list universes"); return }
	if items == nil { items = []store.Universe{} }
	c.JSON(200, gin.H{"universes": items})
}

func (s *Server) getUniverse(c *gin.Context) {
	user := currentUser(c)
	u, err := s.Store.GetUniverseForUser(c.Request.Context(), c.Param("id"), user.ID)
	if err != nil { s.handleStoreErr(c, err); return }
	c.JSON(200, gin.H{"universe": u})
}

func (s *Server) patchUniverse(c *gin.Context) {
	user := currentUser(c)
	u, err := s.Store.GetUniverseForUser(c.Request.Context(), c.Param("id"), user.ID)
	if err != nil { s.handleStoreErr(c, err); return }
	if u.Permission != "owner" { errJSON(c,403,"forbidden","owner access required"); return }
	var req struct {
		Name         *string         `json:"name"`
		Description  *string         `json:"description"`
		Seed         *int64          `json:"seed"`
		InitialState json.RawMessage `json:"initial_state"`
		Rules        json.RawMessage `json:"rules"`
		Archived     *bool           `json:"archived"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { errJSON(c,400,"bad_request","invalid JSON body"); return }
	if req.Name != nil { u.Name = strings.TrimSpace(*req.Name) }
	if req.Description != nil { u.Description = strings.TrimSpace(*req.Description) }
	if req.Seed != nil { u.Seed = *req.Seed }
	if u.Name == "" { errJSON(c,400,"bad_request","name is required"); return }
	if len(req.InitialState) > 0 {
		ini, err := validateInitialState(req.InitialState)
		if err != nil { errJSON(c,400,"bad_request",err.Error()); return }
		u.InitialState = ini
	}
	if len(req.Rules) > 0 {
		rules, err := normalizeRulesJSON(req.Rules)
		if err != nil { errJSON(c,400,"bad_request",err.Error()); return }
		u.Rules = rules
	}
	out, err := s.Store.UpdateUniverse(c.Request.Context(), u.ID, u.Name, u.Description, u.Seed, u.InitialState, u.Rules, req.Archived)
	if err != nil { s.handleStoreErr(c, err); return }
	out.Permission = "owner"
	c.JSON(200, gin.H{"universe": out})
}

func (s *Server) deleteUniverse(c *gin.Context) {
	user := currentUser(c)
	u, err := s.Store.GetUniverseForUser(c.Request.Context(), c.Param("id"), user.ID)
	if err != nil { s.handleStoreErr(c, err); return }
	if u.Permission != "owner" { errJSON(c,403,"forbidden","owner access required"); return }
	if err := s.Store.DeleteUniverse(c.Request.Context(), u.ID); err != nil { s.handleStoreErr(c, err); return }
	c.JSON(200, gin.H{"status":"deleted"})
}

func (s *Server) handleStoreErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		errJSON(c,404,"not_found","resource not found")
	case errors.Is(err, store.ErrForbidden):
		errJSON(c,403,"forbidden","access denied")
	case errors.Is(err, store.ErrConflict):
		errJSON(c,409,"conflict",err.Error())
	default:
		// also check wrapped conflict messages
		if strings.Contains(err.Error(), "invalid fork tick") || strings.Contains(err.Error(), "cannot delete timeline") || strings.Contains(err.Error(), "snapshot at fork tick not found") {
			errJSON(c,400,"bad_request",err.Error()); return
		}
		errJSON(c,500,"internal","internal server error")
	}
}
