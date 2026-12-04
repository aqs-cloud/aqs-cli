package cli

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type vpnAgentCall struct {
	name string
	args []string
}

// setupVPNLocalTest is setupVPNTest with the key route and the agent hooks
// restored afterwards. Nothing here runs sudo.
func setupVPNLocalTest(t *testing.T) rtTestEnv {
	t.Helper()
	env := setupVPNTest(t)
	origLook, origRoot, origRun := vpnAgentLookPath, vpnIsRoot, vpnAgentRun
	t.Cleanup(func() { vpnAgentLookPath, vpnIsRoot, vpnAgentRun = origLook, origRoot, origRun })
	env.dash.ok("POST", vpnTestNet+"/keys", map[string]any{
		"key":    map[string]any{"id": "vk_up", "name": "hubfly-cli-up", "displayPrefix": "hfvk_up000000"},
		"secret": "hfvk_up000000_secret", "hubUrl": "https://hub.vpn.test",
		"installCommand": "curl -fsSL https://hub.vpn.test/install.sh | sudo sh -s -- --key hfvk_up000000_secret",
		"sdkSnippet":     "",
	})
	return env
}

func vpnRecordAgent(calls *[]vpnAgentCall, output string, err error) {
	vpnAgentRun = func(name string, args []string, stdout, _ io.Writer) error {
		*calls = append(*calls, vpnAgentCall{name: name, args: args})
		_, _ = io.WriteString(stdout, output)
		return err
	}
}

func TestVPNUpRunsTheAgentOnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake agent is a shell script")
	}
	env := setupVPNLocalTest(t)
	dir := t.TempDir()
	record := filepath.Join(dir, "args.txt")
	script := "#!/bin/sh\necho \"$@\" > \"" + record + "\"\necho joined\n"
	if err := os.WriteFile(filepath.Join(dir, vpnAgentBinary), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	vpnIsRoot = func() bool { return true }

	mustRun(t, "vpn", "up", "--name", "my-pc", "--ephemeral")
	args, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(args)); got != "join --key hfvk_up000000_secret --hub https://hub.vpn.test --name my-pc" {
		t.Fatalf("agent args = %q", got)
	}
	sent := env.dash.find("POST", vpnTestNet+"/keys")
	if len(sent) != 1 || sent[0].Body["reusable"] != false || sent[0].Body["expiresInSeconds"] != float64(300) ||
		sent[0].Body["nodeKind"] != "device" || sent[0].Body["nodeLifetime"] != "ephemeral" {
		t.Fatalf("key input = %+v", sent)
	}
	if out := env.out.String(); !strings.Contains(out, "joined network 'Office'") || strings.Contains(out, "hfvk_up000000_secret") {
		t.Fatalf("out = %s", out)
	}
}

func TestVPNUpUsesSudoWhenNotRoot(t *testing.T) {
	env := setupVPNLocalTest(t)
	vpnAgentLookPath = func(string) (string, error) { return "/usr/local/bin/hubfly-vpn", nil }
	vpnIsRoot = func() bool { return false }
	var calls []vpnAgentCall
	vpnRecordAgent(&calls, "", nil)
	mustRun(t, "vpn", "up", "office")
	want := "/usr/local/bin/hubfly-vpn join --key hfvk_up000000_secret --hub https://hub.vpn.test"
	if len(calls) != 1 || calls[0].name != "sudo" || strings.Join(calls[0].args, " ") != want {
		t.Fatalf("calls = %+v", calls)
	}
	if sent := env.dash.find("POST", vpnTestNet+"/keys"); sent[0].Body["nodeLifetime"] != nil {
		t.Fatalf("key input = %+v", sent[0].Body)
	}

	vpnRecordAgent(&calls, "", &exec.ExitError{})
	if err := run([]string{"vpn", "up"}); err == nil || !strings.Contains(err.Error(), "hubfly vpn doctor") {
		t.Fatalf("err = %v", err)
	}
}

func TestVPNUpOffersTheInstallCommand(t *testing.T) {
	env := setupVPNLocalTest(t)
	vpnAgentLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	var calls []vpnAgentCall
	vpnRecordAgent(&calls, "", nil)

	err := run([]string{"vpn", "up"})
	if err == nil || !strings.Contains(err.Error(), "not installed") || len(calls) != 0 {
		t.Fatalf("err = %v, calls = %+v", err, calls)
	}
	if out := env.out.String(); !strings.Contains(out, "install.sh | sudo sh -s -- --key hfvk_up000000_secret") {
		t.Fatalf("out = %s", out)
	}
	if runtime.GOOS == "windows" {
		return
	}
	rtInteractive = func() bool { return true }
	setTestStdin("n\n")
	mustRun(t, "vpn", "up")
	if len(calls) != 0 {
		t.Fatalf("ran the installer after a no: %+v", calls)
	}
	setTestStdin("y\n")
	mustRun(t, "vpn", "up")
	if len(calls) != 1 || calls[0].name != "sh" || calls[0].args[0] != "-c" || !strings.Contains(calls[0].args[1], "install.sh") {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestVPNStatusDownDoctor(t *testing.T) {
	env := setupVPNLocalTest(t)
	vpnAgentLookPath = func(string) (string, error) { return "/usr/bin/hubfly-vpn", nil }
	vpnIsRoot = func() bool { return false }
	var calls []vpnAgentCall
	vpnRecordAgent(&calls, `{"state":"connected"}`+"\n", nil)

	mustRun(t, "vpn", "status", "--json")
	if len(calls) != 1 || calls[0].name != "/usr/bin/hubfly-vpn" || strings.Join(calls[0].args, " ") != "status --json" {
		t.Fatalf("calls = %+v", calls)
	}
	if got := strings.TrimSpace(env.out.String()); got != `{"state":"connected"}` {
		t.Fatalf("out = %q", got)
	}
	mustRun(t, "vpn", "down")
	if calls[1].name != "sudo" || strings.Join(calls[1].args, " ") != "/usr/bin/hubfly-vpn down" {
		t.Fatalf("down = %+v", calls[1])
	}
	mustRun(t, "vpn", "doctor")
	if calls[2].name != "/usr/bin/hubfly-vpn" || strings.Join(calls[2].args, " ") != "doctor" {
		t.Fatalf("doctor = %+v", calls[2])
	}

	// A refused socket is retried through sudo.
	calls = nil
	failFirst := true
	vpnAgentRun = func(name string, args []string, stdout, _ io.Writer) error {
		calls = append(calls, vpnAgentCall{name: name, args: args})
		if failFirst {
			failFirst = false
			return errors.New("permission denied")
		}
		return nil
	}
	mustRun(t, "vpn", "status")
	if len(calls) != 2 || calls[1].name != "sudo" {
		t.Fatalf("calls = %+v", calls)
	}

	vpnAgentLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	if err := run([]string{"vpn", "status"}); err == nil || !strings.Contains(err.Error(), "hubfly vpn up") {
		t.Fatalf("err = %v", err)
	}
	if err := run([]string{"vpn", "down", "extra"}); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("err = %v", err)
	}
}
