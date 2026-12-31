package domain

import "testing"

func TestScopeRequiresEveryLevelActive(t *testing.T) {
	if !ScopeIsActive(true, true, true) {
		t.Fatal("all active scope levels should be active")
	}
	for _, flags := range [][3]bool{{false, true, true}, {true, false, true}, {true, true, false}, {false, false, false}} {
		if ScopeIsActive(flags[0], flags[1], flags[2]) {
			t.Errorf("scope %v should be inactive", flags)
		}
	}
}

func TestPublicDocumentRequiresActiveScopeAndPublishability(t *testing.T) {
	cases := []struct {
		feed, year, month bool
		classification    string
		override          *string
		want              bool
	}{
		{true, true, true, PublicationPublish, nil, true},
		{true, true, true, PublicationPromotional, strptr(OverrideInclude), true},
		{true, true, true, PublicationPublish, strptr(OverrideExclude), false},
		{true, true, true, PublicationPromotional, nil, false},
		{false, true, true, PublicationPublish, nil, false},
		{true, false, true, PublicationPublish, nil, false},
		{true, true, false, PublicationPublish, nil, false},
	}
	for _, tc := range cases {
		if got := DocumentIsPublic(tc.feed, tc.year, tc.month, tc.classification, tc.override); got != tc.want {
			t.Errorf("DocumentIsPublic(%t,%t,%t,%q,%v) = %t, want %t", tc.feed, tc.year, tc.month, tc.classification, tc.override, got, tc.want)
		}
	}
}
