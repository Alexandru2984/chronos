package teststore

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/store"

	"github.com/google/uuid"
)

// Store is an ACID-equivalent transactional in-memory implementation of store.Store
// used exclusively for unit, handler, job-runner, and sandbox E2E tests when PostgreSQL is unavailable.
type Store struct {
	mu         sync.RWMutex
	users      map[string]domain.User
	sessions   map[string]domain.Session // keyed by tokenHash
	universes  map[string]domain.Universe
	shares     map[string][]domain.UniverseShare // universeID -> shares
	timelines  map[string]domain.Timeline
	snapshots  map[string]map[int64]domain.Snapshot // timelineID -> tick -> snapshot
	events     map[string][]domain.TimelineEvent    // timelineID -> events
	executions map[string][]domain.EventExecutionRecord
	jobs       map[string]domain.SimulationJob
}

func New() *Store {
	return &Store{
		users:      make(map[string]domain.User),
		sessions:   make(map[string]domain.Session),
		universes:  make(map[string]domain.Universe),
		shares:     make(map[string][]domain.UniverseShare),
		timelines:  make(map[string]domain.Timeline),
		snapshots:  make(map[string]map[int64]domain.Snapshot),
		events:     make(map[string][]domain.TimelineEvent),
		executions: make(map[string][]domain.EventExecutionRecord),
		jobs:       make(map[string]domain.SimulationJob),
	}
}

func (s *Store) Ping(_ context.Context) error { return nil }
func (s *Store) Close()                       {}

func cloneJSON[T any](v T) T {
	raw, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(raw, &out)
	return out
}

// --- Users & Sessions ---

func (s *Store) CreateUser(_ context.Context, user domain.User) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	email := strings.ToLower(strings.TrimSpace(user.Email))
	uname := strings.TrimSpace(user.Username)
	for _, existing := range s.users {
		if strings.EqualFold(existing.Email, email) || strings.EqualFold(existing.Username, uname) {
			return domain.User{}, store.ErrConflict
		}
	}
	now := time.Now().UTC()
	if user.ID == "" {
		user.ID = uuid.NewString()
	}
	if user.Theme == "" {
		user.Theme = "dark"
	}
	user.Email = email
	user.Username = uname
	user.CreatedAt = now
	user.UpdatedAt = now
	s.users[user.ID] = user
	return user, nil
}

func (s *Store) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	target := strings.TrimSpace(email)
	for _, u := range s.users {
		if strings.EqualFold(u.Email, target) {
			return u, nil
		}
	}
	return domain.User{}, store.ErrNotFound
}

func (s *Store) GetUserByUsername(_ context.Context, username string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	target := strings.TrimSpace(username)
	for _, u := range s.users {
		if strings.EqualFold(u.Username, target) {
			return u, nil
		}
	}
	return domain.User{}, store.ErrNotFound
}

func (s *Store) GetUserByID(_ context.Context, id string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return domain.User{}, store.ErrNotFound
	}
	return u, nil
}

func (s *Store) UpdateUserProfile(_ context.Context, userID, displayName, theme string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return domain.User{}, store.ErrNotFound
	}
	u.DisplayName = displayName
	u.Theme = theme
	u.UpdatedAt = time.Now().UTC()
	s.users[userID] = u
	return u, nil
}

func (s *Store) UpdateUserPassword(_ context.Context, userID, newPasswordHash, keepTokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	now := time.Now().UTC()
	u.PasswordHash = newPasswordHash
	u.UpdatedAt = now
	s.users[userID] = u
	for th, sess := range s.sessions {
		if sess.UserID == userID && sess.RevokedAt == nil && th != keepTokenHash {
			sess.RevokedAt = &now
			s.sessions[th] = sess
		}
	}
	return nil
}

func (s *Store) CreateSession(_ context.Context, sess domain.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	sess.CreatedAt = time.Now().UTC()
	s.sessions[sess.TokenHash] = sess
	return nil
}

func (s *Store) GetSessionAndUser(_ context.Context, tokenHash string) (domain.Session, domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[tokenHash]
	if !ok || sess.RevokedAt != nil || !sess.ExpiresAt.After(time.Now().UTC()) {
		return domain.Session{}, domain.User{}, store.ErrNotFound
	}
	u, ok := s.users[sess.UserID]
	if !ok {
		return domain.Session{}, domain.User{}, store.ErrNotFound
	}
	return sess, u, nil
}

func (s *Store) RevokeSession(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[tokenHash]; ok && sess.RevokedAt == nil {
		now := time.Now().UTC()
		sess.RevokedAt = &now
		s.sessions[tokenHash] = sess
	}
	return nil
}

// --- Universe Access Helpers ---

func (s *Store) universeAccessLocked(universeID, userID string) (domain.Universe, string, error) {
	u, ok := s.universes[universeID]
	if !ok {
		return domain.Universe{}, "", store.ErrNotFound
	}
	if u.OwnerID == userID {
		return u, "owner", nil
	}
	if u.IsSharedPublic {
		return u, "viewer", nil
	}
	for _, sh := range s.shares[universeID] {
		if sh.SharedWithUserID == userID {
			return u, "viewer", nil
		}
	}
	return domain.Universe{}, "", store.ErrForbidden
}

