package external

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const (
	minArmigerYear           = 1888
	maxArmigerYear           = 2100
	maxTagLength             = 30
	contentTypeEbook         = "ebook"
	contentTypeXxx           = "xxx"
	armigerTagPrefix         = "armiger-"
	armigerTagMondrianFailed = "armiger-mondrian-failed"
	armigerTagJunk           = "armiger-junk"
)

var armigerCategoryToBitmagnet = map[string]string{
	"movie":          "movie",
	"tv_show":        "tv_show",
	"music":          "music",
	contentTypeEbook: contentTypeEbook,
	"audiobook":      "audiobook",
	"comic":          "comic",
	"software":       "software",
	"game":           "game",
	"course":         contentTypeEbook,
	contentTypeXxx:   contentTypeXxx,
}

var armigerViabilityTagMap = map[string]string{
	"alive_viable":    "armiger-viability-alive-viable",
	"degraded_viable": "armiger-viability-degraded",
	"suspect_stalled": "armiger-viability-stalled",
	"dead_known_zero": "armiger-viability-dead",
	"dead":            "armiger-viability-dead",
	"unknown_cold":    "armiger-viability-unknown-cold",
}

type armigerFile struct {
	Path string `json:"path"`
	Size uint   `json:"size"`
}

type armigerTorrent struct {
	InfoHash    string        `json:"infoHash"`
	Name        string        `json:"name"`
	Size        uint          `json:"size"`
	FilesCount  uint          `json:"filesCount"`
	Seeders     uint          `json:"seeders"`
	Leechers    uint          `json:"leechers"`
	ContentType string        `json:"contentType,omitempty"`
	Files       []armigerFile `json:"files,omitempty"`
}

type armigerConnectorRequest struct {
	ApplyMutations bool             `json:"applyMutations"`
	Torrents       []armigerTorrent `json:"torrents"`
}

type flexYear uint16

func (y *flexYear) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*y = 0
		return nil
	}

	if strings.HasPrefix(trimmed, "\"") && strings.HasSuffix(trimmed, "\"") {
		unquoted, err := strconv.Unquote(trimmed)
		if err != nil {
			*y = 0
			return nil //nolint:nilerr // treat malformed quoted year as unset
		}

		trimmed = strings.TrimSpace(unquoted)
	}

	if trimmed == "" {
		*y = 0
		return nil
	}

	if parsed, err := strconv.ParseUint(trimmed, 10, 16); err == nil {
		*y = flexYear(parsed)
		return nil
	}

	if f, err := strconv.ParseFloat(trimmed, 64); err == nil && f >= 0 && f <= 65535 {
		*y = flexYear(uint16(f))
		return nil
	}

	*y = 0

	return nil
}

type armigerSpanBio struct {
	Title   string   `json:"title"`
	Year    flexYear `json:"year"`
	Episode string   `json:"episode"`
}

type armigerAction struct {
	InfoHash       string          `json:"infoHash"`
	Action         string          `json:"action"`
	Reason         string          `json:"reason"`
	ContentType    string          `json:"contentType"`
	Category       string          `json:"armigerCategory"`
	Tags           []string        `json:"tags"`
	MondrianPassed *bool           `json:"mondrianPassed"`
	SpanBio        *armigerSpanBio `json:"spanBio"`
}

type armigerConnectorResponse struct {
	Actions []armigerAction `json:"actions"`
}

type armigerStandaloneSwarm struct {
	TrackerKnown    bool  `json:"tracker_known"`
	TrackerSeeders  uint  `json:"tracker_seeders"`
	TrackerLeechers uint  `json:"tracker_leechers"`
	Completed       *uint `json:"tracker_completed"`
}

type armigerStandaloneRequest struct {
	InfoHash  string                 `json:"infohash"`
	Name      string                 `json:"name"`
	Size      uint                   `json:"size"`
	Files     []armigerFile          `json:"files"`
	FileCount uint                   `json:"file_count"`
	Swarm     armigerStandaloneSwarm `json:"swarm"`
}

type armigerSwarmViability struct {
	ViabilityTier string `json:"viability_tier"`
}

type armigerHoneypotTrap struct {
	IsHoneypotTrap bool `json:"is_honeypot_trap"`
}

type armigerCSAMSafety struct {
	IsSafe bool `json:"is_safe"`
}

type armigerStandaloneAnime struct {
	AnimeDubStatus string `json:"anime_dub_status"`
}

type armigerStandaloneHeads struct {
	Anime   *armigerStandaloneAnime `json:"anime"`
	SpanBio *armigerSpanBio         `json:"span_bio"`
}

type armigerStandaloneResponse struct {
	Category            string                 `json:"category"`
	Adult               string                 `json:"adult"`
	Junk                string                 `json:"junk"`
	MondrianPassed      *bool                  `json:"mondrian_passed"`
	DisguisedExecutable bool                   `json:"disguised_executable"`
	Anime               string                 `json:"anime"`
	EnglishSubs         string                 `json:"english_subs"`
	Lang                string                 `json:"lang"`
	TitleLanguage       string                 `json:"title_language"`
	SwarmViability      armigerSwarmViability  `json:"swarm_viability"`
	HoneypotTrap        armigerHoneypotTrap    `json:"honeypot_trap"`
	CSAMSafety          armigerCSAMSafety      `json:"csam_safety"`
	Heads               armigerStandaloneHeads `json:"heads"`
}

