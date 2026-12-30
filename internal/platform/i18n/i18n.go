package i18n

import (
	"fmt"
	"strconv"
	"strings"
)

// Language performs the corresponding operation for this package.
//
//nolint:gocognit,gocyclo // Ordered language negotiation preserves the monolith's header precedence.
func Language(headers map[string]string) string {
	for key, value := range headers {
		if strings.EqualFold(key, "Accept-Language") {
			bestQuality := -1.0
			language := "es"
			for _, preference := range strings.Split(value, ",") {
				parts := strings.Split(preference, ";")
				tag := strings.ToLower(strings.TrimSpace(parts[0]))
				quality := 1.0
				for _, parameter := range parts[1:] {
					parameter = strings.TrimSpace(parameter)
					if strings.HasPrefix(parameter, "q=") {
						parsed, err := strconv.ParseFloat(strings.TrimPrefix(parameter, "q="), 64)
						if err != nil || parsed < 0 || parsed > 1 {
							quality = 0
						} else {
							quality = parsed
						}
					}
				}
				candidate := ""
				if strings.HasPrefix(tag, "en") {
					candidate = "en"
				} else if strings.HasPrefix(tag, "es") {
					candidate = "es"
				}
				if candidate != "" && quality > bestQuality {
					language = candidate
					bestQuality = quality
				}
			}
			return language
		}
	}
	return "es"
}

// Message returns the localized text for a message key and language.
func Message(key, language string) (string, error) {
	if byLanguage, ok := messages[key]; ok {
		if message, ok := byLanguage[language]; ok {
			return message, nil
		}
	}
	return "", fmt.Errorf("localized message %q is unavailable for language %q", key, language)
}
