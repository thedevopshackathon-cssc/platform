// Package config reads the api's settings from environment variables and the event file.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is everything the api needs to start.
type Config struct {
	ListenAddr     string
	DatabaseURL    string
	ChallengeDir   string
	ThemeFile      string
	EventFile      string
	SessionSecret  string // signs CSRF tokens and derives team seeds; must stay secret
	CookieSecure   bool
	TrustProxy     bool     // take the client address from X-Forwarded-For (set when Caddy sits in front)
	AllowedOrigins []string // for WebSocket origin checks and CORS in development
	AdminEmail     string   // created at start-up when no admin exists
	AdminPassword  string
	Event          Event
}

// Event is the part of config/event.yaml the api uses.
type Event struct {
	Name        string
	Edition     int
	TeamMaxSize int
	Scoring     Scoring
	Round1      Round
}

// Scoring holds the percentages from config/event.yaml.
type Scoring struct {
	FirstSolverBonusPercent  int
	BonusDecayMinutes        int
	HintCostPercent          int
	LeaderboardFreezeMinutes int
}

// Round holds the settings of one round.
type Round struct {
	WaveSize int
}

type eventFile struct {
	Event struct {
		Name    string `yaml:"name"`
		Edition int    `yaml:"edition"`
	} `yaml:"event"`
	Teams struct {
		MaxSize int `yaml:"maxSize"`
	} `yaml:"teams"`
	Scoring struct {
		FirstSolverBonusPercent  int `yaml:"firstSolverBonusPercent"`
		BonusDecayMinutes        int `yaml:"bonusDecayMinutes"`
		HintCostPercent          int `yaml:"hintCostPercent"`
		LeaderboardFreezeMinutes int `yaml:"leaderboardFreezeMinutes"`
	} `yaml:"scoring"`
	Rounds struct {
		Round1 struct {
			WaveSize int `yaml:"waveSize"`
		} `yaml:"round1"`
	} `yaml:"rounds"`
}

func env(name string, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

// Load reads the environment. Required settings missing give an error that names them.
func Load() (*Config, error) {
	config := &Config{
		ListenAddr:    env("HK_LISTEN_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("HK_DATABASE_URL"),
		ChallengeDir:  env("HK_CHALLENGES_DIR", "../../../challenges-private/linux"),
		ThemeFile:     env("HK_THEME_FILE", "../../themes/gotham/theme.yaml"),
		EventFile:     env("HK_EVENT_FILE", "../../config/event.yaml"),
		SessionSecret: os.Getenv("HK_SESSION_SECRET"),
		AdminEmail:    os.Getenv("HK_ADMIN_EMAIL"),
		AdminPassword: os.Getenv("HK_ADMIN_PASSWORD"),
	}
	config.CookieSecure, _ = strconv.ParseBool(env("HK_COOKIE_SECURE", "false"))
	config.TrustProxy, _ = strconv.ParseBool(env("HK_TRUST_PROXY", "false"))
	for _, origin := range strings.Split(os.Getenv("HK_ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			config.AllowedOrigins = append(config.AllowedOrigins, origin)
		}
	}

	var missing []string
	if config.DatabaseURL == "" {
		missing = append(missing, "HK_DATABASE_URL")
	}
	if len(config.SessionSecret) < 32 {
		missing = append(missing, "HK_SESSION_SECRET (at least 32 characters)")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("config: missing %s", strings.Join(missing, ", "))
	}

	event, err := loadEvent(config.EventFile)
	if err != nil {
		return nil, err
	}
	config.Event = event

	return config, nil
}

func loadEvent(file string) (Event, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Event{}, fmt.Errorf("config: read event file: %w", err)
	}
	var parsed eventFile
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return Event{}, fmt.Errorf("config: parse event file: %w", err)
	}

	return Event{
		Name:        parsed.Event.Name,
		Edition:     parsed.Event.Edition,
		TeamMaxSize: parsed.Teams.MaxSize,
		Scoring: Scoring{
			FirstSolverBonusPercent:  parsed.Scoring.FirstSolverBonusPercent,
			BonusDecayMinutes:        parsed.Scoring.BonusDecayMinutes,
			HintCostPercent:          parsed.Scoring.HintCostPercent,
			LeaderboardFreezeMinutes: parsed.Scoring.LeaderboardFreezeMinutes,
		},
		Round1: Round{WaveSize: parsed.Rounds.Round1.WaveSize},
	}, nil
}

// Load2ForTest reads only the event file; tests use it so they need no environment variables.
func Load2ForTest(file string) (Event, error) { return loadEvent(file) }