func isArmigerStandaloneEndpoint(provider ResolvedProvider) bool {
	if provider.ParsedURL == nil {
		return false
	}

	path := strings.TrimRight(provider.ParsedURL.Path, "/")

	return strings.HasSuffix(path, "/v1/classify")
}

func callArmigerBatch(
	ctx context.Context,
	client *http.Client,
	provider ResolvedProvider,
	inputs []Input,
) ([]Output, error) {
	if len(inputs) == 0 {
		return nil, nil
	}

	torrents := make([]armigerTorrent, len(inputs))

	for i, in := range inputs {
		files := make([]armigerFile, len(in.Torrent.Files))
		for fi, f := range in.Torrent.Files {
			files[fi] = armigerFile{
				Path: f.Path,
				Size: f.Size,
			}
		}

		var filesCount uint
		if in.Torrent.FilesCount != nil {
			filesCount = *in.Torrent.FilesCount
		} else if len(files) > 0 {
			filesCount = uint(len(files))
		}

		var seeders, leechers uint
		if in.Torrent.Seeders != nil {
			seeders = *in.Torrent.Seeders
		}

		if in.Torrent.Leechers != nil {
			leechers = *in.Torrent.Leechers
		}

		torrents[i] = armigerTorrent{
			InfoHash:    in.Torrent.InfoHash,
			Name:        in.Torrent.Name,
			Size:        in.Torrent.Size,
			FilesCount:  filesCount,
			Seeders:     seeders,
			Leechers:    leechers,
			ContentType: in.Classification.ContentType,
			Files:       files,
		}
	}

	reqBody, err := json.Marshal(armigerConnectorRequest{
		ApplyMutations: false,
		Torrents:       torrents,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal armiger batch request: %w", err)
	}

	status, body, err := postJSON(ctx, client, provider, reqBody)
	if err != nil {
		return nil, err
	}

	if status == http.StatusNoContent || len(bytes.TrimSpace(body)) == 0 {
		return make([]Output, len(inputs)), nil
	}

	var parsed armigerConnectorResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode armiger batch response: %w", err)
	}

	indexByHash := make(map[string]int, len(inputs))

	for i, in := range inputs {
		ih := strings.ToLower(strings.TrimSpace(in.Torrent.InfoHash))
		if ih != "" {
			if _, exists := indexByHash[ih]; !exists {
				indexByHash[ih] = i
			}
		}
	}

	outs := make([]Output, len(inputs))
	assigned := make([]bool, len(inputs))

	for i, act := range parsed.Actions {
		targetIdx := -1
		ih := strings.ToLower(strings.TrimSpace(act.InfoHash))

		if ih != "" {
			if idx, ok := indexByHash[ih]; ok && !assigned[idx] {
				targetIdx = idx
			}
		}

		if targetIdx == -1 && i < len(inputs) && !assigned[i] {
			targetIdx = i
		}

		if targetIdx < 0 {
			continue
		}

		assigned[targetIdx] = true
		outs[targetIdx] = mapArmigerAction(act)
	}

	return outs, nil
}

