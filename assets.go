// Package plugintemplate embeds the files the hello-world plugin serves
// verbatim: the manifest it describes itself with, the built UI bundle the
// AInsel console loads at runtime, and the skill documents agents read. They
// live at the repo root so the go:embed patterns here can reach them.
package plugintemplate

import (
	"embed"
	"io/fs"
)

// ManifestJSON is the shipped plugin manifest, the source of truth served
// at GET /ainsel-plugin.json.
//
//go:embed ainsel-plugin.json
var ManifestJSON []byte

// uiDist holds the built UI bundle (ui/dist after `make ui`). The all:
// prefix keeps dotfiles so the directory is never empty for the embedder.
//
//go:embed all:ui/dist
var uiDist embed.FS

// skillsTree holds the skill documents the plugin declares in ainsel-plugin.json
// and serves under /skills/. The hub fetches each declared path from here and
// stores the body as a platform skill, so the file and its declaration are one
// change. The all: prefix keeps dotfiles so the directory is never empty for the
// embedder.
//
//go:embed all:skills
var skillsTree embed.FS

// UI returns the embedded UI bundle as a filesystem rooted at ui/dist,
// ready to serve with http.FS.
func UI() fs.FS {
	sub, err := fs.Sub(uiDist, "ui/dist")
	if err != nil {
		// Unreachable: the "ui/dist" directory is embedded, so fs.Sub
		// cannot fail for it.
		panic("plugintemplate: embedded ui/dist missing: " + err.Error())
	}
	return sub
}

// Skills returns the embedded skill documents as a filesystem rooted at skills,
// ready to serve with http.FS: a manifest path of "/skills/hello/SKILL.md" is the
// file "hello/SKILL.md" in this tree.
func Skills() fs.FS {
	sub, err := fs.Sub(skillsTree, "skills")
	if err != nil {
		// Unreachable: the "skills" directory is embedded, so fs.Sub cannot
		// fail for it.
		panic("plugintemplate: embedded skills directory missing: " + err.Error())
	}
	return sub
}
