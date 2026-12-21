package play

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/thedevopshackathon-cssc/platform/services/api/internal/auth"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/config"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/events"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/mail"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/sim"
	"github.com/thedevopshackathon-cssc/platform/services/api/internal/store"
)

// Service holds everything the handlers need to run the event.
type Service struct {
	Store    *store.Store
	Sim      *sim.Sim
	Sessions *auth.Sessions
	Hasher   *auth.Hasher
	Hub      *events.Hub
	Config   *config.Config
	// Mailer sends verification codes. Set it to an SMTP sender at start-up; the default only writes to the log.
	Mailer mail.Sender

	mailBudget *hourlyBudget
	mailWait   sync.WaitGroup
	timers     roundTimers
	drivers    driverLocks

	verifyLimiter *auth.Limiter

	// The round status is read for every keystroke, so it is kept for a second (and dropped when an organiser changes it).
	roundMu      sync.Mutex
	roundRunning bool
	roundCheckAt time.Time

	mu    sync.Mutex
	live  map[string]*liveTerminal
	locks map[string]*sync.Mutex
}

// New creates the service. Call SyncCatalog and EnsureAdmin once at start-up.
func New(storage *store.Store, simulator *sim.Sim, sessions *auth.Sessions, hub *events.Hub, config *config.Config) *Service {
	return &Service{
		Store:         storage,
		Sim:           simulator,
		Sessions:      sessions,
		Hasher:        auth.NewHasher(4),
		Hub:           hub,
		Config:        config,
		Mailer:        mail.Log{Logger: slog.Default()},
		mailBudget:    &hourlyBudget{limit: config.MailBudgetPerHour},
		verifyLimiter: auth.NewLimiter(500*time.Millisecond, 6),
		live:          map[string]*liveTerminal{},
		locks:         map[string]*sync.Mutex{},
	}
}

// SyncCatalog copies the challenge files into the database, so releases and progress can refer to them.
func (service *Service) SyncCatalog(ctx context.Context) error {
	challenges, err := service.Sim.Catalog()
	if err != nil {
		return err
	}
	for _, challenge := range challenges {
		path, err := service.Sim.FilePath(challenge.ID)
		if err != nil {
			return err
		}
		file, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var generic any
		if err := yaml.Unmarshal(file, &generic); err != nil {
			return err
		}
		body, err := json.Marshal(normalize(generic))
		if err != nil {
			return err
		}
		version := max(challenge.PackVersion, 1)
		_, err = service.Store.Pool.Exec(ctx, `
			INSERT INTO challenges (id, pack_version, track, difficulty, points, round, step_count, body)
			VALUES ($1, $2, $3, $4, $5, 1, $6, $7)
			ON CONFLICT (id, pack_version) DO UPDATE SET track = $3, difficulty = $4, points = $5, step_count = $6, body = $7`,
			challenge.ID, version, challenge.Track, challenge.Difficulty, challenge.Points, len(challenge.Steps), body)
		if err != nil {
			return fmt.Errorf("play: sync challenge %s: %w", challenge.ID, err)
		}
	}

	return nil
}

// normalize turns the map[any]any that YAML can produce into something JSON can encode.
func normalize(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			typed[key] = normalize(item)
		}
		return typed
	case map[any]any:
		converted := map[string]any{}
		for key, item := range typed {
			converted[fmt.Sprint(key)] = normalize(item)
		}
		return converted
	case []any:
		for index, item := range typed {
			typed[index] = normalize(item)
		}
		return typed
	}

	return value
}

// EnsureAdmin creates the first admin account from the environment when there is none.
func (service *Service) EnsureAdmin(ctx context.Context) error {
	var count int
	if err := service.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM admin_users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 || service.Config.AdminEmail == "" || service.Config.AdminPassword == "" {
		return nil
	}
	hash, err := service.Hasher.Hash(service.Config.AdminPassword)
	if err != nil {
		return err
	}
	_, err = service.Store.Pool.Exec(ctx, `INSERT INTO admin_users (email, password_hash, role) VALUES ($1, $2, 'owner')`, service.Config.AdminEmail, hash)

	return err
}

// keyLock returns a mutex for one key, so work on the same team and challenge never runs twice at once.
func (service *Service) keyLock(key string) *sync.Mutex {
	service.mu.Lock()
	defer service.mu.Unlock()
	lock := service.locks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		service.locks[key] = lock
	}

	return lock
}
