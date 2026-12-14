package racefeed

// TrackLearn is durable footprint metadata (+ ribbon paths until UI acks revision).
type TrackLearn struct {
	TrackID        string `json:"trackId,omitempty"`        // learn/store key (may be id#slug)
	GameTrackID    string `json:"gameTrackId,omitempty"`    // raw Session.trackId
	TrackName      string `json:"trackName,omitempty"`
	PreviewAssetID string `json:"previewAssetId,omitempty"` // track-previews basename
	Revision       uint64 `json:"revision"`
	BinCount       int     `json:"binCount"`
	SessionCount   int     `json:"sessionCount,omitempty"`
	// Confidence is always 0..1 TrackConfidence (never binCount / vertex mass).
	Confidence float64 `json:"confidence"`
	// Deprecated on live snapshots — Settings calls App.DataDirBytes instead.
	DataDirBytes int64              `json:"dataDirBytes,omitempty"`
	// Ribbons omitted once UI AckTrackLearnRevision matches Revision (Stage 2 lite).
	Ribbons []TrackLearnRibbon `json:"ribbons,omitempty"`
	// Bake: white-mask PNG (data URL) + world AABB for map image + colour tint.
	BakeReady   bool    `json:"bakeReady,omitempty"`
	BakeDataURL string  `json:"bakeDataUrl,omitempty"`
	BakeMinX    float64 `json:"bakeMinX,omitempty"`
	BakeMaxX    float64 `json:"bakeMaxX,omitempty"`
	BakeMinZ    float64 `json:"bakeMinZ,omitempty"`
	BakeMaxZ    float64 `json:"bakeMaxZ,omitempty"`
	BakeCount   int     `json:"bakeCount,omitempty"` // kept bake rows for this track
	// Durable sectors per LearnStoreID (survive raceEpoch; load on SetTrack).
	SectorLocked       bool              `json:"sectorLocked,omitempty"`
	SectorHasFinish    bool              `json:"sectorHasFinish,omitempty"`
	SectorFinishX      float64           `json:"sectorFinishX,omitempty"`
	SectorFinishZ      float64           `json:"sectorFinishZ,omitempty"`
	SectorFinishHead   float64           `json:"sectorFinishHeading,omitempty"`
	SectorPath         []TrackLearnPoint `json:"sectorPath,omitempty"`
	SectorPathWidth    float64           `json:"sectorPathWidth,omitempty"`
	SectorPathClosed   bool              `json:"sectorPathClosed,omitempty"`
	SectorOriginOffset float64           `json:"sectorOriginOffset,omitempty"`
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
