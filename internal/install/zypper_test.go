package install

import (
	"strings"
	"testing"

	"github.com/mrcyjanek/ftuna/client/internal/catalog"
)

func TestParseSearchKind(t *testing.T) {
	raw := `<?xml version='1.0'?>
<stream>
<message type="error">Some of the repositories have not been refreshed because of an error.</message>
<search-result version="0.0">
<solvable-list>
<solvable status="installed" name="rpm" kind="package" edition="4.16.1.3-1" arch="aarch64" repository="jolla"/>
<solvable status="not-installed" name="rpm" kind="pakiet" edition="9-1" arch="aarch64" repository="ftuna-repo" summary="A package"/>
<solvable status="not-installed" name="rpm" kind="patch" edition="1-1" arch="noarch" repository="ftuna-repo"/>
</solvable-list>
</search-result>
</stream>`
	found := parseZypper(raw)
	if len(found) != 3 {
		t.Fatalf("%+v", found)
	}
	if found[0].Data != "installed" || found[0].Name != "rpm" {
		t.Fatalf("installed %+v", found[0])
	}
	if found[1].Data != "jolla" || found[1].Version != found[0].Version {
		t.Fatalf("installed repo copy %+v", found[1])
	}
	if found[2].Data != "ftuna-repo" || found[2].Summary != "A package" || found[2].Version != "9-1" {
		t.Fatalf("repo %+v", found[2])
	}
	if err := commandError(106, raw); err != nil {
		t.Fatal(err)
	}
	if err := commandError(4, raw); err == nil || err.Error() != "Some of the repositories have not been refreshed because of an error." {
		t.Fatal(err)
	}
}

func TestParseInstallSummaryType(t *testing.T) {
	raw := `<stream>
<install-summary download-size="1" packages-to-change="1">
<to-install>
<solvable type="package" name="alpine" edition="2.26-1" arch="aarch64" repository="sailfishos-chum-testing" summary="Text mail"/>
</to-install>
<to-remove>
<solvable type="package" name="old" edition="1-1" arch="aarch64" repository="jolla" summary="Gone"/>
</to-remove>
</install-summary>
<message type="info">Nothing to do.</message>
</stream>`
	found := parseZypper(raw)
	changes := Changes(found)
	if len(changes) != 2 || changes[0].Action != "Install" || changes[0].Label != "alpine 2.26-1" || changes[1].Action != "Remove" {
		t.Fatalf("%+v", changes)
	}
}

func TestParseRPMDropsEmptyEpoch(t *testing.T) {
	found := parseRPMQuery("rpm\t(none)\t4.16.1.3-1.13\taarch64\nmissing\t0\t1-1\tnoarch\n")
	if len(found) != 2 || found[0].Version != "4.16.1.3-1.13" || found[1].Version != "1-1" {
		t.Fatalf("%+v", found)
	}
	withEpoch := parseRPMQuery("foo\t2\t1.0-1\taarch64\n")
	if withEpoch[0].Version != "2:1.0-1" {
		t.Fatalf("%+v", withEpoch)
	}
}

func TestInstalledSolvableStillCountsAsRepoBuild(t *testing.T) {
	raw := `<?xml version='1.0'?>
<stream>
<search-result version="0.0">
<solvable-list>
<solvable status="installed" name="flutter-sfos-3.47.7" kind="package" edition="3.47.7-2.20261203180727.22.5.2.0.22" arch="aarch64" repository="ftuna-repo-oss.ftuna.eu-5.2.0.22-aarch64"/>
</solvable-list>
</search-result>
</stream>`
	alias := "ftuna-repo-oss.ftuna.eu-5.2.0.22-aarch64"
	found := parseZypper(raw)
	id, skip, ok := choose(found, catalog.RPM{
		Name: "flutter-sfos-3.47.7", Version: "3.47.7", Release: "2.20261203180727.22.5.2.0.22",
	}, alias)
	if !ok || !skip || id != "" {
		t.Fatalf("id %q skip %v ok %v %+v", id, skip, ok, found)
	}
	newerInstalled := append(found, Found{
		ID: "flutter-sfos-3.47.7;9-1;aarch64;installed", Name: "flutter-sfos-3.47.7", Version: "9-1", Data: "installed",
	})
	id, skip, ok = choose(newerInstalled, catalog.RPM{
		Name: "flutter-sfos-3.47.7", Version: "3.47.7", Release: "2.20261203180727.22.5.2.0.22",
	}, alias)
	if !ok || skip || !strings.Contains(id, alias) {
		t.Fatalf("pinned id %q skip %v ok %v", id, skip, ok)
	}
}

func TestInstallSpecsOneAlias(t *testing.T) {
	alias, specs, err := installSpecs([]string{"rpm;1-1;aarch64;ftuna", "bar;2-1;noarch;ftuna"})
	if err != nil || alias != "ftuna" || len(specs) != 2 || specs[0] != "rpm=1-1" {
		t.Fatalf("%s %v %v", alias, specs, err)
	}
	if _, _, err := installSpecs([]string{"rpm;1-1;aarch64;installed"}); err == nil {
		t.Fatal("installed id")
	}
}
