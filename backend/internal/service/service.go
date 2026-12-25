package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chronos/backend/internal/auth"
	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/engine"
	"github.com/chronos/backend/internal/jobs"
	"github.com/chronos/backend/internal/repository"
	"github.com/google/uuid"
)

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

type ChronosService struct {
	authRepo     *repository.AuthRepository
	universeRepo *repository.UniverseRepository
	timelineRepo *repository.TimelineRepository
	jobRepo      *repository.JobRepository
	runner       *jobs.Runner
	sessionTTL   time.Duration
	maxJobTicks  int64
}

func NewChronosService(
	authRepo *repository.AuthRepository,
	universeRepo *repository.UniverseRepository,
	timelineRepo *repository.TimelineRepository,
	jobRepo *repository.JobRepository,
	runner *jobs.Runner,
	sessionTTL time.Duration,
	maxJobTicks int64,
) *ChronosService {
	return &ChronosService{
		authRepo:     authRepo,
		universeRepo: universeRepo,
		timelineRepo: timelineRepo,
		jobRepo:      jobRepo,
		runner:       runner,
		sessionTTL:   sessionTTL,
		maxJobTicks:  maxJobTicks,
	}
}

func (s *ChronosService) Runner() *jobs.Runner {
	return s.runner
}

func (s *ChronosService) MaxJobTicks() int64 {
	return s.maxJobTicks
}

// --- Authentication & Profile ---

type AuthResult struct {
	User         domain.User `json:"user"`
	SessionToken string      `json:"-"`
	CSRFToken    string      `json:"csrf_token"`
	ExpiresAt    time.Time   `json:"expires_at"`
}

func (s *ChronosService) Register(ctx context.Context, email, username, displayName, password, ua, ip string) (AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	username = strings.ToLower(strings.TrimSpace(username))
	displayName = strings.TrimSpace(displayName)

	if !strings.Contains(email, "@") || len(email) < 5 || len(email) > 254 {
		return AuthResult{}, ValidationError{Message: "valid email address is required"}
	}
	if err := engine.ValidateKey(username); err != nil || len(username) < 3 || len(username) > 32 {
		return AuthResult{}, ValidationError{Message: "username must be 3-32 alphanumeric characters (dashes/underscores allowed)"}
	}
	if displayName == "" {
		displayName = username
	}
	if len(displayName) > 80 {
		return AuthResult{}, ValidationError{Message: "display_name must be at most 80 characters"}
	}

	pwHash, err := auth.HashPassword(password)
	if err != nil {
		return AuthResult{}, ValidationError{Message: err.Error()}
	}

	user, err := s.authRepo.CreateUser(ctx, domain.User{
		Email:        email,
		Username:     username,
		DisplayName:  displayName,
		PasswordHash: pwHash,
	})
	if err != nil {
		return AuthResult{}, err
	}

	return s.createSessionForUser(ctx, user, ua, ip)
}

func (s *ChronosService) Login(ctx context.Context, identifier, password, ua, ip string) (AuthResult, error) {
	if strings.TrimSpace(identifier) == "" || password == "" {
		return AuthResult{}, ValidationError{Message: "identifier and password are required"}
	}
	user, err := s.authRepo.GetUserByEmailOrUsername(ctx, identifier)
	if err != nil {
		return AuthResult{}, repository.ErrForbidden
	}
	if !auth.VerifyPassword(password, user.PasswordHash) {
		return AuthResult{}, repository.ErrForbidden
	}
	return s.createSessionForUser(ctx, user, ua, ip)
}

func (s *ChronosService) createSessionForUser(ctx context.Context, user domain.User, ua, ip string) (AuthResult, error) {
	token, tokenHash, err := auth.GenerateSecureToken()
	if err != nil {
		return AuthResult{}, err
	}
	csrf, csrfHash, err := auth.GenerateSecureToken()
	if err != nil {
		return AuthResult{}, err
	}
	expiresAt := time.Now().Add(s.sessionTTL)
	_, err = s.authRepo.CreateSession(ctx, domain.Session{
		UserID:        user.ID,
		TokenHash:     tokenHash,
		CSRFTokenHash: csrfHash,
		UserAgent:     ua,
		IPAddress:     ip,
		ExpiresAt:     expiresAt,
	})
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		User:         user,
		SessionToken: token,
		CSRFToken:    csrf,
		ExpiresAt:    expiresAt,
	}, nil
}

