package banning

import (
	"errors"
	"path"
	"regexp"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
)

var errDeceptiveExecutable = errors.New("deceptive executable release")

var executableExtensions = map[string]struct{}{
	"exe": {},
	"msi": {},
	"scr": {},
	"bat": {},
	"cmd": {},
	"com": {},
	"pif": {},
	"vbs": {},
	"vbe": {},
	"js":  {},
	"jse": {},
	"wsf": {},
	"wsh": {},
	"hta": {},
	"lnk": {},
	"ps1": {},
	"cpl": {},
	"reg": {},
}

var mediaLureExtensions = map[string]struct{}{
	"mp4":  {},
	"mkv":  {},
	"avi":  {},
	"mov":  {},
	"wmv":  {},
	"flv":  {},
	"m4v":  {},
	"mpg":  {},
	"mpeg": {},
	"ts":   {},
	"vob":  {},
	"webm": {},
	"mp3":  {},
	"flac": {},
	"aac":  {},
	"ogg":  {},
	"wav":  {},
	"m4a":  {},
	"m4b":  {},
	"pdf":  {},
	"epub": {},
	"mobi": {},
	"azw3": {},
	"cbz":  {},
	"cbr":  {},
}

var (
	videoEpisodeClaimRegex = regexp.MustCompile(
		`(?i)(?:^|[^a-z0-9])(?:s\d{1,2}e\d{1,2}|\d{1,2}x\d{2})(?:[^a-z0-9]|$)`,
	)
	videoYearClaimRegex = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	videoTagClaimRegex  = regexp.MustCompile(
		`(?i)(?:^|[^a-z0-9])(?:2160p|1080p|720p|480p|4k|uhd|web-?dl|webrip|` +
			`bluray|bdrip|brrip|hdrip|dvdrip|camrip|hdcam|telesync|` +
			`x264|x265|h\.?264|h\.?265|hevc|xvid|av1)(?:[^a-z0-9]|$)`,
	)
	softwareGameKeywordsRegex = regexp.MustCompile(
		`(?i)(?:^|[^a-z0-9])(?:repack|codex|skidrow|plaza|fitgirl|dodi|empress|elamigos|gog|` +
			`crack|keygen|patch|portable|installer|setup|linux|windows|macos|android|` +
			`pc[\s._-]*game|game|iso|software|app|sdk|driver|firmware)(?:[^a-z0-9]|$)`,
	)
)

type deceptiveChecker struct{}

func (deceptiveChecker) Check(info metainfo.Info) error {
	name := info.BestName()

	var totalSize, execSize, mediaSize int64

	if len(info.Files) == 0 {
		if hasDoubleExtensionLure(name) {
			return errDeceptiveExecutable
		}

		if info.Length > 0 {
			totalSize = info.Length
			ext := fileExtensionLower(name)

			if _, ok := executableExtensions[ext]; ok {
				execSize = info.Length
			} else if _, ok := mediaLureExtensions[ext]; ok {
				mediaSize = info.Length
			}
		}
	} else {
		for _, file := range info.Files {
			if metainfo.IsPaddingFile(file) {
				continue
			}

			displayPath := file.DisplayPath(&info)
			if hasDoubleExtensionLure(displayPath) {
				return errDeceptiveExecutable
			}

			if file.Length <= 0 {
				continue
			}

			totalSize += file.Length
			ext := fileExtensionLower(displayPath)

			if _, ok := executableExtensions[ext]; ok {
				execSize += file.Length
			} else if _, ok := mediaLureExtensions[ext]; ok {
				mediaSize += file.Length
			}
		}
	}

	if totalSize > 0 &&
		float64(execSize) > float64(totalSize)*0.5 &&
		float64(mediaSize) < float64(totalSize)*0.1 &&
		claimsVideoRelease(name) &&
		!softwareGameKeywordsRegex.MatchString(name) {
		return errDeceptiveExecutable
	}

	return nil
}

func claimsVideoRelease(name string) bool {
	if videoEpisodeClaimRegex.MatchString(name) {
		return true
	}

	return videoYearClaimRegex.MatchString(name) && videoTagClaimRegex.MatchString(name)
}

func fileExtensionLower(p string) string {
	base := path.Base(strings.ReplaceAll(p, "\\", "/"))
	ext := path.Ext(base)

	if len(ext) <= 1 {
		return ""
	}

	return strings.ToLower(ext[1:])
}

func hasDoubleExtensionLure(p string) bool {
	base := path.Base(strings.ReplaceAll(p, "\\", "/"))
	ext := path.Ext(base)

	if len(ext) <= 1 {
		return false
	}

	if _, ok := executableExtensions[strings.ToLower(ext[1:])]; !ok {
		return false
	}

	withoutExec := base[:len(base)-len(ext)]
	prevExt := path.Ext(withoutExec)

	if len(prevExt) <= 1 {
		return false
	}

	_, isMedia := mediaLureExtensions[strings.ToLower(prevExt[1:])]

	return isMedia
}
