package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

func Run(args []string) int {
	args = configureDebug(args)
	debugf("debug mode enabled")
	if err := run(args); err != nil {
		// A remote command's own exit status: it already printed its output.
		var remote *remoteExitError
		if errors.As(err, &remote) {
			return remote.code
		}
		fmt.Fprintln(os.Stderr, err)
		return exitCodeForError(err)
	}
	return 0
}

func exitCodeForError(err error) int {
	// Commands with documented, specific exit codes (for example deploy's
	// build/upload/rollout failures) carry them on the error itself.
	var coded interface{ ExitCode() int }
	if errors.As(err, &coded) && coded.ExitCode() > 0 {
		return coded.ExitCode()
	}
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		if apiErr.Status == 401 || apiErr.Status == 403 {
			return 3
		}
		if apiErr.Status == 409 {
			return 4
		}
		if apiErr.Status >= 400 {
			return 5
		}
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return 6
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "cancelled") || strings.Contains(message, "declined") {
		return 7
	}
	if strings.Contains(message, "usage:") || strings.Contains(message, "invalid ") || strings.Contains(message, "unknown ") || strings.Contains(message, "unexpected ") || strings.Contains(message, "requires explicit migration") {
		return 2
	}
	return 5
}

func run(args []string) error {
	if len(args) == 0 {
		return projectsFlow("")
	}
	if args[0] == "__connect-tunnel" {
		if len(args) != 4 {
			return errors.New("invalid internal tunnel invocation")
		}
		localPort, localErr := strconv.Atoi(args[2])
		targetPort, targetErr := strconv.Atoi(args[3])
		if localErr != nil || targetErr != nil || localPort <= 0 || targetPort <= 0 {
			return errors.New("invalid tunnel port")
		}
		return connectStoredTunnelFlow(args[1], localPort, targetPort)
	}
	switch args[0] {
	case "auth":
		return runAuthGroup(args[1:])
	case "login":
		return runAuthGroup(append([]string{"login"}, args[1:]...))
	case "logout":
		return runAuthGroup([]string{"logout"})
	case "whoami":
		return runAuthGroup([]string{"status"})
	case "projects":
		orgFilter, err := parseOrgFilter(args[1:])
		if err != nil {
			return err
		}
		return projectsFlow(orgFilter)
	case "orgs", "org", "organizations":
		return organizationsFlow()
	case "project":
		return runProjectGroup(args[1:])
	case "container", "containers", "c":
		return runContainerGroup(args[1:])
	case "vm", "vms", "box", "boxes":
		return runVMGroup(args[1:])
	case "start":
		return runGlobalControlCommand("start", args[1:])
	case "stop":
		return runGlobalControlCommand("stop", args[1:])
	case "restart":
		return runGlobalControlCommand("restart", args[1:])
	case "stats", "top":
		return runStatsCommand(args[1:])
	case "env":
		return runEnvGroup(args[1:])
	case "volume", "volumes", "vol":
		return runVolumeGroup(args[1:])
	case "stream", "live":
		return runStreamGroup(args[1:])
	case "realtime", "rt":
		return runRealtimeGroup(args[1:])
	case "db", "database", "databases":
		return runDBGroup(args[1:])
	case "storage":
		return runStorageGroup(args[1:])
	case "mail":
		return runMailGroup(args[1:])
	case "analytics":
		return runAnalyticsGroup(args[1:])
	case "vpn":
		return runVPNGroup(args[1:])
	case "domains", "domain":
		return runDomainsGroup(args[1:])
	case "logs":
		if len(args) < 2 {
			return errors.New("usage: aqs logs <containerIdOrName> [--follow|-f]")
		}
		return containerLogsFlow(args[1], len(args) > 2 && (args[2] == "--follow" || args[2] == "-f"))
	case "ssh":
		return runLegacyExecCommand("ssh", args[1:])
	case "exec":
		return runLegacyExecCommand("exec", args[1:])
	case "tunnel":
		if len(args) != 4 {
			return errors.New("usage: aqs tunnel <containerIdOrName> <localPort> <targetPort>")
		}
		localPort, localErr := strconv.Atoi(args[2])
		targetPort, targetErr := strconv.Atoi(args[3])
		if localErr != nil || targetErr != nil || localPort <= 0 || targetPort <= 0 {
			return errors.New("invalid tunnel port")
		}
		return tunnelFlow(args[1], localPort, targetPort)
	case "stack":
		return stackFlow(args[1:])
	case "build":
		return runBuildCommand(args[1:])
	case "deploy":
		return runDeployGroup(args[1:])
	case "compose":
		return stackFlow(args[1:])
	case "config":
		return configFlow(args[1:])
	case "update":
		return updateFlow(len(args) > 1 && args[1] == "--check")
	case "version", "--version", "-v":
		showVersion()
		return nil
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return unknownCommandError("", args[0], topLevelCommands)
	}
}