func callArmigerStandalone(
	ctx context.Context,
	client *http.Client,
	provider ResolvedProvider,
	inputs []Input,
) ([]Output, error) {
	if len(inputs) == 0 {
		return nil, nil
	}

	in := inputs[0]
	files := make([]armigerFile, len(in.Torrent.Files))

	for i, f := range in.Torrent.Files {
		files[i] = armigerFile{
			Path: f.Path,
			Size: f.Size,
		}
	}

	fileCount := uint(max(1, len(files)))
	if in.Torrent.FilesCount != nil && *in.Torrent.FilesCount > 0 {
		fileCount = *in.Torrent.FilesCount
	}

	var seeders, leechers uint
	if in.Torrent.Seeders != nil {
		seeders = *in.Torrent.Seeders
	}

	if in.Torrent.Leechers != nil {
		leechers = *in.Torrent.Leechers
	}

	reqBody, err := json.Marshal(armigerStandaloneRequest{
		InfoHash:  in.Torrent.InfoHash,
		Name:      in.Torrent.Name,
		Size:      in.Torrent.Size,
		Files:     files,
		FileCount: fileCount,
		Swarm: armigerStandaloneSwarm{
			TrackerKnown:    seeders > 0 || leechers > 0,
			TrackerSeeders:  seeders,
			TrackerLeechers: leechers,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("marshal armiger standalone request: %w", err)
	}

	status, body, err := postJSON(ctx, client, provider, reqBody)
	if err != nil {
		return nil, err
	}

	if status == http.StatusNoContent || len(bytes.TrimSpace(body)) == 0 {
		return []Output{{}}, nil
	}

	var parsed armigerStandaloneResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode armiger standalone response: %w", err)
	}

	return []Output{mapArmigerStandalone(parsed)}, nil
}

func mapArmigerAction(act armigerAction) Output {
	if strings.EqualFold(strings.TrimSpace(act.Action), "delete") {
		return Output{Delete: true}
	}

	var out Output

	if ct := mapArmigerContentType(act.ContentType, act.Category); ct != "" {
		out.ContentType = &ct
	}

	rawTags := append([]string(nil), act.Tags...)
	if act.MondrianPassed != nil && !*act.MondrianPassed {
		rawTags = append(rawTags, armigerTagMondrianFailed)
	}

	if len(rawTags) > 0 {
		out.AddTags = sanitizeArmigerTags(rawTags)
	}

	if len(out.AddTags) > 0 {
		out.RemoveTagPrefixes = []string{armigerTagPrefix}
	}

	applyArmigerSpanBio(&out, act.SpanBio)

	return out
}

func mapArmigerStandalone(resp armigerStandaloneResponse) Output {
	if !resp.CSAMSafety.IsSafe || resp.HoneypotTrap.IsHoneypotTrap || resp.DisguisedExecutable {
		return Output{Delete: true}
	}

	var out Output

	if strings.EqualFold(strings.TrimSpace(resp.Adult), "adult") {
		ct := contentTypeXxx
		out.ContentType = &ct
	} else if ct := mapArmigerContentType("", resp.Category); ct != "" {
		out.ContentType = &ct
	}

	cat := strings.TrimSpace(strings.ToLower(resp.Category))
	if cat == "" {
		cat = contentTypeUnknown
	}

	rawTags := []string{"armiger-" + cat}

	if lang := strings.TrimSpace(strings.ToLower(resp.Lang)); lang != "" {
		rawTags = append(rawTags, "armiger-lang-"+lang)
	}

	switch strings.TrimSpace(strings.ToLower(resp.TitleLanguage)) {
	case "non_english_title":
		rawTags = append(rawTags, "armiger-title-non-english")
	case "english_title":
		rawTags = append(rawTags, "armiger-title-english")
	}

	if tier := strings.TrimSpace(strings.ToLower(resp.SwarmViability.ViabilityTier)); tier != "" &&
		tier != contentTypeUnknown {
		if mapped, ok := armigerViabilityTagMap[tier]; ok {
			rawTags = append(rawTags, mapped)
		} else {
			rawTags = append(rawTags, "armiger-viability-"+tier)
		}
	}

	if strings.EqualFold(strings.TrimSpace(resp.Anime), "anime") {
		rawTags = append(rawTags, "armiger-anime")
		if resp.Heads.Anime != nil && strings.TrimSpace(resp.Heads.Anime.AnimeDubStatus) != "" {
			rawTags = append(rawTags, "armiger-dub-"+resp.Heads.Anime.AnimeDubStatus)
		}
	}

	if strings.EqualFold(strings.TrimSpace(resp.EnglishSubs), "has_eng_subs") {
		rawTags = append(rawTags, "armiger-eng-subs")
	}

	if strings.EqualFold(strings.TrimSpace(resp.Junk), "junk") {
		rawTags = append(rawTags, armigerTagJunk)
	}

	if resp.MondrianPassed != nil && !*resp.MondrianPassed {
		rawTags = append(rawTags, armigerTagMondrianFailed)
	}

	out.AddTags = sanitizeArmigerTags(rawTags)
	if len(out.AddTags) > 0 {
		out.RemoveTagPrefixes = []string{armigerTagPrefix}
	}

	applyArmigerSpanBio(&out, resp.Heads.SpanBio)

	return out
}

func mapArmigerContentType(contentType string, category string) string {
	for _, candidate := range []string{contentType, category} {
		norm := strings.ToLower(strings.TrimSpace(candidate))
		if norm == "" || norm == contentTypeUnknown {
			continue
		}

		if mapped, ok := armigerCategoryToBitmagnet[norm]; ok {
			return mapped
		}
	}

	return ""
}

func applyArmigerSpanBio(out *Output, sb *armigerSpanBio) {
	if sb == nil {
		return
	}

	if title := strings.TrimSpace(sb.Title); title != "" {
		out.BaseTitle = &title
	}

	if y := uint16(sb.Year); y >= minArmigerYear && y <= maxArmigerYear {
		out.Year = &y
	}

	if ep := strings.TrimSpace(sb.Episode); ep != "" {
		out.Episodes = &ep
	}
}

func sanitizeArmigerTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))

	for _, raw := range tags {
		tag := sanitizeTag(raw)
		if tag == "" {
			continue
		}

		if _, ok := seen[tag]; ok {
			continue
		}

		seen[tag] = struct{}{}

		out = append(out, tag)
	}

	return out
}

func sanitizeTag(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))

	var b strings.Builder

	prevDash := false

	for _, r := range lower {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlnum {
			_, _ = b.WriteRune(r)

			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			_ = b.WriteByte('-')

			prevDash = true
		}

		if b.Len() >= maxTagLength {
			break
		}
	}

	return strings.Trim(b.String(), "-")
}
