package wf2

import (
	"math"

	"wreckscope/internal/racefeed"
)

// Decode applies a raw Pino UDP datagram to the racefeed engine.
// Returns false only for structurally invalid packets (bad signature/size/type).
func Decode(b []byte, e *racefeed.Engine) bool {
	if len(b) < HeaderSize || string(b[:4]) != Signature {
		return false
	}
	typ := int(b[4])
	if typ >= len(PacketSizes) || len(b) != PacketSizes[typ] {
		return false
	}
	h := parseHeader(b)
	// GAME_STATUS_IN_RACE=32, GAME_STATUS_REPLAY=2. Pause (GAME_STATUS_PAUSED=1) stays "in race"
	// so the live map keeps last poses — UI gates between-race slides on gameStatus/sessionStatus.
	// Stuck detection is suppressed separately while paused (SP freeze would false-fire).
	racing := (h.StatusFlags&32) != 0 && (h.StatusFlags&2) == 0
	paused := (h.StatusFlags & 1) != 0
	if !e.MarkPacket(typ, racing, paused, h.SessionMS, h.RaceMS) {
		return true // Valid datagram, outside the current main packet's time window.
	}
	switch typ {
	case 0:
		main, ok := ParseMain(b)
		if !ok {
			return false
		}
		applyMain(e, main)
		return true
	case 1:
		p, ok := ParseParticipantsLeaderboard(b)
		if !ok {
			return false
		}
		e.UpdateVisibility(p.Visibility)
		for i := 0; i < ParticipantsMax; i++ {
			row := p.Rows[i]
			full := toLeaderboard(row)
			e.UpdateBoardRow(i, int(row.Status), int(row.Position), int(row.LapCurrent), int(row.Health), row.DeltaLeader, boardStats(row), &full)
		}
		return true
	case 2:
		p, ok := ParseParticipantsTiming(b)
		if !ok {
			return false
		}
		e.UpdateVisibility(p.Visibility)
		for i := 0; i < ParticipantsMax; i++ {
			e.UpdateTimingRow(i, toTiming(p.Rows[i]))
		}
		return true
	case 3:
		p, ok := ParseParticipantsSectors(b)
		if !ok {
			return false
		}
		e.UpdateVisibility(p.Visibility)
		for i := 0; i < ParticipantsMax; i++ {
			e.UpdateSectorsRow(i, toSectors(p.Rows[i]))
		}
		return true
	case 4:
		p, ok := ParseParticipantsMotion(b)
		if !ok {
			return false
		}
		e.UpdateVisibility(p.Visibility)
		for i := 0; i < ParticipantsMax; i++ {
			m := p.Rows[i]
			if math.Abs(m.X)+math.Abs(m.Z) < .000001 && m.Speed == 0 {
				continue
			}
			e.UpdateMotion(i, m.X, m.Y, m.Z, m.Speed)
			e.UpdateExtents(i, m.Extents)
			e.UpdateOrientation(i, m.QX, m.QY, m.QZ, m.QW)
		}
		return true
	case 5:
		p, ok := ParseParticipantsInfo(b)
		if !ok {
			return false
		}
		e.UpdateVisibility(p.Visibility)
		for i := 0; i < ParticipantsMax; i++ {
			info := p.Rows[i]
			e.UpdateInfoFull(i, toInfo(info), info.Bot)
		}
		return true
	case 6:
		p, ok := ParseParticipantsDamage(b)
		if !ok {
			return false
		}
		e.UpdateVisibility(p.Visibility)
		for i := 0; i < ParticipantsMax; i++ {
			e.UpdateDamage(i, toDamage(p.Rows[i]))
		}
		return true
	}
	return false
}