// topLevelCommands feeds "did you mean" suggestions for mistyped commands.
var topLevelCommands = []string{
	"auth", "login", "logout", "whoami", "projects", "orgs", "project", "container", "vm",
	"start", "stop", "restart", "stats", "env", "volume", "stream", "realtime", "db",
	"storage", "analytics", "vpn", "mail", "domains", "logs", "ssh", "exec", "tunnel", "stack", "build",
	"deploy", "compose", "config", "update", "version", "help",
}

func parseOrgFilter(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if len(args) == 2 && args[0] == "--org" && strings.TrimSpace(args[1]) != "" {
		return args[1], nil
	}
	return "", errors.New("usage: aqs projects [--org <id|slug>]")
}

func runLegacyExecCommand(command string, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: aqs %s <containerIdOrName> [-- <cmd> [args...]]", command)
	}
	if len(args) == 1 {
		if command == "ssh" {
			return sshFlow(args[0])
		}
		return fmt.Errorf("usage: aqs exec <containerIdOrName> -- <cmd> [args...]")
	}
	if len(args) >= 3 && args[1] == "--" {
		return execFlow(args[0], args[2:], 55*time.Second)
	}
	return fmt.Errorf("usage: aqs %s <containerIdOrName> -- <cmd> [args...]", command)
}

func runDeployGroup(args []string) error {
	if len(args) > 0 && (args[0] == "status" || args[0] == "events" || args[0] == "cancel" || args[0] == "retry") {
		if len(args) != 2 {
			return fmt.Errorf("usage: aqs deploy %s <buildId>", args[0])
		}
		token, err := ensureAuth(true)
		if err != nil {
			return err
		}
		switch args[0] {
		case "status":
			status, fetchErr := fetchDeploySession(token, args[1])
			if fetchErr != nil {
				return fetchErr
			}
			fmt.Printf("%s\t%s\t%s\t%s\n", status.Build.ID, status.Build.Status, status.Build.Phase, deploySessionErrorMessage(status))
			return nil
		case "events":
			events, fetchErr := fetchDeploySessionEvents(token, args[1])
			if fetchErr != nil {
				return fetchErr
			}
			for _, event := range events.Events {
				fmt.Printf("%s\t%-14s\t%-8s\t%s\n", event.CreatedAt, event.Phase, event.Status, event.Message)
			}
			return nil
		case "cancel":
			return cancelDeploySession(token, args[1])
		case "retry":
			return retryDeploySession(token, args[1])
		}
	}
	opts, err := parseDeployOptions(args)
	if err != nil {
		return err
	}
	return deployFlowWithOptions(opts)
}

func runAuthGroup(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: aqs auth <login|logout|status>")
	}
	switch args[0] {
	case "login":
		provided := ""
		if len(args) == 3 && args[1] == "--token" {
			provided = args[2]
		} else if len(args) != 1 {
			return errors.New("usage: aqs auth login [--token <token>]")
		}
		return login(provided)
	case "logout":
		token, err := getToken()
		if err != nil {
			return err
		}
		if strings.TrimSpace(token) != "" {
			if err := revokeCurrentToken(token); err != nil {
				return fmt.Errorf("revoke token remotely: %w", err)
			}
		}
		if err := deleteToken(); err != nil {
			return err
		}
		fmt.Println("Logged out successfully.")
		return nil
	case "status":
		_, err := ensureAuth(false)
		return err
	default:
		return fmt.Errorf("unknown auth command %q", args[0])
	}
}

