// Package sim is the round 1 simulator: a small virtual Linux machine built from a challenge file.
// This is the Phase 2 spike. It supports one challenge (night-shift-onboarding) and about 17 commands.
package sim

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Challenge is the part of a challenge file the simulator reads.
type Challenge struct {
	ID          string             `yaml:"id"`
	Title       string             `yaml:"title"`
	Story       string             `yaml:"story"`
	Points      int                `yaml:"points"`
	Track       string             `yaml:"track"`
	Difficulty  string             `yaml:"difficulty"`
	PackVersion int                `yaml:"pack_version"`
	SeedVars    map[string]SeedVar `yaml:"seed_vars"`
	Machine     MachineSpec        `yaml:"machine"`
	Steps       []Step             `yaml:"steps"`
}

// SeedVar describes how one per-team value is chosen.
type SeedVar struct {
	Pick  []any `yaml:"pick"`
	Range []int `yaml:"range"`
	Hex   int   `yaml:"hex"`
}

// MachineSpec is the starting state of the machine.
type MachineSpec struct {
	Image     string                 `yaml:"image"`
	Hostname  string                 `yaml:"hostname"`
	Groups    []string               `yaml:"groups"`
	Users     []UserSpec             `yaml:"users"`
	Files     map[string]FileSpec    `yaml:"files"`
	Services  map[string]ServiceSpec `yaml:"services"`
	Processes []ProcessSpec          `yaml:"processes"`
	Mounts    []MountSpec            `yaml:"mounts"`
	Fill      []FillSpec             `yaml:"fill"`
	Archives  []ArchiveSpec          `yaml:"archives"`
	Firewall  *FirewallSpec          `yaml:"firewall"`
	Resolver  *ResolverSpec          `yaml:"resolver"`
	SSHKey    *SSHKeySpec            `yaml:"ssh_keypair"`
}

// UserSpec is one account (or several, with repeat).
type UserSpec struct {
	Name   string   `yaml:"name"`
	Shell  string   `yaml:"shell"`
	Groups []string `yaml:"groups"`
	Home   *bool    `yaml:"home"`
	Repeat any      `yaml:"repeat"`
}

// FileSpec is one file or folder.
type FileSpec struct {
	Content string `yaml:"content"`
	Owner   string `yaml:"owner"`
	Group   string `yaml:"group"`
	Mode    string `yaml:"mode"`
	Dir     bool   `yaml:"dir"`
	SizeMB  any    `yaml:"size_mb"`
}

// ServiceSpec is a systemd style unit.
type ServiceSpec struct {
	State       string `yaml:"state"`
	Enabled     *bool  `yaml:"enabled"`
	Exec        string `yaml:"exec"`
	Listens     any    `yaml:"listens"`
	User        string `yaml:"user"`
	Restart     string `yaml:"restart"`
	Description string `yaml:"description"`
}

// ProcessSpec is a background process present at the start.
type ProcessSpec struct {
	Name         string    `yaml:"name"`
	User         string    `yaml:"user"`
	Listens      any       `yaml:"listens"`
	CPU          int       `yaml:"cpu_percent"`
	Ignores      []string  `yaml:"ignores"`
	Zombies      int       `yaml:"zombie_children"`
	HoldsOpen    []string  `yaml:"holds_open"`
	HoldsDeleted *HeldSpec `yaml:"holds_deleted"`
	RespawnedBy  string    `yaml:"respawned_by"`
	Unit         string    `yaml:"unit"`
}

// HeldSpec is a deleted file a process still holds.
type HeldSpec struct {
	Path   string `yaml:"path"`
	SizeMB any    `yaml:"size_mb"`
}

// MountSpec is a small filesystem.
type MountSpec struct {
	Path   string `yaml:"path"`
	SizeMB int    `yaml:"size_mb"`
	Inodes int    `yaml:"inodes"`
}

// FillSpec fills a folder with filler.
type FillSpec struct {
	Path        string `yaml:"path"`
	SizeMB      int    `yaml:"size_mb"`
	Files       int    `yaml:"files"`
	NamePattern string `yaml:"name_pattern"`
}

// ArchiveSpec is a tar.gz backup.
type ArchiveSpec struct {
	Path         string            `yaml:"path"`
	Members      map[string]string `yaml:"members"`
	MTimeDaysAgo int               `yaml:"mtime_days_ago"`
}

