use super::classification::is_publicly_publishable;

pub fn scope_is_active(feed_active: bool, year_active: bool, month_active: bool) -> bool {
    feed_active && year_active && month_active
}

pub fn document_is_public(
    feed_active: bool,
    year_active: bool,
    month_active: bool,
    classification: &str,
    override_value: Option<&str>,
) -> bool {
    scope_is_active(feed_active, year_active, month_active)
        && is_publicly_publishable(classification, override_value)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::domain::classification::{PROMOTIONAL, PUBLISH};

    #[test]
    fn scope_requires_every_level_active() {
        assert!(scope_is_active(true, true, true));
        for flags in [
            (false, true, true),
            (true, false, true),
            (true, true, false),
            (false, false, false),
        ] {
            assert!(!scope_is_active(flags.0, flags.1, flags.2), "{flags:?}");
        }
    }

    #[test]
    fn public_document_requires_active_scope_and_publishability() {
        assert!(document_is_public(true, true, true, PUBLISH, None));
        assert!(document_is_public(
            true,
            true,
            true,
            PROMOTIONAL,
            Some("include")
        ));
        assert!(!document_is_public(
            true,
            true,
            true,
            PUBLISH,
            Some("exclude")
        ));
        assert!(!document_is_public(true, true, true, PROMOTIONAL, None));
        assert!(!document_is_public(false, true, true, PUBLISH, None));
        assert!(!document_is_public(true, false, true, PUBLISH, None));
        assert!(!document_is_public(true, true, false, PUBLISH, None));
    }
}
