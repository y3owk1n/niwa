package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

//go:embed machines
var recipes embed.FS

const template = `%s
vmType: qemu
plain: true
cpus: 4
memory: 4GiB
disk: 32GiB
user: {name: lab, home: /home/lab}
video: {display: none}
`

type recipe struct {
	image   string
	parts   []string
	desktop bool
	script  string
}

// ownRecipes is the folder that niwa.toml names under recipes, if any.
func ownRecipes() (string, error) {
	t, err := loadTool()
	if errors.Is(err, errNoTool) || err == nil && t.Recipes == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(t.dir, t.Recipes), nil
}

// readRecipe reads a recipe or a part, from niwa or from the tool. All tools
// share their machines, so a tool cannot replace one of niwa's.
func readRecipe(name string) ([]byte, error) {
	b, err := recipes.ReadFile("machines/" + name)
	dir, ownErr := ownRecipes()
	if ownErr != nil || dir == "" {
		return b, errors.Join(err, ownErr)
	}
	own, ownErr := os.ReadFile(filepath.Join(dir, name))
	if err == nil && ownErr == nil {
		return nil, fmt.Errorf("%s has the name of one that niwa has, rename it", filepath.Join(dir, name))
	}
	if err == nil {
		return b, nil
	}
	return own, ownErr
}

// imageAMD64 is the header of the image for x86-64, where the other one does not fit.
const imageAMD64 = "image-amd64"

// header reads a comment such as "# image: fedora-44".
func header(script, name string) string {
	if f := regexp.MustCompile(`(?m)^# ` + name + `: (.*)$`).FindStringSubmatch(script); f != nil {
		return f[1]
	}
	return ""
}

func (m machine) recipe() (r recipe, err error) {
	file := m.kind() + ".sh"
	if m.windows() {
		file = m.kind() + ".ps1"
	}
	b, err := readRecipe(file)
	if errors.Is(err, fs.ErrNotExist) {
		names, _ := completeMachines()
		if near := closest(string(m), names); near != "" {
			return r, fmt.Errorf("no machine named %s, did you mean %s?", m, near)
		}
		return r, fmt.Errorf("no machine named %s, see: niwa machines", m)
	}
	if err != nil {
		return r, err
	}
	r.script = string(b)
	r.image = header(r.script, "image")
	if other := header(r.script, imageAMD64); other != "" && runtime.GOARCH == "amd64" {
		r.image = other
	} else if other != "" { // it makes no difference here, so its change needs no new build
		r.script = strings.Replace(r.script, "# "+imageAMD64+": "+other+"\n", "", 1)
	}
	r.parts, r.desktop = strings.Fields(header(r.script, "parts")), header(r.script, "desktop") == "yes"
	return r, nil
}

// memory is what the machine takes, in GB. The templates say the same.
func (m machine) memory() int {
	if m.windows() {
		return 8
	}
	return 4
}

// recipeFiles lists the recipes of niwa, then those of the tool.
func recipeFiles() ([]string, error) {
	files, err := fs.Glob(recipes, "machines/*.*")
	if err != nil {
		return nil, err
	}
	dir, err := ownRecipes()
	if err != nil || dir == "" {
		return files, err
	}
	own, err := filepath.Glob(filepath.Join(dir, "*.sh"))
	return append(files, own...), err
}

func recipeName(file string) string {
	return strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
}

func listRecipes(asJSON bool) error {
	files, err := recipeFiles()
	if err != nil {
		return err
	}
	type recipe struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Desktop     bool   `json:"desktop"`
	}
	all := make([]recipe, 0, len(files))
	for _, f := range files {
		b, err := readRecipe(filepath.Base(f))
		if err != nil {
			return err
		}
		first, _, _ := strings.Cut(string(b), "\n")
		all = append(all, recipe{recipeName(f), strings.TrimPrefix(first, "# "), header(string(b), "desktop") == "yes"})
	}
	if asJSON {
		return printJSON(all)
	}
	for _, r := range all {
		fmt.Printf("%s %s\n", toOut.paint(bold, fmt.Sprintf("%-16s", r.Name)), r.Description)
	}
	return nil
}
