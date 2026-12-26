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
	CardName    string             `yaml:"card_name"`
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
	Image      string                 `yaml:"image"`
	Hostname   string                 `yaml:"hostname"`
	Groups     []string               `yaml:"groups"`
	Users      []UserSpec             `yaml:"users"`
	Files      map[string]FileSpec    `yaml:"files"`
	Services   map[string]ServiceSpec `yaml:"services"`
	Processes  []ProcessSpec          `yaml:"processes"`
	Mounts     []MountSpec            `yaml:"mounts"`
	Fill       []FillSpec             `yaml:"fill"`
	Archives   []ArchiveSpec          `yaml:"archives"`
	Firewall   *FirewallSpec          `yaml:"firewall"`
	Docker     *DockerSpec            `yaml:"docker"`
	Kubernetes *K8sSpec               `yaml:"kubernetes"`
	Repo       *RepoSpec              `yaml:"repo"`
	World      *WorldSpec             `yaml:"world"`
	Resolver   *ResolverSpec          `yaml:"resolver"`
	SSHKey     *SSHKeySpec            `yaml:"ssh_keypair"`
}

// RouteSpec is one answer of a small web application.
type RouteSpec struct {
	Status int    `yaml:"status"`
	Body   string `yaml:"body"`
	Delay  int    `yaml:"delay_seconds"`
}

// WorldSpec lists the other machines of the lab network.
type WorldSpec struct {
	Hosts []RemoteHostSpec `yaml:"hosts"`
}

// RemoteHostSpec is one machine and its ports.
type RemoteHostSpec struct {
	IP    string           `yaml:"ip"`
	Ports []RemotePortSpec `yaml:"ports"`
}

// RemotePortSpec is one port. State is open, closed or filtered. DaysLeft is negative for a certificate that has expired.
type RemotePortSpec struct {
	Port   int                  `yaml:"port"`
	State  string               `yaml:"state"`
	Banner string               `yaml:"banner"`
	Routes map[string]RouteSpec `yaml:"routes"`
	TLS    *struct {
		Names    []string `yaml:"names"`
		DaysLeft any      `yaml:"days_left"`
		Issuer   string   `yaml:"issuer"`
	} `yaml:"tls"`
}

// RepoSpec is a git repository in a folder of the machine, with its first commit already pushed to origin.
type RepoSpec struct {
	Root           string            `yaml:"root"`
	Org            string            `yaml:"org"`
	Name           string            `yaml:"name"`
	Message        string            `yaml:"message"`
	Secrets        map[string]string `yaml:"secrets"`
	PushMinutesAgo int               `yaml:"push_minutes_ago"`
	PushRuns       bool              `yaml:"push_runs"`
}

// K8sSpec is the cluster at the start: the images it can pull and the steps that led to the current state, oldest first.
type K8sSpec struct {
	Images     []DockerImageSpec `yaml:"images"`
	Namespaces []string          `yaml:"namespaces"`
	Steps      []K8sStep         `yaml:"steps"`
	MemoryMB   int               `yaml:"node_memory_mb"`
}

// K8sStep is one thing that happened to the cluster, some minutes ago.
type K8sStep struct {
	Apply      string `yaml:"apply"`
	Namespace  string `yaml:"namespace"`
	MinutesAgo int    `yaml:"minutes_ago"`
	SetImage   *struct {
		Namespace  string `yaml:"namespace"`
		Deployment string `yaml:"deployment"`
		Image      string `yaml:"image"`
	} `yaml:"set_image"`
	SetConfig *struct {
		Namespace string `yaml:"namespace"`
		Name      string `yaml:"name"`
		Key       string `yaml:"key"`
		Value     string `yaml:"value"`
	} `yaml:"set_config"`
}

// DockerSpec is the Docker state at the start: images known to the machine, containers, volumes.
type DockerSpec struct {
	Images     []DockerImageSpec     `yaml:"images"`
	Containers []DockerContainerSpec `yaml:"containers"`
	Volumes    []string              `yaml:"volumes"`
	// ComposeDir is a folder with a compose file. Containers with a project and service are matched to it.
	ComposeDir string   `yaml:"compose_dir"`
	Networks   []string `yaml:"networks"`
}

// DockerImageSpec is one image. Local defaults to true; an image that is not local can still be pulled.
type DockerImageSpec struct {
	Ref        string            `yaml:"ref"`
	SizeMB     int               `yaml:"size_mb"`
	Local      *bool             `yaml:"local"`
	User       string            `yaml:"user"`
	WorkDir    string            `yaml:"workdir"`
	Env        map[string]string `yaml:"env"`
	Cmd        []string          `yaml:"cmd"`
	Entrypoint []string          `yaml:"entrypoint"`
	Expose     []string          `yaml:"expose"`
	Files      map[string]string `yaml:"files"`
	AgeDays    int               `yaml:"age_days"`
}

