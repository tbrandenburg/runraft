package session

import (
	"os"
	"strings"
	"testing"
)

const fakeGH = `echo "$@" >> "$GH_LOG"
case "$*" in
"api repos/owner/fork/actions/runs/123") echo '{"status":"in_progress","conclusion":null,"html_url":"https://example.test/run","run_attempt":1}';;
"api repos/owner/fork/actions/runs/123/artifacts") echo '{"artifacts":[{"name":"runraft-` + sid + `","expired":false}]}';;
"run download"*) while [ $# -gt 0 ]; do [ "$1" = -D ] && dir=$2; shift; done
  printf '%s' "$ENDPOINT" > "$dir/endpoint.json";;
*) exit 1;;
esac`

func TestUpReusesExistingSessionWithoutDispatch(t *testing.T) {
	f := newFixture(t)
	f.c.Run = ExecRunner
	if err := f.c.saveSession(testSession()); err != nil {
		t.Fatal(err)
	}
	log := t.TempDir() + "/gh.log"
	t.Setenv("GH_LOG", log)
	t.Setenv("ENDPOINT", string(endpointJSON(t, nil)))
	fakeBinaries(t, map[string]string{"gh": fakeGH, "git": "exit 1", "ssh": "exit 0", "ssh-keygen": "exit 1"})
	if err := f.c.Up(60); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if strings.Contains(string(calls), "workflow run") {
		t.Fatalf("existing session must not dispatch again:\n%s", calls)
	}
	if !IsFile(f.c.path("ready")) || !IsFile(f.c.path("ssh_config")) {
		t.Fatal("ready marker or ssh_config missing")
	}
	if !strings.Contains(f.out.String(), "Reconnecting to the existing session") ||
		!strings.Contains(f.out.String(), "Ready: https://example.test/run") {
		t.Fatalf("output = %q", f.out.String())
	}
}

func TestUpRejectsBadTimeoutAndMissingTools(t *testing.T) {
	f := newFixture(t)
	if err := f.c.Up(4); err == nil {
		t.Error("timeout below 5 must fail")
	}
	if err := f.c.Up(361); err == nil {
		t.Error("timeout above 360 must fail")
	}
	t.Setenv("PATH", t.TempDir())
	if err := f.c.Up(60); err == nil || !strings.Contains(err.Error(), "Missing prerequisite: gh") {
		t.Errorf("err = %v", err)
	}
}

func TestMainReportsErrorsAndExitCodes(t *testing.T) {
	f := newFixture(t)
	if code := f.c.Main([]string{"bogus"}); code != 2 {
		t.Errorf("unknown command exit = %d", code)
	}
	if code := f.c.Main([]string{"--instance", "all", "status"}); code != 1 ||
		!strings.Contains(f.err.String(), "runraft: NAME must be") {
		t.Errorf("reserved instance exit=%d stderr=%q", code, f.err.String())
	}
	if code := f.c.Main([]string{"ssh"}); code != 1 || !strings.Contains(f.err.String(), "No ready SSH configuration") {
		t.Errorf("ssh without session: exit=%d stderr=%q", code, f.err.String())
	}
}

func TestValidateName(t *testing.T) {
	for _, ok := range []string{"runraft", "a", "node-1", strings.Repeat("a", 32)} {
		if _, err := ValidateName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "1a", "-a", "A", "a_b", "all", "ungrouped", "localhost", strings.Repeat("a", 33), "a\n"} {
		if _, err := ValidateName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