func (s *ChronosService) AuthenticateSession(ctx context.Context, rawToken string) (domain.Session, domain.User, error) {
	if rawToken == "" {
		return domain.Session{}, domain.User{}, repository.ErrForbidden
	}
	tokenHash := auth.HashToken(rawToken)
	sess, user, err := s.authRepo.GetSessionAndUserByTokenHash(ctx, tokenHash)
	if err != nil {
		return domain.Session{}, domain.User{}, repository.ErrForbidden
	}
	s.authRepo.TouchSession(ctx, sess.ID)
	return sess, user, nil
}

func (s *ChronosService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return s.authRepo.DeleteSessionByTokenHash(ctx, auth.HashToken(rawToken))
}

func (s *ChronosService) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName string) (domain.User, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || len(displayName) > 80 {
		return domain.User{}, ValidationError{Message: "display_name must be 1-80 characters"}
	}
	return s.authRepo.UpdateUserProfile(ctx, userID, displayName)
}

func (s *ChronosService) ChangePassword(ctx context.Context, userID, currentSessionID uuid.UUID, currentPassword, newPassword string) error {
	user, err := s.authRepo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !auth.VerifyPassword(currentPassword, user.PasswordHash) {
		return ValidationError{Message: "current password is incorrect"}
	}
	pwHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return ValidationError{Message: err.Error()}
	}
	if err := s.authRepo.UpdateUserPassword(ctx, userID, pwHash); err != nil {
		return err
	}
	return s.authRepo.DeleteAllUserSessionsExcept(ctx, userID, currentSessionID)
}

// --- Authorization Helpers ---

func (s *ChronosService) RequireUniverseAccess(ctx context.Context, universeID, userID uuid.UUID, requireWrite bool) (string, error) {
	role, err := s.universeRepo.GetUserAccessRole(ctx, universeID, userID)
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", repository.ErrForbidden
	}
	if requireWrite && role != "owner" {
		return "", repository.ErrForbidden
	}
	return role, nil
}

func (s *ChronosService) RequireTimelineAccess(ctx context.Context, timelineID, userID uuid.UUID, requireWrite bool) (domain.Timeline, string, error) {
	tl, err := s.timelineRepo.GetTimelineByID(ctx, timelineID)
	if err != nil {
		return domain.Timeline{}, "", err
	}
	role, err := s.RequireUniverseAccess(ctx, tl.UniverseID, userID, requireWrite)
	if err != nil {
		return domain.Timeline{}, "", err
	}
	return tl, role, nil
}

// --- Universes ---

type CreateUniverseInput struct {
	Name          string
	Description   string
	Seed          int64
	InitialConfig *domain.RuleConfig
	Factions      []domain.Faction
	Relationships []domain.Relationship
	Rules         []domain.SimulationRule
	RootName      string
}

func (s *ChronosService) CreateUniverse(ctx context.Context, ownerID uuid.UUID, in CreateUniverseInput) (domain.Universe, domain.Timeline, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return domain.Universe{}, domain.Timeline{}, ValidationError{Message: "universe name must be 1-120 characters"}
	}
	cfg := domain.DefaultRuleConfig()
	if in.InitialConfig != nil {
		cfg = *in.InitialConfig
	}
	if err := engine.ValidateRuleConfig(cfg); err != nil {
		return domain.Universe{}, domain.Timeline{}, ValidationError{Message: err.Error()}
	}
	for _, r := range in.Rules {
		if err := engine.ValidateSimulationRule(r); err != nil {
			return domain.Universe{}, domain.Timeline{}, ValidationError{Message: err.Error()}
		}
	}
	if _, err := engine.BuildInitialState(in.Seed, in.Factions, in.Relationships); err != nil {
		return domain.Universe{}, domain.Timeline{}, ValidationError{Message: err.Error()}
	}

	return s.universeRepo.CreateUniverseWithRoot(ctx, repository.CreateUniverseParams{
		Universe: domain.Universe{
			OwnerID:       ownerID,
			Name:          name,
			Description:   strings.TrimSpace(in.Description),
			Seed:          in.Seed,
			SchemaVersion: domain.CurrentSchemaVersion,
			InitialConfig: cfg,
		},
		Factions:      in.Factions,
		Relationships: in.Relationships,
		Rules:         in.Rules,
		RootName:      strings.TrimSpace(in.RootName),
	})
}