func (s *Store) countTimelinesLocked(universeID string) int {
	n := 0
	for _, tl := range s.timelines {
		if tl.UniverseID == universeID {
			n++
		}
	}
	return n
}

func (s *Store) hasActiveJobOnTimelineLocked(timelineID string) bool {
	for _, j := range s.jobs {
		if j.TimelineID == timelineID && (j.Status == "queued" || j.Status == "running") {
			return true
		}
	}
	return false
}

// --- Universes & Sharing ---

func (s *Store) CreateUniverse(_ context.Context, u domain.Universe, rootTimelineName string) (domain.Universe, domain.Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	u.SchemaVersion = domain.SchemaVersion
	u.InitialConfig = cloneJSON(u.InitialConfig)
	if u.InitialConfig.Rules.ConditionalRules == nil {
		u.InitialConfig.Rules.ConditionalRules = []domain.ConditionalRule{}
	}
	if owner, ok := s.users[u.OwnerID]; ok {
		u.OwnerUsername = owner.Username
	}
	u.CreatedAt = now
	u.UpdatedAt = now
	s.universes[u.ID] = u

	if strings.TrimSpace(rootTimelineName) == "" {
		rootTimelineName = "Prime Timeline"
	}
	tl, err := s.createRootTimelineLocked(u, rootTimelineName, "Originating root timeline at tick 0", u.InitialConfig.Rules)
	if err != nil {
		delete(s.universes, u.ID)
		return domain.Universe{}, domain.Timeline{}, err
	}

	u.TimelineCount = 1
	u.AccessRole = "owner"
	s.universes[u.ID] = u
	return cloneJSON(u), cloneJSON(tl), nil
}