// DockerContainerSpec is one container at the start. A container that is not running was stopped with ExitCode.
type DockerContainerSpec struct {
	Name      string            `yaml:"name"`
	Image     string            `yaml:"image"`
	Env       map[string]string `yaml:"env"`
	Ports     []string          `yaml:"ports"`
	Mounts    []string          `yaml:"mounts"`
	Restart   string            `yaml:"restart"`
	User      string            `yaml:"user"`
	Network   string            `yaml:"network"`
	Aliases   []string          `yaml:"aliases"`
	Cmd       []string          `yaml:"cmd"`
	Running   *bool             `yaml:"running"`
	State     string            `yaml:"state"`
	Project   string            `yaml:"project"`
	Service   string            `yaml:"service"`
	Health    bool              `yaml:"healthcheck"`
	ExitCode  int               `yaml:"exit_code"`
	Logs      []string          `yaml:"logs"`
	UpMinutes int               `yaml:"up_minutes"`
	Memory    string            `yaml:"memory"`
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
	Routes      map[string]RouteSpec `yaml:"routes"`
	Banner      string               `yaml:"banner"`
	State       string               `yaml:"state"`
	Enabled     *bool                `yaml:"enabled"`
	Exec        string               `yaml:"exec"`
	Listens     any                  `yaml:"listens"`
	User        string               `yaml:"user"`
	Restart     string               `yaml:"restart"`
	Description string               `yaml:"description"`
}

// ProcessSpec is a background process present at the start.
type ProcessSpec struct {
	Routes       map[string]RouteSpec `yaml:"routes"`
	Banner       string               `yaml:"banner"`
	Name         string               `yaml:"name"`
	User         string               `yaml:"user"`
	Listens      any                  `yaml:"listens"`
	CPU          int                  `yaml:"cpu_percent"`
	Ignores      []string             `yaml:"ignores"`
	Zombies      int                  `yaml:"zombie_children"`
	HoldsOpen    []string             `yaml:"holds_open"`
	HoldsDeleted *HeldSpec            `yaml:"holds_deleted"`
	RespawnedBy  string               `yaml:"respawned_by"`
	Unit         string               `yaml:"unit"`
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
	file, err := ChallengeFile(directory, id)
	if err != nil {
		return nil, fmt.Errorf("sim: read challenge %s: %w", id, err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("sim: read challenge %s: %w", id, err)
	}

	var challenge Challenge
	if err := yaml.Unmarshal(data, &challenge); err != nil {
		return nil, fmt.Errorf("sim: parse challenge %s: %w", id, err)
	}

	return &challenge, nil
}

// TrackDirs lists the folders that hold challenge files: the folder given, plus its sibling track folders
// (linux, docker, kubernetes and so on) that contain challenge files. The solutions and research folders are never challenges.
func TrackDirs(directory string) []string {
	dirs := []string{directory}
	parent := filepath.Dir(directory)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return dirs
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || name == "solutions" || name == "research" || strings.HasPrefix(name, ".") || filepath.Join(parent, name) == filepath.Clean(directory) {
			continue
		}
		files, err := filepath.Glob(filepath.Join(parent, name, "*.yaml"))
		if err == nil && len(files) > 0 {
			dirs = append(dirs, filepath.Join(parent, name))
		}
	}

	return dirs
}

// ChallengeFile finds the file of one challenge in any track folder.
func ChallengeFile(directory string, id string) (string, error) {
	for _, dir := range TrackDirs(directory) {
		candidate := filepath.Join(dir, id+".yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("no challenge file %s.yaml", id)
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

// Text replaces every {{placeholder}}, repeating because a seed pick may itself hold a vocab placeholder. A word that opens a
// sentence gets a capital letter, so "the Commissioner" reads "The Commissioner" at the start of a sentence.
func (values Values) Text(text string) string {
	for round := 0; round < 5; round++ {
		var rebuilt strings.Builder
		last := 0

		for _, span := range placeholderPattern.FindAllStringSubmatchIndex(text, -1) {
			// Step 1: the text before this placeholder is kept as it is.
			rebuilt.WriteString(text[last:span[0]])
			last = span[1]

			// Step 2: an unknown placeholder stays, a known one is replaced.
			value, found := values[text[span[2]:span[3]]]
			if !found {
				rebuilt.WriteString(text[span[0]:span[1]])

				continue
			}

			// Step 3: a vocabulary word that opens a sentence of prose gets a capital letter.
			name := text[span[2]:span[3]]
			inProse := span[1] < len(text) && text[span[1]] == ' '
			if strings.HasPrefix(name, "vocab.") && inProse && opensSentence(text[:span[0]]) {
				value = capitaliseFirst(value)
			}

			rebuilt.WriteString(value)
		}

		rebuilt.WriteString(text[last:])
		replaced := rebuilt.String()
		if replaced == text {
			break
		}

		text = replaced
	}

	return text
}

// opensSentence says whether a sentence begins right after the given text: the very start, a new line, or a full stop, question
// mark or exclamation mark followed by a space.
func opensSentence(before string) bool {
	if before == "" || strings.HasSuffix(before, "\n") {
		return true
	}

	trimmed := strings.TrimRight(before, " ")
	if trimmed == before {
		return false
	}

	return strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, "!") || strings.HasSuffix(trimmed, "?")
}

// capitaliseFirst turns the first letter of a word into a capital.
func capitaliseFirst(word string) string {
	for position, letter := range word {
		return strings.ToUpper(string(letter)) + word[position+len(string(letter)):]
	}

	return word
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