func (s *ChronosService) ListUniverses(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]domain.Universe, error) {
	return s.universeRepo.ListUniversesForUser(ctx, userID, includeArchived)
}

type UniverseDetails struct {
	Universe      domain.Universe         `json:"universe"`
	Factions      []domain.Faction        `json:"factions"`
	Relationships []domain.Relationship   `json:"relationships"`
	Timelines     []domain.Timeline       `json:"timelines"`
	Rules         []domain.SimulationRule `json:"rules"`
}

func (s *ChronosService) GetUniverseDetails(ctx context.Context, universeID, userID uuid.UUID) (UniverseDetails, error) {
	role, err := s.RequireUniverseAccess(ctx, universeID, userID, false)
	if err != nil {
		return UniverseDetails{}, err
	}
	u, err := s.universeRepo.GetUniverseByID(ctx, universeID)
	if err != nil {
		return UniverseDetails{}, err
	}
	u.AccessRole = role
	return s.loadUniverseDetails(ctx, u)
}

func (s *ChronosService) GetSharedUniverseByToken(ctx context.Context, rawToken string) (UniverseDetails, error) {
	if rawToken == "" {
		return UniverseDetails{}, repository.ErrNotFound
	}
	u, err := s.universeRepo.GetUniverseByShareTokenHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return UniverseDetails{}, err
	}
	return s.loadUniverseDetails(ctx, u)
}

func (s *ChronosService) ListSharedSnapshots(ctx context.Context, rawToken string, timelineID uuid.UUID) ([]domain.SnapshotMetadata, error) {
	if rawToken == "" {
		return nil, repository.ErrNotFound
	}
	u, err := s.universeRepo.GetUniverseByShareTokenHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return nil, err
	}
	tl, err := s.timelineRepo.GetTimelineByID(ctx, timelineID)
	if err != nil {
		return nil, err
	}
	if tl.UniverseID != u.ID {
		return nil, repository.ErrForbidden
	}
	return s.timelineRepo.ListSnapshotMetadata(ctx, timelineID)
}

func (s *ChronosService) GetSharedSnapshot(ctx context.Context, rawToken string, timelineID uuid.UUID, tick int64) (domain.Snapshot, error) {
	if rawToken == "" {
		return domain.Snapshot{}, repository.ErrNotFound
	}
	u, err := s.universeRepo.GetUniverseByShareTokenHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return domain.Snapshot{}, err
	}
	tl, err := s.timelineRepo.GetTimelineByID(ctx, timelineID)
	if err != nil {
		return domain.Snapshot{}, err
	}
	if tl.UniverseID != u.ID {
		return domain.Snapshot{}, repository.ErrForbidden
	}
	return s.timelineRepo.GetSnapshotByTick(ctx, timelineID, tick)
}

func (s *ChronosService) loadUniverseDetails(ctx context.Context, u domain.Universe) (UniverseDetails, error) {
	factions, err := s.universeRepo.ListFactions(ctx, u.ID)
	if err != nil {
		return UniverseDetails{}, err
	}
	rels, err := s.universeRepo.ListRelationships(ctx, u.ID)
	if err != nil {
		return UniverseDetails{}, err
	}
	timelines, err := s.timelineRepo.ListTimelinesByUniverse(ctx, u.ID)
	if err != nil {
		return UniverseDetails{}, err
	}
	rules, err := s.timelineRepo.ListRulesByUniverse(ctx, u.ID)
	if err != nil {
		return UniverseDetails{}, err
	}
	return UniverseDetails{
		Universe:      u,
		Factions:      factions,
		Relationships: rels,
		Timelines:     timelines,
		Rules:         rules,
	}, nil
}

type UpdateUniverseInput struct {
	Name          *string
	Description   *string
	Seed          *int64
	InitialConfig *domain.RuleConfig
	IsArchived    *bool
}

