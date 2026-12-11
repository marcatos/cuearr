// Package unraid holds the Community Applications template. The test keeps
// cuearr.xml valid for CA on every push and pull request (#42).
package unraid

import (
	"bytes"
	"encoding/xml"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const rawMain = "https://raw.githubusercontent.com/marcatos/cuearr/main/"

type config struct {
	Name        string `xml:"Name,attr"`
	Target      string `xml:"Target,attr"`
	Default     string `xml:"Default,attr"`
	Mode        string `xml:"Mode,attr"`
	Description string `xml:"Description,attr"`
	Type        string `xml:"Type,attr"`
	Display     string `xml:"Display,attr"`
	Required    string `xml:"Required,attr"`
	Mask        string `xml:"Mask,attr"`
	Value       string `xml:",chardata"`
}

type container struct {
	XMLName     xml.Name `xml:"Container"`
	Version     string   `xml:"version,attr"`
	Name        string   `xml:"Name"`
	Repository  string   `xml:"Repository"`
	Registry    string   `xml:"Registry"`
	Network     string   `xml:"Network"`
	Shell       string   `xml:"Shell"`
	Privileged  string   `xml:"Privileged"`
	Support     string   `xml:"Support"`
	Project     string   `xml:"Project"`
	Overview    string   `xml:"Overview"`
	Category    string   `xml:"Category"`
	WebUI       string   `xml:"WebUI"`
	TemplateURL string   `xml:"TemplateURL"`
	Icon        string   `xml:"Icon"`
	ExtraParams string   `xml:"ExtraParams"`
	Configs     []config `xml:"Config"`
}

// caCategories is the Community Applications category list (Category is a
// space-separated list of these, subcategories after the colon).
var caCategories = map[string]bool{
	"Backup:": true, "Cloud:": true, "Downloaders:": true, "HomeAutomation:": true,
	"Productivity:": true, "Tools:": true, "Other:": true, "Network:Other": true,
	"MediaApp:Music": true, "MediaApp:Video": true, "MediaApp:Books": true, "MediaApp:Photos": true, "MediaApp:Other": true,
	"MediaServer:Music": true, "MediaServer:Video": true, "MediaServer:Other": true,
}

func load(t *testing.T) (container, []byte) {
	t.Helper()
	data, err := os.ReadFile("cuearr.xml")
	if err != nil {
		t.Fatal(err)
	}
	var c container
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("cuearr.xml is not valid XML: %v", err)
	}
	return c, data
}

func TestTemplateHasRequiredCAFields(t *testing.T) {
	c, _ := load(t)
	required := map[string]string{
		"Name": c.Name, "Repository": c.Repository, "Registry": c.Registry, "Network": c.Network,
		"Support": c.Support, "Project": c.Project, "Overview": c.Overview, "Category": c.Category,
		"WebUI": c.WebUI, "TemplateURL": c.TemplateURL, "Icon": c.Icon,
	}
	for field, v := range required {
		if strings.TrimSpace(v) == "" {
			t.Errorf("<%s> is empty", field)
		}
	}
	if c.Version != "2" {
		t.Errorf("Container version=%q, want 2", c.Version)
	}
	if c.Repository != "ghcr.io/marcatos/cuearr:latest" {
		t.Errorf("Repository=%q", c.Repository)
	}
	for field, v := range map[string]string{"Registry": c.Registry, "Support": c.Support, "Project": c.Project, "TemplateURL": c.TemplateURL, "Icon": c.Icon} {
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			t.Errorf("<%s> %q is not an https URL", field, v)
		}
	}
	if c.TemplateURL != rawMain+"deploy/unraid/cuearr.xml" {
		t.Errorf("TemplateURL=%q, want the raw main URL of this file", c.TemplateURL)
	}
	if !strings.HasPrefix(c.Support, "https://github.com/marcatos/cuearr") || c.Project != "https://github.com/marcatos/cuearr" {
		t.Errorf("Support=%q Project=%q", c.Support, c.Project)
	}
}

func TestTemplateIsUnprivilegedAndRunsAs99100(t *testing.T) {
	c, _ := load(t)
	if c.Privileged != "false" {
		t.Errorf("Privileged=%q, CA warns on privileged containers", c.Privileged)
	}
	if !regexp.MustCompile(`(^|\s)--user[ =]99:100(\s|$)`).MatchString(c.ExtraParams) {
		t.Errorf("ExtraParams=%q, want --user 99:100", c.ExtraParams)
	}
	for _, bad := range []string{"--privileged", "--cap-add", "--device", "--pid=host", "--network=host"} {
		if strings.Contains(c.ExtraParams, bad) {
			t.Errorf("ExtraParams contains %s", bad)
		}
	}
}

