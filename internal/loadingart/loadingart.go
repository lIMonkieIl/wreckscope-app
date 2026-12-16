// Package loadingart discovers between-race loading images from the WF2 savegame
// and an optional fresh datamine cache under %AppData%\WreckScope\loading-art.
package loadingart

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"

	"wreckscope/internal/settings"
)

const (
	maxFilesPerKind = 24
	maxBytesPerFile = 6 << 20 // 6 MiB — savegame screenshots / icons / decals
	// Game-art track loading PNGs can be ~10 MiB; we downscale before base64 IPC.
	maxGameArtSourceBytes = 12 << 20
	maxGameArtFiles       = 12
	maxGameArtEdge        = 1280
)

// GameArtDirOverride, when set (tests), replaces GameArtDir().
var GameArtDirOverride string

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
	Collage      []Image `json:"collage"` // garage wall — car_icons only
	ArtWall      []Image `json:"artWall"` // art wall — decal_groups PNGs only
	GameArt      []Image `json:"gameArt"` // fresh datamine cache only
	GameArtRoot  string  `json:"gameArtRoot,omitempty"`
}

// GameArtDir is the fresh selective datamine cache (not the stale Desktop dump).
func GameArtDir() string {
	if GameArtDirOverride != "" {
		return GameArtDirOverride
	}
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
	b.GameArt = loadGameArt(GameArtDir(), maxGameArtFiles)
	return b, nil
}

type gameArtFile struct {
	path  string
	name  string
	cat   string
	score int
	size  int64
	mod   time.Time
}

func loadGameArt(root string, limit int) []Image {
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return nil
	}
	var hits []gameArtFile
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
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
		if info.Size() <= 0 || info.Size() > maxGameArtSourceBytes {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = d.Name()
		}
		slash := filepath.ToSlash(rel)
		cat := gameArtCategory(slash)
		hits = append(hits, gameArtFile{
			path:  path,
			name:  slash,
			cat:   cat,
			score: gameArtScore(slash, cat),
			size:  info.Size(),
			mod:   info.ModTime(),
		})
		return nil
	})
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if hits[i].size != hits[j].size {
			return hits[i].size < hits[j].size
		}
		return hits[i].mod.After(hits[j].mod)
	})
	picked := pickBalancedGameArt(hits, limit)
	out := make([]Image, 0, len(picked))
	for _, h := range picked {
		dataURL, err := gameArtDataURL(h.path)
		if err != nil {
			continue
		}
		out = append(out, Image{Kind: "gameart", Name: h.name, DataURL: dataURL})
	}
	return out
}

func gameArtCategory(relSlash string) string {
	lower := strings.ToLower(relSlash)
	switch {
	case strings.Contains(lower, "track-thumbnails/") || strings.Contains(lower, "/gui/image/track/"):
		return "track"
	case strings.Contains(lower, "car-previews/") || strings.Contains(lower, "/gui/image/car/"):
		return "car"
	case strings.Contains(lower, "menu-backgrounds/"):
		return "menu"
	case strings.Contains(lower, "titlescreen") || strings.Contains(lower, "menu_background"):
		return "menu"
	default:
		return "other"
	}
}

func gameArtScore(relSlash, cat string) int {
	lower := strings.ToLower(relSlash)
	base := filepath.Base(lower)
	score := 10
	switch cat {
	case "menu":
		score = 40
	case "track":
		score = 30
	case "car":
		score = 25
	}
	if strings.Contains(base, "loading_track") {
		score += 20
	}
	if strings.Contains(base, "titlescreen") || strings.Contains(base, "menu_background") {
		score += 15
	}
	if strings.Contains(base, "_default.") && !strings.Contains(base, "_base.") {
		score += 8
	}
	if strings.Contains(base, "_blur") || strings.Contains(base, "env_") || strings.Contains(base, "_base.") {
		score -= 25
	}
	if strings.Contains(base, "placeholder") || strings.Contains(base, "autonavi") {
		score -= 10
	}
	return score
}

// pickBalancedGameArt takes top-scored files with a soft mix of track / car / menu.
func pickBalancedGameArt(hits []gameArtFile, limit int) []gameArtFile {
	if limit <= 0 || len(hits) == 0 {
		return nil
	}
	if len(hits) <= limit {
		return hits
	}
	quota := map[string]int{
		"track": limit / 2,
		"car":   limit / 3,
		"menu":  2,
	}
	if quota["track"] < 1 {
		quota["track"] = 1
	}
	if quota["car"] < 1 {
		quota["car"] = 1
	}
	used := map[string]int{}
	var out []gameArtFile
	take := func(want string) {
		for _, h := range hits {
			if len(out) >= limit {
				return
			}
			if want != "" && h.cat != want {
				continue
			}
			if want != "" && used[want] >= quota[want] {
				continue
			}
			already := false
			for _, o := range out {
				if o.path == h.path {
					already = true
					break
				}
			}
			if already {
				continue
			}
			out = append(out, h)
			used[h.cat]++
		}
	}
	take("menu")
	take("track")
	take("car")
	take("") // fill remainder with next-best anything
	return out
}

func gameArtDataURL(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 1 || h < 1 {
		return "", fmt.Errorf("empty image")
	}
	maxEdge := w
	if h > maxEdge {
		maxEdge = h
	}
	if maxEdge > maxGameArtEdge {
		scale := float64(maxGameArtEdge) / float64(maxEdge)
		nw := int(float64(w)*scale + 0.5)
		nh := int(float64(h)*scale + 0.5)
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
		img = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
		return "", err
	}
	if buf.Len() == 0 || buf.Len() > maxBytesPerFile {
		return "", fmt.Errorf("encoded too large")
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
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