func (s *ChronosService) UpdateUniverse(ctx context.Context, universeID, userID uuid.UUID, in UpdateUniverseInput) (domain.Universe, error) {
	if _, err := s.RequireUniverseAccess(ctx, universeID, userID, true); err != nil {
		return domain.Universe{}, err
	}
	u, err := s.universeRepo.GetUniverseByID(ctx, universeID)
	if err != nil {
		return domain.Universe{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 120 {
			return domain.Universe{}, ValidationError{Message: "universe name must be 1-120 characters"}
		}
		u.Name = n
	}
	if in.Description != nil {
		u.Description = strings.TrimSpace(*in.Description)
	}
	if in.Seed != nil {
		u.Seed = *in.Seed
	}
	if in.InitialConfig != nil {
		if err := engine.ValidateRuleConfig(*in.InitialConfig); err != nil {
			return domain.Universe{}, ValidationError{Message: err.Error()}
		}
		u.InitialConfig = *in.InitialConfig
	}
	if in.IsArchived != nil {
		u.IsArchived = *in.IsArchived
	}
	return s.universeRepo.UpdateUniverse(ctx, u)
}

func (s *ChronosService) DeleteUniverse(ctx context.Context, universeID, userID uuid.UUID) error {
	if _, err := s.RequireUniverseAccess(ctx, universeID, userID, true); err != nil {
		return err
	}
	return s.universeRepo.DeleteUniverse(ctx, universeID)
}

func (s *ChronosService) DuplicateUniverse(ctx context.Context, universeID, userID uuid.UUID, newName string) (domain.Universe, error) {
	if _, err := s.RequireUniverseAccess(ctx, universeID, userID, false); err != nil {
		return domain.Universe{}, err
	}
	doc, err := s.universeRepo.ExportUniverse(ctx, s.timelineRepo, universeID)
	if err != nil {
		return domain.Universe{}, err
	}
	if strings.TrimSpace(newName) != "" {
		doc.Universe.Name = strings.TrimSpace(newName)
	} else {
		doc.Universe.Name = doc.Universe.Name + " (Copy)"
	}
	if len(doc.Universe.Name) > 120 {
		doc.Universe.Name = doc.Universe.Name[:120]
	}
	return s.universeRepo.ImportUniverse(ctx, userID, doc)
}

func (s *ChronosService) ReplaceInitialEntities(ctx context.Context, universeID, userID uuid.UUID, factions []domain.Faction, rels []domain.Relationship) error {
	if _, err := s.RequireUniverseAccess(ctx, universeID, userID, true); err != nil {
		return err
	}
	u, err := s.universeRepo.GetUniverseByID(ctx, universeID)
	if err != nil {
		return err
	}
	if _, err := engine.BuildInitialState(u.Seed, factions, rels); err != nil {
		return ValidationError{Message: err.Error()}
	}
	return s.universeRepo.ReplaceInitialEntities(ctx, universeID, factions, rels)
}

// --- Sharing ---

func (s *ChronosService) CreateShare(ctx context.Context, universeID, ownerID uuid.UUID, targetIdentifier, label string) (domain.UniverseShare, error) {
	if _, err := s.RequireUniverseAccess(ctx, universeID, ownerID, true); err != nil {
		return domain.UniverseShare{}, err
	}
	share := domain.UniverseShare{
		UniverseID: universeID,
		Label:      strings.TrimSpace(label),
		Permission: "read",
		CreatedBy:  ownerID,
	}
	if strings.TrimSpace(targetIdentifier) != "" {
		targetUser, err := s.authRepo.GetUserByEmailOrUsername(ctx, targetIdentifier)
		if err != nil {
			return domain.UniverseShare{}, ValidationError{Message: "target user not found"}
		}
		if targetUser.ID == ownerID {
			return domain.UniverseShare{}, ValidationError{Message: "cannot share universe with yourself"}
		}
		share.SharedWithUserID = &targetUser.ID
		created, err := s.universeRepo.CreateShare(ctx, share)
		if err != nil {
			return domain.UniverseShare{}, err
		}
		created.SharedWithEmail = targetUser.Email
		created.SharedWithName = targetUser.DisplayName
		return created, nil
	}

	// Read-only link share (only hashed token persisted; plaintext returned once).
	rawToken, tokenHash, err := auth.GenerateSecureToken()
	if err != nil {
		return domain.UniverseShare{}, err
	}
	share.ShareTokenHash = tokenHash
	if share.Label == "" {
		share.Label = "Read-only share link"
	}
	created, err := s.universeRepo.CreateShare(ctx, share)
	if err != nil {
		return domain.UniverseShare{}, err
	}
	created.ShareToken = rawToken
	return created, nil
}

func (s *ChronosService) ListShares(ctx context.Context, universeID, ownerID uuid.UUID) ([]domain.UniverseShare, error) {
	if _, err := s.RequireUniverseAccess(ctx, universeID, ownerID, true); err != nil {
		return nil, err
	}
	return s.universeRepo.ListShares(ctx, universeID)
}

func (s *ChronosService) RevokeShare(ctx context.Context, universeID, shareID, ownerID uuid.UUID) error {
	if _, err := s.RequireUniverseAccess(ctx, universeID, ownerID, true); err != nil {
		return err
	}
	return s.universeRepo.RevokeShare(ctx, universeID, shareID)
}

// --- Timelines ---

func (s *ChronosService) ListTimelines(ctx context.Context, universeID, userID uuid.UUID) ([]domain.Timeline, error) {
	if _, err := s.RequireUniverseAccess(ctx, universeID, userID, false); err != nil {
		return nil, err
	}
	return s.timelineRepo.ListTimelinesByUniverse(ctx, universeID)
}

func (s *ChronosService) GetTimeline(ctx context.Context, timelineID, userID uuid.UUID) (domain.Timeline, error) {
	tl, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false)
	return tl, err
}

