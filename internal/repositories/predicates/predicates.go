// Package predicates contains SQL expressions shared by repository queries.
package predicates

const NeedsReview = "sd.extraction_status IN ('pending', 'failure') OR sd.promotional_classification NOT IN ('publish', 'promotional')"

const Publishable = "CASE COALESCE(sd.promotional_override, sd.promotional_classification) WHEN 'include' THEN 'publish' WHEN 'exclude' THEN 'promotional' ELSE COALESCE(sd.promotional_override, sd.promotional_classification) END = 'publish'"

const ActiveScope = "f.active = 1 AND fy.active = 1 AND fm.active = 1"

const Archived = "CASE WHEN f.active = 0 OR fy.active = 0 OR fm.active = 0 THEN 1 ELSE 0 END"
