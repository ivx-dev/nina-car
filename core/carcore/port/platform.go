package port

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"

	"gopkg.in/yaml.v3"
)

// Where the platform keeps plugins, and what the image says of itself (ivx-hmi ivi-core/Plugin.h: the same three).
const (
	ImagePlugins     = "/usr/share/ivx/plugins"
	InstalledPlugins = "/var/lib/ivx/plugins"
	PlatformFile     = "/etc/ivx/platform.yaml"
)

// Roots is IVI Core's rule: the image's plugins always, the installed ones only where the image's own file says that
// plugins may be installed. Without that file, or with one that breaks a rule, only the image's; why says it.
func Roots(image, installed, platform string) (roots []string, why error) {
	allowed, err := mayInstall(platform)
	if err != nil {
		return []string{image}, fmt.Errorf("installed plugins are not read: %w", err)
	}
	if !allowed || installed == "" {
		return []string{image}, nil
	}
	return []string{image, installed}, nil
}

var (
	buildName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	qtVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	facility  = regexp.MustCompile(`^[a-z][a-z0-9-]*/[0-9]+$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
	commitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	machines  = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}
)

// mayInstall reads the file by the same rules as IVI Core (readDevice), so that the two never differ about a device.
func mayInstall(file string) (bool, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	var y struct {
		Build, Machine, Qt string
		Facilities         []string
		Plugins            *struct {
			Install yaml.Node
			Listing *struct{ Repo, Commit string }
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&y); err != nil {
		return false, fmt.Errorf("%s: %w", file, err)
	}
	var bad []error
	no := func(f string, a ...any) { bad = append(bad, fmt.Errorf(file+": "+f, a...)) }
	if !buildName.MatchString(y.Build) {
		no("build is missing or not valid")
	}
	if y.Machine != machines[runtime.GOARCH] {
		no("machine %q is not this one's, %s", y.Machine, machines[runtime.GOARCH])
	}
	if !qtVersion.MatchString(y.Qt) {
		no("qt is not valid")
	}
	for _, f := range y.Facilities {
		if !facility.MatchString(f) {
			no("facility %q is not valid", f)
		}
	}
	install := false
	if p := y.Plugins; p != nil {
		if p.Install.Value != "true" && p.Install.Value != "false" || p.Install.Tag != "!!bool" { // `yes` is no word here
			no("plugins.install must be true or false")
		}
		install = p.Install.Value == "true"
		if l := p.Listing; l != nil && (!repoName.MatchString(l.Repo) || !commitSHA.MatchString(l.Commit)) {
			no("plugins.listing is not valid")
		}
	}
	return install && len(bad) == 0, errors.Join(bad...)
}
