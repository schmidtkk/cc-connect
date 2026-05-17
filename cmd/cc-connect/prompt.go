package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
)

func runPromptCommand(args []string) {
	if len(args) == 0 {
		printPromptUsage()
		os.Exit(1)
	}

	switch args[0] {
	case "show":
		runPromptShow(args[1:])
	case "help", "--help", "-h":
		printPromptUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown prompt subcommand: %s\n\n", args[0])
		printPromptUsage()
		os.Exit(1)
	}
}

func printPromptUsage() {
	fmt.Println(`Usage: cc-connect prompt <command> [options]

Commands:
  show     Print the fully-assembled system prompt the agent will receive
           for a given project + platform. Useful for debugging
           ~/.cc-connect/CLAUDE.md and ~/.cc-connect/platforms/<p>.md edits.

Examples:
  cc-connect prompt show --project my-backend --platform slack
  cc-connect prompt show --project my-backend             # uses first platform
  cc-connect prompt show --project my-backend -c /etc/cc-connect/config.toml`)
}

func runPromptShow(args []string) {
	// extractPromptArgs picks --config / --project / --platform out of args so
	// the positional-vs-flag ordering issue (same as cc-connect project) doesn't
	// bite users who type flags after positionals.
	configFile, project, platform := extractPromptArgs(args)

	fs := flag.NewFlagSet("prompt show", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: cc-connect prompt show --project <name> [--platform <p>] [--config <path>]")
		fs.PrintDefaults()
	}
	_ = fs.Parse(nil) // we already extracted manually

	if project == "" {
		fmt.Fprintln(os.Stderr, "Error: --project <name> is required")
		fs.Usage()
		os.Exit(1)
	}

	initConfigPath(configFile)
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: load config %s: %v\n", config.ConfigPath, err)
		os.Exit(1)
	}

	var proj *config.ProjectConfig
	for i := range cfg.Projects {
		if cfg.Projects[i].Name == project {
			proj = &cfg.Projects[i]
			break
		}
	}
	if proj == nil {
		fmt.Fprintf(os.Stderr, "Error: project %q not found in %s\n", project, config.ConfigPath)
		os.Exit(1)
	}

	// If --platform omitted, use the first platform declared in the project so
	// users get useful output without having to remember the type string.
	if platform == "" {
		if len(proj.Platforms) > 0 {
			platform = proj.Platforms[0].Type
		}
	}

	// Derive the same fields the engine would pass at session start. session_key
	// can't be predicted without a real incoming message, so we synthesize a
	// representative one: "<platform>:debug:cli" — enough for template vars to
	// substitute correctly. work_dir comes from agent options.
	workDir := ""
	if proj.Agent.Options != nil {
		if wd, ok := proj.Agent.Options["work_dir"].(string); ok {
			workDir = wd
		}
	}
	runtimeGuidanceFile := ""
	if proj.Agent.Options != nil {
		if v, ok := proj.Agent.Options["runtime_guidance_file"].(string); ok {
			runtimeGuidanceFile = v
		}
	}

	sessionKey := fmt.Sprintf("%s:debug:cli", platform)
	guidance := core.RuntimeGuidance(core.RuntimeGuidanceOpts{
		OverridePath: runtimeGuidanceFile,
		Project:      project,
		Platform:     platform,
		SessionKey:   sessionKey,
		WorkDir:      workDir,
	})

	// Assemble in the same order as agent/claudecode/session.go:
	//   AgentSystemPrompt + "## Formatting\n<platformPrompt>" + "## Runtime Guidance\n<guidance>"
	// We don't have the platform's actual platformPrompt at hand without
	// instantiating a real Platform; print a placeholder marker so the user
	// knows where it would slot in and what the rest of the prompt looks like.
	var b strings.Builder
	b.WriteString("# ─── cc-connect AgentSystemPrompt ───\n")
	b.WriteString(core.AgentSystemPrompt())
	b.WriteString("\n# ─── (## Formatting block from platform " + platform + " would appear here at runtime) ───\n")
	if guidance != "" {
		b.WriteString("\n## Runtime Guidance\n")
		b.WriteString(guidance)
		b.WriteString("\n")
	} else {
		b.WriteString("\n# (no runtime guidance loaded — would resolve from:\n")
		for _, path := range debugGuidancePaths(runtimeGuidanceFile, platform) {
			b.WriteString("#   - " + path + "\n")
		}
		b.WriteString("# create one of these to populate the Runtime Guidance section)\n")
	}

	fmt.Print(b.String())
}

// debugGuidancePaths returns the candidate paths RuntimeGuidance would search,
// used only to render a helpful "no guidance loaded — try creating one of these"
// hint in `prompt show`. Kept here (not in core) because it's a CLI-only diagnostic.
func debugGuidancePaths(overridePath, platform string) []string {
	paths := []string{}
	if overridePath != "" {
		paths = append(paths, overridePath+" (project-specific override)")
	}
	if home, err := os.UserHomeDir(); err == nil {
		if platform != "" {
			paths = append(paths, home+"/.cc-connect/platforms/"+platform+".md")
		}
		paths = append(paths, home+"/.cc-connect/CLAUDE.md")
	}
	return paths
}

// extractPromptArgs scans for --config/-c, --project/-p, --platform flags so
// they can appear anywhere on the command line. Mirrors the pattern used by
// extractProjectArgs in project.go.
func extractPromptArgs(args []string) (configFile, project, platform string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--config" || a == "-c":
			if i+1 < len(args) {
				configFile = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--config="):
			configFile = strings.TrimPrefix(a, "--config=")
		case a == "--project" || a == "-p":
			if i+1 < len(args) {
				project = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--project="):
			project = strings.TrimPrefix(a, "--project=")
		case a == "--platform":
			if i+1 < len(args) {
				platform = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--platform="):
			platform = strings.TrimPrefix(a, "--platform=")
		}
	}
	return configFile, project, platform
}
