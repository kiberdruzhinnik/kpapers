package domain

func ScopeIsActive(feedActive, yearActive, monthActive bool) bool {
	return feedActive && yearActive && monthActive
}

func DocumentIsPublic(feedActive, yearActive, monthActive bool, classification string, override *string) bool {
	return ScopeIsActive(feedActive, yearActive, monthActive) && IsPubliclyPublishable(classification, override)
}