func TestTemplateCategoryAndOverview(t *testing.T) {
	c, _ := load(t)
	cats := strings.Fields(c.Category)
	hasMusic := false
	for _, cat := range cats {
		if !caCategories[cat] {
			t.Errorf("unknown CA category %q", cat)
		}
		hasMusic = hasMusic || cat == "MediaApp:Music"
	}
	if !hasMusic {
		t.Errorf("Category=%q, want MediaApp:Music", c.Category)
	}
	if regexp.MustCompile(`<[a-zA-Z/]`).MatchString(c.Overview) {
		t.Error("Overview contains markup; CA shows it as plain text")
	}
	if n := len(c.Overview); n < 100 || n > 2000 {
		t.Errorf("Overview is %d bytes, want 100-2000", n)
	}
}

func TestTemplateIconIsASquarePNGInTheRepo(t *testing.T) {
	c, _ := load(t)
	if !strings.HasPrefix(c.Icon, rawMain) {
		t.Fatalf("Icon %q is not served from this repository's main branch", c.Icon)
	}
	path := filepath.Join("..", "..", filepath.FromSlash(strings.TrimPrefix(c.Icon, rawMain)))
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("Icon file: %v", err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("Icon %s is not a PNG: %v", path, err)
	}
	if cfg.Width != cfg.Height || cfg.Width < 256 || cfg.Width > 1024 {
		t.Errorf("Icon is %dx%d, want square 256-1024 px", cfg.Width, cfg.Height)
	}
}

func TestTemplateConfigs(t *testing.T) {
	c, _ := load(t)
	known := knownEnv(t)
	types := map[string]bool{"Port": true, "Path": true, "Variable": true, "Label": true, "Device": true}
	targets := map[string]config{}
	for _, cf := range c.Configs {
		if cf.Name == "" || cf.Target == "" || !types[cf.Type] {
			t.Errorf("config %+v: Name, Target and a valid Type are required", cf)
		}
		if cf.Display == "" || (cf.Required != "true" && cf.Required != "false") || (cf.Mask != "true" && cf.Mask != "false") {
			t.Errorf("config %s: Display, Required and Mask must be set", cf.Name)
		}
		if _, dup := targets[cf.Target]; dup {
			t.Errorf("duplicate target %s", cf.Target)
		}
		targets[cf.Target] = cf
		switch cf.Type {
		case "Path":
			if !strings.HasPrefix(cf.Default, "/mnt/user/") || (cf.Mode != "rw" && cf.Mode != "ro") {
				t.Errorf("path %s: default %q mode %q", cf.Name, cf.Default, cf.Mode)
			}
		case "Variable":
			if strings.HasPrefix(cf.Target, "CUEARR_") && !known[cf.Target] {
				t.Errorf("variable %s is not read by cuearr", cf.Target)
			}
			secret := strings.Contains(cf.Target, "PASSWORD") || strings.Contains(cf.Target, "KEY") || strings.Contains(cf.Target, "SECRET")
			if secret && cf.Mask != "true" {
				t.Errorf("variable %s holds a secret but is not masked", cf.Target)
			}
		}
	}
	if p, ok := targets["8787"]; !ok || p.Type != "Port" || p.Mode != "tcp" {
		t.Error("missing tcp port 8787")
	}
	if !strings.Contains(c.WebUI, "[PORT:8787]") {
		t.Errorf("WebUI=%q, want [PORT:8787]", c.WebUI)
	}
	for _, mount := range []string{"/data", "/watch", "/out"} {
		if cf, ok := targets[mount]; !ok || cf.Type != "Path" || cf.Required != "true" {
			t.Errorf("missing required path %s", mount)
		}
	}
}

// knownEnv lists the CUEARR_* variables the binary reads.
func knownEnv(t *testing.T) map[string]bool {
	t.Helper()
	re := regexp.MustCompile(`Getenv\("(CUEARR_[A-Z_]+)"\)`)
	known := map[string]bool{}
	for _, dir := range []string{"../../internal/adapters/config", "../../internal/adapters/auth", "../../cmd/cuearr"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				known[m[1]] = true
			}
		}
	}
	if len(known) < 5 {
		t.Fatalf("found only %d CUEARR_* variables; the scan is broken", len(known))
	}
	return known
}

// TestCAProfile checks ca_profile.xml in the repository root: Community Apps
// blocks a submission without a non-empty <Profile>.
func TestCAProfile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "ca_profile.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		XMLName xml.Name `xml:"CommunityApplications"`
		Profile string   `xml:"Profile"`
		Icon    string   `xml:"Icon"`
		WebPage string   `xml:"WebPage"`
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	if err := dec.Decode(&p); err != nil {
		t.Fatalf("ca_profile.xml: %v", err)
	}
	if strings.TrimSpace(p.Profile) == "" {
		t.Error("ca_profile.xml needs a non-empty <Profile>")
	}
	c, _ := load(t)
	if p.Icon != c.Icon || p.WebPage != c.Project {
		t.Errorf("profile icon/webpage %q %q should match the template %q %q", p.Icon, p.WebPage, c.Icon, c.Project)
	}
}
