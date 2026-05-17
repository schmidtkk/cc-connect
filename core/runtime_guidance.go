package core

import (
	"os"
	"path/filepath"
	"strings"
)

// RuntimeGuidanceOpts identifies the project + platform + session context
// used to load and template-substitute a runtime guidance file.
type RuntimeGuidanceOpts struct {
	// OverridePath, when non-empty, is read directly and skips the
	// home-relative search below. Set this when a project's TOML config
	// specifies an explicit runtime_guidance_file path.
	OverridePath string

	// Project, Platform, SessionKey, WorkDir are substituted into any
	// {{var}} placeholders in the loaded file. Empty values are substituted
	// as empty strings (no error).
	Project    string
	Platform   string
	SessionKey string
	WorkDir    string
}

// RuntimeGuidance loads a cc-connect-specific runtime guidance prompt and
// substitutes {{project}}, {{platform}}, {{session_key}}, {{work_dir}}
// placeholders. Used by agent adapters to append per-deployment instructions
// to the system prompt without polluting the project's work_dir/CLAUDE.md.
//
// Lookup order (first non-empty wins):
//  1. opts.OverridePath if set (typically from project's runtime_guidance_file config)
//  2. ~/.cc-connect/platforms/<platform>.md (platform-specific variant)
//  3. ~/.cc-connect/CLAUDE.md (global default)
//
// Returns "" (no error) when no file exists at any candidate path — callers
// should not surface this as a failure. Returns "" (no error) on I/O errors
// too, so that a broken file never blocks an agent from starting; missing
// runtime guidance is always a soft no-op.
func RuntimeGuidance(opts RuntimeGuidanceOpts) string {
	for _, path := range runtimeGuidancePaths(opts) {
		if path == "" {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if text == "" {
			continue
		}
		return substituteGuidanceVars(text, opts)
	}
	return ""
}

// runtimeGuidancePaths returns the ordered candidate paths for opts. Exposed
// for testing; production callers go through RuntimeGuidance.
func runtimeGuidancePaths(opts RuntimeGuidanceOpts) []string {
	out := make([]string, 0, 3)
	if opts.OverridePath != "" {
		out = append(out, opts.OverridePath)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return out
	}
	base := filepath.Join(home, ".cc-connect")
	if opts.Platform != "" {
		out = append(out, filepath.Join(base, "platforms", opts.Platform+".md"))
	}
	out = append(out, filepath.Join(base, "CLAUDE.md"))
	return out
}

// substituteGuidanceVars replaces {{project}}, {{platform}}, {{session_key}},
// {{work_dir}} placeholders with opts values. Whitespace inside braces is
// tolerated (e.g. {{ project }}). Unknown placeholders are left unchanged so
// that runtime guidance files can document them literally if needed.
func substituteGuidanceVars(text string, opts RuntimeGuidanceOpts) string {
	replacer := strings.NewReplacer(
		"{{project}}", opts.Project,
		"{{ project }}", opts.Project,
		"{{platform}}", opts.Platform,
		"{{ platform }}", opts.Platform,
		"{{session_key}}", opts.SessionKey,
		"{{ session_key }}", opts.SessionKey,
		"{{work_dir}}", opts.WorkDir,
		"{{ work_dir }}", opts.WorkDir,
	)
	return replacer.Replace(text)
}

// PlatformFromSessionKey extracts the platform name prefix from a session
// key (e.g. "slack:C123:U456" → "slack"). Returns "" when no colon is found.
// Exposed for agent adapters that need to derive the platform without
// threading an extra parameter through StartSession.
func PlatformFromSessionKey(sessionKey string) string {
	if i := strings.IndexByte(sessionKey, ':'); i > 0 {
		return sessionKey[:i]
	}
	return ""
}
