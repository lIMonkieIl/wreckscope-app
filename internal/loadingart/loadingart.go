// Package loadingart discovers between-race loading images from the WF2 savegame
// and an optional fresh datamine cache under %AppData%\WreckScope\loading-art.
package loadingart

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wreckscope/internal/settings"
)

const (
	maxFilesPerKind = 24
	maxBytesPerFile = 6 << 20 // 6 MiB
)

// Image is one displayable asset (data URL for the desktop UI).
type Image struct {
	Kind    string `json:"kind"` // screenshot | car_icon | decal | gameart
	Name    string `json:"name"`
	DataURL string `json:"dataURL"`
}

// Bundle is what the between-race slideshow needs for cycle slides.
type Bundle struct {
	SavegameRoot string  `json:"savegameRoot,omitempty"`
	ProfileID    string  `json:"profileId,omitempty"`
	Screenshots  []Image `json:"screenshots"`
	Collage      []Image `json:"collage"`  // garage wall — car_icons only
	ArtWall      []Image `json:"artWall"`  // art wall — decal_groups PNGs only
	GameArt      []Image `json:"gameArt"`  // fresh datamine cache only
	GameArtRoot  string  `json:"gameArtRoot,omitempty"`
}

// GameArtDir is the fresh selective datamine cache (not the stale Desktop dump).
func GameArtDir() string {
	dir, err := settings.DataDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "loading-art")
}

// SavegameRootFromTelemetry turns .../savegame/telemetry/config.json into .../savegame.
func SavegameRootFromTelemetry(configPath string) string {
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		return ""
	}
	dir := filepath.Clean(filepath.Dir(configPath)) // .../telemetry
	if !strings.EqualFold(filepath.Base(dir), "telemetry") {
		return ""
	}
	root := filepath.Dir(dir) // .../savegame
	if !strings.EqualFold(filepath.Base(root), "savegame") {
		return ""
	}
	return root
}

// DiscoverSavegameRoot prefers the telemetry config's profile, else the richest profile.
func DiscoverSavegameRoot(telemetryConfigPath string) (root, profileID string, err error) {
	if r := SavegameRootFromTelemetry(telemetryConfigPath); r != "" {
		if st, e := os.Stat(r); e == nil && st.IsDir() {
			return r, filepath.Base(filepath.Dir(r)), nil
		}
	}
	candidates, err := listSavegameRoots()
	if err != nil {
		return "", "", err
	}
	if len(candidates) == 0 {
		return "", "", fmt.Errorf("no Wreckfest 2 savegame folder found")
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.score > best.score {
			best = c
		}
	}
	return best.root, best.profileID, nil
}

type savegameCandidate struct {
	root      string
	profileID string
	score     int
	mtime     time.Time
}

func listSavegameRoots() ([]savegameCandidate, error) {
	var out []savegameCandidate
	for _, doc := range documentsRoots() {
		base := filepath.Join(doc, "My Games", "Wreckfest 2")
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			sg := filepath.Join(base, e.Name(), "savegame")
			st, err := os.Stat(sg)
			if err != nil || !st.IsDir() {
				continue
			}
			out = append(out, savegameCandidate{
				root:      sg,
				profileID: e.Name(),
				score:     scoreSavegame(sg),
				mtime:     st.ModTime(),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].mtime.After(out[j].mtime)
	})
	return out, nil
}

func documentsRoots() []string {
	roots := []string{filepath.Join(os.Getenv("USERPROFILE"), "Documents")}
	for _, variable := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if root := os.Getenv(variable); root != "" {
			roots = append(roots, filepath.Join(root, "Documents"))
		}
	}
	return roots
}

func scoreSavegame(root string) int {
	score := 0
	for _, sub := range []string{"screenshots", "car_icons", "decal_groups", "telemetry"} {
		if st, err := os.Stat(filepath.Join(root, sub)); err == nil && st.IsDir() {
			score += 10
		}
	}
	score += countImages(filepath.Join(root, "screenshots"), 20)
	score += countImages(filepath.Join(root, "car_icons"), 20)
	score += countImages(filepath.Join(root, "decal_groups"), 20)
	return score
}

func countImages(dir string, limit int) int {
	n := 0
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if isImageName(d.Name()) {
			n++
			if n >= limit {
				return fs.SkipAll
			}
		}
		return nil
	})
	return n
}

func isImageName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	default:
		return false
	}
}

// LoadBundle gathers cycle-slide images. Empty slices mean skip that slide.
func LoadBundle(telemetryConfigPath string) (Bundle, error) {
	b := Bundle{
		Screenshots: []Image{},
		Collage:     []Image{},
		ArtWall:     []Image{},
		GameArt:     []Image{},
		GameArtRoot: GameArtDir(),
	}
	root, profile, err := DiscoverSavegameRoot(telemetryConfigPath)
	if err == nil {
		b.SavegameRoot = root
		b.ProfileID = profile
		b.Screenshots = loadDirImages(filepath.Join(root, "screenshots"), "screenshot", maxFilesPerKind)
		b.Collage = loadDirImages(filepath.Join(root, "car_icons"), "car_icon", maxFilesPerKind)
		b.ArtWall = loadDirImages(filepath.Join(root, "decal_groups"), "decal", maxFilesPerKind)
	}
	b.GameArt = loadGameArt(GameArtDir(), maxFilesPerKind)
	return b, nil
}

func loadGameArt(root string, limit int) []Image {
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return nil
	}
	return loadDirImages(root, "gameart", limit)
}

func loadDirImages(dir, kind string, limit int) []Image {
	type fileHit struct {
		path string
		name string
		mod  time.Time
	}
	var hits []fileHit
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !isImageName(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Size() <= 0 || info.Size() > maxBytesPerFile {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			rel = d.Name()
		}
		hits = append(hits, fileHit{path: path, name: filepath.ToSlash(rel), mod: info.ModTime()})
		return nil
	})
	sort.Slice(hits, func(i, j int) bool {
		return hits[i].mod.After(hits[j].mod)
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Image, 0, len(hits))
	for _, h := range hits {
		dataURL, err := fileDataURL(h.path)
		if err != nil {
			continue
		}
		out = append(out, Image{Kind: kind, Name: h.name, DataURL: dataURL})
	}
	return out
}

func fileDataURL(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || len(raw) > maxBytesPerFile {
		return "", fmt.Errorf("skip")
	}
	mime := "application/octet-stream"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".png":
		mime = "image/png"
	case ".webp":
		mime = "image/webp"
	case ".gif":
		mime = "image/gif"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}