func (s *ChronosService) ForkTimeline(ctx context.Context, parentID, userID uuid.UUID, forkTick int64, name, description string, cfg *domain.RuleConfig) (domain.Timeline, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, parentID, userID, true); err != nil {
		return domain.Timeline{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return domain.Timeline{}, ValidationError{Message: "timeline name must be 1-120 characters"}
	}
	tl, err := s.timelineRepo.ForkTimeline(ctx, repository.ForkTimelineParams{
		ParentID:    parentID,
		ForkTick:    forkTick,
		Name:        name,
		Description: strings.TrimSpace(description),
		Config:      cfg,
	})
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return domain.Timeline{}, ValidationError{Message: err.Error()}
		}
		return domain.Timeline{}, err
	}
	return tl, nil
}

func (s *ChronosService) UpdateTimeline(ctx context.Context, timelineID, userID uuid.UUID, name, description, status string, cfg *domain.RuleConfig) (domain.Timeline, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true); err != nil {
		return domain.Timeline{}, err
	}
	if name != "" && len(strings.TrimSpace(name)) > 120 {
		return domain.Timeline{}, ValidationError{Message: "timeline name must be 1-120 characters"}
	}
	if status != "" && status != "active" && status != "archived" {
		return domain.Timeline{}, ValidationError{Message: "status must be active or archived"}
	}
	if cfg != nil {
		if err := engine.ValidateRuleConfig(*cfg); err != nil {
			return domain.Timeline{}, ValidationError{Message: err.Error()}
		}
	}
	return s.timelineRepo.UpdateTimeline(ctx, timelineID, strings.TrimSpace(name), strings.TrimSpace(description), status, cfg)
}

func (s *ChronosService) DeleteTimeline(ctx context.Context, timelineID, userID uuid.UUID) error {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true); err != nil {
		return err
	}
	return s.timelineRepo.DeleteTimeline(ctx, timelineID)
}

// --- Rules & Events ---

func (s *ChronosService) ListTimelineRules(ctx context.Context, timelineID, userID uuid.UUID) ([]domain.SimulationRule, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false); err != nil {
		return nil, err
	}
	return s.timelineRepo.ListRulesByTimeline(ctx, timelineID)
}

func (s *ChronosService) CreateTimelineRule(ctx context.Context, timelineID, userID uuid.UUID, rule domain.SimulationRule) (domain.SimulationRule, error) {
	tl, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true)
	if err != nil {
		return domain.SimulationRule{}, err
	}
	if err := engine.ValidateSimulationRule(rule); err != nil {
		return domain.SimulationRule{}, ValidationError{Message: err.Error()}
	}
	rule.UniverseID = tl.UniverseID
	rule.TimelineID = &tl.ID
	return s.timelineRepo.CreateRule(ctx, rule)
}

func (s *ChronosService) DeleteTimelineRule(ctx context.Context, timelineID, ruleID, userID uuid.UUID) error {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true); err != nil {
		return err
	}
	return s.timelineRepo.DeleteRule(ctx, timelineID, ruleID)
}

