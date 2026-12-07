package main

import (
	"os/exec"
	"strings"
	"testing"
)

const (
	rootReplaced = "module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core v0.0.0\n\nreplace github.com/orilloai/placket/core => ./core\n"
	changelog010 = "# Changelog\n\n## Unreleased\n\n## [0.1.0] - 2026-11-24\n\n- The first.\n"
	changelog020 = "# Changelog\n\n## Unreleased\n\n## [0.2.0] - 2026-12-07\n\n- The second.\n\n## [0.1.0] - 2026-11-24\n\n- The first.\n"
)

func rootTagged(v string) string {
	return "module github.com/orilloai/placket\n\ngo 1.27\n\nrequire github.com/orilloai/placket/core " + v + "\n"
}

// A release case starts from a clone whose one commit holds a core and the changelog of 0.1.0,
// tagged core/v0.1.0 and, unless untagged, v0.1.0. Then the case writes the files it names, commits
// them unless loose, and writes the files loose names without committing them.
type releaseCase struct {
	name     string
	untagged bool
	files    map[string]string
	loose    map[string]string
	want     []string
}

// root-module at a release: a tree is at a release when CHANGELOG.md's newest version section names
// a version the clone has no tag vX.Y.Z for. There the root requires the core at a tag the clone
// holds, with no replace, and the core in the work tree is that tag's core, file for file. Between
// releases either state passes, a tag the core has moved past included. A clone with no release tag
// at all cannot tell, and says so in a note.
var releaseCases = []releaseCase{
	{name: "between-releases-replaced", files: map[string]string{"go.mod": rootReplaced}},
	{name: "between-releases-behind", files: map[string]string{"go.mod": rootTagged("v0.1.0"), "core/a.go": "package core\n\nvar A = 1\n"}},
	{name: "release-replaced", files: map[string]string{"go.mod": rootReplaced, "CHANGELOG.md": changelog020}, want: []string{
		"go.mod:7: the release 0.2.0 (CHANGELOG.md:5, not yet tagged v0.2.0) requires the core at a tag, not at v0.0.0 replaced with ./core",
	}},
	{name: "release-untagged-core", files: map[string]string{"go.mod": rootTagged("v0.2.0"), "CHANGELOG.md": changelog020}, want: []string{
		"go.mod:5: the release 0.2.0 (CHANGELOG.md:5, not yet tagged v0.2.0) requires the core at core/v0.2.0, which is not a tag in this clone",
	}},
	{name: "release-core-moved", files: map[string]string{
		"go.mod": rootTagged("v0.1.0"), "CHANGELOG.md": changelog020, "core/a.go": "package core\n\nvar A = 1\n", "core/b/b.go": "package b\n",
	}, want: []string{
		"go.mod:5: the release 0.2.0 (CHANGELOG.md:5, not yet tagged v0.2.0) requires the core at core/v0.1.0, and 2 files of the core in the tree differ from that tag's",
		"    core/a.go",
		"    core/b/b.go",
	}},
	{name: "release-core-changed-loose", files: map[string]string{"go.mod": rootTagged("v0.1.0"), "CHANGELOG.md": changelog020},
		loose: map[string]string{"core/a.go": "package core\n\nvar A = 2\n"}, want: []string{
			"go.mod:5: the release 0.2.0 (CHANGELOG.md:5, not yet tagged v0.2.0) requires the core at core/v0.1.0, and 1 file of the core in the tree differs from that tag's",
			"    core/a.go",
		}},
	{name: "release-at-the-core-tag", files: map[string]string{"go.mod": rootTagged("v0.1.0"), "CHANGELOG.md": changelog020}},
	{name: "no-release-tag", untagged: true, files: map[string]string{"go.mod": rootReplaced}, want: []string{
		"CHANGELOG.md:5: (note) this clone has no tag vX.Y.Z, so whether 0.1.0 is a release is not checked; fetch the tags",
	}},
}

func TestRootModuleAtARelease(t *testing.T) {
	for _, c := range releaseCases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			git := func(args ...string) {
				t.Helper()
				base := []string{"-C", dir, "-c", "user.name=guard", "-c", "user.email=guard@example.invalid",
					"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
				if out, err := exec.Command("git", append(base, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
				}
			}
			git("init", "-q")
			write(t, dir, "go.mod", rootTagged("v0.1.0"))
			write(t, dir, "core/go.mod", "module github.com/orilloai/placket/core\n\ngo 1.27\n")
			write(t, dir, "core/a.go", "package core\n")
			write(t, dir, "CHANGELOG.md", changelog010)
			git("add", "-A")
			git("commit", "-q", "-m", "0.1.0")
			git("tag", "core/v0.1.0")
			if !c.untagged {
				git("tag", "v0.1.0")
			}
			for rel, s := range c.files {
				write(t, dir, rel, s)
			}
			git("add", "-A")
			git("commit", "-q", "--allow-empty", "-m", "the case")
			for rel, s := range c.loose {
				write(t, dir, rel, s)
			}
			var got []string
			for _, f := range rootModule(newTree(dir)) {
				l := f.place() + ": "
				if f.note {
					l += "(note) "
				}
				got = append(got, l+f.text)
				for _, d := range f.details {
					got = append(got, "    "+d)
				}
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Fatalf("want:\n%s\ngot:\n%s", strings.Join(c.want, "\n"), strings.Join(got, "\n"))
			}
		})
	}
}
