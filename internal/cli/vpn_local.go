package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// `hubfly vpn up|down|status|doctor`: this machine. The work is done by the
// local agent (`hubfly-vpn`); the CLI mints a short single-use key and hands
// it over, with sudo when not root.

const vpnAgentBinary = "hubfly-vpn"

// vpnUpKeySeconds is how long the key minted by `hubfly vpn up` lives.
const vpnUpKeySeconds = 300

// Replaced in tests: no real sudo, no real agent.
var (
	vpnAgentLookPath = exec.LookPath
	vpnIsRoot        = func() bool { return runtime.GOOS == "windows" || os.Geteuid() == 0 }
	vpnAgentRun      = func(name string, args []string, stdout, stderr io.Writer) error {
		cmd := exec.Command(name, args...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		return cmd.Run()
	}
)

// vpnAgentCommand returns the command line for the agent, through sudo when
// asked and not root.
func vpnAgentCommand(binary string, sudo bool, args ...string) (string, []string) {
	if sudo && !vpnIsRoot() {
		return "sudo", append([]string{binary}, args...)
	}
	return binary, args
}

func vpnAgentFailure(action string, err error) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return fmt.Errorf("the VPN agent could not %s (exit %d); see what is wrong with: hubfly vpn doctor", action, exitErr.ExitCode())
	}
	return fmt.Errorf("could not run the VPN agent: %w", err)
}

func vpnUpFlow(args []string) error {
	const usage = "hubfly vpn up [<network>] [--name <name>] [--ephemeral] [--yes]"
	fs, org := newVPNFlags("up")
	name := fs.String("name", "", "")
	ephemeral := fs.Bool("ephemeral", false, "")
	yes := fs.Bool("yes", false, "")
	fs.BoolVar(yes, "y", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	expires := vpnUpKeySeconds
	input := vpnCreateKeyInput{
		Name:             "hubfly-cli-up",
		Reusable:         false,
		ExpiresInSeconds: &expires,
		NodeKind:         "device",
	}
	if nodeName := strings.TrimSpace(*name); nodeName != "" {
		input.Name = "hubfly-cli-up-" + nodeName
	}
	if *ephemeral {
		input.NodeLifetime = "ephemeral"
	}
	created, err := createVPNKey(call.token, call.network.ID, input)
	if err != nil {
		return err
	}
	hubURL := created.HubURL
	if hubURL == "" && call.network.HubURL != nil {
		hubURL = *call.network.HubURL
	}

	binary, lookErr := vpnAgentLookPath(vpnAgentBinary)
	if lookErr != nil {
		return vpnInstallAgent(call.network, created, *yes)
	}
	if hubURL == "" {
		return errors.New("this network has no VPN hub yet; try again shortly")
	}
	joinArgs := []string{"join", "--key", created.Secret, "--hub", hubURL}
	if nodeName := strings.TrimSpace(*name); nodeName != "" {
		joinArgs = append(joinArgs, "--name", nodeName)
	}
	command, commandArgs := vpnAgentCommand(binary, true, joinArgs...)
	if command == "sudo" {
		_, _ = fmt.Fprintln(rtErr, "Joining needs administrator rights; sudo may ask for your password.")
	}
	if err := vpnAgentRun(command, commandArgs, rtOut, rtErr); err != nil {
		return vpnAgentFailure("join the network", err)
	}
	_, _ = fmt.Fprintf(rtOut, "This machine joined network '%s'. See it with: hubfly vpn status\n", call.network.Name)
	return nil
}

// vpnInstallAgent runs when the agent is missing: it prints the install
// command from the key answer and offers to run it.
func vpnInstallAgent(network vpnNetwork, created vpnCreatedKey, yes bool) error {
	_, _ = fmt.Fprintf(rtOut, "The Hubfly space VPN agent (%s) is not installed on this machine.\n", vpnAgentBinary)
	if created.InstallCommand == "" {
		return errors.New("the Dashboard gave no install command; install the agent from the network page, then run: hubfly vpn up")
	}
	_, _ = fmt.Fprintf(rtOut, "Install it and join '%s' with (the key in it works once, for 5 minutes):\n\n  %s\n\n", network.Name, created.InstallCommand)
	if runtime.GOOS == "windows" {
		return errors.New("run the install command above, then: hubfly vpn status")
	}
	if !yes {
		if !rtInteractive() {
			return errors.New("the VPN agent is not installed; run the install command above, or re-run with --yes to run it now")
		}
		run, err := promptYesNo("Run it now? [y/N]: ", false)
		if err != nil {
			return err
		}
		if !run {
			return nil
		}
	}
	if err := vpnAgentRun("sh", []string{"-c", created.InstallCommand}, rtOut, rtErr); err != nil {
		return fmt.Errorf("the install command failed: %w", err)
	}
	_, _ = fmt.Fprintf(rtOut, "Installed. This machine joined network '%s'. See it with: hubfly vpn status\n", network.Name)
	return nil
}

// vpnAgentFlow runs `hubfly-vpn down|status|doctor`.
func vpnAgentFlow(command string, args []string) error {
	usage := "hubfly vpn " + command
	fs, _ := newVPNFlags(command)
	asJSON := new(bool)
	if command == "status" {
		usage += " [--json]"
		asJSON = fs.Bool("json", false, "")
	}
	positionals, err := parseRealtimeArgs(fs, args, usage)
	if err != nil {
		return err
	}
	if len(positionals) > 0 {
		return fmt.Errorf("usage: %s", usage)
	}
	binary, lookErr := vpnAgentLookPath(vpnAgentBinary)
	if lookErr != nil {
		return fmt.Errorf("the Hubfly space VPN agent (%s) is not installed on this machine; install it and join a network with: hubfly vpn up", vpnAgentBinary)
	}
	agentArgs := []string{command}
	if *asJSON {
		agentArgs = append(agentArgs, "--json")
	}
	if command == "down" {
		name, nameArgs := vpnAgentCommand(binary, true, agentArgs...)
		if err := vpnAgentRun(name, nameArgs, rtOut, rtErr); err != nil {
			return vpnAgentFailure("disconnect", err)
		}
		return nil
	}
	// status and doctor only read: try as this user first (members of the
	// hubfly-vpn group may), then through sudo.
	var out, errOut bytes.Buffer
	runErr := vpnAgentRun(binary, agentArgs, &out, &errOut)
	if runErr != nil && !vpnIsRoot() {
		out.Reset()
		errOut.Reset()
		name, nameArgs := vpnAgentCommand(binary, true, agentArgs...)
		runErr = vpnAgentRun(name, nameArgs, &out, &errOut)
	}
	_, _ = rtOut.Write(out.Bytes())
	_, _ = rtErr.Write(errOut.Bytes())
	if runErr != nil {
		if command == "doctor" {
			return vpnAgentFailure("finish its checks", runErr)
		}
		return vpnAgentFailure("report its status", runErr)
	}
	return nil
}
