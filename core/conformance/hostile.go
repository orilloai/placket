package conformance

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"
)

// hostileClasses are the classes of the hostile set, in the order conformance-vectors-12 lists them.
var hostileClasses = []string{"stripped", "altered", "small-order", "non-canonical", "malformed"}

// A Class of the hostile set is one of its classes and the number of vectors the list names in it
// (conformance-vectors-12).
type Class struct {
	Name    string
	Vectors int
}

// checkHostile reads vectors/hostile.txt, the hostile set (conformance-vectors-12): one line per
// vector, its class, a space and its name. Every vector named is found, named once, and a verify
// vector that expects a code or a verify-signature vector that expects valid false; every class has
// a vector, and no other class is named. It returns the problems, the count of each class in the
// order of hostileClasses, and whether the vectors hold the list at all; a list that is there and
// does not read is a problem, with no class counted.
func checkHostile(vectors fs.FS, found map[string]bool) ([]string, []Class, bool) {
	const list = "vectors/hostile.txt: "
	b, err := fs.ReadFile(vectors, "hostile.txt")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false
	}
	if err != nil {
		return []string{list + "is there and does not read"}, nil, true
	}
	var problems []string
	bad := func(s string) { problems = append(problems, s) }
	count := map[string]int{}
	known := map[string]bool{}
	for _, c := range hostileClasses {
		known[c] = true
	}
	named := map[string]bool{}
	lines := strings.Split(string(b), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		where := list + "line " + strconv.Itoa(i+1) + ": "
		class, name, ok := strings.Cut(l, " ")
		if !ok || !known[class] || !vectorName(name) {
			bad(where + strconv.Quote(l) + " is not a class of the hostile set, a space and a vector's name")
			continue
		}
		if named[name] {
			bad(where + name + " is named twice")
			continue
		}
		named[name] = true
		if !found[name] {
			bad(where + "names " + name + ", and there is no vectors/" + name + ".json")
			continue
		}
		if !refuses(vectors, name) {
			bad(where + name + " is no verify vector that expects a code and no verify-signature vector that expects valid false")
			continue
		}
		count[class]++
	}
	var classes []Class
	for _, c := range hostileClasses {
		if count[c] == 0 {
			bad(list + "no vector of the class " + c)
		}
		classes = append(classes, Class{Name: c, Vectors: count[c]})
	}
	return problems, classes, true
}

// refuses reports whether the vector named expects a verifier to refuse it: a verify vector whose
// expectation holds a code, or a verify-signature vector whose expectation is valid false.
func refuses(vectors fs.FS, name string) bool {
	b, err := fs.ReadFile(vectors, name+".json")
	if err != nil {
		return false
	}
	v, err := read(b)
	if err != nil {
		return false
	}
	o, ok := v.(*object)
	if !ok {
		return false
	}
	e, ok := o.values["expect"].(*object)
	if !ok {
		return false
	}
	switch o.values["operation"] {
	case "verify":
		_, ok := e.values["code"].(string)
		return ok
	case "verify-signature":
		valid, ok := e.values["valid"].(bool)
		return ok && !valid
	}
	return false
}
