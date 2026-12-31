package domain

import "testing"

func strptr(value string) *string { return &value }

func TestEffectiveClassificationMatchesOverrideRules(t *testing.T) {
	cases := []struct {
		classification string
		override       *string
		want           string
	}{
		{PublicationPublish, nil, PublicationPublish},
		{PublicationPromotional, nil, PublicationPromotional},
		{PublicationPublish, strptr(OverrideInclude), PublicationPublish},
		{PublicationPublish, strptr(OverrideExclude), PublicationPromotional},
		{PublicationPromotional, strptr(OverrideInclude), PublicationPublish},
		{PublicationPromotional, strptr(OverrideExclude), PublicationPromotional},
		{"unknown", nil, "unknown"},
		{PublicationPublish, strptr("unknown"), "unknown"},
	}
	for _, tc := range cases {
		if got := EffectivePublicationClassification(tc.classification, tc.override); got != tc.want {
			t.Errorf("classification=%q override=%v got %q, want %q", tc.classification, tc.override, got, tc.want)
		}
	}
}

func TestPublishabilityOnlyAcceptsEffectivePublish(t *testing.T) {
	for _, tc := range []struct {
		classification string
		override       *string
		want           bool
	}{
		{PublicationPublish, nil, true},
		{PublicationPromotional, nil, false},
		{PublicationPromotional, strptr(OverrideInclude), true},
		{PublicationPublish, strptr(OverrideExclude), false},
		{"unknown", nil, false},
		{PublicationPublish, strptr("unknown"), false},
	} {
		if got := IsPubliclyPublishable(tc.classification, tc.override); got != tc.want {
			t.Errorf("classification=%q override=%v got %t, want %t", tc.classification, tc.override, got, tc.want)
		}
	}
}

func TestReviewQueueUsesExtractionStatusOrRawClassification(t *testing.T) {
	for _, status := range []string{"pending", "failure"} {
		for _, classification := range []string{PublicationPublish, PublicationPromotional} {
			if !NeedsReview(status, classification) {
				t.Errorf("NeedsReview(%q, %q) = false", status, classification)
			}
		}
	}
	for _, tc := range []struct {
		status         string
		classification string
		want           bool
	}{{"success", PublicationPublish, false}, {"success", PublicationPromotional, false}, {"success", "unknown", true}} {
		if got := NeedsReview(tc.status, tc.classification); got != tc.want {
			t.Errorf("NeedsReview(%q, %q) = %t, want %t", tc.status, tc.classification, got, tc.want)
		}
	}
}
