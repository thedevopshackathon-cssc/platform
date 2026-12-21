// Package config reads the api's settings from environment variables and the event file.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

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
	// Mail server for verification codes. With no host set, codes are only written to the api log (local work).
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string // for example "The DevOps Hackathon <hello@example.org>"
	// MailBudgetPerHour caps the verification and reset emails the whole api sends in an hour, so registration cannot be used
	// to burn the mail account's daily quota or to flood strangers.
	MailBudgetPerHour int
	Event        Event
}

// Event is the part of config/event.yaml the api uses.
type Event struct {
	Name        string
	Edition     int
	PortalURL   string // where teams log in, for the links in emails
	TeamMinSize int // people per team, the leader included
	TeamMaxSize int
	MaxTeams    int // verified teams allowed; the next verification is refused once it is reached
	Scoring     Scoring
	Round1      Round
	Round2      Round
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
	WaveSize      int
	DurationHours float64
	// PlannedStart is the date in config/event.yaml. The real start is whenever the organisers press Start.
	PlannedStart time.Time
}

type eventFile struct {
	Event struct {
		Name    string `yaml:"name"`
		Edition int    `yaml:"edition"`
	} `yaml:"event"`
	URLs struct {
		Portal string `yaml:"portal"`
	} `yaml:"urls"`
	Teams struct {
		MinSize  int `yaml:"minSize"`
		MaxSize  int `yaml:"maxSize"`
		MaxTeams int `yaml:"maxTeams"`
	} `yaml:"teams"`
	Scoring struct {
		FirstSolverBonusPercent  int `yaml:"firstSolverBonusPercent"`
		BonusDecayMinutes        int `yaml:"bonusDecayMinutes"`
		HintCostPercent          int `yaml:"hintCostPercent"`
		LeaderboardFreezeMinutes int `yaml:"leaderboardFreezeMinutes"`
	} `yaml:"scoring"`
	Dates struct {
		Round1Start string `yaml:"round1Start"`
		Round2Start string `yaml:"round2Start"`
	} `yaml:"dates"`
	Rounds struct {
		Round1 struct {
			WaveSize      int     `yaml:"waveSize"`
			DurationHours float64 `yaml:"durationHours"`
		} `yaml:"round1"`
		Round2 struct {
			DurationHours float64 `yaml:"durationHours"`
		} `yaml:"round2"`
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
		SMTPHost:      os.Getenv("HK_SMTP_HOST"),
		SMTPUser:      os.Getenv("HK_SMTP_USER"),
		SMTPPassword:  os.Getenv("HK_SMTP_PASSWORD"),
		SMTPFrom:      os.Getenv("HK_SMTP_FROM"),
	}
	config.SMTPPort, _ = strconv.Atoi(env("HK_SMTP_PORT", "587"))
	config.MailBudgetPerHour, _ = strconv.Atoi(env("HK_MAIL_BUDGET_PER_HOUR", "120"))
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
		PortalURL:   strings.TrimRight(parsed.URLs.Portal, "/"),
		TeamMinSize: parsed.Teams.MinSize,
		TeamMaxSize: parsed.Teams.MaxSize,
		MaxTeams:    parsed.Teams.MaxTeams,
		Scoring: Scoring{
			FirstSolverBonusPercent:  parsed.Scoring.FirstSolverBonusPercent,
			BonusDecayMinutes:        parsed.Scoring.BonusDecayMinutes,
			HintCostPercent:          parsed.Scoring.HintCostPercent,
			LeaderboardFreezeMinutes: parsed.Scoring.LeaderboardFreezeMinutes,
		},
		Round1: Round{WaveSize: parsed.Rounds.Round1.WaveSize, DurationHours: parsed.Rounds.Round1.DurationHours, PlannedStart: parseDate(parsed.Dates.Round1Start)},
		Round2: Round{DurationHours: parsed.Rounds.Round2.DurationHours, PlannedStart: parseDate(parsed.Dates.Round2Start)},
	}, nil
}

// parseDate reads one date from the event file. A missing or unreadable date is the zero time, which means "not planned".
func parseDate(text string) time.Time {
	moment, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}

	return moment
}

// Load2ForTest reads only the event file; tests use it so they need no environment variables.
func Load2ForTest(file string) (Event, error) { return loadEvent(file) }
