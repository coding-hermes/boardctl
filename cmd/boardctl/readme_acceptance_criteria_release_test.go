package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coding-hermes/boardctl/internal/versioncheck"
)

// TestREADMEAcceptanceCriteriaPublishedReleaseContract keeps the v0.1.11
// limitation labelled as history. The flag shipped in v0.2.0, so README must
// not claim that the published release rejects it; the historical wording
// names v0.1.11-and-earlier as the rejecting versions.
func TestREADMEAcceptanceCriteriaPublishedReleaseContract(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root, err := versioncheck.RepoRoot(cwd)
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, versioncheck.READMEName))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	doc := string(data)

	// The expected release tag is DERIVED from internal/versioncheck's own
	// surfaces, never hard-coded: internal/versioncheck already gates the
	// README pin line and download URLs (make version-check / CI / plain
	// go test), so this assertion must not duplicate a vX.Y.Z literal that
	// no documented release-cut step updates. A release-prep commit bumps
	// README only; this test keeps following it.
	readmePath := filepath.Join(root, versioncheck.READMEName)
	surfaces, err := versioncheck.ReadSurfaces(readmePath)
	if err != nil {
		t.Fatalf("read README release surfaces: %v", err)
	}
	if len(surfaces.PinTags) == 0 {
		t.Fatalf("README has no \"Current release: **vX.Y.Z**\" pin line (read via %s)", readmePath)
	}
	expectedTag := surfaces.PinTags[0]

	// Cross-surface consistency (RELEASE-2026-11-09-02): every pin line and
	// every download-URL tag in README must name the same tag as the first
	// pin line. This is what catches a partially-updated release-prep
	// commit that bumped one surface but not the others.
	var problems []string
	for i, tag := range surfaces.PinTags[1:] {
		if tag != expectedTag {
			problems = append(problems, fmt.Sprintf("pin line #%d says %q but pin line #1 says %q", i+2, tag, expectedTag))
		}
	}
	for i, tag := range surfaces.URLTags {
		if tag != expectedTag {
			problems = append(problems, fmt.Sprintf("download URL #%d pins %q but the release pin line says %q", i+1, tag, expectedTag))
		}
	}
	if len(problems) > 0 {
		t.Fatalf("README release surfaces disagree on the release tag:\n  %s", strings.Join(problems, "\n  "))
	}

	sectionStart := strings.Index(doc, "## Acceptance criteria (DF-BOARDCTL-50)")
	if sectionStart < 0 {
		t.Fatal("README has no DF-BOARDCTL-50 acceptance-criteria section")
	}
	sectionEnd := strings.Index(doc[sectionStart+len("## Acceptance criteria (DF-BOARDCTL-50)"):], "\n## ")
	if sectionEnd < 0 {
		t.Fatal("README acceptance-criteria section has no closing heading")
	}
	section := doc[sectionStart : sectionStart+len("## Acceptance criteria (DF-BOARDCTL-50)")+sectionEnd]

	// README-013: the flag shipped in v0.2.0, so this section's wording must be
	// HISTORICAL — v0.1.11 and earlier reject the flag; the published release
	// accepts it. (Live proof: both fenced examples run verbatim against the
	// published release asset; see the README-013 evidence run.)
	for _, want := range []string{
		"v0.1.11 and earlier reject",
		"since v0.2.0",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("README acceptance-criteria section missing historical-labelling wording %q", want)
		}
	}

	// The v0.1.11-era CURRENT-TENSE claims are false statements about the
	// published release; they must not survive anywhere in the README.
	for _, forbidden := range []string{
		"SOURCE BUILD / NEXT RELEASE ONLY",
		"The published v0.1.11 asset does not accept this flag",
		"do not use these examples with v0.1.11",
		"Published v0.1.11 limitation",
		"Both verbs now take `--acceptance-criteria TEXT`:",
		"sanctioned write path for current HEAD/next-release builds",
	} {
		if strings.Contains(doc, forbidden) {
			t.Errorf("README still contains the stale v0.1.11-era claim %q", forbidden)
		}
	}

	// The Usage acceptance-criteria examples are unqualified on purpose now:
	// the published release runs them as written. They must not regain the
	// stale source-build qualification, and must still show both examples
	// (three --acceptance-criteria mentions each: note, feature description,
	// command).
	usageStart := strings.Index(doc, "## Usage")
	if usageStart < 0 {
		t.Fatal("README has no Usage section")
	}
	usageEnd := strings.Index(doc[usageStart+len("## Usage"):], "\n## ")
	if usageEnd < 0 {
		t.Fatal("README Usage section has no closing heading")
	}
	usage := doc[usageStart : usageStart+len("## Usage")+usageEnd]
	if strings.Count(usage, "SOURCE BUILD / NEXT RELEASE ONLY") != 0 {
		t.Fatalf("README Usage still carries %d stale source-build qualifiers, want 0", strings.Count(usage, "SOURCE BUILD / NEXT RELEASE ONLY"))
	}
	if strings.Count(usage, "--acceptance-criteria") != 6 {
		t.Fatalf("README Usage acceptance-criteria mentions = %d, want 6 (three per example: note, feature description, command)", strings.Count(usage, "--acceptance-criteria"))
	}
}
