package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/cc-connect/config"
)

const projectFixture = `
[[projects]]
name = "alpha"
[projects.agent]
type = "codex"
[[projects.platforms]]
type = "telegram"
[projects.platforms.options]
bot_token = "x"

[[projects]]
name = "beta"
enabled = false
[projects.agent]
type = "claudecode"
[[projects.platforms]]
type = "telegram"
[projects.platforms.options]
bot_token = "y"
`

// writeProjectFixture writes the fixture to a temp dir and points
// config.ConfigPath at it. Restores config.ConfigPath on test cleanup.
func writeProjectFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(projectFixture), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	prev := config.ConfigPath
	t.Cleanup(func() { config.ConfigPath = prev })
	return path
}

func readEnabledFlag(t *testing.T, path, name string) (set bool, value bool) {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, p := range cfg.Projects {
		if p.Name == name {
			if p.Enabled == nil {
				return false, false
			}
			return true, *p.Enabled
		}
	}
	t.Fatalf("project %q not in reloaded config", name)
	return false, false
}

func TestExtractProjectArgs(t *testing.T) {
	cases := []struct {
		in         []string
		wantRest   []string
		wantConfig string
		wantName   string
	}{
		{[]string{"alpha"}, []string{"alpha"}, "", ""},
		{[]string{"alpha", "--config", "/x"}, []string{"alpha"}, "/x", ""},
		{[]string{"--config", "/x", "alpha"}, []string{"alpha"}, "/x", ""},
		{[]string{"--config=/x", "alpha"}, []string{"alpha"}, "/x", ""},
		{[]string{"-c", "/x", "--name", "beta"}, []string{}, "/x", "beta"},
		{[]string{"--name=beta", "-c", "/x"}, []string{}, "/x", "beta"},
	}
	for i, c := range cases {
		rest, cfg, name := extractProjectArgs(c.in)
		if cfg != c.wantConfig || name != c.wantName || !equalStrings(rest, c.wantRest) {
			t.Errorf("[%d] in=%v → rest=%v cfg=%q name=%q; want rest=%v cfg=%q name=%q",
				i, c.in, rest, cfg, name, c.wantRest, c.wantConfig, c.wantName)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRunProjectDisable_Positional(t *testing.T) {
	path := writeProjectFixture(t)
	silenceStdout(t)

	runProjectDisable([]string{"alpha", "--config", path})

	set, val := readEnabledFlag(t, path, "alpha")
	if !set || val != false {
		t.Fatalf("alpha Enabled set=%v val=%v, want set=true val=false", set, val)
	}
}

func TestRunProjectEnable_NameFlag(t *testing.T) {
	path := writeProjectFixture(t)
	silenceStdout(t)

	// beta starts with enabled=false; flip it back on via --name.
	runProjectEnable([]string{"--name", "beta", "--config", path})

	set, val := readEnabledFlag(t, path, "beta")
	if !set || val != true {
		t.Fatalf("beta Enabled set=%v val=%v, want set=true val=true", set, val)
	}
}

func TestProjectIsEnabled(t *testing.T) {
	// nil pointer = enabled (default; matches existing configs that never
	// set the field). The runtime panic that motivated this test happened
	// when the engine-construction loop skipped disabled projects but
	// downstream loops still indexed cfg.Projects, going out of bounds.
	// projectIsEnabled is the single source of truth for that decision.
	cases := []struct {
		name string
		in   *bool
		want bool
	}{
		{"nil pointer means enabled", nil, true},
		{"pointer to true means enabled", boolPtr(true), true},
		{"pointer to false means disabled", boolPtr(false), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := projectIsEnabled(config.ProjectConfig{Name: "x", Enabled: c.in})
			if got != c.want {
				t.Errorf("got=%v want=%v", got, c.want)
			}
		})
	}
}

func boolPtr(v bool) *bool { return &v }

func TestRunProjectList_OutputContents(t *testing.T) {
	path := writeProjectFixture(t)
	out := captureStdout(t, func() {
		runProjectList([]string{"--config", path})
	})

	if !strings.Contains(out, "alpha") || !strings.Contains(out, "enabled") {
		t.Errorf("missing alpha/enabled row in:\n%s", out)
	}
	if !strings.Contains(out, "beta") || !strings.Contains(out, "disabled") {
		t.Errorf("missing beta/disabled row in:\n%s", out)
	}
	if !strings.Contains(out, "codex") || !strings.Contains(out, "claudecode") {
		t.Errorf("missing agent types in:\n%s", out)
	}
}

func silenceStdout(t *testing.T) {
	t.Helper()
	orig := os.Stdout
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open /dev/null: %v", err)
	}
	os.Stdout = devnull
	t.Cleanup(func() {
		os.Stdout = orig
		_ = devnull.Close()
	})
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan struct{})
	var buf bytes.Buffer
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()
	fn()
	_ = w.Close()
	<-done
	os.Stdout = orig
	return buf.String()
}