func (s *ChronosService) ListTimelineEvents(ctx context.Context, timelineID, userID uuid.UUID) ([]domain.TimelineEvent, []domain.EventExecution, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false); err != nil {
		return nil, nil, err
	}
	evs, err := s.timelineRepo.ListEventsByTimeline(ctx, timelineID)
	if err != nil {
		return nil, nil, err
	}
	execs, err := s.timelineRepo.ListEventExecutions(ctx, timelineID)
	if err != nil {
		return nil, nil, err
	}
	return evs, execs, nil
}

func (s *ChronosService) CreateTimelineEvent(ctx context.Context, timelineID, userID uuid.UUID, ev domain.TimelineEvent) (domain.TimelineEvent, error) {
	tl, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true)
	if err != nil {
		return domain.TimelineEvent{}, err
	}
	if err := engine.ValidateTimelineEvent(ev); err != nil {
		return domain.TimelineEvent{}, ValidationError{Message: err.Error()}
	}
	if ev.EventType == "scheduled" && ev.ScheduledTick != nil && *ev.ScheduledTick <= tl.CurrentTick {
		return domain.TimelineEvent{}, ValidationError{Message: fmt.Sprintf("scheduled_tick (%d) must be greater than timeline current_tick (%d)", *ev.ScheduledTick, tl.CurrentTick)}
	}
	ev.TimelineID = timelineID
	return s.timelineRepo.CreateEvent(ctx, ev)
}

func (s *ChronosService) DeleteTimelineEvent(ctx context.Context, timelineID, eventID, userID uuid.UUID) error {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true); err != nil {
		return err
	}
	return s.timelineRepo.DeleteEvent(ctx, timelineID, eventID)
}

// --- Snapshots & Replay ---

func (s *ChronosService) ListSnapshots(ctx context.Context, timelineID, userID uuid.UUID) ([]domain.SnapshotMetadata, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false); err != nil {
		return nil, err
	}
	return s.timelineRepo.ListSnapshotMetadata(ctx, timelineID)
}

func (s *ChronosService) GetSnapshot(ctx context.Context, timelineID uuid.UUID, tick int64, userID uuid.UUID) (domain.Snapshot, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false); err != nil {
		return domain.Snapshot{}, err
	}
	return s.timelineRepo.GetSnapshotByTick(ctx, timelineID, tick)
}

type ReplayResult struct {
	TimelineID    uuid.UUID `json:"timeline_id"`
	FromTick      int64     `json:"from_tick"`
	ToTick        int64     `json:"to_tick"`
	TicksVerified int64     `json:"ticks_verified"`
	Consistent    bool      `json:"consistent"`
	MismatchTick  *int64    `json:"mismatch_tick,omitempty"`
	FinalHash     string    `json:"final_hash"`
}

// ReplayTimeline deterministically re-executes ticks from fork_tick..targetTick
// and verifies every canonical SHA-256 hash matches persisted snapshots.
func (s *ChronosService) ReplayTimeline(ctx context.Context, timelineID, userID uuid.UUID, toTick *int64) (ReplayResult, error) {
	tl, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false)
	if err != nil {
		return ReplayResult{}, err
	}
	target := tl.CurrentTick
	if toTick != nil {
		if *toTick < tl.ForkTick || *toTick > tl.CurrentTick {
			return ReplayResult{}, ValidationError{Message: fmt.Sprintf("to_tick must be between %d and %d", tl.ForkTick, tl.CurrentTick)}
		}
		target = *toTick
	}
	startSnap, err := s.timelineRepo.GetSnapshotByTick(ctx, timelineID, tl.ForkTick)
	if err != nil {
		return ReplayResult{}, err
	}
	rules, err := s.timelineRepo.ListRulesByTimeline(ctx, timelineID)
	if err != nil {
		return ReplayResult{}, err
	}
	events, err := s.timelineRepo.ListEventsByTimeline(ctx, timelineID)
	if err != nil {
		return ReplayResult{}, err
	}
	snapsMeta, err := s.timelineRepo.ListSnapshotMetadata(ctx, timelineID)
	if err != nil {
		return ReplayResult{}, err
	}
	hashByTick := make(map[int64]string, len(snapsMeta))
	for _, sm := range snapsMeta {
		hashByTick[sm.Tick] = sm.StateHash
	}

	curState := startSnap.State
	finalHash := startSnap.StateHash
	var verified int64
	for t := tl.ForkTick + 1; t <= target; t++ {
		out, err := engine.ExecuteTick(engine.TickInput{
			PreviousState: curState,
			Config:        tl.Config,
			Rules:         rules,
			Events:        events,
		})
		if err != nil {
			return ReplayResult{}, err
		}
		expectedHash, ok := hashByTick[t]
		if !ok || out.StateHash != expectedHash {
			mt := t
			return ReplayResult{
				TimelineID:    timelineID,
				FromTick:      tl.ForkTick,
				ToTick:        target,
				TicksVerified: verified,
				Consistent:    false,
				MismatchTick:  &mt,
				FinalHash:     out.StateHash,
			}, nil
		}
		curState = out.State
		finalHash = out.StateHash
		verified++
	}
	return ReplayResult{
		TimelineID:    timelineID,
		FromTick:      tl.ForkTick,
		ToTick:        target,
		TicksVerified: verified,
		Consistent:    true,
		FinalHash:     finalHash,
	}, nil
}

