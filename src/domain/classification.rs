pub const PUBLISH: &str = "publish";
pub const PROMOTIONAL: &str = "promotional";
pub const INCLUDE_OVERRIDE: &str = "include";
pub const EXCLUDE_OVERRIDE: &str = "exclude";

pub fn effective_publication_classification<'a>(
    classification: &'a str,
    override_value: Option<&'a str>,
) -> &'a str {
    match override_value.unwrap_or(classification) {
        INCLUDE_OVERRIDE => PUBLISH,
        EXCLUDE_OVERRIDE => PROMOTIONAL,
        other => other,
    }
}

pub fn is_publicly_publishable(classification: &str, override_value: Option<&str>) -> bool {
    effective_publication_classification(classification, override_value) == PUBLISH
}

pub fn needs_review(extraction_status: &str, promotional_classification: &str) -> bool {
    matches!(extraction_status, "pending" | "failure")
        || !matches!(promotional_classification, PUBLISH | PROMOTIONAL)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn effective_classification_matches_override_rules() {
        assert_eq!(effective_publication_classification(PUBLISH, None), PUBLISH);
        assert_eq!(
            effective_publication_classification(PROMOTIONAL, None),
            PROMOTIONAL
        );
        assert_eq!(
            effective_publication_classification(PUBLISH, Some(INCLUDE_OVERRIDE)),
            PUBLISH
        );
        assert_eq!(
            effective_publication_classification(PUBLISH, Some(EXCLUDE_OVERRIDE)),
            PROMOTIONAL
        );
        assert_eq!(
            effective_publication_classification(PROMOTIONAL, Some(INCLUDE_OVERRIDE)),
            PUBLISH
        );
        assert_eq!(
            effective_publication_classification(PROMOTIONAL, Some(EXCLUDE_OVERRIDE)),
            PROMOTIONAL
        );
        assert_eq!(
            effective_publication_classification("unknown", None),
            "unknown"
        );
        assert_eq!(
            effective_publication_classification(PUBLISH, Some("unknown")),
            "unknown"
        );
    }

    #[test]
    fn publishability_only_accepts_effective_publish() {
        assert!(is_publicly_publishable(PUBLISH, None));
        assert!(!is_publicly_publishable(PROMOTIONAL, None));
        assert!(is_publicly_publishable(PROMOTIONAL, Some(INCLUDE_OVERRIDE)));
        assert!(!is_publicly_publishable(PUBLISH, Some(EXCLUDE_OVERRIDE)));
        assert!(!is_publicly_publishable("unknown", None));
        assert!(!is_publicly_publishable(PUBLISH, Some("unknown")));
    }

    #[test]
    fn review_queue_uses_extraction_status_or_raw_classification() {
        for status in ["pending", "failure"] {
            for classification in [PUBLISH, PROMOTIONAL] {
                assert!(
                    needs_review(status, classification),
                    "{status} {classification}"
                );
            }
        }
        assert!(!needs_review("success", PUBLISH));
        assert!(!needs_review("success", PROMOTIONAL));
        assert!(needs_review("success", "unknown"));
    }
}
