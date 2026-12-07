package main

import (
	"regexp"
	"strconv"
	"strings"
)

// main-is-thin: cmd/placket/main.go, when it exists, is under 40 lines; the 40th is named.
func mainIsThin(t *tree) []finding {
	const f = "cmd/placket/main.go"
	if !t.isFile(f) {
		return nil
	}
	b, _ := t.read(f)
	if n := len(splitLines(string(b))); n >= 40 {
		return []finding{{file: f, line: 40, text: "main.go has " + strconv.Itoa(n) + " lines"}}
	}
	return nil
}

var recipeUpwardRE = regexp.MustCompile(`^github\.com/orilloai/placket/(adapters|cmd)(/.*)?$`)

// recipes-core-only: no Go file under recipes/, test files included and testdata/ aside, imports a
// path under adapters/ or cmd/, and no import path there is written with an escape. With no recipes/
// the check passes. A symbolic link is not followed; no-hidden-text refuses a tracked one.
func recipesCoreOnly(t *tree) []finding {
	if !t.isDir("recipes") {
		return nil
	}
	files := t.files("recipes", []string{"testdata"}, func(rel string) bool { return strings.HasSuffix(rel, ".go") })
	return eachFile(t, files, func(rel string, g *goFile) []finding {
		var out []finding
		for _, s := range g.f.Imports {
			p, ok := importPath(s)
			if !ok || recipeUpwardRE.MatchString(p) {
				out = append(out, g.at(rel, s.Path.Pos()))
			}
		}
		return out
	})
}

const coreModule = "github.com/orilloai/placket/core"

