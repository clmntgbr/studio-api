package render

import "strings"

// EffectiveCropMode returns fit_blur when blur fill is on for a letterbox landscape preset.
func EffectiveCropMode(cropMode string, width, height int, aspectRatio string, blurFill bool) string {
	if !blurFill {
		return cropMode
	}
	if strings.ToLower(strings.TrimSpace(cropMode)) != "none" {
		return cropMode
	}
	if isLandscapePreset(width, height, aspectRatio) {
		return "fit_blur"
	}
	return cropMode
}

func isLandscapePreset(width, height int, aspectRatio string) bool {
	if width > 0 && height > 0 {
		return width > height
	}
	return aspectRatio == "16:9"
}
