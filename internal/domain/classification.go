package domain

const (
	PublicationPublish     = "publish"
	PublicationPromotional = "promotional"
	OverrideInclude        = "include"
	OverrideExclude        = "exclude"
)

// EffectivePublicationClassification applies the explicit promotion override
// when present and otherwise preserves the stored classification.
func EffectivePublicationClassification(classification string, override *string) string {
	if override == nil {
		return classification
	}
	switch *override {
	case OverrideInclude:
		return PublicationPublish
	case OverrideExclude:
		return PublicationPromotional
	default:
		return *override
	}
}

func IsPubliclyPublishable(classification string, override *string) bool {
	return EffectivePublicationClassification(classification, override) == PublicationPublish
}

func NeedsReview(extractionStatus, promotionalClassification string) bool {
	return extractionStatus == "pending" || extractionStatus == "failure" ||
		(promotionalClassification != PublicationPublish && promotionalClassification != PublicationPromotional)
}
