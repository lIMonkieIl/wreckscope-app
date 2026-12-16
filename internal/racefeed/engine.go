// Package racefeed turns recovery detections into dashboard snapshots.
package racefeed

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	detector "wreckscope/internal/recovery"
	"wreckscope/internal/settings"
)

type Car = detector.Car

type Snapshot struct {
	Race          *RaceDetails      `json:"race,omitempty"`
	Player        *PlayerTelemetry  `json:"player,omitempty"`
	Standings     []Standing        `json:"standings"`
	Mode          string            `json:"mode"`
	Connection    string            `json:"connection"`
	LastPacket    string            `json:"lastPacket"`
	PacketCount   uint64            `json:"packetCount"`
	PacketTypes   map[int]uint64    `json:"packetTypes"`
	Cars          []Car             `json:"cars"`
	Settings      settings.Settings `json:"settings"`
	SessionRacing bool              `json:"sessionRacing"`
	RaceEpoch     uint64            `json:"raceEpoch"`
	LocalSlot     *int              `json:"localSlot,omitempty"`
	Medics        []int             `json:"medics"` // current slots for marked players (no cap)
	AlwaysMedics  []AlwaysMedic     `json:"alwaysMedics,omitempty"` // built-in names (not in settings)
	Visibility    *byte             `json:"participantVisibility,omitempty"`
	Message       string            `json:"message"`
	// TrackLearn: persistent auto-learn outline (WR-73); filled by App before marshal.
	TrackLearn *TrackLearn `json:"trackLearn,omitempty"`
}
type Engine struct {
	raceDetails   *RaceDetails
	standings     [36]Standing
	player        *PlayerTelemetry
	playerAt      time.Time
	visibility    byte
	hasVisibility bool
	clock         func() time.Time
	mu            sync.Mutex
	detector      *detector.Engine
	settings      settings.Settings
	packetCount   uint64
	packetTypes   map[int]uint64
	lastPacket    time.Time
	mainAt        time.Time
	clockAt       time.Time
	sessionMS     int32
	raceMS        int32
	raceEpoch     uint64
	localSlot     int
	localName     string
	racing        bool
	paused        bool // GAME_STATUS_PAUSED — suppress stuck classify; keep poses / sessionRacing
	mode          string
	message       string
	medicsDirty   bool // lastSeen (or roster) changed; App persists throttled / on toggle / shutdown
}

func New() *Engine {
	return NewWithClock(time.Now)
}

// NewWithClock: for capture replay (clock from packet timestamps).
func NewWithClock(clock func() time.Time) *Engine {
	return &Engine{
		clock:       clock,
		detector:    detector.New(),
		packetTypes: map[int]uint64{},
		settings:    settings.Default(),
		mode:        "live",
	}
}

func (e *Engine) medicNameSetLocked() map[string]struct{} {
	set := alwaysMedicNameSet()
	if set == nil {
		set = make(map[string]struct{})
	}
	for _, m := range e.settings.Medics {
		if name := strings.TrimSpace(m.Name); name != "" {
			set[name] = struct{}{}
		}
	}
	return set
}

func (e *Engine) medicSlotsLocked() []int {
	set := e.medicNameSetLocked()
	if len(set) == 0 {
		return []int{}
	}
	slots := make([]int, 0, len(set))
	for slot := 0; slot < 36; slot++ {
		name := strings.TrimSpace(e.standings[slot].Name)
		if name == "" {
			continue
		}
		if _, marked := set[name]; !marked {
			continue
		}
		slots = append(slots, slot)
	}
	sort.Ints(slots)
	return slots
}

func (e *Engine) playerNameLocked(slot int) string {
	if slot < 0 || slot >= 36 {
		return ""
	}
	return strings.TrimSpace(e.standings[slot].Name)
}

func (e *Engine) medicIndexLocked(name string) int {
	for i, m := range e.settings.Medics {
		if m.Name == name {
			return i
		}
	}
	return -1
}

func stampUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// ToggleMedic assigns or clears a user-marked medic by player name for the given slot.
// Built-in always-medics stay marked; toggle never adds them to settings.Medics.
// Local driver is view-driven only — never mark/unmark self via toggle.
// No cap; bad slots / unnamed participants ignored. User roster lives in settings.Medics.
func (e *Engine) ToggleMedic(slot int) []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	name := e.playerNameLocked(slot)
	if name == "" {
		return e.medicSlotsLocked()
	}
	// Self medic is display-only (recovery view); refuse click/API promote.
	if e.localName != "" && (name == e.localName || slot == e.localSlot) {
		return e.medicSlotsLocked()
	}
	// Always-medics: drop any accidental user-roster copy; never persist or clear built-in.
	if isAlwaysMedicName(name) {
		if i := e.medicIndexLocked(name); i >= 0 {
			e.settings.Medics = append(e.settings.Medics[:i], e.settings.Medics[i+1:]...)
			if len(e.settings.Medics) == 0 {
				e.settings.Medics = nil
			}
			e.medicsDirty = true
		}
		return e.medicSlotsLocked()
	}
	now := stampUTC(e.clock())
	if i := e.medicIndexLocked(name); i >= 0 {
		e.settings.Medics = append(e.settings.Medics[:i], e.settings.Medics[i+1:]...)
		if len(e.settings.Medics) == 0 {
			e.settings.Medics = nil
		}
	} else {
		e.settings.Medics = append(e.settings.Medics, settings.Medic{
			Name:     name,
			MarkedAt: now,
			LastSeen: now,
		})
		e.settings = settings.Normalize(e.settings, e.settings)
	}
	e.medicsDirty = true
	return e.medicSlotsLocked()
}

// UnmarkMedic removes a user-marked medic by player name (Settings list / offline players).
// Built-in always-medics are never cleared; a matching user-roster entry is still removed.
func (e *Engine) UnmarkMedic(name string) []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		return e.medicSlotsLocked()
	}
	if i := e.medicIndexLocked(name); i >= 0 {
		e.settings.Medics = append(e.settings.Medics[:i], e.settings.Medics[i+1:]...)
		if len(e.settings.Medics) == 0 {
			e.settings.Medics = nil
		}
		e.medicsDirty = true
	}
	return e.medicSlotsLocked()
}

func (e *Engine) Medics() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.medicSlotsLocked()
}

// touchMedicsLastSeenLocked sets LastSeen when a marked name is in the current race.
func (e *Engine) touchMedicsLastSeenLocked(now time.Time) {
	if len(e.settings.Medics) == 0 {
		return
	}
	present := make(map[string]struct{}, 36)
	for slot := 0; slot < 36; slot++ {
		if name := strings.TrimSpace(e.standings[slot].Name); name != "" {
			present[name] = struct{}{}
		}
	}
	if len(present) == 0 {
		return
	}
	stamp := stampUTC(now)
	for i := range e.settings.Medics {
		name := e.settings.Medics[i].Name
		if _, ok := present[name]; !ok {
			continue
		}
		if e.settings.Medics[i].LastSeen == stamp {
			continue
		}
		// Throttle disk noise: only dirty when second changes (RFC3339 second precision).
		e.settings.Medics[i].LastSeen = stamp
		e.medicsDirty = true
	}
}

// MedicsDirty is true when the medic roster or lastSeen needs persisting.
func (e *Engine) MedicsDirty() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.medicsDirty
}

// ApplySettings updates settings only after persist succeeds (when set).
func (e *Engine) ApplySettings(s settings.Settings, persist func(settings.Settings) error) (settings.Settings, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s = settings.Normalize(s, e.settings)
	s.Settings = e.detector.Settings(s.Settings)
	if persist != nil {
		if err := persist(s); err != nil {
			e.detector.Settings(e.settings.Settings)
			return e.settings, err
		}
	}
	e.settings = s
	e.medicsDirty = false
	return e.settings, nil
}

func (e *Engine) Settings() settings.Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings
}

func (e *Engine) SetMessage(msg string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.message = msg
}

func (e *Engine) UpdateMotion(slot int, x, y, z, speed float64) {
	e.detector.UpdateMotion(e.clock(), slot, x, y, z, speed)
}

func (e *Engine) UpdateBoard(slot, status, place, lap, health int, gap int32, stats *BoardStats) {
	e.UpdateBoardRow(slot, status, place, lap, health, gap, stats, nil)
}

func (e *Engine) UpdateBoardRow(slot, status, place, lap, health int, gap int32, stats *BoardStats, full *ParticipantLeaderboard) {
	e.updateStanding(slot, status, place, lap, health, gap, stats, full)
	e.detector.UpdateBoard(e.clock(), slot, status, place, lap, health)
}

func (e *Engine) UpdateExtents(slot int, extents [3]uint16) {
	e.detector.UpdateExtents(slot, extents)
}

func (e *Engine) UpdateOrientation(slot int, x, y, z, w float64) {
	e.detector.UpdateOrientation(e.clock(), slot, x, y, z, w)
}

func (e *Engine) UpdateInfo(slot int, name, carID, carName string, bot bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.detector.UpdateInfo(slot, name, carID, bot)
	row := &e.standings[slot]
	row.Name, row.CarID, row.CarName, row.bot = name, carID, carName, bot
}

