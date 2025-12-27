package services

import (
	"strings"
	"sync"

	"phishsheriff/common/logging"
)

// LogoAsset represents an approved logo/image that can be referenced in generated emails.
type LogoAsset struct {
	Name string   `json:"name"`
	URL  string   `json:"url"`
	Tags []string `json:"tags,omitempty"`
}

// LogoRegistry keeps an in-memory cache of the approved logos.
type LogoRegistry struct {
	logos []LogoAsset
}

var (
	logoRegistryOnce sync.Once
	logoRegistry     *LogoRegistry
)

// GetLogoRegistry returns the singleton registry instance (initialized with static logo data).
func GetLogoRegistry() *LogoRegistry {
	logoRegistryOnce.Do(func() {
		logoRegistry = &LogoRegistry{logos: logoPoolData}
		logging.Infof("LogoRegistry: initialized with %d logos from static data", len(logoPoolData))
	})
	return logoRegistry
}

// Match returns up to `limit` logos that best fit the given subject/details keywords.
// If no specific matches are found it falls back to a generic assortment.
func (lr *LogoRegistry) Match(subject, details string, limit int) []LogoAsset {
	if lr == nil {
		logging.Warnf("LogoRegistry.Match: registry is nil")
		return nil
	}
	if len(lr.logos) == 0 {
		logging.Warnf("LogoRegistry.Match: no logos loaded in registry")
		return nil
	}
	if limit <= 0 {
		return nil
	}

	searchCorpus := strings.ToLower(strings.TrimSpace(subject + " " + details))
	logging.Debugf("LogoRegistry.Match: searching with corpus='%s'", searchCorpus)

	seen := map[string]struct{}{}
	addLogo := func(dst *[]LogoAsset, logo LogoAsset) {
		if len(*dst) >= limit {
			return
		}
		if _, ok := seen[logo.URL]; ok {
			return
		}
		*dst = append(*dst, logo)
		seen[logo.URL] = struct{}{}
	}

	var matches []LogoAsset
	var general []LogoAsset

	for _, logo := range lr.logos {
		nameLower := strings.ToLower(logo.Name)

		// First check: exact name match (e.g., "youtube logo" in "youtube logo reset")
		if searchCorpus != "" && strings.Contains(searchCorpus, nameLower) {
			logging.Debugf("LogoRegistry.Match: exact match for '%s'", logo.Name)
			addLogo(&matches, logo)
			continue
		}

		// Second check: token-based matching (e.g., "youtube" in "youtube account reset")
		tokens := tokenize(nameLower)
		found := false
		for _, token := range tokens {
			if len(token) < 3 {
				continue
			}
			// Check if token appears in search corpus
			if strings.Contains(searchCorpus, token) {
				logging.Debugf("LogoRegistry.Match: token match '%s' for logo '%s'", token, logo.Name)
				addLogo(&matches, logo)
				found = true
				break
			}
			// Also check reverse: if search corpus token matches logo token
			// (e.g., "youtube" in search matches "youtube" in logo name)
			searchTokens := tokenize(searchCorpus)
			for _, searchToken := range searchTokens {
				if len(searchToken) >= 3 && searchToken == token {
					logging.Debugf("LogoRegistry.Match: reverse token match '%s' for logo '%s'", token, logo.Name)
					addLogo(&matches, logo)
					found = true
					break
				}
			}
			if found {
				break
			}
		}

		if !found && isGeneralPurposeLogo(nameLower) {
			general = append(general, logo)
		}

		if len(matches) >= limit {
			break
		}
	}

	if len(matches) < limit {
		for _, genericLogo := range general {
			addLogo(&matches, genericLogo)
			if len(matches) >= limit {
				break
			}
		}
	}

	if len(matches) < limit {
		for _, logo := range lr.logos {
			addLogo(&matches, logo)
			if len(matches) >= limit {
				break
			}
		}
	}

	return matches
}

// tokenize splits a logo name into lowercase keywords.
func tokenize(name string) []string {
	normalized := strings.NewReplacer("-", " ", "_", " ").Replace(name)
	parts := strings.Fields(normalized)
	for i, part := range parts {
		parts[i] = strings.ToLower(part)
	}
	return parts
}

// isGeneralPurposeLogo identifies abstract/generic logos we can fall back to.
func isGeneralPurposeLogo(nameLower string) bool {
	generalKeywords := []string{
		"abstract",
		"arrow",
		"shield",
		"message",
		"deadline",
		"line",
		"right",
		"left",
		"training",
	}

	for _, keyword := range generalKeywords {
		if strings.Contains(nameLower, keyword) {
			return true
		}
	}

	return false
}

