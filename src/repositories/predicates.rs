pub const NEEDS_REVIEW_PREDICATE: &str = "sd.extraction_status IN ('pending', 'failure') OR sd.promotional_classification NOT IN ('publish', 'promotional')";

pub const PUBLISHABLE_PREDICATE: &str = "CASE COALESCE(sd.promotional_override, sd.promotional_classification) WHEN 'include' THEN 'publish' WHEN 'exclude' THEN 'promotional' ELSE COALESCE(sd.promotional_override, sd.promotional_classification) END = 'publish'";

pub const ACTIVE_SCOPE_PREDICATE: &str = "f.active = 1 AND fy.active = 1 AND fm.active = 1";

pub const ARCHIVED_PREDICATE: &str =
    "CASE WHEN f.active = 0 OR fy.active = 0 OR fm.active = 0 THEN 1 ELSE 0 END";