func (e *Engine) UpdateLocalDriver(slot int, name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if slot >= 36 || name == "" {
		return
	}
	e.localSlot, e.localName = slot, name
}

// MarkPacket advances clocks and only admits participant data for the same race.
// paused is GAME_STATUS_PAUSED: session stays "racing" for the live map, but stuck
// classification is suppressed for the freeze (SP pause freezes all bots).
func (e *Engine) MarkPacket(typ int, racing bool, paused bool, sessionMS, raceMS int32) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.packetCount++
	e.packetTypes[typ]++
	now := e.clock()
	e.lastPacket = now
	e.paused = paused
	if typ == 0 {
		if !e.mainAt.IsZero() && (int64(sessionMS)+250 < int64(e.sessionMS) || int64(raceMS)+1000 < int64(e.raceMS)) {
			e.detector.Reset()
			e.raceDetails = nil
			e.standings = [36]Standing{}
			e.player = nil
			e.playerAt = time.Time{}
			e.raceEpoch++
			e.localName = ""
			// Medics stay keyed by player name across races in this app run.
		}
		// Always refresh on main — pause freezes raceMS, which used to drop sessionRacing
		// after 750ms and wrongly kick the between-race slideshow.
		e.clockAt = now
		e.mainAt, e.sessionMS, e.raceMS = now, sessionMS, raceMS
		e.racing = racing && raceMS > 0
		return true
	}
	if e.mainAt.IsZero() {
		return true // Participant data can arrive before the first main packet.
	}
	maxAge := 750 * time.Millisecond
	if typ == 5 {
		maxAge = 2500 * time.Millisecond
	}
	return now.Sub(e.mainAt) <= maxAge &&
		math.Abs(float64(sessionMS)-float64(e.sessionMS)) <= float64(maxAge.Milliseconds()) &&
		math.Abs(float64(raceMS)-float64(e.raceMS)) <= float64(maxAge.Milliseconds())
}
func (e *Engine) Mode() string { e.mu.Lock(); defer e.mu.Unlock(); return e.mode }
func (e *Engine) SetMode(m string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.mode = m
	e.detector.Reset()
	e.raceDetails = nil
	e.standings = [36]Standing{}
	e.player = nil
	e.playerAt = time.Time{}
	e.visibility = 0
	e.hasVisibility = false
	e.packetCount = 0
	e.packetTypes = map[int]uint64{}
	e.lastPacket = time.Time{}
	e.mainAt = time.Time{}
	e.clockAt = time.Time{}
	e.racing = false
	e.paused = false
	e.raceEpoch++
	e.localName = ""
	// Medics persist across live/demo for the app run; remapped by name when participants return.
}
// CarsForTrackLearn returns every recently updated competitor (bots included).
// HideBots and LocalSlot must never gate track auto-learn.
func (e *Engine) CarsForTrackLearn() []Car {
	e.mu.Lock()
	now := e.clock()
	racing := e.mode == "demo" || (e.racing && now.Sub(e.clockAt) <= 750*time.Millisecond)
	paused := e.paused
	e.mu.Unlock()
	if paused {
		e.detector.NotePaused(now)
	}
	return e.detector.EvaluateAllCompetitors(now, racing && !paused)
}

// BoardForTrackLearn returns per-slot telemetry for learn (no HideBots filter).
func (e *Engine) BoardForTrackLearn() map[int]LearnBoard {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.clock()
	out := make(map[int]LearnBoard, 36)
	for slot, row := range e.standings {
		boardFresh := !row.boardAt.IsZero() && now.Sub(row.boardAt) <= 2*time.Second
		timingFresh := !row.timingAt.IsZero() && now.Sub(row.timingAt) <= 2*time.Second
		if !boardFresh && !timingFresh {
			continue
		}
		b := LearnBoard{Status: row.Status, Health: row.Health}
		if row.BoardStats != nil {
			b.TrackStatus = row.TrackStatus
			b.HasTrackStatus = true
		}
		if row.Progress != nil {
			b.Progress = *row.Progress
			b.HasProgress = true
		}
		// Lap comes from board/standings row (UpdateBoard); 0 is valid before green.
		if boardFresh || row.Lap > 0 {
			b.Lap = row.Lap
			b.HasLap = true
		}
		out[slot] = b
	}
	return out
}

// LearnBoard is the telemetry subset track learn needs (all competitors).
type LearnBoard struct {
	Status         int
	Health         int
	TrackStatus    byte
	HasTrackStatus bool
	Progress       float64
	HasProgress    bool
	Lap            int
	HasLap         bool
}

