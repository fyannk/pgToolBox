// Copyright 2026 The pgToolBox Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package pgbackrest

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fyannk/pgToolBox/internal/evidence/evidence"
)

func assessmentOf(t *testing.T, report Report, kind BackupType) Assessment {
	t.Helper()
	assessments := report.Assess()
	for index, backup := range report.Backups {
		if backup.Backup.Type == kind {
			return assessments[index]
		}
	}
	t.Fatalf("no %s backup", kind)
	return Assessment{}
}

func TestAspectsOfRealRepositories(t *testing.T) {
	t.Parallel()
	plain := loadFixture(t, fixtureRoot, "plain")
	encrypted := loadFixture(t, fixtureRoot, "encrypted")
	info, _ := loadInfoPair(t, "plain")
	diff := info.Backups[1]

	tests := []struct {
		name    string
		report  func(*testing.T) Report
		overall evidence.State
		check   func(*testing.T, Report, Aspects)
	}{
		{
			name:    "plain: every backup usable",
			report:  func(t *testing.T) Report { return analyzeFixture(t, plain, "plain") },
			overall: evidence.Healthy,
			check: func(t *testing.T, report Report, aspects Aspects) {
				for _, assessment := range report.Assess() {
					if !assessment.Usable || assessment.State != evidence.Healthy || len(assessment.Unusable) != 0 {
						t.Fatalf("assessment %+v", assessment)
					}
				}
				if aspects.Encryption.Reason != "the repository is not encrypted" || report.RepositoryFormat() != 5 {
					t.Fatalf("encryption %+v, format %d", aspects.Encryption, report.RepositoryFormat())
				}
			},
		},
		{
			// repo2 was not the repository restored: its incremental on
			// timeline 1 cannot reach timeline 2. A restore must name
			// timeline 1, so the backup is a warning, and so is the
			// catalog: the reader alone calls this repository healthy.
			name:    "encrypted: a backup on an abandoned branch",
			report:  func(t *testing.T) Report { return analyzeFixture(t, encrypted, "encrypted") },
			overall: evidence.Warning,
			check: func(t *testing.T, report Report, aspects Aspects) {
				branch := assessmentOf(t, report, BackupIncremental)
				if branch.Usable || branch.State != evidence.Warning || !reflect.DeepEqual(branch.Unusable, []UnusableReason{UnusableOffTargetTimeline}) {
					t.Fatalf("branch %+v", branch)
				}
				if aspects.Catalog.State != evidence.Warning || aspects.Coverage.State != evidence.Healthy || aspects.Encryption.State != evidence.Healthy || aspects.Encryption.Reason != "encrypted info files and manifests opened" {
					t.Fatalf("aspects %+v", aspects)
				}
			},
		},
		{
			name: "encrypted without a passphrase",
			report: func(t *testing.T) Report {
				return Analyze(context.Background(), encrypted.reader(t), encrypted.objects, Options{Stanza: "demo", Generation: 1})
			},
			overall: evidence.Unknown,
			check: func(t *testing.T, _ Report, aspects Aspects) {
				if aspects.Encryption.State != evidence.Unknown || aspects.Encryption.Reason != "the repository is encrypted and no passphrase is configured" || aspects.Catalog.State != evidence.Unknown {
					t.Fatalf("aspects %+v", aspects)
				}
			},
		},
		{
			name: "format 6 is detected and refused",
			report: func(t *testing.T) Report {
				return analyzeFixture(t, loadFixture(t, fixtureRoot, "format6"), "format6")
			},
			overall: evidence.Unknown,
			check: func(t *testing.T, report Report, aspects Aspects) {
				if report.RepositoryFormat() != 6 || aspects.Catalog.State != evidence.Unknown || aspects.WAL.State != evidence.Unknown {
					t.Fatalf("format %d, aspects %+v", report.RepositoryFormat(), aspects)
				}
			},
		},
		{
			// The roll-up question of B1, answered as Barman answers it: a
			// Barman repository with one FAILED backup is unhealthy even
			// when another backup gives it a recovery path (the catalog
			// aspect is the worst backup). So is this one: the
			// differential lost the WAL it needs to reach consistency, the
			// recovery window still exists, and the repository is
			// unhealthy, not healthy.
			name: "one unusable backup beside a recovery window",
			report: func(t *testing.T) Report {
				return analyzeFixture(t, plain.without(segmentKey(t, plain, diff.ArchiveStop)), "plain")
			},
			overall: evidence.Unhealthy,
			check: func(t *testing.T, report Report, aspects Aspects) {
				if report.Window == nil || report.State != evidence.Warning {
					t.Fatalf("the reader's own roll-up: window %+v, state %s", report.Window, report.State)
				}
				broken := assessmentOf(t, report, BackupDifferential)
				if broken.Usable || broken.State != evidence.Unhealthy || !reflect.DeepEqual(broken.Unusable, []UnusableReason{UnusableWALToConsistency}) {
					t.Fatalf("differential %+v", broken)
				}
				if aspects.Catalog.State != evidence.Unhealthy || aspects.Coverage.State == evidence.Unknown {
					t.Fatalf("aspects %+v", aspects)
				}
			},
		},
		{
			name: "split stanza: coverage is at most a warning",
			report: func(t *testing.T) Report {
				report := analyzeFixture(t, plain, "plain")
				report.AddFinding(StanzaSplitFinding("demo", "demo-wal"))
				return report
			},
			overall: evidence.Warning,
			check: func(t *testing.T, report Report, aspects Aspects) {
				if aspects.Coverage.State != evidence.Warning || !slices.ContainsFunc(report.Findings, func(finding Finding) bool { return finding.Code == FindingStanzaSplit }) {
					t.Fatalf("aspects %+v findings %+v", aspects, report.Findings)
				}
			},
		},
		{
			name: "no backup",
			report: func(t *testing.T) Report {
				report := analyzeFixture(t, plain, "plain")
				report.Backups, report.Window = nil, nil
				return report
			},
			overall: evidence.Unknown,
			check: func(t *testing.T, _ Report, aspects Aspects) {
				if aspects.Catalog.State != evidence.Unhealthy || aspects.Coverage.State != evidence.Unknown {
					t.Fatalf("aspects %+v", aspects)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report := test.report(t)
			aspects := report.Aspects()
			if aspects.Overall.State != test.overall {
				t.Fatalf("overall %+v, want %s; aspects %+v", aspects.Overall, test.overall, aspects)
			}
			for index, assessment := range report.Assess() {
				if assessment.Usable != report.Backups[index].Usable || assessment.Usable != (len(assessment.Unusable) == 0) {
					t.Fatalf("assessment %+v disagrees with the reader's usability %v", assessment, report.Backups[index].Usable)
				}
			}
			test.check(t, report, aspects)
		})
	}
}

// damageCase breaks exactly one thing in the plain repository and names the
// backup it makes unusable, why, and the roll-up.
type damageCase struct {
	name       string
	repository *fixtureRepository
	options    func(*Options)
	kind       BackupType
	state      evidence.State
	unusable   []UnusableReason
	reason     string
	overall    evidence.State
}

// oneDamageCases is the breakage table of TestOneDamageMakesTheBackupUnusable,
// one row per UnusableReason at least (TestEveryUnusableReasonHasABreakage).
func oneDamageCases(t *testing.T) []damageCase {
	t.Helper()
	plain := loadFixture(t, fixtureRoot, "plain")
	info, _ := loadInfoPair(t, "plain")
	diff := info.Backups[1]
	backupInfo := plain.content["backup/demo/backup.info"]
	bothInfo := func(content []byte) *fixtureRepository {
		return plain.with("backup/demo/backup.info", content).with("backup/demo/backup.info.copy", content)
	}
	manifestKey := ManifestKey("demo", diff.Label)
	bothManifests := func(content []byte) *fixtureRepository {
		return plain.with(manifestKey, content).with(manifestKey+".copy", content)
	}
	diffLine := func(edit func(string) string) []byte {
		return rewriteINI(t, backupInfo, func(body string) string {
			lines := strings.Split(body, "\n")
			for index, line := range lines {
				if strings.HasPrefix(line, diff.Label+"=") {
					lines[index] = edit(line)
				}
			}
			return strings.Join(lines, "\n")
		})
	}

	brokenManifest := bytes.Replace(plain.content[manifestKey], []byte(`backup-type="diff"`), []byte(`backup-type="diff" `), 1)

	return []damageCase{
		{
			name: "pgBackRest recorded page checksum errors",
			repository: bothInfo(diffLine(func(line string) string {
				return strings.Replace(line, `"backup-error":false`, `"backup-error":true`, 1)
			})),
			kind: BackupDifferential, state: evidence.Unhealthy, unusable: []UnusableReason{UnusableBackupError},
			reason: "pgBackRest recorded errors (page checksums) in this backup", overall: evidence.Unhealthy,
		},
		{
			name:       "neither manifest verifies",
			repository: bothManifests(brokenManifest),
			kind:       BackupDifferential, state: evidence.Unhealthy, unusable: []UnusableReason{UnusableManifestUnhealthy},
			reason: "manifest does not verify", overall: evidence.Unhealthy,
		},
		{
			// The first incremental depends on the differential, whose
			// manifest does not verify; its own manifest does.
			name:       "a dependency's manifest does not verify",
			repository: bothManifests(brokenManifest),
			kind:       BackupIncremental, state: evidence.Unhealthy, unusable: []UnusableReason{UnusableDependencyManifest},
			reason: "the manifest of " + diff.Label + " does not verify", overall: evidence.Unhealthy,
		},
		{
			name: "the manifest contradicts backup.info",
			repository: bothManifests(rewriteINI(t, plain.content[manifestKey], func(body string) string {
				return strings.Replace(body, "backup-timestamp-stop=1794039063", "backup-timestamp-stop=1794039064", 1)
			})),
			kind: BackupDifferential, state: evidence.Unhealthy, unusable: []UnusableReason{UnusableManifestUnhealthy},
			reason: "manifest contradicts backup.info", overall: evidence.Unhealthy,
		},
		{
			name:       "neither manifest can be read",
			repository: bothManifests([]byte("not a manifest")),
			kind:       BackupDifferential, state: evidence.Unknown, unusable: []UnusableReason{UnusableManifestUnknown},
			reason: "manifest cannot be read", overall: evidence.Unknown,
		},
		{
			name: "an older full backup beyond the manifest bound",
			repository: bothInfo(rewriteINI(t, backupInfo, func(body string) string {
				full := info.Backups[0]
				_, after, _ := strings.Cut(body, "\n"+full.Label+"=")
				line, _, _ := strings.Cut(full.Label+"="+after, "\n")
				older := strings.Replace(strings.Replace(line, full.Label, "20200101-000000F", 1), `"backup-timestamp-start":17`, `"backup-timestamp-start":16`, 1)
				older = strings.Replace(older, `"backup-timestamp-stop":17`, `"backup-timestamp-stop":16`, 1)
				return strings.Replace(body, "[backup:current]\n", "[backup:current]\n"+older+"\n", 1)
			})),
			options: func(options *Options) { options.MaxManifests = 1 },
			// The catalog counts older backups not read as not read, not as
			// damage, so the roll-up stays healthy.
			kind: BackupFull, state: evidence.Unknown, unusable: []UnusableReason{UnusableManifestNotInspected}, overall: evidence.Healthy,
		},
		{
			name: "the chain is broken",
			repository: bothInfo(rewriteINI(t, backupInfo, func(body string) string {
				lines := strings.Split(body, "\n")
				return strings.Join(slices.DeleteFunc(lines, func(line string) bool { return strings.HasPrefix(line, diff.Label+"=") }), "\n")
			})),
			kind: BackupIncremental, state: evidence.Unhealthy, unusable: []UnusableReason{UnusableChainBroken}, overall: evidence.Unhealthy,
		},
		{
			// Timeline 2 is known from its WAL only: no path can be walked.
			name:       "the target timeline's history is missing",
			repository: plain.without(switchHistoryKey),
			kind:       BackupFull, state: evidence.Unknown, unusable: []UnusableReason{UnusableWALUnknown}, overall: evidence.Unknown,
		},
		{
			// The full is consistent on timeline 1 but cannot follow the
			// switch: timeline 2's first segment is gone, later ones remain.
			name:       "the child timeline's switch segment is missing",
			repository: plain.without(segmentKey(t, plain, switchSegmentTL2)),
			kind:       BackupFull, state: evidence.Unhealthy, unusable: []UnusableReason{UnusableWALToTargetTimeline},
			reason: "segment " + switchSegmentTL2 + " is not archived", overall: evidence.Unhealthy,
		},
	}
}

// TestOneDamageMakesTheBackupUnusable checks, for each damage, the reader's
// usability, the assessment's reasons and the roll-up: every unusable branch
// is a tested branch.
func TestOneDamageMakesTheBackupUnusable(t *testing.T) {
	t.Parallel()
	for _, test := range oneDamageCases(t) {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			options := Options{Stanza: "demo", Generation: 1}
			if test.options != nil {
				test.options(&options)
			}
			report := Analyze(context.Background(), test.repository.reader(t), test.repository.objects, options)
			backup, assessment := backupOfType(t, report, test.kind), assessmentOf(t, report, test.kind)
			if backup.Usable || assessment.Usable || assessment.State != test.state || !reflect.DeepEqual(assessment.Unusable, test.unusable) {
				t.Fatalf("%s: usable %v, assessment %+v", backup.Backup.Label, backup.Usable, assessment)
			}
			if test.reason != "" && assessment.Reason != test.reason {
				t.Fatalf("reason %q, want %q", assessment.Reason, test.reason)
			}
			if aspects := report.Aspects(); aspects.Overall.State != test.overall || aspects.Catalog.State != test.overall {
				t.Fatalf("aspects %+v", aspects)
			}
		})
	}
}

