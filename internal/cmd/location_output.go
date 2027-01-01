package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/client"
)

// TimeWords is a duration as a person says it: "25 minutes", "3 hours", "2 days".
func TimeWords(duration time.Duration) string {
	switch {
	case duration < time.Minute:
		return "under a minute"
	case duration < time.Hour:
		return CountWords(int(duration/time.Minute), "minute")
	case duration < 48*time.Hour:
		hours, minutes := int(duration/time.Hour), int(duration%time.Hour/time.Minute)
		if minutes == 0 || hours >= 10 {
			return CountWords(hours, "hour")
		}
		return fmt.Sprintf("%s %s", CountWords(hours, "hour"), CountWords(minutes, "minute"))
	}
	return CountWords(int(duration/(24*time.Hour)), "day")
}

// PlaceLine is a place as one cell, called by what the person would call it:
// the name they gave it, with its label in brackets; else its label word
// (Home, Work), with what the map calls it in parentheses; else the name the
// map gave it, then its address, then its city.
func PlaceLine(found *client.Place) string {
	if found == nil {
		return ""
	}
	mapName := found.OSMName
	if mapName == "" {
		mapName = found.AddressText
	}
	switch {
	case found.IsNamedByPerson && found.PlaceName != "":
		if found.PlaceLabel != "" {
			return fmt.Sprintf("%s [%s]", found.PlaceName, found.PlaceLabel)
		}
		return found.PlaceName
	case found.PlaceLabel != "":
		label := strings.ToUpper(found.PlaceLabel[:1]) + found.PlaceLabel[1:]
		if mapName != "" {
			return fmt.Sprintf("%s (%s)", label, mapName)
		}
		return label
	case mapName != "":
		return mapName
	case found.PlaceName != "":
		return found.PlaceName
	}
	return "(not named yet)"
}

// TimeCell formats a local time or an empty cell.
func TimeCell(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.In(time.Local).Format("2006-01-02 15:04")
}

// PauseEndWords is when a pause ends, as a person says it: "until 15:00", with
// the day when it is not today, or "until you resume".
func PauseEndWords(endedAt *time.Time, now time.Time) string {
	if endedAt == nil {
		return "until you resume"
	}
	local := endedAt.In(time.Local)
	if local.YearDay() == now.In(time.Local).YearDay() && local.Year() == now.In(time.Local).Year() {
		return "until " + local.Format("15:04")
	}
	return "until " + local.Format("2006-01-02 15:04")
}
