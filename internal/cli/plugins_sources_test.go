package cli_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func acmeRepoWith(releases ...release) *fakeRepo {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	for _, r := range releases {
		repo.publish(acmeRepo, r)
	}
	return repo
}

func acme(versions ...string) release {
	return release{name: "acme", dir: "tools/acme", versions: versions}
}

func TestPlugins_InstallFromARepositoryNeedsConfirmation(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0"))
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitUsage, "plugins", "install", acmeRepo)
	if want := "blanc: refusing to install plugins from " + acmeRepo + " without --yes when stdin is not a terminal\n"; h.Err.String() != want {
		t.Errorf("stderr = %q, want %q", h.Err, want)
	}
	if len(repo.installs) != 0 || h.userConfigText() != "" {
		t.Errorf("installs = %v, config = %q: nothing may change without consent", repo.installs, h.userConfigText())
	}

	if out := h.must("plugins", "install", acmeRepo, "--yes"); out != "acme\n" {
		t.Errorf("stdout = %q", out)
	}
	if repo.origins["acme"] != acmeRepo || h.userConfigText() != "plugins = [\"acme\"]\n" {
		t.Errorf("origins = %v, config = %q", repo.origins, h.userConfigText())
	}
}

func TestPlugins_InstallFromARepositoryAsksOnATerminal(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0"))
	h := newHarness(t).withRepo(repo).terminal().withStdin("n\n")
	h.expectExit(cli.ExitInterrupted, "plugins", "install", acmeRepo)
	if !strings.Contains(h.Err.String(), "install acme 0.3.0 from "+acmeRepo+"? It will run as you") || len(repo.installs) != 0 {
		t.Errorf("stderr = %q, installs = %v", h.Err, repo.installs)
	}

	h.withStdin("y\n")
	out := h.must("plugins", "install", acmeRepo)
	if !strings.Contains(out, "installed acme 0.3.0 (") {
		t.Errorf("stdout = %q", out)
	}
}

func TestPlugins_InstallFromAKnownSourceDoesNotAskAgain(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0", "0.2.0"))
	h := newHarness(t).withRepo(repo)
	h.must("plugins", "install", acmeRepo, "--yes")
	if out := h.must("plugins", "install", acmeRepo+"@0.2.0"); out != "acme\n" {
		t.Errorf("stdout = %q", out)
	}
	if want := "acme@0.3.0 acme@0.2.0"; strings.Join(repo.installs, " ") != want {
		t.Errorf("installs = %v, want %v", repo.installs, want)
	}
}

func TestPlugins_InstallFromAFolderOfARepository(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0"), release{name: "beta", dir: "tools/beta", versions: []string{"1.0.0"}})
	h := newHarness(t).withRepo(repo)

	h.expectExit(cli.ExitUsage, "plugins", "install", acmeRepo, "--yes")
	if !strings.Contains(h.Err.String(), acmeRepo+" publishes several plugins (acme in tools/acme, beta in tools/beta); name the folder of one, such as "+acmeRepo+"/tools/acme") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.expectExit(cli.ExitUsage, "plugins", "install", acmeRepo+"/tools/nothing", "--yes")
	if !strings.Contains(h.Err.String(), "publishes no plugin in the folder 'tools/nothing'") {
		t.Errorf("stderr = %q", h.Err)
	}
	if out := h.must("plugins", "install", "github.com/"+acmeRepo+"/tools/beta@v1.0.0", "--yes"); out != "beta\n" {
		t.Errorf("stdout = %q", out)
	}
	if want := "beta@1.0.0"; strings.Join(repo.installs, " ") != want {
		t.Errorf("installs = %v, want %v", repo.installs, want)
	}
}

func TestPlugins_InstallFromTheOfficialRepositoryByFolder(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"), plugin("other", "1.0.0"))
	h := newHarness(t).withRepo(repo)
	if out := h.must("plugins", "install", "zion-off/blanc/plugins/claude"); out != "claude\n" {
		t.Errorf("stdout = %q", out)
	}
	if len(repo.origins) != 0 {
		t.Errorf("origins = %v: the official repository is never recorded", repo.origins)
	}
}

func TestPlugins_APluginInstalledFromAnotherSourceIsNotReplacedWithoutTheFlag(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0"))
	repo.publish("", acme("0.1.0"))
	repo.installed["acme"] = "0.3.0"
	repo.origins["acme"] = acmeRepo
	h := newHarness(t).withRepo(repo)

	h.expectExit(cli.ExitFailure, "plugins", "install", "acme")
	if want := "blanc: plugin 'acme' is installed from " + acmeRepo + "; pass --replace to install it from zion-off/blanc instead\n"; h.Err.String() != want {
		t.Errorf("stderr = %q, want %q", h.Err, want)
	}
	if out := h.must("plugins", "install", "acme", "--replace"); out != "acme\n" {
		t.Errorf("stdout = %q", out)
	}
	if _, kept := repo.origins["acme"]; kept {
		t.Errorf("origins = %v, want the record cleared", repo.origins)
	}
}

func TestPlugins_AnUnrecordedProgramIsNotReplacedByAnotherSourceWithoutTheFlag(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0"))
	repo.installed["acme"] = "0.1.0"
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitFailure, "plugins", "install", acmeRepo, "--yes")
	if len(repo.installs) != 0 {
		t.Errorf("installs = %v", repo.installs)
	}
	h.must("plugins", "install", acmeRepo, "--yes", "--replace")
	if repo.installed["acme"] != "0.3.0" || repo.origins["acme"] != acmeRepo {
		t.Errorf("installed = %v, origins = %v", repo.installed, repo.origins)
	}
}

func TestPlugins_UpdateFollowsTheRecordedSource(t *testing.T) {
	repo := acmeRepoWith(acme("0.4.0"))
	repo.publish("", acme("9.0.0"))
	repo.installed["acme"] = "0.3.0"
	repo.origins["acme"] = acmeRepo
	repo.installed["claude"] = "0.1.0"
	h := newHarness(t).withRepo(repo).terminal()

	out := h.must("plugins", "update")
	if !strings.Contains(out, "updated claude 0.1.0 -> 0.2.0") || !strings.Contains(out, "updated acme 0.3.0 -> 0.4.0") {
		t.Errorf("stdout = %q", out)
	}
	if out := h.must("plugins", "update", "acme"); !strings.Contains(out, "reinstalled acme 0.4.0") {
		t.Errorf("named update = %q", out)
	}
	if repo.origins["acme"] != acmeRepo {
		t.Errorf("origins = %v: update must not switch sources", repo.origins)
	}
}

func TestPlugins_FailingToRecordTheSourceIsReported(t *testing.T) {
	repo := acmeRepoWith(acme("0.3.0"))
	repo.rememberE = errors.New("disk full")
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitFailure, "plugins", "install", acmeRepo, "--yes")
	if !strings.Contains(h.Err.String(), "its source could not be recorded: disk full") {
		t.Errorf("stderr = %q", h.Err)
	}
}