// --- Simulation Execution ---

func (s *ChronosService) StartSimulation(ctx context.Context, timelineID, userID uuid.UUID, ticks int64, async bool) (domain.SimulationJob, *domain.Snapshot, error) {
	if ticks < 1 || ticks > s.maxJobTicks {
		return domain.SimulationJob{}, nil, ValidationError{Message: fmt.Sprintf("ticks must be between 1 and %d", s.maxJobTicks)}
	}
	tl, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, true)
	if err != nil {
		return domain.SimulationJob{}, nil, err
	}
	if tl.Status == "archived" {
		return domain.SimulationJob{}, nil, ValidationError{Message: "cannot simulate an archived timeline"}
	}

	job, err := s.jobRepo.CreateJob(ctx, timelineID, userID, ticks)
	if err != nil {
		return domain.SimulationJob{}, nil, err
	}

	if !async && ticks == 1 {
		// Fast synchronous path for single-tick stepping while still protected by active job constraint.
		runningJob, err := s.jobRepo.MarkJobRunning(ctx, job.ID)
		if err != nil {
			return domain.SimulationJob{}, nil, err
		}
		rules, err := s.timelineRepo.ListRulesByTimeline(ctx, timelineID)
		if err != nil {
			_, _ = s.jobRepo.FailJob(ctx, job.ID, err.Error())
			return domain.SimulationJob{}, nil, err
		}
		events, err := s.timelineRepo.ListEventsByTimeline(ctx, timelineID)
		if err != nil {
			_, _ = s.jobRepo.FailJob(ctx, job.ID, err.Error())
			return domain.SimulationJob{}, nil, err
		}
		snap, err := s.timelineRepo.GetSnapshotByTick(ctx, timelineID, tl.CurrentTick)
		if err != nil {
			_, _ = s.jobRepo.FailJob(ctx, job.ID, err.Error())
			return domain.SimulationJob{}, nil, err
		}
		tickOut, err := engine.ExecuteTick(engine.TickInput{
			PreviousState: snap.State,
			Config:        tl.Config,
			Rules:         rules,
			Events:        events,
		})
		if err != nil {
			_, _ = s.jobRepo.FailJob(ctx, job.ID, err.Error())
			return domain.SimulationJob{}, nil, err
		}
		committed, err := s.timelineRepo.CommitTick(ctx, timelineID, &runningJob.ID, tickOut)
		if err != nil {
			_, _ = s.jobRepo.FailJob(ctx, job.ID, err.Error())
			return domain.SimulationJob{}, nil, err
		}
		completed, err := s.jobRepo.CompleteJob(ctx, runningJob.ID, committed.Tick)
		if err != nil {
			return domain.SimulationJob{}, nil, err
		}
		return completed, &committed, nil
	}

	s.runner.Enqueue(job.ID)
	return job, nil, nil
}