var (
	moduleRE   = regexp.MustCompile(`^[ \t]*module[ \t]`)
	blockRE    = regexp.MustCompile(`^[ \t]*(require|replace)[ \t]*[(][ \t]*$`)
	blockEndRE = regexp.MustCompile(`^[ \t]*[)]`)
	verbRE     = regexp.MustCompile(`^[ \t]*[a-z]+[ \t]+`)
	arrowRE    = regexp.MustCompile(`.*=>[ \t]*`)
	// tagRE is a release version, the version of a tag core/vX.Y.Z: no pre-release, no build and no
	// pseudo-version.
	tagRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$`)
)

// modPath returns a module path of go.mod as Go reads it: a quoted one unquoted, escapes and all.
func modPath(s string) string {
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	return s
}

// root-module: no go.work or go.work.sum outside testdata/; and a root go.mod, when it exists, is the
// module github.com/orilloai/placket and requires the core module in one of two states: at v0.0.0,
// replaced with ./core, so the root builds against the core in the tree; or at a tagged version, with
// no replace. Between releases either state passes. At a release (atRelease), only the tagged state
// passes, at a tag the clone holds whose core is the core in the tree, file for file.
func rootModule(t *tree) []finding {
	var fs []finding
	for _, e := range t.walk(".", func(_, name string) bool { return name == ".git" || name == "testdata" }) {
		if n := e.path[strings.LastIndex(e.path, "/")+1:]; n == "go.work" || n == "go.work.sum" {
			fs = append(fs, finding{file: e.path, text: "a workspace file; none is committed"})
		}
	}
	if !t.isFile("go.mod") {
		return fs
	}
	b, _ := t.read("go.mod")
	mod, req := false, false
	reqLine, reqVer := 0, ""
	type replaced struct {
		line int
		to   string
	}
	var reps []replaced
	blk := ""
	for i, raw := range splitLines(string(b)) {
		n := i + 1
		l := stripSlashComment(raw)
		fields := strings.Fields(l)
		if moduleRE.MatchString(l) {
			mod = true
			name := ""
			if len(fields) > 1 {
				name = modPath(fields[1])
			}
			if name != "github.com/orilloai/placket" {
				fs = append(fs, finding{file: "go.mod", line: n, text: "the module is " + name + ", not github.com/orilloai/placket"})
			}
		}
		if blockRE.MatchString(l) {
			blk = fields[0]
			continue
		}
		if blk != "" && blockEndRE.MatchString(l) {
			blk = ""
			continue
		}
		kind, line := blk, l
		if blk == "" {
			if len(fields) > 0 {
				kind = fields[0]
			}
			line = verbRE.ReplaceAllString(l, "")
		}
		args := strings.Fields(line)
		if len(args) == 0 || modPath(args[0]) != coreModule {
			continue
		}
		switch kind {
		case "require":
			req, reqLine, reqVer = true, n, ""
			if len(args) > 1 {
				reqVer = args[1]
			}
		case "replace":
			reps = append(reps, replaced{line: n, to: strings.TrimRight(arrowRE.ReplaceAllString(line, ""), " \t")})
		}
	}
	if !mod {
		fs = append(fs, finding{file: "go.mod", text: "no module line"})
	}
	if !req {
		fs = append(fs, finding{file: "go.mod", text: "no require of " + coreModule})
	}
	rel, relLine, relNote := atRelease(t)
	if relNote != nil {
		fs = append(fs, *relNote)
	}
	release := "the release " + rel + " (CHANGELOG.md:" + strconv.Itoa(relLine) + ", not yet tagged v" + rel + ") requires the core at "
	switch {
	case req && reqVer != "v0.0.0" && tagRE.MatchString(reqVer):
		// The tagged state: the core comes from its tag, and nothing points it back at a tree.
		for _, r := range reps {
			fs = append(fs, finding{file: "go.mod", line: r.line, text: coreModule + " is replaced with " + r.to +
				" beside its tagged require " + reqVer + "; a tagged core takes no replace"})
		}
		if rel == "" {
			break
		}
		tag := "core/" + reqVer
		if _, err := t.git("rev-parse", "-q", "--verify", "refs/tags/"+tag+"^{commit}"); err != nil {
			fs = append(fs, finding{file: "go.mod", line: reqLine, text: release + tag + ", which is not a tag in this clone"})
			break
		}
		out, err := t.git("diff", "--no-renames", "--name-only", "-z", "refs/tags/"+tag, "--", "core")
		if err != nil {
			fs = append(fs, finding{file: "go.mod", line: reqLine, text: release + tag + ", and git cannot compare the core in the tree with it"})
			break
		}
		var differ []string
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				differ = append(differ, p)
			}
		}
		if len(differ) > 0 {
			n := strconv.Itoa(len(differ)) + " files of the core in the tree differ"
			if len(differ) == 1 {
				n = "1 file of the core in the tree differs"
			}
			fs = append(fs, finding{file: "go.mod", line: reqLine, text: release + tag + ", and " + n + " from that tag's", details: differ})
		}
	case req && reqVer != "v0.0.0":
		fs = append(fs, finding{file: "go.mod", line: reqLine, text: coreModule + " is required at " + reqVer +
			", neither v0.0.0 replaced with ./core nor a tagged version"})
	default:
		// The untagged state: the core comes from ./core.
		for _, r := range reps {
			if r.to != "./core" && r.to != "./core/" {
				fs = append(fs, finding{file: "go.mod", line: r.line, text: coreModule + " is replaced with " + r.to + ", not ./core"})
			}
		}
		if len(reps) == 0 {
			fs = append(fs, finding{file: "go.mod", text: "no replace of " + coreModule + " with ./core"})
		}
		if req && rel != "" {
			f := finding{file: "go.mod", line: reqLine, text: release + "a tag, not at v0.0.0 replaced with ./core"}
			if len(reps) > 0 {
				f.line = reps[0].line
			}
			fs = append(fs, f)
		}
	}
	return fs
}

// versionHeadRE is a version section of CHANGELOG.md, "## [X.Y.Z]", its version captured.
var versionHeadRE = regexp.MustCompile(`^## \[((0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*))\]`)

// atRelease returns the version a tree releases, and the line of CHANGELOG.md that names it: the
// newest version section's, when the clone has no tag vX.Y.Z for it. A release pull request adds that
// section, and the release workflow tags vX.Y.Z only after make ci passes at its merge, so both run
// make ci at a release. It returns "" when the tree is no git clone, since no tag can be read, or has
// no CHANGELOG.md or no version section in it; and "" with a note when the clone has no release tag
// at all, as one cloned without its tags, so that every version would look untagged.
func atRelease(t *tree) (string, int, *finding) {
	if !t.isFile("CHANGELOG.md") {
		return "", 0, nil
	}
	if _, ok := t.tracked(); !ok {
		return "", 0, nil
	}
	b, _ := t.read("CHANGELOG.md")
	for i, l := range splitLines(string(b)) {
		m := versionHeadRE.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		tags, err := t.git("tag", "-l", "v*")
		if err != nil || strings.TrimSpace(tags) == "" {
			return "", 0, &finding{file: "CHANGELOG.md", line: i + 1, note: true,
				text: "this clone has no tag vX.Y.Z, so whether " + m[1] + " is a release is not checked; fetch the tags"}
		}
		for _, tag := range strings.Fields(tags) {
			if tag == "v"+m[1] {
				return "", 0, nil
			}
		}
		return m[1], i + 1, nil
	}
	return "", 0, nil
}
