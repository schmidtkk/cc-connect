package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setHomeForTest points HOME at a temp dir for the duration of the test so
// RuntimeGuidance reads from a sandbox instead of the developer's real home.
func setHomeForTest(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	return tmp
}

func TestRuntimeGuidance_EmptyWhenNoFiles(t *testing.T) {
	setHomeForTest(t)
	got := RuntimeGuidance(RuntimeGuidanceOpts{Project: "p", Platform: "slack"})
	if got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func TestRuntimeGuidance_ReadsGlobalFile(t *testing.T) {
	home := setHomeForTest(t)
	mustWrite(t, filepath.Join(home, ".cc-connect", "CLAUDE.md"), "global guidance")

	got := RuntimeGuidance(RuntimeGuidanceOpts{Project: "p", Platform: "slack"})
	if got != "global guidance" {
		t.Fatalf("got %q, want %q", got, "global guidance")
	}
}

func TestRuntimeGuidance_PlatformOverridesGlobal(t *testing.T) {
	home := setHomeForTest(t)
	mustWrite(t, filepath.Join(home, ".cc-connect", "CLAUDE.md"), "global guidance")
	mustWrite(t, filepath.Join(home, ".cc-connect", "platforms", "slack.md"), "slack-specific guidance")

	if got := RuntimeGuidance(RuntimeGuidanceOpts{Platform: "slack"}); got != "slack-specific guidance" {
		t.Errorf("slack: got %q, want platform-specific", got)
	}
	// A platform without its own file falls back to the global file.
	if got := RuntimeGuidance(RuntimeGuidanceOpts{Platform: "telegram"}); got != "global guidance" {
		t.Errorf("telegram: got %q, want global fallback", got)
	}
	// No platform set: same fallback path.
	if got := RuntimeGuidance(RuntimeGuidanceOpts{}); got != "global guidance" {
		t.Errorf("no-platform: got %q, want global fallback", got)
	}
}

func TestRuntimeGuidance_OverridePathTakesPrecedence(t *testing.T) {
	home := setHomeForTest(t)
	mustWrite(t, filepath.Join(home, ".cc-connect", "platforms", "slack.md"), "platform guidance")
	override := filepath.Join(t.TempDir(), "custom.md")
	mustWrite(t, override, "project-specific guidance")

	got := RuntimeGuidance(RuntimeGuidanceOpts{Platform: "slack", OverridePath: override})
	if got != "project-specific guidance" {
		t.Fatalf("got %q, want project-specific (override should win)", got)
	}
}

func TestRuntimeGuidance_TemplateSubstitution(t *testing.T) {
	home := setHomeForTest(t)
	mustWrite(t, filepath.Join(home, ".cc-connect", "CLAUDE.md"),
		"hello {{project}} on {{platform}} (session={{session_key}}, dir={{work_dir}})")

	got := RuntimeGuidance(RuntimeGuidanceOpts{
		Project:    "team-public",
		Platform:   "slack",
		SessionKey: "slack:C09PROJ:U_ALICE",
		WorkDir:    "/home/me/work",
	})
	want := "hello team-public on slack (session=slack:C09PROJ:U_ALICE, dir=/home/me/work)"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRuntimeGuidance_SubstitutionTolerantOfSpaces(t *testing.T) {
	home := setHomeForTest(t)
	mustWrite(t, filepath.Join(home, ".cc-connect", "CLAUDE.md"),
		"{{ project }} / {{ platform }}")

	got := RuntimeGuidance(RuntimeGuidanceOpts{Project: "alpha", Platform: "slack"})
	if got != "alpha / slack" {
		t.Fatalf("got %q, want %q", got, "alpha / slack")
	}
}

func TestRuntimeGuidance_UnknownPlaceholderUnchanged(t *testing.T) {
	home := setHomeForTest(t)
	mustWrite(t, filepath.Join(home, ".cc-connect", "CLAUDE.md"),
		"docs say {{project}} {{undefined}} {{platform}}")

	got := RuntimeGuidance(RuntimeGuidanceOpts{Project: "p", Platform: "slack"})
	want := "docs say p {{undefined}} slack"
	if got != want {
		t.Fatalf("got %q, want %q (unknown placeholders must pass through)", got, want)
	}
}

func TestRuntimeGuidance_EmptyFileSkipped(t *testing.T) {
	home := setHomeForTest(t)
	// platform file exists but is whitespace-only → fall back to global.
	mustWrite(t, filepath.Join(home, ".cc-connect", "platforms", "slack.md"), "   \n\n  ")
	mustWrite(t, filepath.Join(home, ".cc-connect", "CLAUDE.md"), "global guidance")

	got := RuntimeGuidance(RuntimeGuidanceOpts{Platform: "slack"})
	if got != "global guidance" {
		t.Fatalf("got %q, want global fallback (empty platform file should skip)", got)
	}
}

func TestRuntimeGuidancePaths(t *testing.T) {
	home := setHomeForTest(t)
	got := runtimeGuidancePaths(RuntimeGuidanceOpts{
		OverridePath: "/custom/path.md",
		Platform:     "slack",
	})
	want := []string{
		"/custom/path.md",
		filepath.Join(home, ".cc-connect", "platforms", "slack.md"),
		filepath.Join(home, ".cc-connect", "CLAUDE.md"),
	}
	if !equalSlices(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	// No override, no platform → just global.
	got = runtimeGuidancePaths(RuntimeGuidanceOpts{})
	want = []string{filepath.Join(home, ".cc-connect", "CLAUDE.md")}
	if !equalSlices(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPlatformFromSessionKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"slack:C09PROJ:U_ALICE", "slack"},
		{"weixin:dm:peer@im.wechat", "weixin"},
		{"feishu:oc_xxx", "feishu"},
		{"bridge:web-admin:project", "bridge"},
		{"", ""},
		{"noColon", ""},
		{":leadingColon", ""}, // i must be > 0
	}
	for _, c := range cases {
		if got := PlatformFromSessionKey(c.in); got != c.want {
			t.Errorf("PlatformFromSessionKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func equalSlices(a, b []string) bool {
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

// Compile-time check: substituteGuidanceVars is exercised indirectly via
// the public RuntimeGuidance, but reference it here to keep go vet happy
// if future refactors temporarily orphan it.
var _ = substituteGuidanceVars
var _ = strings.TrimSpace
