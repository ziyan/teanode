package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// What a card's layout other than text carries, checked as it is posted so
// that every app can draw it without guessing. The body stays plain Markdown
// whatever the layout, for the command line and for an app that does not know
// a layout yet.

const (
	feedListRowsMost       = 10
	feedHourlyForecastMost = 12
	feedAgendaEntriesMost  = 24
	feedLayoutTextMost     = 300
)

type feedListLayout struct {
	ListRows []feedListRow `json:"listRows"`
}

type feedListRow struct {
	RowTitle           string                 `json:"rowTitle"`
	RowDetail          string                 `json:"rowDetail,omitempty"`
	RowMeta            string                 `json:"rowMeta,omitempty"`
	RowSymbol          string                 `json:"rowSymbol,omitempty"`
	RowURL             string                 `json:"rowUrl,omitempty"`
	RowRecordReference *models.AgentReference `json:"rowRecordReference,omitempty"`
}

type feedWeatherLayout struct {
	PlaceName          string               `json:"placeName"`
	CurrentTemperature *float64             `json:"currentTemperature"`
	TemperatureUnit    string               `json:"temperatureUnit"`
	ConditionText      string               `json:"conditionText"`
	ConditionSymbol    string               `json:"conditionSymbol,omitempty"`
	HighTemperature    *float64             `json:"highTemperature,omitempty"`
	LowTemperature     *float64             `json:"lowTemperature,omitempty"`
	HourlyForecast     []feedHourlyForecast `json:"hourlyForecast,omitempty"`
}

type feedHourlyForecast struct {
	ForecastHour               string   `json:"forecastHour"`
	ForecastTemperature        *float64 `json:"forecastTemperature"`
	ForecastSymbol             string   `json:"forecastSymbol,omitempty"`
	PrecipitationChancePercent *float64 `json:"precipitationChancePercent,omitempty"`
}

type feedAgendaLayout struct {
	AgendaEntries []feedAgendaEntry `json:"agendaEntries"`
}

type feedAgendaEntry struct {
	StartsAt              string                 `json:"startsAt"`
	EndsAt                string                 `json:"endsAt,omitempty"`
	AgendaTitle           string                 `json:"agendaTitle"`
	AgendaEntryKind       string                 `json:"agendaEntryKind,omitempty"`
	AgendaDetail          string                 `json:"agendaDetail,omitempty"`
	AgendaRecordReference *models.AgentReference `json:"agendaRecordReference,omitempty"`
}

// feedAgendaEntryKinds are the kinds of entry of a day plan.
var feedAgendaEntryKinds = []string{"meeting", "focus", "task", "break"}

// decodeLayoutContent reads layout content strictly: a field the layout does
// not have is refused by name, as is a value of the wrong type.
func decodeLayoutContent(content string, target any) error {
	decoder := json.NewDecoder(bytes.NewReader([]byte(content)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return feedRefusal("layout_content is not what this layout takes: %s", errorprefix.ForPerson(err))
	}
	if decoder.More() {
		return feedRefusal("layout_content must be one JSON object")
	}
	return nil
}

func isFeedTime(text string) bool {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if _, err := time.Parse(layout, text); err == nil {
			return true
		}
	}
	return false
}