func runGlobalControlCommand(action string, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: aqs %s <containerOrVmIdOrName>", action)
	}
	target := args[0]
	token, err := ensureAuth(true)
	if err != nil {
		return err
	}

	// Try finding as container first
	c, _, cErr := findContainer(token, target)
	if cErr == nil && c != nil {
		return containerControlFlow(target, action)
	}

	// Try finding as box/vm
	boxAction := action
	if action == "stop" {
		boxAction = "shutdown"
	} else if action == "restart" {
		boxAction = "reboot"
	}
	box, _, bErr := findBox(token, target)
	if bErr == nil && box != nil {
		return vmControlFlow(target, boxAction)
	}

	return fmt.Errorf("target '%s' not found as container or virtual machine", target)
}

func printUsage() {
	fmt.Println("AQS Cloud CLI - Cloud Containers, Virtual Machines & Stacks")
	fmt.Println("")
	fmt.Println("Usage:")
	fmt.Println("  aqs login [--token <TOKEN>]")
	fmt.Println("  aqs logout")
	fmt.Println("  aqs whoami")
	fmt.Println("  aqs projects [--org <id|slug>]")
	fmt.Println("  aqs orgs")
	fmt.Println("")
	fmt.Println("Project Transfers & History (details: aqs project help):")
	fmt.Println("  aqs project transfer <project> --to <email> [--rotate-credentials] [--yes --confirm-name <name>]")
	fmt.Println("  aqs project transfers [list|status|show|accept|decline|cancel] ...")
	fmt.Println("  aqs project history <project> [--json]")
	fmt.Println("")
	fmt.Println("Containers (Cells):")
	fmt.Println("  aqs container list [--project <id|name>] [--org <id|slug>]")
	fmt.Println("  aqs container inspect <containerIdOrName>")
	fmt.Println("  aqs container start <containerIdOrName>")
	fmt.Println("  aqs container stop <containerIdOrName>")
	fmt.Println("  aqs container restart <containerIdOrName>")
	fmt.Println("  aqs container delete <containerIdOrName> [--yes|-y]")
	fmt.Println("  aqs container logs <containerIdOrName> [--follow|-f]")
	fmt.Println("  aqs container ssh <containerIdOrName> [-- <cmd> [args...]]")
	fmt.Println("  aqs container exec <containerIdOrName> -- <cmd> [args...]")
	fmt.Println("  aqs container tunnel <containerIdOrName> <localPort> <targetPort>")
	fmt.Println("")
	fmt.Println("Virtual Machines (KVM Boxes):")
	fmt.Println("  aqs vm list [--project <id|name>] [--org <id|slug>]")
	fmt.Println("  aqs vm inspect <vmIdOrName>")
	fmt.Println("  aqs vm start <vmIdOrName>")
	fmt.Println("  aqs vm stop <vmIdOrName>")
	fmt.Println("  aqs vm restart <vmIdOrName>")
	fmt.Println("  aqs vm force-stop <vmIdOrName>")
	fmt.Println("  aqs vm resize <vmIdOrName> [--vcpu <n>] [--ram <mb>] [--disk <gb>] [--mode <mode>]")
	fmt.Println("  aqs vm delete <vmIdOrName> [--yes|-y]")
	fmt.Println("  aqs vm images")
	fmt.Println("  aqs vm create --name <name> --image <imageId> [--vcpu <n>] [--ram <mb>] [--disk <gb>]")
	fmt.Println("  aqs vm ports <vmIdOrName>")
	fmt.Println("  aqs vm port-map <vmIdOrName> <guestPort> [--protocol tcp|udp]")
	fmt.Println("  aqs vm port-unmap <mappingId>")
	fmt.Println("")
	fmt.Println("Resource Monitoring:")
	fmt.Println("  aqs stats [containerOrVmIdOrName] [--stream|-f] [--project <id|name>]")
	fmt.Println("  aqs top [containerOrVmIdOrName] [--stream|-f] [--project <id|name>]")
	fmt.Println("")
	fmt.Println("Environment Variables:")
	fmt.Println("  aqs env list [--project <id|name>] [--reveal]")
	fmt.Println("  aqs env set KEY=VALUE [KEY2=VALUE2...] [--project <id|name>] [--secret]")
	fmt.Println("  aqs env unset KEY [KEY2...] [--project <id|name>]")
	fmt.Println("")
	fmt.Println("Storage Volumes:")
	fmt.Println("  aqs volume list [--project <id|name>]")
	fmt.Println("  aqs volume create --name <name> --size <gb> [--type cell|box] [--project <id|name>]")
	fmt.Println("  aqs volume attach <volumeIdOrName> <boxIdOrName>")
	fmt.Println("  aqs volume detach <volumeIdOrName>")
	fmt.Println("  aqs volume resize <volumeIdOrName> --size <gb>")
	fmt.Println("  aqs volume delete <volumeIdOrName> [--yes|-y]")
	fmt.Println("")
	fmt.Println("Managed Databases (PostgreSQL, MySQL, SQLite/libSQL; details: aqs db help):")
	fmt.Println("  aqs db list|engines [--json]")
	fmt.Println("  aqs db create <name> [--engine postgresql|mysql|libsql] [--size <preset>] [--project <id|name|new>] [--yes]")
	fmt.Println("  aqs db info|start|stop|restart|resize|delete <db>")
	fmt.Println("  aqs db url|env|credentials|connect|shell <db>")
	fmt.Println("  aqs db query <db> \"<sql>\" [--write]")
	fmt.Println("  aqs db databases|users|tokens|extensions <db> ...")
	fmt.Println("  aqs db network|bind <db> ...")
	fmt.Println("  aqs db export|import|logs|metrics|sessions|config <db> ...")
	fmt.Println("")
	fmt.Println("Managed Realtime (alias: rt; details: aqs realtime help):")
	fmt.Println("  aqs realtime list [--project <id|name>] [--json]")
	fmt.Println("  aqs realtime create <name> [--size <preset>] [--project <id|name|new>] [--yes]")
	fmt.Println("  aqs realtime info|start|stop|restart|resize|delete <server>")
	fmt.Println("  aqs realtime apps|keys|bind|env|webhooks <server> ...")
	fmt.Println("  aqs realtime publish|send <server> ...")
	fmt.Println("  aqs realtime tail <server> [--app <app>] [--family <list>] [--json]")
	fmt.Println("  aqs realtime channels|history|connections|insights <server> ...")
	fmt.Println("  aqs realtime keygen [--kid <kid>]")
	fmt.Println("")
	fmt.Println("Managed Streams (alias: live; details: aqs stream help):")
	fmt.Println("  aqs stream list [--project <id|name>] [--json]")
	fmt.Println("  aqs stream create <name> [--speed <mbps>] [--project <id|name|new>] [--yes]")
	fmt.Println("  aqs stream info|speed|start|stop|settings|live|usage|delete <server>")
	fmt.Println("  aqs stream inputs|channels|destinations|mixers|playlists|schedules <server> ...")
	fmt.Println("  aqs stream recordings|clips|playback-keys|webhooks|graphics|domains|bindings <server> ...")
	fmt.Println("  aqs stream control|scene <server> ...")
	fmt.Println("  aqs stream tail <server> [--meters] [--json]")
	fmt.Println("  aqs stream push <server> <file|device> | play <server> <channel>")
	fmt.Println("")
	fmt.Println("Object Storage (S3-compatible; details: aqs storage help):")
	fmt.Println("  aqs storage list|create|info|usage [<project>]")
	fmt.Println("  aqs storage buckets [list|create|update|delete] ...")
	fmt.Println("  aqs storage ls [<bucket>[/<prefix>]]")
	fmt.Println("  aqs storage put <file|dir> <bucket>[/<key>] | get <bucket>/<key> [<file>] | rm <bucket>/<key>")
	fmt.Println("  aqs storage url <bucket>/<key>")
	fmt.Println("  aqs storage keys [list|create|revoke] ...")
	fmt.Println("  aqs storage publish|share|encode <bucket>/<key>")
	fmt.Println("")
	fmt.Println("Web Analytics (cookieless; details: aqs analytics help):")
	fmt.Println("  aqs analytics sites [list|create <domain>|enable --domain <host>|info|status|pause|resume|delete] ...")
	fmt.Println("  aqs analytics verify <domain> | snippet <site>")
	fmt.Println("  aqs analytics stats <site> [--period 30d] [--by <dimension>]")
	fmt.Println("  aqs analytics realtime <site> [--watch] | export <site> --from <date> --to <date>")
	fmt.Println("  aqs analytics usage [<project>] | keys [list|create|revoke] <site>")
	fmt.Println("")
	fmt.Println("VPN (private networks between machines, Boxes and code; details: aqs vpn help):")
	fmt.Println("  aqs vpn networks [create <name>|show|delete] | nodes <network> | keys <network> [create|revoke]")
	fmt.Println("  aqs vpn links <network> | links add <network> --from <a> --to <b> [--port tcp:22] [--until 2h]")
	fmt.Println("  aqs vpn check <network> <from> <to> [--tcp --port <n>] | top|metrics|events|activity <network>")
	fmt.Println("  aqs vpn up [<network>] | down | status [--json] | doctor")
	fmt.Println("")
	fmt.Println("Mail (details: aqs mail help):")
	fmt.Println("  aqs mail domains [list|status <domain> [--check]]")
	fmt.Println("  aqs mail plan [show|change] <domain> [--plan <name>]")
	fmt.Println("  aqs mail send-test --from <address> --to <address>")
	fmt.Println("")
	fmt.Println("Custom domains:")
	fmt.Println("  aqs domains list [--json]")
	fmt.Println("  aqs domains add <domain> [--wait]        (prints the TXT record to set)")
	fmt.Println("  aqs domains verify <domain> [--wait] | remove <domain> [--yes]")
	fmt.Println("")
	fmt.Println("Shortcuts:")
	fmt.Println("  aqs start <containerOrVmIdOrName>")
	fmt.Println("  aqs stop <containerOrVmIdOrName>")
	fmt.Println("  aqs restart <containerOrVmIdOrName>")
	fmt.Println("  aqs ssh <containerOrVmIdOrName> [-- <cmd> [args...]]   (Ctrl+] to detach)")
	fmt.Println("  aqs exec <containerIdOrName> -- <cmd> [args...]")
	fmt.Println("  aqs logs <containerIdOrName> [--follow|-f]")
	fmt.Println("  aqs tunnel <containerIdOrName> <localPort> <targetPort>")
	fmt.Println("")
	fmt.Println("Deployment & Stacks:")
	fmt.Println("  aqs deploy [advanced|--advanced] [--project <id|name|new>] [--region <region>] [--yes]")
	fmt.Println("              [--config <path>] [--detach] [--dockerfile <path>] [--builder-version <tag>]")
	fmt.Println("  aqs stack <plan|up|status|logs|exec|ssh|down> [options]")
	fmt.Println("  aqs build <init|validate|edit|explain> [options]")
	fmt.Println("  aqs compose <plan|up|status|logs|exec|ssh|down> [options]")
	fmt.Println("  aqs config <validate|migrate|explain>")
	fmt.Println("  aqs update [--check]")
	fmt.Println("  aqs version")
	fmt.Println("  aqs doctor [--json]                      (connectivity, auth, clock and version checks)")
	fmt.Println("")
	fmt.Println("Global flags (before the command, e.g. aqs --timeout 90s projects):")
	fmt.Println("  --timeout <duration>   limit each API request (default 45s)")
	fmt.Println("  --json-errors          print errors as JSON on stderr")
	fmt.Println("  --no-retry             do not retry failed requests")
	fmt.Println("  --debug                print HTTP requests and responses (secrets masked)")
	fmt.Println("")
	fmt.Println("Exit codes (container logs, stats, exec):")
	fmt.Println("  8   container not running (stopped, sleeping or no runtime); start it first")
	fmt.Println("  9   the container's region is temporarily unavailable; retry shortly")
}