func (s *Store) createRootTimelineLocked(u domain.Universe, name, desc string, rules domain.RuleSet) (domain.Timeline, error) {
	now := time.Now().UTC()
	initState := engine.BuildInitialWorldState(u.Seed, u.InitialConfig.Factions, u.InitialConfig.Relationships)
	rawBytes, stateHash, err := engine.SerializeCanonical(initState)
	if err != nil {
		return domain.Timeline{}, err
	}
	tl := domain.Timeline{
		ID:              uuid.NewString(),
		UniverseID:      u.ID,
		ForkTick:        0,
		Name:            name,
		Description:     desc,
		CurrentTick:     0,
		Rules:           cloneJSON(rules),
		Status:          "active",
		LatestStateHash: stateHash,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.timelines[tl.ID] = tl
	s.snapshots[tl.ID] = map[int64]domain.Snapshot{
		0: {
			ID:         uuid.NewString(),
			TimelineID: tl.ID,
			Tick:       0,
			State:      initState,
			StateJSON:  rawBytes,
			StateHash:  stateHash,
			CreatedAt:  now,
		},
	}
	s.events[tl.ID] = []domain.TimelineEvent{}
	s.executions[tl.ID] = []domain.EventExecutionRecord{}
	return tl, nil
}

func (s *Store) ListUniversesForUser(_ context.Context, userID string, includeArchived bool) ([]domain.Universe, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var list []domain.Universe
	for id := range s.universes {
		u, role, err := s.universeAccessLocked(id, userID)
		if err != nil {
			continue
		}
		if !includeArchived && u.IsArchived {
			continue
		}
		uCopy := cloneJSON(u)
		uCopy.AccessRole = role
		uCopy.TimelineCount = s.countTimelinesLocked(id)
		if owner, ok := s.users[u.OwnerID]; ok {
			uCopy.OwnerUsername = owner.Username
		}
		list = append(list, uCopy)
	}
	slices.SortFunc(list, func(a, b domain.Universe) int {
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			if a.UpdatedAt.After(b.UpdatedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if list == nil {
		list = []domain.Universe{}
	}
	return list, nil
}

func (s *Store) GetUniverseForUser(_ context.Context, universeID, userID string) (domain.Universe, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, role, err := s.universeAccessLocked(universeID, userID)
	if err != nil {
		return domain.Universe{}, err
	}
	out := cloneJSON(u)
	out.AccessRole = role
	out.TimelineCount = s.countTimelinesLocked(universeID)
	if owner, ok := s.users[u.OwnerID]; ok {
		out.OwnerUsername = owner.Username
	}
	return out, nil
}

func (s *Store) UpdateUniverse(_ context.Context, universeID, userID string, upd store.UniverseUpdate) (domain.Universe, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, role, err := s.universeAccessLocked(universeID, userID)
	if err != nil {
		return domain.Universe{}, err
	}
	if role != "owner" {
		return domain.Universe{}, store.ErrForbidden
	}

	seedChanged := false
	if upd.Name != nil {
		u.Name = *upd.Name
	}
	if upd.Description != nil {
		u.Description = *upd.Description
	}
	if upd.Seed != nil {
		if u.Seed != *upd.Seed {
			seedChanged = true
		}
		u.Seed = *upd.Seed
	}
	if upd.IsArchived != nil {
		u.IsArchived = *upd.IsArchived
	}
	if upd.IsSharedPublic != nil {
		u.IsSharedPublic = *upd.IsSharedPublic
	}
	if upd.InitialConfig != nil {
		u.InitialConfig = cloneJSON(*upd.InitialConfig)
	}
	u.UpdatedAt = time.Now().UTC()
	s.universes[universeID] = u

	if upd.InitialConfig != nil || seedChanged {
		initState := engine.BuildInitialWorldState(u.Seed, u.InitialConfig.Factions, u.InitialConfig.Relationships)
		rawBytes, stateHash, err := engine.SerializeCanonical(initState)
		if err != nil {
			return domain.Universe{}, err
		}
		for tid, tl := range s.timelines {
			if tl.UniverseID == universeID && tl.ParentTimelineID == nil && tl.CurrentTick == 0 && !s.hasActiveJobOnTimelineLocked(tid) {
				if upd.InitialConfig != nil {
					tl.Rules = cloneJSON(u.InitialConfig.Rules)
				}
				tl.LatestStateHash = stateHash
				tl.UpdatedAt = u.UpdatedAt
				s.timelines[tid] = tl
				snap := s.snapshots[tid][0]
				snap.State = initState
				snap.StateJSON = rawBytes
				snap.StateHash = stateHash
				s.snapshots[tid][0] = snap
			}
		}
	}

	out := cloneJSON(u)
	out.AccessRole = "owner"
	out.TimelineCount = s.countTimelinesLocked(universeID)
	return out, nil
}

func (s *Store) DuplicateUniverse(ctx context.Context, universeID, userID, newName string) (domain.Universe, domain.Timeline, error) {
	orig, err := s.GetUniverseForUser(ctx, universeID, userID)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	if strings.TrimSpace(newName) == "" {
		newName = orig.Name + " (Copy)"
	}
	dup := domain.Universe{
		ID:            uuid.NewString(),
		OwnerID:       userID,
		Name:          newName,
		Description:   orig.Description,
		Seed:          orig.Seed,
		SchemaVersion: domain.SchemaVersion,
		InitialConfig: orig.InitialConfig,
	}
	return s.CreateUniverse(ctx, dup, "Prime Timeline")
}

func (s *Store) DeleteUniverse(_ context.Context, universeID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, role, err := s.universeAccessLocked(universeID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}
	for _, j := range s.jobs {
		if j.UniverseID == universeID && (j.Status == "queued" || j.Status == "running") {
			return store.ErrActiveJobExists
		}
	}
	for tid, tl := range s.timelines {
		if tl.UniverseID == universeID {
			delete(s.snapshots, tid)
			delete(s.events, tid)
			delete(s.executions, tid)
			delete(s.timelines, tid)
		}
	}
	for jid, j := range s.jobs {
		if j.UniverseID == universeID {
			delete(s.jobs, jid)
		}
	}
	delete(s.shares, universeID)
	delete(s.universes, universeID)
	return nil
}

func (s *Store) ListUniverseShares(_ context.Context, universeID, ownerID string) ([]domain.UniverseShare, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, role, err := s.universeAccessLocked(universeID, ownerID)
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, store.ErrForbidden
	}
	out := cloneJSON(s.shares[universeID])
	if out == nil {
		out = []domain.UniverseShare{}
	}
	return out, nil
}

func (s *Store) AddUniverseShare(_ context.Context, universeID, ownerID, targetIdentifier string) (domain.UniverseShare, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, role, err := s.universeAccessLocked(universeID, ownerID)
	if err != nil {
		return domain.UniverseShare{}, err
	}
	if role != "owner" {
		return domain.UniverseShare{}, store.ErrForbidden
	}

	ident := strings.TrimSpace(targetIdentifier)
	var target *domain.User
	for _, u := range s.users {
		if strings.EqualFold(u.Email, ident) || strings.EqualFold(u.Username, ident) {
			cp := u
			target = &cp
			break
		}
	}
	if target == nil {
		return domain.UniverseShare{}, store.ErrNotFound
	}
	if target.ID == ownerID {
		return domain.UniverseShare{}, fmt.Errorf("%w: cannot share universe with yourself", store.ErrValidation)
	}
	for _, existing := range s.shares[universeID] {
		if existing.SharedWithUserID == target.ID {
			return existing, nil
		}
	}
	sh := domain.UniverseShare{
		ID:               uuid.NewString(),
		UniverseID:       universeID,
		SharedWithUserID: target.ID,
		SharedWithEmail:  target.Email,
		SharedWithName:   target.Username,
		Permission:       "readonly",
		CreatedAt:        time.Now().UTC(),
	}
	s.shares[universeID] = append(s.shares[universeID], sh)
	return sh, nil
}

func (s *Store) RemoveUniverseShare(_ context.Context, universeID, ownerID, shareID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, role, err := s.universeAccessLocked(universeID, ownerID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}
	cur := s.shares[universeID]
	idx := -1
	for i, sh := range cur {
		if sh.ID == shareID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return store.ErrNotFound
	}
	s.shares[universeID] = append(cur[:idx], cur[idx+1:]...)
	return nil
}

// --- Timelines & Branching ---

func (s *Store) timelineAccessLocked(timelineID, userID string) (domain.Timeline, string, error) {
	tl, ok := s.timelines[timelineID]
	if !ok {
		return domain.Timeline{}, "", store.ErrNotFound
	}
	_, role, err := s.universeAccessLocked(tl.UniverseID, userID)
	if err != nil {
		return domain.Timeline{}, "", err
	}
	if snap, ok := s.snapshots[timelineID][tl.CurrentTick]; ok {
		tl.LatestStateHash = snap.StateHash
	}
	return tl, role, nil
}

func (s *Store) ListTimelinesByUniverse(_ context.Context, universeID, userID string) ([]domain.Timeline, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, _, err := s.universeAccessLocked(universeID, userID); err != nil {
		return nil, err
	}
	var list []domain.Timeline
	for _, tl := range s.timelines {
		if tl.UniverseID == universeID {
			cp := cloneJSON(tl)
			if snap, ok := s.snapshots[tl.ID][tl.CurrentTick]; ok {
				cp.LatestStateHash = snap.StateHash
			}
			list = append(list, cp)
		}
	}
	slices.SortFunc(list, func(a, b domain.Timeline) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.Before(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if list == nil {
		list = []domain.Timeline{}
	}
	return list, nil
}

func (s *Store) CreateRootTimeline(_ context.Context, universeID, userID, name, description string, rules *domain.RuleSet) (domain.Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, role, err := s.universeAccessLocked(universeID, userID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if role != "owner" {
		return domain.Timeline{}, store.ErrForbidden
	}
	rs := u.InitialConfig.Rules
	if rules != nil {
		rs = *rules
	}
	tl, err := s.createRootTimelineLocked(u, name, description, rs)
	if err != nil {
		return domain.Timeline{}, err
	}
	return cloneJSON(tl), nil
}

func (s *Store) GetTimelineForUser(_ context.Context, timelineID, userID string) (domain.Timeline, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tl, role, err := s.timelineAccessLocked(timelineID, userID)
	if err != nil {
		return domain.Timeline{}, "", err
	}
	return cloneJSON(tl), role, nil
}

func (s *Store) UpdateTimeline(_ context.Context, timelineID, userID string, upd store.TimelineUpdate) (domain.Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tl, role, err := s.timelineAccessLocked(timelineID, userID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if role != "owner" {
		return domain.Timeline{}, store.ErrForbidden
	}
	if upd.Name != nil {
		tl.Name = *upd.Name
	}
	if upd.Description != nil {
		tl.Description = *upd.Description
	}
	if upd.Status != nil {
		tl.Status = *upd.Status
	}
	if upd.Rules != nil {
		if s.hasActiveJobOnTimelineLocked(timelineID) {
			return domain.Timeline{}, store.ErrActiveJobExists
		}
		tl.Rules = cloneJSON(*upd.Rules)
	}
	tl.UpdatedAt = time.Now().UTC()
	s.timelines[timelineID] = tl
	return cloneJSON(tl), nil
}

func (s *Store) DeleteTimeline(_ context.Context, timelineID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tl, role, err := s.timelineAccessLocked(timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}
	if s.hasActiveJobOnTimelineLocked(timelineID) {
		return store.ErrActiveJobExists
	}
	for _, other := range s.timelines {
		if other.ParentTimelineID != nil && *other.ParentTimelineID == timelineID {
			return store.ErrTimelineHasChildren
		}
	}
	if s.countTimelinesLocked(tl.UniverseID) <= 1 {
		return fmt.Errorf("%w: cannot delete the last remaining timeline of a universe", store.ErrValidation)
	}
	delete(s.snapshots, timelineID)
	delete(s.events, timelineID)
	delete(s.executions, timelineID)
	delete(s.timelines, timelineID)
	return nil
}

func (s *Store) ForkTimeline(_ context.Context, parentTimelineID, userID string, req store.ForkRequest) (domain.Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	parent, role, err := s.timelineAccessLocked(parentTimelineID, userID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if role != "owner" {
		return domain.Timeline{}, store.ErrForbidden
	}
	if req.ForkTick < 0 || req.ForkTick > parent.CurrentTick {
		return domain.Timeline{}, fmt.Errorf("%w: fork_tick %d out of committed range [0, %d]", store.ErrValidation, req.ForkTick, parent.CurrentTick)
	}
	forkSnap, ok := s.snapshots[parent.ID][req.ForkTick]
	if !ok {
		return domain.Timeline{}, fmt.Errorf("%w: parent snapshot missing at tick %d", store.ErrValidation, req.ForkTick)
	}

	childRules := cloneJSON(parent.Rules)
	if req.RulesOverride != nil {
		childRules = cloneJSON(*req.RulesOverride)
	}

	now := time.Now().UTC()
	parentID := parent.ID
	child := domain.Timeline{
		ID:               uuid.NewString(),
		UniverseID:       parent.UniverseID,
		ParentTimelineID: &parentID,
		ForkTick:         req.ForkTick,
		Name:             req.Name,
		Description:      req.Description,
		CurrentTick:      req.ForkTick,
		Rules:            childRules,
		Status:           "active",
		LatestStateHash:  forkSnap.StateHash,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	// Copy committed snapshots 0..fork_tick into isolated child snapshot map.
	childSnaps := make(map[int64]domain.Snapshot, req.ForkTick+1)
	for t := int64(0); t <= req.ForkTick; t++ {
		if sp, exists := s.snapshots[parent.ID][t]; exists {
			cp := cloneJSON(sp)
			cp.ID = uuid.NewString()
			cp.TimelineID = child.ID
			childSnaps[t] = cp
		}
	}

	// Clone events, resetting any event executed strictly after fork_tick back to pending.
	seenEventIDs := make(map[string]bool)
	var childEvents []domain.TimelineEvent
	for _, ev := range s.events[parent.ID] {
		cp := cloneJSON(ev)
		cp.TimelineID = child.ID
		if cp.ExecutedTick != nil && *cp.ExecutedTick > req.ForkTick {
			cp.Status = "pending"
			cp.ExecutedTick = nil
		}
		childEvents = append(childEvents, cp)
		seenEventIDs[cp.ID] = true
	}
	for _, ev := range req.InitialEvents {
		if seenEventIDs[ev.ID] {
			return domain.Timeline{}, fmt.Errorf("%w: duplicate event id %q", store.ErrConflict, ev.ID)
		}
		cp := cloneJSON(ev)
		cp.TimelineID = child.ID
		cp.Status = "pending"
		cp.ExecutedTick = nil
		cp.CreatedAt = now
		childEvents = append(childEvents, cp)
		seenEventIDs[cp.ID] = true
	}

	var childExecs []domain.EventExecutionRecord
	for _, ex := range s.executions[parent.ID] {
		if ex.ExecutedTick <= req.ForkTick {
			cp := cloneJSON(ex)
			cp.ID = uuid.NewString()
			cp.TimelineID = child.ID
			childExecs = append(childExecs, cp)
		}
	}
	if childEvents == nil {
		childEvents = []domain.TimelineEvent{}
	}
	if childExecs == nil {
		childExecs = []domain.EventExecutionRecord{}
	}

	s.timelines[child.ID] = child
	s.snapshots[child.ID] = childSnaps
	s.events[child.ID] = childEvents
	s.executions[child.ID] = childExecs
	return cloneJSON(child), nil
}

// --- Snapshots ---

func (s *Store) ListSnapshotSummaries(ctx context.Context, timelineID, userID string) ([]domain.SnapshotSummary, error) {
	snaps, err := s.ListSnapshotsRange(ctx, timelineID, userID, 0, 100_000_000)
	if err != nil {
		return nil, err
	}
	out := make([]domain.SnapshotSummary, len(snaps))
	for i, sp := range snaps {
		out[i] = engine.SummarizeSnapshot(sp)
	}
	return out, nil
}

func (s *Store) ListSnapshotsRange(_ context.Context, timelineID, userID string, fromTick, toTick int64) ([]domain.Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, _, err := s.timelineAccessLocked(timelineID, userID); err != nil {
		return nil, err
	}
	var list []domain.Snapshot
	for tick, sp := range s.snapshots[timelineID] {
		if tick >= fromTick && tick <= toTick {
			list = append(list, cloneJSON(sp))
		}
	}
	slices.SortFunc(list, func(a, b domain.Snapshot) int {
		return cmp.Compare(a.Tick, b.Tick)
	})
	if list == nil {
		list = []domain.Snapshot{}
	}
	return list, nil
}

func (s *Store) GetSnapshotAtTick(_ context.Context, timelineID, userID string, tick int64) (domain.Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, _, err := s.timelineAccessLocked(timelineID, userID); err != nil {
		return domain.Snapshot{}, err
	}
	sp, ok := s.snapshots[timelineID][tick]
	if !ok {
		return domain.Snapshot{}, store.ErrNotFound
	}
	return cloneJSON(sp), nil
}

// --- Events ---

func (s *Store) ListTimelineEvents(_ context.Context, timelineID, userID string) ([]domain.TimelineEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, _, err := s.timelineAccessLocked(timelineID, userID); err != nil {
		return nil, err
	}
	list := cloneJSON(s.events[timelineID])
	slices.SortFunc(list, func(a, b domain.TimelineEvent) int {
		return cmp.Compare(a.ID, b.ID)
	})
	if list == nil {
		list = []domain.TimelineEvent{}
	}
	return list, nil
}

func (s *Store) CreateTimelineEvent(_ context.Context, timelineID, userID string, ev domain.TimelineEvent) (domain.TimelineEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tl, role, err := s.timelineAccessLocked(timelineID, userID)
	if err != nil {
		return domain.TimelineEvent{}, err
	}
	if role != "owner" {
		return domain.TimelineEvent{}, store.ErrForbidden
	}
	if s.hasActiveJobOnTimelineLocked(timelineID) {
		return domain.TimelineEvent{}, store.ErrActiveJobExists
	}
	if ev.EventType == "scheduled" && ev.Trigger.TargetTick <= tl.CurrentTick {
		return domain.TimelineEvent{}, fmt.Errorf("%w: scheduled event target_tick %d must be > timeline current_tick %d", store.ErrValidation, ev.Trigger.TargetTick, tl.CurrentTick)
	}
	for _, existing := range s.events[timelineID] {
		if existing.ID == ev.ID {
			return domain.TimelineEvent{}, store.ErrConflict
		}
	}
	ev = cloneJSON(ev)
	ev.RecordID = uuid.NewString()
	ev.TimelineID = timelineID
	ev.Status = "pending"
	ev.ExecutedTick = nil
	ev.CreatedAt = time.Now().UTC()
	s.events[timelineID] = append(s.events[timelineID], ev)
	return cloneJSON(ev), nil
}

func (s *Store) DeleteTimelineEvent(_ context.Context, timelineID, userID, eventID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, role, err := s.timelineAccessLocked(timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}
	cur := s.events[timelineID]
	idx := -1
	for i, ev := range cur {
		if ev.ID == eventID && ev.Status != "executed" {
			idx = i
			break
		}
	}
	if idx < 0 {
		return store.ErrNotFound
	}
	s.events[timelineID] = append(cur[:idx], cur[idx+1:]...)
	return nil
}

func (s *Store) ListEventExecutions(_ context.Context, timelineID, userID string) ([]domain.EventExecutionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, _, err := s.timelineAccessLocked(timelineID, userID); err != nil {
		return nil, err
	}
	out := cloneJSON(s.executions[timelineID])
	if out == nil {
		out = []domain.EventExecutionRecord{}
	}
	return out, nil
}

// --- Simulation Jobs & Worker Execution ---

func (s *Store) CreateSimulationJob(_ context.Context, timelineID, userID string, ticks int64) (domain.SimulationJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tl, role, err := s.timelineAccessLocked(timelineID, userID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if role != "owner" {
		return domain.SimulationJob{}, store.ErrForbidden
	}
	if tl.Status == "archived" {
		return domain.SimulationJob{}, fmt.Errorf("%w: archived timeline cannot be simulated", store.ErrValidation)
	}
	if s.hasActiveJobOnTimelineLocked(timelineID) {
		return domain.SimulationJob{}, store.ErrActiveJobExists
	}

	now := time.Now().UTC()
	j := domain.SimulationJob{
		ID:             uuid.NewString(),
		TimelineID:     timelineID,
		UniverseID:     tl.UniverseID,
		CreatedBy:      userID,
		StartTick:      tl.CurrentTick,
		TargetTick:     engine.SafeAdd(tl.CurrentTick, ticks),
		CurrentTick:    tl.CurrentTick,
		RequestedTicks: ticks,
		CompletedTicks: 0,
		Status:         "queued",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	s.jobs[j.ID] = j
	return j, nil
}

func (s *Store) GetSimulationJobForUser(_ context.Context, jobID, userID string) (domain.SimulationJob, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	j, ok := s.jobs[jobID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if _, _, err := s.universeAccessLocked(j.UniverseID, userID); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) GetSimulationJobInternal(_ context.Context, jobID string) (domain.SimulationJob, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	j, ok := s.jobs[jobID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	return j, nil
}

func (s *Store) RequestCancelJob(_ context.Context, jobID, userID string) (domain.SimulationJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	j, ok := s.jobs[jobID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	_, role, err := s.universeAccessLocked(j.UniverseID, userID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if role != "owner" {
		return domain.SimulationJob{}, store.ErrForbidden
	}
	if j.Status == "queued" || j.Status == "running" {
		now := time.Now().UTC()
		j.Status = "cancelled"
		j.FinishedAt = &now
		j.UpdatedAt = now
		s.jobs[jobID] = j
	}
	return j, nil
}

func (s *Store) LoadWorkerTimelineContext(_ context.Context, timelineID string) (domain.Timeline, domain.Snapshot, []domain.TimelineEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tl, ok := s.timelines[timelineID]
	if !ok {
		return domain.Timeline{}, domain.Snapshot{}, nil, store.ErrNotFound
	}
	snap, ok := s.snapshots[timelineID][tl.CurrentTick]
	if !ok {
		return domain.Timeline{}, domain.Snapshot{}, nil, store.ErrNotFound
	}
	evs := cloneJSON(s.events[timelineID])
	slices.SortFunc(evs, func(a, b domain.TimelineEvent) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return cloneJSON(tl), cloneJSON(snap), evs, nil
}

func (s *Store) MarkJobRunning(_ context.Context, jobID string) (domain.SimulationJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	j, ok := s.jobs[jobID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if j.Status == "cancelled" {
		return j, store.ErrJobCancelled
	}
	now := time.Now().UTC()
	j.Status = "running"
	if j.StartedAt == nil {
		j.StartedAt = &now
	}
	j.UpdatedAt = now
	s.jobs[jobID] = j
	return j, nil
}

func (s *Store) CommitSimulationTick(_ context.Context, in store.CommitTickInput) (domain.SimulationJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	j, ok := s.jobs[in.JobID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if j.Status == "cancelled" {
		return j, store.ErrJobCancelled
	}
	tl, ok := s.timelines[in.TimelineID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if tl.CurrentTick+1 != in.Tick {
		return domain.SimulationJob{}, fmt.Errorf("tick conflict: expected %d, got %d", tl.CurrentTick+1, in.Tick)
	}

	now := time.Now().UTC()
	if s.snapshots[in.TimelineID] == nil {
		s.snapshots[in.TimelineID] = make(map[int64]domain.Snapshot)
	}
	s.snapshots[in.TimelineID][in.Tick] = domain.Snapshot{
		ID:         uuid.NewString(),
		TimelineID: in.TimelineID,
		Tick:       in.Tick,
		State:      cloneJSON(in.State),
		StateJSON:  append([]byte(nil), in.StateJSON...),
		StateHash:  in.StateHash,
		CreatedAt:  now,
	}

	for _, ex := range in.Executions {
		dup := false
		for _, prev := range s.executions[in.TimelineID] {
			if prev.EventID == ex.EventID && prev.ExecutedTick == ex.ExecutedTick {
				dup = true
				break
			}
		}
		if !dup {
			rec := cloneJSON(ex)
			rec.ID = uuid.NewString()
			rec.TimelineID = in.TimelineID
			rec.CreatedAt = now
			s.executions[in.TimelineID] = append(s.executions[in.TimelineID], rec)
		}
		for i := range s.events[in.TimelineID] {
			if s.events[in.TimelineID][i].ID == ex.EventID {
				tCopy := ex.ExecutedTick
				s.events[in.TimelineID][i].Status = "executed"
				s.events[in.TimelineID][i].ExecutedTick = &tCopy
			}
		}
	}

	tl.CurrentTick = in.Tick
	tl.LatestStateHash = in.StateHash
	tl.UpdatedAt = now
	s.timelines[in.TimelineID] = tl

	j.CurrentTick = in.Tick
	j.CompletedTicks = in.Tick - j.StartTick
	j.UpdatedAt = now
	s.jobs[in.JobID] = j
	return j, nil
}

func (s *Store) MarkJobTerminal(_ context.Context, jobID, status, errMsg string) (domain.SimulationJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	j, ok := s.jobs[jobID]
	if !ok {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if j.Status == "cancelled" && status == "completed" {
		return j, nil
	}
	now := time.Now().UTC()
	j.Status = status
	j.ErrorMessage = errMsg
	j.FinishedAt = &now
	j.UpdatedAt = now
	s.jobs[jobID] = j
	return j, nil
}

func (s *Store) RecoverIncompleteJobs(_ context.Context) ([]domain.SimulationJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	var toResume []domain.SimulationJob
	for id, j := range s.jobs {
		if j.Status != "queued" && j.Status != "running" {
			continue
		}
		tl, ok := s.timelines[j.TimelineID]
		if !ok {
			continue
		}
		completed := tl.CurrentTick - j.StartTick
		if completed < 0 {
			completed = 0
		}
		j.CurrentTick = tl.CurrentTick
		j.CompletedTicks = completed
		j.UpdatedAt = now
		if tl.CurrentTick >= j.TargetTick {
			j.Status = "completed"
			j.FinishedAt = &now
			s.jobs[id] = j
			continue
		}
		j.Status = "queued"
		s.jobs[id] = j
		toResume = append(toResume, j)
	}
	slices.SortFunc(toResume, func(a, b domain.SimulationJob) int {
		if a.CreatedAt.Before(b.CreatedAt) {
			return -1
		}
		if a.CreatedAt.After(b.CreatedAt) {
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return toResume, nil
}

// --- Export & Import ---

func (s *Store) BuildExportDocument(_ context.Context, universeID, userID string) (domain.UniverseExportDocument, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, _, err := s.universeAccessLocked(universeID, userID)
	if err != nil {
		return domain.UniverseExportDocument{}, err
	}

	var tls []domain.Timeline
	for _, tl := range s.timelines {
		if tl.UniverseID == universeID {
			tls = append(tls, cloneJSON(tl))
		}
	}
	slices.SortFunc(tls, func(a, b domain.Timeline) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.Before(b.CreatedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})

	expTimelines := make([]domain.ExportTimeline, len(tls))
	for i, tl := range tls {
		evs := cloneJSON(s.events[tl.ID])
		slices.SortFunc(evs, func(a, b domain.TimelineEvent) int { return cmp.Compare(a.ID, b.ID) })
		expEvs := make([]domain.ExportEvent, len(evs))
		for j, ev := range evs {
			expEvs[j] = domain.ExportEvent{
				ID:           ev.ID,
				Name:         ev.Name,
				Description:  ev.Description,
				EventType:    ev.EventType,
				Trigger:      ev.Trigger,
				Effects:      ev.Effects,
				Status:       ev.Status,
				ExecutedTick: ev.ExecutedTick,
			}
		}

		exs := cloneJSON(s.executions[tl.ID])
		expExs := make([]domain.ExportEventExecution, len(exs))
		for j, ex := range exs {
			expExs[j] = domain.ExportEventExecution{
				EventID:      ex.EventID,
				EventName:    ex.EventName,
				EventType:    ex.EventType,
				ExecutedTick: ex.ExecutedTick,
				Effects:      ex.Effects,
			}
		}

		var snaps []domain.ExportSnapshot
		for _, sp := range s.snapshots[tl.ID] {
			snaps = append(snaps, domain.ExportSnapshot{
				Tick:      sp.Tick,
				StateHash: sp.StateHash,
				State:     cloneJSON(sp.State),
			})
		}
		slices.SortFunc(snaps, func(a, b domain.ExportSnapshot) int { return cmp.Compare(a.Tick, b.Tick) })
		if snaps == nil {
			snaps = []domain.ExportSnapshot{}
		}

		expTimelines[i] = domain.ExportTimeline{
			RefID:       tl.ID,
			ParentRefID: tl.ParentTimelineID,
			ForkTick:    tl.ForkTick,
			CurrentTick: tl.CurrentTick,
			Name:        tl.Name,
			Description: tl.Description,
			Status:      tl.Status,
			Rules:       tl.Rules,
			Events:      expEvs,
			Executions:  expExs,
			Snapshots:   snaps,
		}
	}

	return domain.UniverseExportDocument{
		Format:        "chronos.universe.export",
		SchemaVersion: domain.SchemaVersion,
		Universe: domain.ExportUniverseMeta{
			Name:        u.Name,
			Description: u.Description,
			Seed:        u.Seed,
		},
		InitialConfig: cloneJSON(u.InitialConfig),
		Timelines:     expTimelines,
	}, nil
}

func (s *Store) ImportUniverseDocument(_ context.Context, userID string, doc domain.UniverseExportDocument) (domain.Universe, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	u := domain.Universe{
		ID:            uuid.NewString(),
		OwnerID:       userID,
		Name:          strings.TrimSpace(doc.Universe.Name),
		Description:   doc.Universe.Description,
		Seed:          doc.Universe.Seed,
		SchemaVersion: domain.SchemaVersion,
		InitialConfig: cloneJSON(doc.InitialConfig),
		AccessRole:    "owner",
		TimelineCount: len(doc.Timelines),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if owner, ok := s.users[userID]; ok {
		u.OwnerUsername = owner.Username
	}
	s.universes[u.ID] = u

	refToNewID := make(map[string]string, len(doc.Timelines))
	for _, et := range doc.Timelines {
		refToNewID[et.RefID] = uuid.NewString()
	}

	for idx, et := range doc.Timelines {
		newTID := refToNewID[et.RefID]
		var parentID *string
		if et.ParentRefID != nil && *et.ParentRefID != "" {
			pid := refToNewID[*et.ParentRefID]
			parentID = &pid
		}
		status := et.Status
		if status != "active" && status != "archived" {
			status = "active"
		}
		tl := domain.Timeline{
			ID:               newTID,
			UniverseID:       u.ID,
			ParentTimelineID: parentID,
			ForkTick:         et.ForkTick,
			Name:             et.Name,
			Description:      et.Description,
			CurrentTick:      et.CurrentTick,
			Rules:            cloneJSON(et.Rules),
			Status:           status,
			CreatedAt:        now.Add(time.Duration(idx) * time.Millisecond),
			UpdatedAt:        now,
		}

		snapMap := make(map[int64]domain.Snapshot, len(et.Snapshots))
		for _, sp := range et.Snapshots {
			raw, hash, err := engine.SerializeCanonical(sp.State)
			if err != nil {
				return domain.Universe{}, err
			}
			snapMap[sp.Tick] = domain.Snapshot{
				ID:         uuid.NewString(),
				TimelineID: newTID,
				Tick:       sp.Tick,
				State:      cloneJSON(sp.State),
				StateJSON:  raw,
				StateHash:  hash,
				CreatedAt:  now,
			}
			if sp.Tick == tl.CurrentTick {
				tl.LatestStateHash = hash
			}
		}

		evs := make([]domain.TimelineEvent, len(et.Events))
		for i, ev := range et.Events {
			evs[i] = domain.TimelineEvent{
				ID:           ev.ID,
				RecordID:     uuid.NewString(),
				TimelineID:   newTID,
				Name:         ev.Name,
				Description:  ev.Description,
				EventType:    ev.EventType,
				Trigger:      cloneJSON(ev.Trigger),
				Effects:      cloneJSON(ev.Effects),
				Status:       ev.Status,
				ExecutedTick: ev.ExecutedTick,
				CreatedAt:    now,
			}
		}

		exs := make([]domain.EventExecutionRecord, len(et.Executions))
		for i, ex := range et.Executions {
			exs[i] = domain.EventExecutionRecord{
				ID:           uuid.NewString(),
				TimelineID:   newTID,
				EventID:      ex.EventID,
				EventName:    ex.EventName,
				EventType:    ex.EventType,
				ExecutedTick: ex.ExecutedTick,
				Effects:      cloneJSON(ex.Effects),
				CreatedAt:    now,
			}
		}

		s.timelines[newTID] = tl
		s.snapshots[newTID] = snapMap
		s.events[newTID] = evs
		s.executions[newTID] = exs
	}

	return cloneJSON(u), nil
}