func isWebAddress(text string) bool {
	parsed, err := url.Parse(text)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

// feedTextLinkPattern is a Markdown link in a layout's text. Its address
// may hold one level of parentheses, as an encyclopedia's page names do.
var feedTextLinkPattern = regexp.MustCompile(`\[([^\]\n]+)\]\(((?:[^()\s]|\([^()\s]*\))+)\)`)

// unlinkFeedText leaves each Markdown link in a layout's text as its words,
// because every app draws that text plain, and returns where the first link
// pointed: a mail or a page of memory as a record, or a web address. A row
// or entry that has no link of its own takes it, so the words "Read the mail"
// open the mail instead of showing its id.
func unlinkFeedText(text string) (string, *models.AgentReference, string) {
	var reference *models.AgentReference
	var address string
	unlinked := feedTextLinkPattern.ReplaceAllStringFunc(text, func(link string) string {
		parts := feedTextLinkPattern.FindStringSubmatch(link)
		if reference == nil && address == "" {
			reference, address = feedLinkTarget(parts[2])
		}
		return parts[1]
	})
	return unlinked, reference, address
}

// feedLinkTarget is what a link's target opens: a record for the
// dashboard's own mail: and memory: schemes, an http or https address, or
// nothing.
func feedLinkTarget(target string) (*models.AgentReference, string) {
	if isWebAddress(target) {
		return nil, target
	}
	scheme, rest, _ := strings.Cut(target, ":")
	if models.DashboardPath(scheme, rest) == "" {
		return nil, ""
	}
	switch scheme {
	case "mail":
		return &models.AgentReference{ItemID: rest}, ""
	case "memory":
		// A page shared by somebody else names its owner, which a record
		// cannot carry; its words stay without a link.
		if strings.Contains(rest, "@") {
			return nil, ""
		}
		path, _, _ := strings.Cut(rest, "#")
		return &models.AgentReference{Path: path}, ""
	}
	return nil, ""
}

// normalizeFeedLayout checks the layout and its content and writes the content
// back in its one canonical form. Text has none.
func normalizeFeedLayout(item *models.AgentFeedItem) error {
	if item.FeedCardLayout == "" {
		item.FeedCardLayout = models.FeedLayoutText
	}
	// A project's status is TeaNode's own card, whose content it made itself.
	if item.FeedCardLayout == models.FeedLayoutProject && item.FeedSourceKind == models.FeedSourceCodingProject {
		return decodeLayoutContent(item.LayoutContent, &codingteam.ProjectLayout{})
	}
	if !models.IsFeedCardLayout(item.FeedCardLayout) || item.FeedCardLayout == models.FeedLayoutProject {
		return feedRefusal("%q is not a card_layout; use text, list, weather or agenda", item.FeedCardLayout)
	}
	content := strings.TrimSpace(item.LayoutContent)
	if item.FeedCardLayout == models.FeedLayoutText {
		if content != "" {
			return feedRefusal("layout_content is for the list, weather and agenda layouts; a text card has none")
		}
		item.LayoutContent = ""
		return nil
	}
	if content == "" {
		return feedRefusal("a %s card needs layout_content", item.FeedCardLayout)
	}
	var normalized any
	switch item.FeedCardLayout {
	case models.FeedLayoutList:
		var list feedListLayout
		if err := decodeLayoutContent(content, &list); err != nil {
			return err
		}
		if len(list.ListRows) == 0 || len(list.ListRows) > feedListRowsMost {
			return feedRefusal("layout_content.listRows has %d rows; a list has from 1 to %d", len(list.ListRows), feedListRowsMost)
		}
		for index := range list.ListRows {
			row := &list.ListRows[index]
			rowPath := fmt.Sprintf("layoutContent.listRows[%d]", index)
			for _, text := range []*string{&row.RowTitle, &row.RowDetail, &row.RowMeta} {
				var reference *models.AgentReference
				var address string
				*text, reference, address = unlinkFeedText(*text)
				if row.RowURL == "" && row.RowRecordReference == nil {
					row.RowURL, row.RowRecordReference = address, reference
				}
			}
			row.RowTitle = feedLine(item, rowPath+".rowTitle", row.RowTitle, feedLayoutTextMost)
			row.RowDetail, row.RowMeta = feedText(item, rowPath+".rowDetail", row.RowDetail, feedLayoutTextMost*2), feedLine(item, rowPath+".rowMeta", row.RowMeta, feedLayoutTextMost)
			if row.RowTitle == "" {
				return feedRefusal("layout_content.listRows[%d].rowTitle is empty", index)
			}
			if row.RowURL != "" && !isWebAddress(strings.TrimSpace(row.RowURL)) {
				return feedRefusal("layout_content.listRows[%d].rowUrl must be an http or https address", index)
			}
			row.RowURL = strings.TrimSpace(row.RowURL)
		}
		normalized = list
	case models.FeedLayoutWeather:
		var weather feedWeatherLayout
		if err := decodeLayoutContent(content, &weather); err != nil {
			return err
		}
		weather.PlaceName, weather.ConditionText = feedLine(item, "layoutContent.placeName", weather.PlaceName, feedLayoutTextMost), feedLine(item, "layoutContent.conditionText", weather.ConditionText, feedLayoutTextMost)
		switch {
		case weather.PlaceName == "":
			return feedRefusal("layout_content.placeName is empty")
		case weather.CurrentTemperature == nil:
			return feedRefusal("layout_content.currentTemperature is missing; give a number")
		case strings.TrimSpace(weather.TemperatureUnit) == "":
			return feedRefusal("layout_content.temperatureUnit is missing; give C or F")
		case weather.ConditionText == "":
			return feedRefusal("layout_content.conditionText is empty")
		case len(weather.HourlyForecast) > feedHourlyForecastMost:
			return feedRefusal("layout_content.hourlyForecast has %d hours; at most %d", len(weather.HourlyForecast), feedHourlyForecastMost)
		}
		for index, hour := range weather.HourlyForecast {
			if !isFeedTime(hour.ForecastHour) {
				return feedRefusal("layout_content.hourlyForecast[%d].forecastHour must be an ISO time such as 2026-11-19T09:00", index)
			}
			if hour.ForecastTemperature == nil {
				return feedRefusal("layout_content.hourlyForecast[%d].forecastTemperature is missing; give a number", index)
			}
			if hour.PrecipitationChancePercent != nil && (*hour.PrecipitationChancePercent < 0 || *hour.PrecipitationChancePercent > 100) {
				return feedRefusal("layout_content.hourlyForecast[%d].precipitationChancePercent must be from 0 to 100", index)
			}
		}
		normalized = weather
	case models.FeedLayoutAgenda:
		var agenda feedAgendaLayout
		if err := decodeLayoutContent(content, &agenda); err != nil {
			return err
		}
		if len(agenda.AgendaEntries) == 0 || len(agenda.AgendaEntries) > feedAgendaEntriesMost {
			return feedRefusal("layout_content.agendaEntries has %d entries; a day plan has from 1 to %d", len(agenda.AgendaEntries), feedAgendaEntriesMost)
		}
		for index := range agenda.AgendaEntries {
			entry := &agenda.AgendaEntries[index]
			entryPath := fmt.Sprintf("layoutContent.agendaEntries[%d]", index)
			for _, text := range []*string{&entry.AgendaTitle, &entry.AgendaDetail} {
				var reference *models.AgentReference
				// An entry opens a record, never a page: a web address is
				// left as its words.
				*text, reference, _ = unlinkFeedText(*text)
				if entry.AgendaRecordReference == nil {
					entry.AgendaRecordReference = reference
				}
			}
			entry.AgendaTitle, entry.AgendaDetail = feedLine(item, entryPath+".agendaTitle", entry.AgendaTitle, feedLayoutTextMost), feedText(item, entryPath+".agendaDetail", entry.AgendaDetail, feedLayoutTextMost*2)
			switch {
			case entry.AgendaTitle == "":
				return feedRefusal("layout_content.agendaEntries[%d].agendaTitle is empty", index)
			case !isFeedTime(entry.StartsAt):
				return feedRefusal("layout_content.agendaEntries[%d].startsAt must be an ISO time such as 2026-11-19T09:00", index)
			case entry.EndsAt != "" && !isFeedTime(entry.EndsAt):
				return feedRefusal("layout_content.agendaEntries[%d].endsAt must be an ISO time such as 2026-11-19T09:30", index)
			}
			if entry.AgendaEntryKind != "" && !containsString(feedAgendaEntryKinds, entry.AgendaEntryKind) {
				return feedRefusal("layout_content.agendaEntries[%d].agendaEntryKind is %q; use meeting, focus, task or break", index, entry.AgendaEntryKind)
			}
		}
		normalized = agenda
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	item.LayoutContent = string(encoded)
	return nil
}

func containsString(list []string, wanted string) bool {
	for _, each := range list {
		if each == wanted {
			return true
		}
	}
	return false
}
