package wreckdb

import "math"

const (
	graphCellSize   = 6.0
	graphMaxWalk    = 800
	graphMinSection = 8
)

type gNode struct {
	X, Y, Z float64
	Hits    int
}

type gEdge struct {
	To     cellKey
	Weight int
}

// Section is one traversable piece of track (graph edge-chain geometry).
type Section struct {
	Points []RibbonPoint
	Closed bool
	Hits   int
	Width  float64
}

func graphKey(x, z float64) cellKey {
	return cellKey{
		CX: int(math.Floor(x / graphCellSize)),
		CZ: int(math.Floor(z / graphCellSize)),
	}
}

// buildSectionsFromJourneys: occupancy corridor → centreline + envelope width.
// Proper usable road from journey evidence (any track journeys cover).
func buildSectionsFromJourneys(journeys []*Journey, sessions int) []Section {
	return corridorRoad(journeys, sessions)
}

