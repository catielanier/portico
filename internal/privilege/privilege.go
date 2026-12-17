package privilege

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type Utility string

const (
	Auto   Utility = "auto"
	Sudo   Utility = "sudo"
	SudoRS Utility = "sudo-rs"
	Doas   Utility = "doas"
	Run0   Utility = "run0"
	Pkexec Utility = "pkexec"
	Su     Utility = "su"
)

type WarningKind string

const (
	NoWarning         WarningKind = ""
	MissingPreference WarningKind = "missing-preference"
	UnknownPreference WarningKind = "unknown-preference"
	UnreadableConfig  WarningKind = "unreadable-config"
)

type Choice struct {
	Utility   Utility
	Root      bool
	Preferred string
	Warning   WarningKind
	Cause     error
}

var priority = []Utility{
	Sudo, SudoRS, Doas, Run0, Pkexec, Su,
}

func IsRoot() bool {
	return os.Geteuid() == 0
}

func ConfigPath() (string, error) {
	if home := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(home) {
		return filepath.Join(home, "portico", "config.toml"), nil
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "portico", "config.toml"), nil
}

func ReadPreference() (string, error) {
	path, err := ConfigPath()
	if err != nil {
		return "", err
	}

	var cfg struct {
		Privilege struct {
			Escalator string `toml:"escalator"`
		} `toml:"privilege"`
	}

	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		if os.IsNotExist(err) {
			return string(Auto), nil
		}
		return "", err
	}

	value := strings.TrimSpace(cfg.Privilege.Escalator)
	if value == "" {
		return string(Auto), nil
	}

	return value, nil
}

// Resolve never authenticates or executes an escalation utility.
func Resolve() Choice {
	if IsRoot() {
		return Choice{Root: true}
	}

	pref, err := ReadPreference()
	if err != nil {
		choice := Choose(string(Auto), exec.LookPath)
		choice.Warning = UnreadableConfig
		choice.Cause = err
		return choice
	}

	return Choose(pref, exec.LookPath)
}

// Choose accepts an injectable LookPath function for unit tests.
func Choose(
	preference string,
	lookPath func(string) (string, error),
) Choice {
	preference = strings.TrimSpace(preference)
	if preference == "" {
		preference = string(Auto)
	}

	selected := Choice{Preferred: preference}

	if preference != string(Auto) {
		if !known(Utility(preference)) {
			selected.Warning = UnknownPreference
		} else if _, err := lookPath(preference); err == nil {
			selected.Utility = Utility(preference)
			return selected
		} else {
			selected.Warning = MissingPreference
		}
	}

	for _, tool := range priority {
		if _, err := lookPath(string(tool)); err == nil {
			selected.Utility = tool
			return selected
		}
	}

	return selected
}

func known(value Utility) bool {
	for _, tool := range priority {
		if value == tool {
			return true
		}
	}
	return false
}

// Format generates a command suggestion from individual argv values.
// It never executes the command.
func (c Choice) Format(argv ...string) string {
	joined := ShellJoin(argv...)

	if c.Root || c.Utility == "" {
		return joined
	}

	if c.Utility == Su {
		return "su -c " + Quote(joined)
	}

	return string(c.Utility) + " " + joined
}

var unquoted = regexp.MustCompile(
	`^[A-Za-z0-9_@%+=:,./-]+$`,
)

// Quote handles POSIX and fish shell quoting.
// Apostrophes and backslashes are escaped outside quoted segments.
func Quote(value string) string {
	if value != "" && unquoted.MatchString(value) {
		return value
	}

	var b strings.Builder
	b.WriteByte('\'')

	for _, r := range value {
		switch r {
		case '\'':
			b.WriteString("'\\''")
		case '\\':
			b.WriteString("'\\\\'")
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('\'')
	return b.String()
}

func ShellJoin(argv ...string) string {
	parts := make([]string, 0, len(argv))

	for _, item := range argv {
		parts = append(parts, Quote(item))
	}

	return strings.Join(parts, " ")
}
