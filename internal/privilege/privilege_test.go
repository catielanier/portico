package privilege

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeLook(
	names ...string,
) func(string) (string, error) {
	available := make(map[string]bool)

	for _, name := range names {
		available[name] = true
	}

	return func(name string) (string, error) {
		if available[name] {
			return "/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func TestChoose(t *testing.T) {
	cases := []struct {
		name    string
		pref    string
		present []string
		want    Utility
		warning WarningKind
	}{
		{
			name:    "doas before su",
			pref:    "auto",
			present: []string{"doas", "su"},
			want:    Doas,
		},
		{
			name:    "sudo first",
			pref:    "auto",
			present: []string{"sudo", "sudo-rs", "doas"},
			want:    Sudo,
		},
		{
			name:    "explicit sudo-rs",
			pref:    "sudo-rs",
			present: []string{"sudo-rs", "sudo"},
			want:    SudoRS,
		},
		{
			name:    "explicit doas",
			pref:    "doas",
			present: []string{"run0", "doas", "sudo"},
			want:    Doas,
		},
		{
			name:    "missing preferred utility",
			pref:    "doas",
			present: []string{"run0", "su"},
			want:    Run0,
			warning: MissingPreference,
		},
		{
			name:    "unknown preference",
			pref:    "unknown",
			present: []string{"pkexec"},
			want:    Pkexec,
			warning: UnknownPreference,
		},
		{
			name: "no available utility",
			pref: "auto",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Choose(tc.pref, fakeLook(tc.present...))

			if got.Utility != tc.want ||
				got.Warning != tc.warning {
				t.Fatalf(
					"expected %q/%q, got %+v",
					tc.want,
					tc.warning,
					got,
				)
			}
		})
	}
}

func TestUtilityFormatting(t *testing.T) {
	args := []string{
		"portico",
		"install",
		"app-misc/foo@1.2::guru",
		"dev-util/bar",
		"literal value",
	}

	cases := []struct {
		utility Utility
		prefix  string
	}{
		{Sudo, "sudo portico"},
		{SudoRS, "sudo-rs portico"},
		{Doas, "doas portico"},
		{Run0, "run0 portico"},
		{Pkexec, "pkexec portico"},
		{Su, "su -c "},
	}

	for _, tc := range cases {
		got := (Choice{Utility: tc.utility}).Format(args...)

		if !strings.HasPrefix(got, tc.prefix) {
			t.Errorf(
				"%s: unexpected command %q",
				tc.utility,
				got,
			)
		}
	}
}

func TestRootFormatting(t *testing.T) {
	args := []string{
		"portico",
		"rebuild",
		"app-misc/foo",
	}

	want := ShellJoin(args...)

	got := (Choice{
		Root:    true,
		Utility: Sudo,
	}).Format(args...)

	if got != want {
		t.Fatalf("root command: got %q, want %q", got, want)
	}

	got = (Choice{}).Format(args...)
	if got != want {
		t.Fatalf("no-utility fallback: got %q, want %q", got, want)
	}
}

func TestSuFormatting(t *testing.T) {
	got := (Choice{Utility: Su}).Format(
		"portico",
		"install",
		"literal value",
	)

	want := `su -c 'portico install '\''literal value'\'''`

	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDefaultPriority(t *testing.T) {
	want := []Utility{
		Sudo,
		SudoRS,
		Doas,
		Run0,
		Pkexec,
		Su,
	}

	if !reflect.DeepEqual(priority, want) {
		t.Fatalf("unexpected order: %v", priority)
	}
}

func TestShellJoinPOSIXRoundTrip(t *testing.T) {
	values := []string{
		"plain",
		"a b",
		"a'b",
		`c\d`,
		"$(echo boom)",
		"semi;colon",
		"",
		"a\nb",
		"x#y",
		"a$b",
	}

	command := "set -- " + ShellJoin(values...) +
		`; printf '%s\000' "$@"`

	output, err := exec.Command("sh", "-c", command).Output()
	if err != nil {
		t.Fatal(err)
	}

	got := strings.Split(
		strings.TrimSuffix(string(output), "\x00"),
		"\x00",
	)

	if !reflect.DeepEqual(got, values) {
		t.Fatalf("got %#v, want %#v", got, values)
	}
}

func TestConfiguredPreference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	path := filepath.Join(dir, "portico", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	content := []byte("[privilege]\nescalator = \"doas\"\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ReadPreference()
	if err != nil {
		t.Fatal(err)
	}

	if got != "doas" {
		t.Fatalf("got %q, want doas", got)
	}
}