// TestAssessKeepsTheReadersUnusability: a backup the reader did not prove
// usable stays unusable even when no named cause applies.
func TestAssessKeepsTheReadersUnusability(t *testing.T) {
	t.Parallel()
	report := analyzeFixture(t, loadFixture(t, fixtureRoot, "plain"), "plain")
	report.Backups[0].Usable = false
	got := report.Assess()[0]
	if got.Usable || got.State != evidence.Unknown || !reflect.DeepEqual(got.Unusable, []UnusableReason{UnusableWALUnknown}) {
		t.Fatalf("assessment %+v", got)
	}
}

// TestEveryUnusableReasonHasABreakage fails when assess.go declares an
// UnusableReason that no damage of oneDamageCases, nor a real-fixture case
// named here, produces.
func TestEveryUnusableReasonHasABreakage(t *testing.T) {
	t.Parallel()
	covered := map[UnusableReason]string{
		UnusableOffTargetTimeline: "TestAspectsOfRealRepositories",
		UnusableWALToConsistency:  "TestAspectsOfRealRepositories",
	}
	for _, test := range oneDamageCases(t) {
		for _, reason := range test.unusable {
			covered[reason] = test.name
		}
	}
	wire := map[string]string{} // the contract's string constants by name
	checked := 0
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "..", "pkg", "evidence", "v1alpha1", "*.go"))
	for _, path := range append(files, "assess.go") { // assess.go last: it refers to wire
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.ValueSpec)
			if !ok || len(spec.Values) != len(spec.Names) {
				return true
			}
			for index, value := range spec.Values {
				name := spec.Names[index].Name
				if literal, ok := value.(*ast.BasicLit); ok && literal.Kind == token.STRING {
					wire[name], _ = strconv.Unquote(literal.Value)
				}
				call, ok := value.(*ast.CallExpr)
				if !ok || len(call.Args) != 1 || !isIdent(call.Fun, "UnusableReason") {
					continue
				}
				selector, ok := call.Args[0].(*ast.SelectorExpr)
				if !ok || wire[selector.Sel.Name] == "" {
					t.Fatalf("%s is not defined from a contract constant", name)
				}
				checked++
				if reason := UnusableReason(wire[selector.Sel.Name]); covered[reason] == "" {
					t.Errorf("%s (%s) has no breakage test: add a row to oneDamageCases", name, reason)
				}
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("no UnusableReason constant found in assess.go")
	}
}

func isIdent(expression ast.Expr, name string) bool {
	ident, ok := expression.(*ast.Ident)
	return ok && ident.Name == name
}

func TestCloneReportIsDeep(t *testing.T) {
	t.Parallel()
	original := analyzeFixture(t, loadFixture(t, fixtureRoot, "encrypted"), "encrypted")
	snapshot := CloneReport(original)
	clone := CloneReport(original)
	clone.Database.SystemID++
	clone.ArchiveIDs[0] = "x"
	clone.Backups[1].Backup.Reference[0] = "x"
	for key := range clone.Backups[0].Backup.Annotations {
		clone.Backups[0].Backup.Annotations[key] = "x"
	}
	clone.WAL[0].Ranges[0].Count++
	clone.Timelines[0].Edges[0].Parent++
	clone.Window.Assumptions[0] = "x"
	clone.Findings = append(clone.Findings, Finding{})
	if !reflect.DeepEqual(original, snapshot) {
		t.Fatal("mutating a clone changed the original report")
	}
}