// FirewallSpec is the ufw state.
type FirewallSpec struct {
	Active          bool   `yaml:"active"`
	DefaultIncoming string `yaml:"default_incoming"`
	Allow           []any  `yaml:"allow"`
}

// ResolverSpec is DNS configuration.
type ResolverSpec struct {
	Nameservers []string `yaml:"nameservers"`
	LocalDNS    *struct {
		Listen  string            `yaml:"listen"`
		Records map[string]string `yaml:"records"`
	} `yaml:"local_dns"`
}

// SSHKeySpec describes a key pair.
type SSHKeySpec struct {
	User       string `yaml:"user"`
	PrivateKey string `yaml:"private_key"`
}

// Step is one question or task.
type Step struct {
	N          int      `yaml:"n"`
	Kind       string   `yaml:"kind"`
	Weight     int      `yaml:"weight"`
	Prompt     string   `yaml:"prompt"`
	Hint       string   `yaml:"hint"`
	Options    []string `yaml:"options"`
	AnswerFrom string   `yaml:"answer_from"`
	Answer     string   `yaml:"answer"`
	Accept     string   `yaml:"accept"`
	Gate       any      `yaml:"gate"`
	Freeze     bool     `yaml:"freeze"`
}

// LoadChallenge reads one challenge file from a directory of challenge files.
func LoadChallenge(directory string, id string) (*Challenge, error) {
	// The id comes from a request, so it must be a plain challenge id and never a path.
	if !challengeIDPattern.MatchString(id) {
		return nil, fmt.Errorf("sim: invalid challenge id %q", id)
	}
	data, err := os.ReadFile(filepath.Join(directory, id+".yaml"))
	if err != nil {
		return nil, fmt.Errorf("sim: read challenge %s: %w", id, err)
	}

	var challenge Challenge
	if err := yaml.Unmarshal(data, &challenge); err != nil {
		return nil, fmt.Errorf("sim: parse challenge %s: %w", id, err)
	}

	return &challenge, nil
}

// LoadVocab reads the vocab map of a theme pack.
func LoadVocab(themeFile string) (map[string]string, error) {
	data, err := os.ReadFile(themeFile)
	if err != nil {
		return nil, fmt.Errorf("sim: read theme: %w", err)
	}

	var theme struct {
		Vocab map[string]string `yaml:"vocab"`
	}
	if err := yaml.Unmarshal(data, &theme); err != nil {
		return nil, fmt.Errorf("sim: parse theme: %w", err)
	}

	return theme.Vocab, nil
}

var challengeIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var placeholderPattern = regexp.MustCompile(`\{\{\s*([a-z_.0-9]+)\s*\}\}`)

// Values holds resolved seed variables and vocab words for one team.
type Values map[string]string

// Text replaces every {{placeholder}}, repeating because a seed pick may itself hold a vocab placeholder.
func (values Values) Text(text string) string {
	for round := 0; round < 5; round++ {
		replaced := placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
			name := placeholderPattern.FindStringSubmatch(match)[1]
			if value, found := values[name]; found {
				return value
			}

			return match
		})
		if replaced == text {
			break
		}

		text = replaced
	}

	return text
}

// ResolveSeeds picks every seed variable from the team seed. Same seed, same values, in any process.
func ResolveSeeds(challenge *Challenge, vocab map[string]string, seed int64) Values {
	values := Values{}
	for key, word := range vocab {
		values["vocab."+key] = word
	}

	// Visit names in sorted order so the random stream is the same every time.
	names := make([]string, 0, len(challenge.SeedVars))
	for name := range challenge.SeedVars {
		names = append(names, name)
	}
	sort.Strings(names)

	random := rand.New(rand.NewSource(seed))
	for _, name := range names {
		variable := challenge.SeedVars[name]

		switch {
		case len(variable.Pick) > 0:
			values[name] = fmt.Sprint(variable.Pick[random.Intn(len(variable.Pick))])
		case len(variable.Range) == 2:
			values[name] = strconv.Itoa(variable.Range[0] + random.Intn(variable.Range[1]-variable.Range[0]+1))
		case variable.Hex > 0:
			const digits = "0123456789abcdef"
			builder := strings.Builder{}
			for position := 0; position < variable.Hex; position++ {
				builder.WriteByte(digits[random.Intn(len(digits))])
			}
			values[name] = builder.String()
		}
	}

	// A seed pick may itself contain a vocab placeholder.
	for _, name := range names {
		values[name] = values.Text(values[name])
	}

	return values
}
