mod extract;
mod images;
mod layout;
mod links;
mod render;
mod site;
#[cfg(test)]
mod test_support;

#[derive(Debug)]
pub struct ExtractedText {
    pub full_text: String,
    pub html: String,
    pub markdown: String,
    pub first_page: String,
    pub page_count: usize,
}

pub use extract::{cache_fingerprint, extract_pdf};
#[cfg(test)]
pub use render::text_to_safe_html;
pub use render::{html_to_markdown, normalize_article_heading_html, normalize_text};
pub use site::classify_promotion;
pub use site::filename_display_title;
pub use site::snmi::remove_snmi_publication_timestamp;
pub use site::sponsr::repair_sponsr_title_from_filename;
