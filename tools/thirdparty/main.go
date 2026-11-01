// Command thirdparty writes THIRD_PARTY_LICENSES: the license of every module
// built into route22, and of the Go runtime, which every Go binary contains.
// The MIT and BSD licenses of these modules require their notices to ship
// with the binaries. Run it from the repository root: go run ./tools/thirdparty
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type module struct {
	Path    string
	Version string
	Dir     string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "thirdparty:", err)
		os.Exit(1)
	}
}

func run() error {
	modules, err := linkedModules("./cmd/route22")
	if err != nil {
		return err
	}
	var out bytes.Buffer
	out.WriteString("Route22 is built with the following third-party software, whose licenses\nrequire these notices to accompany it.\n")
	goroot := runtime.GOROOT()
	if err := section(&out, "The Go programming language (runtime and standard library)", []string{filepath.Join(goroot, "LICENSE")}); err != nil {
		return err
	}
	for _, m := range modules {
		files, err := licenseFiles(m.Dir)
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("no license file found for %s", m.Path)
		}
		if err := section(&out, m.Path+" "+m.Version, files); err != nil {
			return err
		}
	}
	return os.WriteFile("THIRD_PARTY_LICENSES", out.Bytes(), 0o644)
}

// releaseSystems are the systems releases are built for. Each links different
// modules, such as golang.org/x/sys/windows, so the notices cover all of them.
var releaseSystems = []string{"linux", "darwin", "windows"}

// linkedModules lists the modules whose packages are compiled into the target
// on any release system.
func linkedModules(target string) ([]module, error) {
	seen := map[string]module{}
	for _, goos := range releaseSystems {
		if err := addLinkedModules(seen, target, goos); err != nil {
			return nil, err
		}
	}
	modules := make([]module, 0, len(seen))
	for _, m := range seen {
		modules = append(modules, m)
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Path < modules[j].Path })
	return modules, nil
}

func addLinkedModules(seen map[string]module, target, goos string) error {
	cmd := exec.Command("go", "list", "-deps", "-json=Standard,Module", target)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var pkg struct {
			Standard bool
			Module   *struct {
				Path, Version, Dir string
				Main               bool
				Replace            *struct{ Path, Version, Dir string }
			}
		}
		if err := decoder.Decode(&pkg); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if pkg.Standard || pkg.Module == nil || pkg.Module.Main {
			continue
		}
		m := module{Path: pkg.Module.Path, Version: pkg.Module.Version, Dir: pkg.Module.Dir}
		if r := pkg.Module.Replace; r != nil {
			m.Version, m.Dir = r.Version, r.Dir
		}
		seen[m.Path] = m
	}
}

// licenseFiles returns the license and notice files at the root of a module.
func licenseFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		name := strings.ToUpper(e.Name())
		if !e.IsDir() && (strings.HasPrefix(name, "LICENSE") || strings.HasPrefix(name, "LICENCE") ||
			strings.HasPrefix(name, "COPYING") || strings.HasPrefix(name, "NOTICE")) {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func section(out *bytes.Buffer, title string, files []string) error {
	rule := strings.Repeat("=", 78)
	fmt.Fprintf(out, "\n%s\n%s\n%s\n", rule, title, rule)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
		fmt.Fprintf(out, "\n%s\n", text)
	}
	return nil
}