// ParticipantRacing reports whether a participant should contribute track samples.
// Racing (2) always; unset (0) allowed while the session is racing (board lag);
// lobby (1) and finished/DNF (≥3) never.
func ParticipantRacing(status int, sessionRacing bool) bool {
	switch {
	case status == 2:
		return true
	case status >= 3, status == 1:
		return false
	case status == 0:
		return sessionRacing
	default:
		return false
	}
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.clock()
	e.touchMedicsLastSeenLocked(now)
	racing := e.mode == "demo" || (e.racing && now.Sub(e.clockAt) <= 750*time.Millisecond)
	paused := e.paused && e.mode != "demo"
	lastPacket := ""
	if !e.lastPacket.IsZero() {
		lastPacket = e.lastPacket.UTC().Format(time.RFC3339Nano)
	}
	s := Snapshot{Mode: e.mode, PacketCount: e.packetCount, PacketTypes: map[int]uint64{}, LastPacket: lastPacket, Settings: e.settings, SessionRacing: racing, Cars: []Car{}, Medics: e.medicSlotsLocked(), AlwaysMedics: AlwaysMedics(), Message: e.message}
	for k, v := range e.packetTypes {
		s.PacketTypes[k] = v
	}
	if e.mode == "demo" {
		s.Connection = "demo"
	} else if e.lastPacket.IsZero() {
		s.Connection = "waiting"
	} else if now.Sub(e.lastPacket) > 3*time.Second {
		s.Connection = "stale"
	} else {
		s.Connection = "live"
	}
	// Pause: keep SessionRacing/poses for the map; do not classify stuck on frozen bots.
	if paused {
		e.detector.NotePaused(now)
	}
	s.Cars = e.detector.Evaluate(now, racing && !paused)
	if now.Sub(e.mainAt) <= 2*time.Second {
		s.Race = e.raceDetails
	}
	s.Standings = e.currentStandings(now)
	s.RaceEpoch = e.raceEpoch
	if e.player != nil && now.Sub(e.playerAt) <= 2*time.Second {
		cp := *e.player
		s.Player = &cp
	}
	if e.hasVisibility {
		v := e.visibility
		s.Visibility = &v
	}
	if e.mode == "live" && e.localName != "" && now.Sub(e.mainAt) <= 750*time.Millisecond {
		for _, car := range s.Cars {
			if car.Slot == e.localSlot && car.Name == e.localName && !car.IsBot {
				slot := car.Slot
				s.LocalSlot = &slot
				break
			}
		}
	}
	return s
}
func (e *Engine) DemoTick(t float64) {
	e.mu.Lock()
	e.racing = true
	e.lastPacket = e.clock()
	e.mainAt = e.lastPacket
	e.raceDetails = &RaceDetails{
		TrackID: "track07_5", Track: "Scrapyard Figure 8",
		Grid: 13, Remaining: 13, Mode: 0, Damage: 1, Clock: int32(t * 1000),
	}
	e.packetCount++
	e.packetTypes[4]++
	e.mu.Unlock()
	for i := 0; i < 13; i++ {
		phase := t*.14 + float64(i)*.46
		speed := 24.0
		if i == 4 && t > 8 {
			phase = 8*.14 + float64(i)*.46
			speed = 0
		}
		if i == 9 && math.Mod(t, 48) > 20 && math.Mod(t, 48) < 36 {
			speed = 0
			phase = (t-math.Mod(t, 48)+20)*.14 + float64(i)*.46
		}
		x := 220*math.Cos(phase) + 36*math.Cos(2*phase)
		z := 125 * math.Sin(phase)
		e.UpdateMotion(i, x, 0, z, speed/3.6)
		if i == 4 && t > 8 {
			e.UpdateOrientation(i, 1, 0, 0, 0)
		} else {
			e.UpdateOrientation(i, 0, 0, 0, 1)
		}
		e.UpdateInfo(i, []string{"Recovery Driver", "SmashKing", "RoadRunner", "BangerBoy", "LostWheel", "Redline", "KartMan", "Bishop", "Sideways", "TowNeeded", "Wrecker", "CrashTest", "HillClimber"}[i], fmt.Sprintf("car%02d", i+1), "", false)
		// Lap progress so track-learn demo uses the same progress-binned path as live.
		prog := math.Mod(phase/(2*math.Pi), 1)
		if prog < 0 {
			prog = 0
		}
		e.UpdateTimingRow(i, ParticipantTiming{LapProgress: prog})
		e.UpdateBoard(i, 2, i+1, int(t/40)+1, 90, -1, nil)
	}
}
