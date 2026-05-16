package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/chenhg5/cc-connect/config"
)

func runProjectCommand(args []string) {
	if len(args) == 0 {
		printProjectUsage()
		os.Exit(1)
	}

	switch args[0] {
	case "enable":
		runProjectEnable(args[1:])
	case "disable":
		runProjectDisable(args[1:])
	case "list", "ls":
		runProjectList(args[1:])
	case "help", "--help", "-h":
		printProjectUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown project subcommand: %s\n\n", args[0])
		printProjectUsage()
		os.Exit(1)
	}
}

func printProjectUsage() {
	fmt.Println(`Usage: cc-connect project <command> [options]

Commands:
  enable <name>   Re-enable a previously disabled project
  disable <name>  Mute a project at startup without removing its config
  list            List all configured projects with their enabled/disabled status

Notes:
  Toggling enable/disable mutates config.toml but does not restart the daemon.
  Run "cc-connect daemon restart" to apply, or toggle from the web UI which
  offers a one-click restart prompt.

Examples:
  cc-connect project list
  cc-connect project disable my-backend
  cc-connect project enable  my-backend --config /etc/cc-connect/config.toml`)
}

// extractProjectArgs scans args for --config/-c and --name/-n flags so they
// can appear in any position alongside the positional project name. Returns
// the remaining args (with the consumed flags stripped) and the parsed values.
// Supports "--flag value" and "--flag=value" forms.
func extractProjectArgs(args []string) (rest []string, configFile, name string) {
	rest = make([]string, 0, len(args))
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
		case a == "--name" || a == "-n":
			if i+1 < len(args) {
				name = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--name="):
			name = strings.TrimPrefix(a, "--name=")
		default:
			rest = append(rest, a)
		}
	}
	return rest, configFile, name
}

// runProjectEnable / runProjectDisable share their flag parsing and config
// mutation; only the resolved bool value differs.
func runProjectEnable(args []string)  { setProjectEnabled(args, true, "enable") }
func runProjectDisable(args []string) { setProjectEnabled(args, false, "disable") }

func setProjectEnabled(args []string, enabled bool, verb string) {
	// The Go flag package stops at the first non-flag arg, so we accept the
	// project name as a positional but pre-extract --config/-c (and --name)
	// so they can appear before or after the positional.
	args, configFile, nameFromFlag := extractProjectArgs(args)
	fs := flag.NewFlagSet("project "+verb, flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: cc-connect project %s <name> [--config <path>]\n", verb)
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	name := nameFromFlag
	if name == "" && fs.NArg() > 0 {
		name = fs.Arg(0)
	}
	if name == "" {
		fmt.Fprintf(os.Stderr, "Error: project name required\n\n")
		fs.Usage()
		os.Exit(1)
	}

	initConfigPath(configFile)

	if err := config.SaveProjectSettings(name, config.ProjectSettingsUpdate{Enabled: &enabled}); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	state := "enabled"
	if !enabled {
		state = "disabled"
	}
	fmt.Printf("project %q %s in %s\n", name, state, config.ConfigPath)
	fmt.Println("Restart the daemon to apply: cc-connect daemon restart")
}

func runProjectList(args []string) {
	args, configFile, _ := extractProjectArgs(args)
	fs := flag.NewFlagSet("project list", flag.ExitOnError)
	_ = fs.Parse(args)

	initConfigPath(configFile)

	projects := config.ListConfiguredProjects()
	if projects == nil {
		fmt.Fprintf(os.Stderr, "Error: could not read config at %s\n", config.ConfigPath)
		os.Exit(1)
	}
	if len(projects) == 0 {
		fmt.Println("(no projects configured)")
		return
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tAGENT\tSTATUS")
	for _, p := range projects {
		status := "enabled"
		if !p.Enabled {
			status = "disabled"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", p.Name, p.AgentType, status)
	}
	_ = tw.Flush()
}