func (s *ChronosService) GetJob(ctx context.Context, jobID, userID uuid.UUID) (domain.SimulationJob, error) {
	job, err := s.jobRepo.GetJobByID(ctx, jobID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if _, _, err := s.RequireTimelineAccess(ctx, job.TimelineID, userID, false); err != nil {
		return domain.SimulationJob{}, err
	}
	return job, nil
}

func (s *ChronosService) ListTimelineJobs(ctx context.Context, timelineID, userID uuid.UUID) ([]domain.SimulationJob, error) {
	if _, _, err := s.RequireTimelineAccess(ctx, timelineID, userID, false); err != nil {
		return nil, err
	}
	return s.jobRepo.ListJobsByTimeline(ctx, timelineID, 25)
}

func (s *ChronosService) CancelJob(ctx context.Context, jobID, userID uuid.UUID) (domain.SimulationJob, error) {
	job, err := s.jobRepo.GetJobByID(ctx, jobID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if _, _, err := s.RequireTimelineAccess(ctx, job.TimelineID, userID, true); err != nil {
		return domain.SimulationJob{}, err
	}
	updated, err := s.jobRepo.RequestCancel(ctx, jobID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	s.runner.SignalCancel(jobID)
	return updated, nil
}

// --- Comparison ---

func (s *ChronosService) CompareTimelines(ctx context.Context, userID uuid.UUID, timelineIDs []uuid.UUID, tick *int64) (engine.ComparisonResult, error) {
	if len(timelineIDs) < 2 || len(timelineIDs) > 6 {
		return engine.ComparisonResult{}, ValidationError{Message: "compare requires between 2 and 6 timelines"}
	}
	items := make([]engine.ComparedTimelineData, 0, len(timelineIDs))
	for _, tlID := range timelineIDs {
		tl, _, err := s.RequireTimelineAccess(ctx, tlID, userID, false)
		if err != nil {
			return engine.ComparisonResult{}, err
		}
		targetTick := tl.CurrentTick
		if tick != nil {
			if *tick < 0 {
				return engine.ComparisonResult{}, ValidationError{Message: "tick must be >= 0"}
			}
			if *tick < targetTick {
				targetTick = *tick
			}
		}
		snap, err := s.timelineRepo.GetSnapshotByTick(ctx, tlID, targetTick)
		if err != nil {
			return engine.ComparisonResult{}, err
		}
		metas, err := s.timelineRepo.ListSnapshotMetadata(ctx, tlID)
		if err != nil {
			return engine.ComparisonResult{}, err
		}
		series := make([]engine.TimelineSeriesPoint, 0, len(metas))
		for _, m := range metas {
			if m.Tick > targetTick {
				break
			}
			series = append(series, engine.TimelineSeriesPoint{
				Tick:            m.Tick,
				StateHash:       m.StateHash,
				TotalPopulation: m.Summary.TotalPopulation,
				TotalFood:       m.Summary.TotalFood,
				TotalEnergy:     m.Summary.TotalEnergy,
				TotalMaterials:  m.Summary.TotalMaterials,
				AvgTechnology:   m.Summary.AvgTechnology,
				AvgStability:    m.Summary.AvgStability,
			})
		}
		execs, err := s.timelineRepo.ListEventExecutions(ctx, tlID)
		if err != nil {
			return engine.ComparisonResult{}, err
		}
		filteredExecs := make([]domain.EventExecution, 0, len(execs))
		for _, ex := range execs {
			if ex.Tick <= targetTick {
				filteredExecs = append(filteredExecs, ex)
			}
		}

		items = append(items, engine.ComparedTimelineData{
			TimelineID:     tl.ID.String(),
			Name:           tl.Name,
			CurrentTick:    tl.CurrentTick,
			ComparedTick:   targetTick,
			StateHash:      snap.StateHash,
			Summary:        snap.Summary,
			State:          snap.State,
			Series:         series,
			ExecutedEvents: filteredExecs,
		})
	}
	return engine.CompareTimelines(items), nil
}

// --- Import & Export ---

func (s *ChronosService) ExportUniverse(ctx context.Context, universeID, userID uuid.UUID) (repository.ExportDocument, error) {
	if _, err := s.RequireUniverseAccess(ctx, universeID, userID, false); err != nil {
		return repository.ExportDocument{}, err
	}
	return s.universeRepo.ExportUniverse(ctx, s.timelineRepo, universeID)
}

func (s *ChronosService) ImportUniverse(ctx context.Context, userID uuid.UUID, doc repository.ExportDocument) (domain.Universe, error) {
	u, err := s.universeRepo.ImportUniverse(ctx, userID, doc)
	if err != nil {
		return domain.Universe{}, ValidationError{Message: err.Error()}
	}
	return u, nil
}
