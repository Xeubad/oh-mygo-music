// Package main provides a small CLI to manage the fork's four-part Vx.y.z.q
// release version in internal/buildinfo/release.json without following the
// upstream repository's numbering.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const defaultReleaseFile = "internal/buildinfo/release.json"

type quadVersion struct {
	major, minor, patch, build int
}

func (v quadVersion) String() string {
	return fmt.Sprintf("%d.%d.%d.%d", v.major, v.minor, v.patch, v.build)
}

func (v quadVersion) bump(part string) (quadVersion, error) {
	switch strings.ToLower(strings.TrimSpace(part)) {
	case "", "build", "q":
		v.build++
	case "patch", "z":
		v.patch++
		v.build = 0
	case "minor", "y":
		v.minor++
		v.patch = 0
		v.build = 0
	case "major", "x":
		v.major++
		v.minor = 0
		v.patch = 0
		v.build = 0
	default:
		return quadVersion{}, fmt.Errorf("unknown bump part %q (use major, minor, patch, or build)", part)
	}
	return v, nil
}

// parseVersion parses either "Vx.y.z.q" / "vx.y.z.q" / "x.y.z.q" or the
// legacy fork format "x.y.z-a.b.c" (mapped to x.y.z.c so existing installed
// apps compare strictly older than the next bumped x.y.z.(c+1)).
func parseVersion(raw string) (quadVersion, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "V")
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return quadVersion{}, errors.New("version is empty")
	}

	if base, suffix, hasDash := strings.Cut(s, "-"); hasDash {
		bParts := strings.Split(base, ".")
		sParts := strings.Split(suffix, ".")
		if len(bParts) != 3 || len(sParts) == 0 {
			return quadVersion{}, fmt.Errorf("invalid legacy version %q", raw)
		}
		return parseInts(bParts[0], bParts[1], bParts[2], sParts[len(sParts)-1])
	}

	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return quadVersion{}, fmt.Errorf("version %q must have 4 numeric parts (Vx.y.z.q)", raw)
	}
	return parseInts(parts[0], parts[1], parts[2], parts[3])
}

func parseInts(a, b, c, d string) (quadVersion, error) {
	nums := make([]int, 4)
	for i, s := range []string{a, b, c, d} {
		if s == "" {
			return quadVersion{}, fmt.Errorf("empty version segment in %s.%s.%s.%s", a, b, c, d)
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return quadVersion{}, fmt.Errorf("invalid version number %q", s)
		}
		nums[i] = n
	}
	return quadVersion{nums[0], nums[1], nums[2], nums[3]}, nil
}

func updateReleaseFile(path string, fn func(current quadVersion) (quadVersion, error), dryRun bool) (quadVersion, quadVersion, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return quadVersion{}, quadVersion{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return quadVersion{}, quadVersion{}, fmt.Errorf("parse %s: %w", path, err)
	}
	raw, _ := doc["version"].(string)
	cur, err := parseVersion(raw)
	if err != nil {
		return quadVersion{}, quadVersion{}, fmt.Errorf("invalid current version in %s: %w", path, err)
	}
	next, err := fn(cur)
	if err != nil {
		return quadVersion{}, quadVersion{}, err
	}
	if !dryRun {
		doc["version"] = next.String()
		out, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return quadVersion{}, quadVersion{}, err
		}
		out = append(out, '\n')
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return quadVersion{}, quadVersion{}, err
		}
	}
	return cur, next, nil
}

func main() {
	file := flag.String("file", defaultReleaseFile, "path to release.json")
	dryRun := flag.Bool("dry-run", false, "print the computed version without writing release.json")
	flag.Parse()

	args := flag.Args()
	cmd := "next"
	if len(args) > 0 {
		cmd = args[0]
	}

	var (
		cur, next quadVersion
		err       error
	)
	switch cmd {
	case "next":
		cur, next, err = updateReleaseFile(*file, func(c quadVersion) (quadVersion, error) {
			return c.bump("build")
		}, true)
		if err == nil {
			fmt.Println(next.String())
			return
		}
	case "bump":
		part := "build"
		if len(args) > 1 {
			part = args[1]
		}
		cur, next, err = updateReleaseFile(*file, func(c quadVersion) (quadVersion, error) {
			return c.bump(part)
		}, *dryRun)
		if err == nil {
			if *dryRun {
				fmt.Println(next.String())
			} else {
				fmt.Printf("%s -> %s\n", cur, next)
			}
			return
		}
	case "set":
		if len(args) < 2 {
			err = errors.New("usage: version set <Vx.y.z.q>")
			break
		}
		target, perr := parseVersion(args[1])
		if perr != nil {
			err = perr
			break
		}
		cur, next, err = updateReleaseFile(*file, func(quadVersion) (quadVersion, error) {
			return target, nil
		}, *dryRun)
		if err == nil {
			if *dryRun {
				fmt.Println(next.String())
			} else {
				fmt.Printf("%s -> %s\n", cur, next)
			}
			return
		}
	default:
		err = fmt.Errorf("unknown command %q (use next, bump [major|minor|patch|build], or set <Vx.y.z.q>)", cmd)
	}

	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
