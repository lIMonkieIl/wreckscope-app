package racefeed

// TrackLearn is durable footprint metadata (+ ribbon paths when revision pushes).
type TrackLearn struct {
	TrackID      string `json:"trackId,omitempty"`
	TrackName    string `json:"trackName,omitempty"`
	Revision     uint64 `json:"revision"`
	BinCount     int    `json:"binCount"`
	SessionCount int    `json:"sessionCount,omitempty"`
	Confidence   float64 `json:"confidence,omitempty"`
	// Deprecated on live snapshots — Settings calls App.DataDirBytes instead.
	DataDirBytes int64              `json:"dataDirBytes,omitempty"`
	Ribbons      []TrackLearnRibbon `json:"ribbons,omitempty"`
	// Bake: white-mask PNG (data URL) + world AABB for map image + colour tint.
	BakeReady   bool    `json:"bakeReady,omitempty"`
	BakeDataURL string  `json:"bakeDataUrl,omitempty"`
	BakeMinX    float64 `json:"bakeMinX,omitempty"`
	BakeMaxX    float64 `json:"bakeMaxX,omitempty"`
	BakeMinZ    float64 `json:"bakeMinZ,omitempty"`
	BakeMaxZ    float64 `json:"bakeMaxZ,omitempty"`
}

// TrackLearnRibbon is a solid centerline ribbon (open grow-as-driven, or closed at S/F).
type TrackLearnRibbon struct {
	Points []TrackLearnPoint `json:"points"`
	Closed bool              `json:"closed,omitempty"`
	Width  float64           `json:"width"` // world units, full width
}

// TrackLearnPoint is a world-space centerline vertex.
type TrackLearnPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}
