use super::images::is_safe_inline_jpeg_image_markup;
use super::layout::{
    PositionedImage, StyledLine, StyledRun, append_runs, body_right_edge, body_text_size,
    hyphenated_line_continuation, is_heading_candidate, is_opening_title_candidate,
    large_gap_starts_paragraph, lowercase_prose_continuation_shape, merge_wrapped_title_lines,
    page_boundary_continues, page_boundary_quote_continues, push_line_separator,
};
use super::site::filename_display_title;
use super::site::snmi::is_snmi_filename;

pub(super) const LITERAL_MARKDOWN_DISCLAIMER: &str = "**это не инвестиционные рекомендации**";

pub fn normalize_article_heading_html(html: &str, filename: &str) -> String {
    let first_heading = (1..=6)
        .filter_map(|level| {
            let opening = format!("<h{level}>");
            let closing = format!("</h{level}>");
            let start = html.find(&opening)?;
            let content_start = start + opening.len();
            let end = content_start + html[content_start..].find(&closing)? + closing.len();
            Some((start, content_start, end, level))
        })
        .min_by_key(|(start, _, _, _)| *start);
    let first_title = first_heading.filter(|(_, _, _, level)| *level <= 2);
    let (title, body, title_level) = if let Some((start, content_start, end, level)) = first_title {
        (
            format!(
                "<h2>{}</h2>",
                &html[content_start..end - format!("</h{level}>").len()]
            ),
            format!("{}{}", &html[..start], &html[end..]),
            level,
        )
    } else if is_snmi_filename(filename) {
        // The filename date remains the RSS item title, but it is metadata,
        // not an article heading when extraction did not find a title.
        if let Some((start, content_start, end, 3)) = first_heading {
            // Removing the leading timestamp heading can leave the article's
            // extracted title at h3. Promote it so published documents still
            // begin with their article title at the top heading level.
            (
                format!("<h2>{}</h2>", &html[content_start..end - "</h3>".len()]),
                format!("{}{}", &html[..start], &html[end..]),
                3,
            )
        } else {
            (String::new(), html.to_owned(), 2)
        }
    } else {
        let title = filename_display_title(filename);
        let title = if title.is_empty() {
            "Document"
        } else {
            title.as_str()
        };
        (
            format!("<h2>{}</h2>", escape_html(title)),
            html.to_owned(),
            1,
        )
    };

    let body = normalize_secondary_heading_levels(body.trim_matches('\n'), 2i8 - title_level as i8);
    let body = if is_snmi_filename(filename) {
        promote_standalone_bold_section_paragraphs(&body)
    } else {
        body
    };
    if title.is_empty() {
        body
    } else if body.is_empty() {
        title
    } else {
        format!("{title}\n{body}")
    }
}

pub(super) fn promote_standalone_bold_section_paragraphs(html: &str) -> String {
    html.lines()
        .map(|line| {
            let trimmed = line.trim();
            let (open, close, bold_open, bold_close) =
                if trimmed.starts_with("<p><b>") && trimmed.ends_with("</b></p>") {
                    ("<p><b>", "</b></p>", "<b>", "</b>")
                } else if trimmed.starts_with("<p><strong>") && trimmed.ends_with("</strong></p>") {
                    ("<p><strong>", "</strong></p>", "<strong>", "</strong>")
                } else {
                    return line.to_owned();
                };
            let content = &trimmed[open.len()..trimmed.len() - close.len()];
            let stripped_text = strip_html_tags(content);
            let text = stripped_text.trim();
            let is_section_label = text.chars().count() <= 100
                && !text.chars().last().is_some_and(|ch| ".!?;:".contains(ch));
            if is_section_label {
                format!("<h3>{bold_open}{content}{bold_close}</h3>")
            } else {
                line.to_owned()
            }
        })
        .collect::<Vec<_>>()
        .join("\n")
}

pub(super) fn normalize_secondary_heading_levels(html: &str, level_offset: i8) -> String {
    let mut output = String::with_capacity(html.len());
    let mut cursor = 0;
    let mut previous_level = 2u8;
    let mut open_level = None::<u8>;

    while let Some((start, end, source_level, closing)) = next_heading_tag(html, cursor) {
        output.push_str(&html[cursor..start]);
        let replacement = if closing {
            open_level.take().unwrap_or(source_level)
        } else {
            let desired_level = (source_level as i8 + level_offset).clamp(3, 6) as u8;
            let normalized_level = desired_level.min(previous_level.saturating_add(1)).max(3);
            previous_level = normalized_level;
            open_level = Some(normalized_level);
            normalized_level
        };
        if replacement <= 3 {
            if closing {
                output.push_str(&format!("</h{replacement}>"));
            } else {
                output.push_str(&format!("<h{replacement}>"));
            }
        } else if closing {
            output.push_str("</b></p>");
        } else {
            output.push_str("<p><b>");
        }
        cursor = end;
    }

    output.push_str(&html[cursor..]);
    output
}

pub(super) fn next_heading_tag(html: &str, cursor: usize) -> Option<(usize, usize, u8, bool)> {
    (1..=6)
        .flat_map(|level| {
            [
                (format!("<h{level}>"), level, false),
                (format!("</h{level}>"), level, true),
            ]
        })
        .filter_map(|(tag, level, closing)| {
            html[cursor..].find(&tag).map(|relative| {
                (
                    cursor + relative,
                    cursor + relative + tag.len(),
                    level,
                    closing,
                )
            })
        })
        .min_by_key(|(start, _, _, _)| *start)
}

pub fn html_to_markdown(html: &str) -> String {
    let mut blocks = Vec::new();
    let mut quote_blocks = Vec::new();
    let mut in_quote = false;

    for raw_line in html.lines() {
        let mut line = raw_line.trim();
        if let Some(inner) = line.strip_prefix("<blockquote>") {
            in_quote = true;
            line = inner;
        }
        let closes_quote = in_quote && line.ends_with("</blockquote>");
        if closes_quote {
            line = line.strip_suffix("</blockquote>").unwrap_or(line);
        }
        let rendered = html_block_to_markdown(line);
        if !rendered.is_empty() {
            if in_quote {
                quote_blocks.push(rendered);
            } else {
                blocks.push(rendered);
            }
        }
        if closes_quote {
            if !quote_blocks.is_empty() {
                blocks.push(format!("> {}", quote_blocks.join("\n>\n> ")));
                quote_blocks.clear();
            }
            in_quote = false;
        }
    }

    if !quote_blocks.is_empty() {
        blocks.push(format!("> {}", quote_blocks.join("\n>\n> ")));
    }
    blocks.join("\n\n")
}

pub(super) fn html_block_to_markdown(block: &str) -> String {
    for (tag, prefix) in [("h1", "## "), ("h2", "## "), ("h3", "### "), ("p", "")] {
        let open = format!("<{tag}>");
        let close = format!("</{tag}>");
        if let Some(content) = block
            .strip_prefix(&open)
            .and_then(|content| content.strip_suffix(&close))
        {
            return format!("{prefix}{}", html_inline_to_markdown(content));
        }
    }
    html_inline_to_markdown(block)
}

pub(super) fn html_inline_to_markdown(input: &str) -> String {
    let mut output = String::new();
    let mut cursor = 0;
    while cursor < input.len() {
        let remaining = &input[cursor..];
        if remaining.starts_with("<img ")
            && let Some(tag_end) = remaining.find('>')
        {
            let tag_end = tag_end + 1;
            let tag = &remaining[..tag_end];
            if is_safe_inline_jpeg_image_markup(tag) {
                output.push_str(tag);
                cursor += tag_end;
                continue;
            }
        }
        let (token, replacement, is_formatting) = if remaining.starts_with("<strong>") {
            ("<strong>", Some("**"), true)
        } else if remaining.starts_with("</strong>") {
            ("</strong>", Some("**"), true)
        } else if remaining.starts_with("<b>") {
            ("<b>", Some("**"), true)
        } else if remaining.starts_with("</b>") {
            ("</b>", Some("**"), true)
        } else if remaining.starts_with("<em>") {
            ("<em>", Some("_"), true)
        } else if remaining.starts_with("</em>") {
            ("</em>", Some("_"), true)
        } else if remaining.starts_with("&amp;") {
            ("&amp;", Some("&"), false)
        } else if remaining.starts_with("&lt;") {
            ("&lt;", Some("<"), false)
        } else if remaining.starts_with("&gt;") {
            ("&gt;", Some(">"), false)
        } else {
            let Some(ch) = remaining.chars().next() else {
                break;
            };
            push_markdown_text(&mut output, ch);
            cursor += ch.len_utf8();
            continue;
        };
        if let Some(replacement) = replacement {
            if is_formatting {
                output.push_str(replacement);
            } else {
                for ch in replacement.chars() {
                    push_markdown_text(&mut output, ch);
                }
            }
        }
        cursor += token.len();
    }
    output
}

pub(super) fn push_markdown_text(output: &mut String, ch: char) {
    if matches!(ch, '\\' | '*' | '_' | '`' | '[' | ']' | '<' | '>' | '|') {
        output.push('\\');
    }
    output.push(ch);
}

pub(super) fn strip_html_tags(text: &str) -> String {
    let mut inside_tag = false;
    text.chars()
        .filter(|ch| match *ch {
            '<' => {
                inside_tag = true;
                false
            }
            '>' => {
                inside_tag = false;
                false
            }
            _ if inside_tag => false,
            _ => true,
        })
        .collect::<String>()
        .trim()
        .to_owned()
}

pub(super) fn normalize_title_for_comparison(text: &str) -> String {
    text.split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .replace("и\u{0306}", "й")
        .replace("И\u{0306}", "Й")
}

#[cfg(test)]
pub(super) fn is_xml_10_char(ch: char) -> bool {
    matches!(ch, '\u{9}' | '\u{a}' | '\u{d}')
        || ('\u{20}'..='\u{d7ff}').contains(&ch)
        || ('\u{e000}'..='\u{fffd}').contains(&ch)
        || ('\u{10000}'..='\u{10ffff}').contains(&ch)
}

pub fn normalize_text(input: &str) -> String {
    let clean = input
        .replace(['\0', '\u{fffd}'], "")
        .replace("\r\n", "\n")
        .replace('\r', "\n");
    let mut paragraphs = Vec::new();
    let mut current = Vec::new();
    for line in clean.lines() {
        let line = line.split_whitespace().collect::<Vec<_>>().join(" ");
        if line.is_empty() {
            if !current.is_empty() {
                paragraphs.push(current.join(" "));
                current.clear();
            }
        } else {
            current.push(line);
        }
    }
    if !current.is_empty() {
        paragraphs.push(current.join(" "));
    }
    paragraphs.join("\n\n")
}

#[cfg(test)]
pub fn text_to_safe_html(text: &str) -> String {
    text.split("\n\n")
        .map(str::trim)
        .filter(|paragraph| !paragraph.is_empty())
        .map(|paragraph| format!("<p>{}</p>", escape_html(paragraph)))
        .collect::<Vec<_>>()
        .join("\n")
}

pub(super) fn escape_html(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
}

pub(super) fn styled_runs_html(runs: &[StyledRun]) -> String {
    let mut coalesced = Vec::new();
    let mut index = 0;
    while index < runs.len() {
        let run = &runs[index];
        if run.text.chars().all(char::is_whitespace)
            && !coalesced.is_empty()
            && index + 1 < runs.len()
            && coalesced.last().is_some_and(|last: &StyledRun| {
                last.bold == runs[index + 1].bold && last.italic == runs[index + 1].italic
            })
        {
            if let Some(previous) = coalesced.last_mut() {
                previous.text.push_str(&run.text);
                previous.text.push_str(&runs[index + 1].text);
                index += 2;
            } else {
                append_runs(&mut coalesced, std::slice::from_ref(run));
                index += 1;
            }
            continue;
        }
        append_runs(&mut coalesced, std::slice::from_ref(run));
        index += 1;
    }

    let mut html = String::new();
    let mut open_tags: Vec<&str> = Vec::new();
    for run in &coalesced {
        // Keep italic as the outer element so bold phrases inside an italic
        // passage do not split the passage into repeated <em> elements.
        let mut tags = Vec::new();
        if run.italic {
            tags.push("em");
        }
        if run.bold {
            tags.push("strong");
        }

        let shared = open_tags
            .iter()
            .zip(&tags)
            .take_while(|(open, wanted)| open == wanted)
            .count();
        for tag in open_tags[shared..].iter().rev() {
            html.push_str(&format!("</{tag}>"));
        }
        for tag in &tags[shared..] {
            html.push_str(&format!("<{tag}>"));
        }
        open_tags = tags;
        html.push_str(&escape_html(&run.text));
    }
    for tag in open_tags.iter().rev() {
        html.push_str(&format!("</{tag}>"));
    }
    html
}

#[cfg(test)]
pub(super) fn lines_to_html(pages: &[Vec<StyledLine>]) -> String {
    let page_images = vec![Vec::new(); pages.len()];
    lines_and_images_to_html(pages, &page_images)
}

pub(super) fn lines_and_images_to_html(
    pages: &[Vec<StyledLine>],
    page_images: &[Vec<PositionedImage>],
) -> String {
    let mut grouped_pages = pages.to_vec();
    merge_wrapped_title_lines(&mut grouped_pages);
    let pages = grouped_pages.as_slice();
    let all_lines = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .collect::<Vec<_>>();
    if all_lines.is_empty() {
        return String::new();
    }

    let body_size = body_text_size(pages);
    let body_right = body_right_edge(pages, body_size);
    let headings = HeadingInfo::new(&all_lines, body_size);
    let mut builder = PageBlockBuilder::default();
    for (index, page) in pages.iter().enumerate() {
        builder.process_page(
            page,
            page_images.get(index).map(Vec::as_slice).unwrap_or(&[]),
            body_size,
            body_right,
            &headings,
        );
    }
    builder.flush_paragraph();
    render_document_blocks(&builder.blocks)
}

pub(super) type HtmlBlock = (String, Vec<StyledRun>, bool);

pub(super) struct HeadingInfo {
    candidates: Vec<usize>,
    sizes: Vec<f32>,
    title: Option<usize>,
}

impl HeadingInfo {
    fn new(lines: &[&StyledLine], body_size: f32) -> Self {
        let candidates = lines
            .iter()
            .enumerate()
            .filter(|(index, line)| {
                let continues_prose = index
                    .checked_sub(1)
                    .and_then(|previous| lines.get(previous))
                    .is_some_and(|previous| {
                        !is_heading_candidate(previous, body_size)
                            && lowercase_prose_continuation_shape(previous, line)
                    });
                !is_literal_markdown_disclaimer(line)
                    && !continues_prose
                    && (is_heading_candidate(line, body_size)
                        || is_opening_title_candidate(line, body_size, *index))
            })
            .map(|(index, _)| index)
            .collect::<Vec<_>>();
        let title = candidates.first().copied();
        let mut sizes = candidates
            .iter()
            .filter(|index| Some(**index) != title)
            .map(|index| lines[*index].size)
            .collect::<Vec<_>>();
        sizes.sort_by(|a, b| b.total_cmp(a));
        sizes.dedup_by(|a, b| (*a - *b).abs() < 0.5);
        Self {
            candidates,
            sizes,
            title,
        }
    }

    fn tag(&self, index: usize, line: &StyledLine) -> Option<&'static str> {
        if self.title == Some(index) {
            return Some("h2");
        }
        if !self.candidates.contains(&index) {
            return None;
        }
        match self
            .sizes
            .iter()
            .position(|size| (line.size - *size).abs() < 0.5)
        {
            Some(0) => Some("h3"),
            _ => Some("b"),
        }
    }
}

#[derive(Default)]
pub(super) struct PageBlockBuilder {
    blocks: Vec<HtmlBlock>,
    paragraph: Vec<StyledRun>,
    paragraph_quote: bool,
    quote_left: Option<f32>,
    global_index: usize,
    previous_page_last: Option<StyledLine>,
}

impl PageBlockBuilder {
    fn flush_paragraph(&mut self) {
        if !self.paragraph.is_empty() {
            self.blocks.push((
                "p".to_owned(),
                std::mem::take(&mut self.paragraph),
                self.paragraph_quote,
            ));
        }
    }

    fn push_image(&mut self, image: &PositionedImage) {
        self.blocks.push((
            "img".to_owned(),
            vec![StyledRun {
                text: image.html.clone(),
                bold: false,
                italic: false,
            }],
            image.quote_member || self.quote_left.is_some(),
        ));
    }

    fn process_page(
        &mut self,
        page: &[StyledLine],
        page_images: &[PositionedImage],
        body_size: f32,
        body_right: Option<f32>,
        headings: &HeadingInfo,
    ) {
        let mut images = page_images.to_vec();
        images.sort_by(|left, right| compare_image_y(left.y, right.y));
        let lines = page
            .iter()
            .filter(|line| !line.text().trim().is_empty())
            .collect::<Vec<_>>();
        let Some(first) = lines.first() else {
            self.flush_paragraph();
            for image in &images {
                self.push_image(image);
            }
            self.previous_page_last = None;
            return;
        };
        let base_left = lines
            .iter()
            .map(|line| line.left)
            .min_by(f32::total_cmp)
            .unwrap_or(0.0);
        let quote_continues = first.left >= base_left + 5.0
            && self.previous_page_last.as_ref().is_some_and(|previous| {
                page_boundary_quote_continues(previous, first, body_size, body_right)
            });
        let continues = quote_continues
            || self.previous_page_last.as_ref().is_some_and(|previous| {
                page_boundary_continues(previous, first, body_size, body_right)
            });
        if quote_continues && !self.paragraph.is_empty() {
            self.paragraph_quote = true;
        }
        if !continues {
            self.flush_paragraph();
        }
        self.process_page_lines(&lines, &images, base_left, continues, headings);
        self.previous_page_last = lines.last().map(|line| (*line).clone());
    }

    fn process_page_lines(
        &mut self,
        lines: &[&StyledLine],
        images: &[PositionedImage],
        base_left: f32,
        continues: bool,
        headings: &HeadingInfo,
    ) {
        let mut next_image = 0;
        let mut previous_line = None;
        for (position, line) in lines.iter().enumerate() {
            while images
                .get(next_image)
                .and_then(|image| image.y)
                .is_some_and(|y| y >= line.y)
            {
                self.flush_paragraph();
                self.push_image(&images[next_image]);
                next_image += 1;
            }
            self.process_line(
                line,
                position == 0 && continues,
                base_left,
                headings,
                previous_line,
            );
            previous_line = Some(*line);
        }
        while next_image < images.len() {
            self.flush_paragraph();
            self.push_image(&images[next_image]);
            next_image += 1;
        }
    }

    fn process_line(
        &mut self,
        line: &StyledLine,
        continues_quote: bool,
        base_left: f32,
        headings: &HeadingInfo,
        previous: Option<&StyledLine>,
    ) {
        if line.left >= base_left + 5.0 {
            self.quote_left = Some(line.left);
        } else if !continues_quote && self.quote_left.is_some_and(|left| line.left < left - 2.0) {
            self.quote_left = None;
        }
        let in_quote = line.quote_member || self.quote_left.is_some();
        let index = self.global_index;
        self.global_index += 1;
        if is_literal_markdown_disclaimer(line) {
            self.flush_paragraph();
            let mut runs = line.runs.clone();
            for run in &mut runs {
                run.bold = true;
            }
            self.blocks.push(("p".to_owned(), runs, in_quote));
            return;
        }
        if let Some(tag) = headings.tag(index, line) {
            self.flush_paragraph();
            self.blocks
                .push((tag.to_owned(), line.runs.clone(), in_quote));
            return;
        }
        let hyphenated =
            previous.is_some_and(|prior| hyphenated_line_continuation(&prior.text(), &line.text()));
        let paragraph_break =
            previous.is_some_and(|prior| large_gap_starts_paragraph(prior, line)) && !hyphenated;
        if !self.paragraph.is_empty() && (paragraph_break || self.paragraph_quote != in_quote) {
            self.flush_paragraph();
        }
        if self.paragraph.is_empty() {
            self.paragraph_quote = in_quote;
        }
        push_line_separator(&mut self.paragraph, &line.runs);
        append_runs(&mut self.paragraph, &line.runs);
    }
}

pub(super) fn compare_image_y(left: Option<f32>, right: Option<f32>) -> std::cmp::Ordering {
    match (left, right) {
        (Some(left), Some(right)) => right.total_cmp(&left),
        (Some(_), None) => std::cmp::Ordering::Less,
        (None, Some(_)) => std::cmp::Ordering::Greater,
        (None, None) => std::cmp::Ordering::Equal,
    }
}

pub(super) fn render_document_blocks(blocks: &[HtmlBlock]) -> String {
    let mut output = Vec::new();
    let mut index = 0;
    while index < blocks.len() {
        let (tag, runs, in_quote) = &blocks[index];
        if tag == "img" {
            if let Some(image) = runs.first() {
                output.push(image.text.clone());
            }
            index += 1;
        } else if *in_quote {
            output.push(render_quote_blocks(blocks, &mut index));
        } else {
            output.push(render_heading_or_block(tag, runs));
            index += 1;
        }
    }
    output.join("\n")
}

pub(super) fn render_quote_blocks(blocks: &[HtmlBlock], index: &mut usize) -> String {
    let mut quote = Vec::new();
    while *index < blocks.len() && blocks[*index].2 {
        let (tag, runs, _) = &blocks[*index];
        quote.push(if tag == "img" {
            runs.first()
                .map(|image| image.text.clone())
                .unwrap_or_default()
        } else {
            render_heading_or_block(tag, runs)
        });
        *index += 1;
    }
    format!("<blockquote>{}</blockquote>", quote.join("\n"))
}

pub(super) fn render_heading_or_block(tag: &str, runs: &[StyledRun]) -> String {
    if tag == "b" {
        let body_runs = runs
            .iter()
            .cloned()
            .map(|mut run| {
                run.bold = false;
                run
            })
            .collect::<Vec<_>>();
        format!("<p><b>{}</b></p>", styled_runs_html(&body_runs))
    } else {
        format!("<{tag}>{}</{tag}>", styled_runs_html(runs))
    }
}

pub(super) fn is_literal_markdown_disclaimer(line: &StyledLine) -> bool {
    line.text().trim() == LITERAL_MARKDOWN_DISCLAIMER
}

#[cfg(test)]
#[allow(unused_imports)]
mod tests {
    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::extract::*;
    use crate::pdf::images::*;
    use crate::pdf::layout::*;
    use crate::pdf::site::crimsonanalytics::*;
    use crate::pdf::site::newsdesk::*;
    use crate::pdf::site::skladchik::*;
    use crate::pdf::site::snmi::*;
    use crate::pdf::site::sponsr::*;
    use crate::pdf::site::*;
    use crate::pdf::test_support::*;
    use base64::{Engine as _, engine::general_purpose::STANDARD};
    use pdf_oxide::extractors::{ColorSpace, ImageData, PdfImage, PixelFormat};
    use pdf_oxide::geometry::Rect;
    use pdf_oxide::layout::{FontWeight, TextChar, TextLine, Word};
    use rand::{Rng, RngCore, SeedableRng, rngs::StdRng};
    use spellbook::Dictionary;

    #[test]
    fn positions_images_between_page_text_lines_by_vertical_bounds() {
        let mut earlier = line("Earlier", 12.0);
        earlier.y = 200.0;
        let mut later = line("Later", 12.0);
        later.y = 100.0;
        let pages = vec![vec![earlier, later]];
        let html = lines_and_images_to_html(
            &pages,
            &[vec![PositionedImage {
                y: Some(150.0),
                html: "<img src=\"data:image/jpeg;base64,between\" alt=\"\">".into(),

                quote_member: false,
            }]],
        );
        assert!(
            html.find("Earlier").unwrap() < html.find("between").unwrap()
                && html.find("between").unwrap() < html.find("Later").unwrap(),
            "{html}"
        );
    }

    #[test]
    fn keeps_positioned_image_inside_one_blockquote() {
        let mut body = line("Ordinary text before the quote.", 12.0);
        body.y = 400.0;
        let mut quote_start = line("Quoted text before the figure,", 12.0);
        quote_start.left = 60.0;
        quote_start.y = 300.0;
        let mut quote_end = line("and quoted text after it.", 12.0);
        quote_end.left = 60.0;
        quote_end.y = 100.0;
        let html = lines_and_images_to_html(
            &[vec![body, quote_start, quote_end]],
            &[vec![PositionedImage {
                y: Some(200.0),
                html: "<img src=\"data:image/jpeg;base64,quoted\" alt=\"\">".into(),

                quote_member: false,
            }]],
        );

        assert!(
            html.contains(
                "<blockquote><p>Quoted text before the figure,</p>\n<img src=\"data:image/jpeg;base64,quoted\" alt=\"\">\n<p>and quoted text after it.</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.find("Ordinary text before").unwrap() < html.find("<blockquote>").unwrap());
    }

    #[test]
    fn positions_images_without_bounds_after_their_page_text() {
        let pages = vec![vec![line("Page text", 12.0)]];
        let html = lines_and_images_to_html(
            &pages,
            &[vec![PositionedImage {
                y: None,
                html: "<img src=\"data:image/jpeg;base64,unpositioned\" alt=\"\">".into(),

                quote_member: false,
            }]],
        );
        assert!(
            html.find("Page text").unwrap() < html.find("unpositioned").unwrap(),
            "{html}"
        );
    }

    #[test]
    fn markdown_preserves_safe_inline_images_in_article_order() {
        let data_uri = format!("data:image/jpeg;base64,{}", STANDARD.encode([1, 2, 3]));
        let image = inline_jpeg_image_html(&data_uri, 3, 2).unwrap();
        let markdown = html_to_markdown(&format!("<p>Before</p>\n{image}\n<p>After</p>"));
        assert!(markdown.find("Before").unwrap() < markdown.find(&image).unwrap());
        assert!(markdown.find(&image).unwrap() < markdown.find("After").unwrap());

        let unsafe_markdown = html_to_markdown(
            "<p>Before</p>\n<img src=\"https://example.test/image.jpg\">\n<p>After</p>",
        );
        assert!(unsafe_markdown.contains("\\<img src=\"https://"));
        assert!(unsafe_markdown.contains("Before") && unsafe_markdown.contains("After"));
    }

    #[test]
    fn joins_wrapped_lines_inside_a_paragraph() {
        let input = "Четверг, ув. друзья, и самое время вступить на офигенно скользкий лёд и\nпройтись под его весёлый хруст по настоящему и будущему великой\nстраны.";
        assert_eq!(
            normalize_text(input),
            "Четверг, ув. друзья, и самое время вступить на офигенно скользкий лёд и пройтись под его весёлый хруст по настоящему и будущему великой страны."
        );
    }

    #[test]
    fn preserves_paragraph_heading_and_list_boundaries() {
        let input =
            "Heading\n\nFirst paragraph wraps\nover two lines.\n\n- First item\n\n- Second item";
        assert_eq!(
            normalize_text(input),
            "Heading\n\nFirst paragraph wraps over two lines.\n\n- First item\n\n- Second item"
        );
    }

    #[test]
    fn safe_html_uses_reflowed_paragraphs_and_keeps_escaping() {
        let normalized =
            normalize_text("First <span> wraps\nline & continues.\n\nSecond paragraph.");
        assert_eq!(
            text_to_safe_html(&normalized),
            "<p>First &lt;span&gt; wraps line &amp; continues.</p>\n<p>Second paragraph.</p>"
        );
    }

    #[test]
    fn rejects_xml_1_0_forbidden_control_characters() {
        assert!(!is_xml_10_char('\u{2}'));
        assert!(is_xml_10_char('\t'));
        assert!(is_xml_10_char('ё'));
        assert!(is_xml_10_char('𐀀'));
    }

    #[test]
    fn generated_text_keeps_normalization_and_safe_html_invariants() {
        let mut rng = StdRng::seed_from_u64(0x004b_5041_5045_5253);
        for _ in 0..512 {
            let mut bytes = vec![0; rng.gen_range(0..512)];
            rng.fill_bytes(&mut bytes);
            let raw = String::from_utf8_lossy(&bytes);
            let normalized = normalize_text(&raw);

            assert_eq!(normalize_text(&normalized), normalized);
            assert!(!normalized.contains('\0'));
            assert!(!normalized.contains('\u{fffd}'));

            let html = text_to_safe_html(&normalized);
            for fragment in html.split('<').skip(1) {
                let (tag, _) = fragment.split_once('>').expect("well-formed generated tag");
                assert!(matches!(tag, "p" | "/p"), "unexpected tag <{tag}>");
            }
            assert!(!html.contains("<script"));
            assert!(!html.contains("<img"));
            assert!(matches!(
                classify_promotion(&raw, &normalized),
                "publish" | "promotional"
            ));
        }
    }

    #[test]
    fn preserves_unmatched_asterisks_as_ordinary_text() {
        assert_eq!(
            lines_to_html(&[vec![line("An unmatched ** marker remains literal.", 12.0)]]),
            "<p>An unmatched ** marker remains literal.</p>"
        );
    }

    #[test]
    fn markdown_renderer_preserves_semantic_blocks_and_escapes_source_markup() {
        assert_eq!(
            html_to_markdown(
                "<h1>Title &amp; intro</h1>\n<h2><strong>Section</strong></h2>\n<p><em>Soft</em> and **literal** &lt;script&gt;</p>\n<blockquote><p>Notice one</p>\n<p><strong>Notice two</strong></p></blockquote>"
            ),
            "## Title & intro\n\n## **Section**\n\n_Soft_ and \\*\\*literal\\*\\* \\<script\\>\n\n> Notice one\n>\n> **Notice two**"
        );
    }

    #[test]
    fn markdown_renderer_converts_bold_heading_paragraphs() {
        assert_eq!(
            html_to_markdown("<h2>Title</h2>\n<p><b>Deeper section</b></p>"),
            "## Title\n\n**Deeper section**"
        );
    }

    #[test]
    fn normalizes_article_headings_to_one_title_and_a_valid_hierarchy() {
        let html =
            "<p>Lead</p>\n<h1>Article title</h1>\n<h1>Section title</h1>\n<h3>Nested section</h3>";
        let normalized = normalize_article_heading_html(html, "filename.pdf");
        assert_eq!(
            normalized,
            "<h2>Article title</h2>\n<p>Lead</p>\n\n<h3>Section title</h3>\n<p><b>Nested section</b></p>"
        );
        assert_eq!(normalized.matches("<h1>").count(), 0);
        assert_eq!(normalized.matches("<h4>").count(), 0);
    }

    #[test]
    fn uses_filename_title_when_article_has_no_h1_and_repairs_heading_skips() {
        let normalized = normalize_article_heading_html(
            "<h3>Section</h3>\n<h2>Another section</h2>",
            "reference.pdf",
        );
        assert_eq!(
            normalized,
            "<h2>reference</h2>\n<h3>Section</h3>\n<h3>Another section</h3>"
        );
        assert_eq!(normalized.matches("<h1>").count(), 0);
    }

    #[test]
    fn normalizes_current_heading_levels_and_boldifies_deeper_headings() {
        let normalized = normalize_article_heading_html(
            "<h2>Article title</h2>\n<h3>Section</h3>\n<h4>Subsection</h4>",
            "article.pdf",
        );
        assert_eq!(
            normalized,
            "<h2>Article title</h2>\n<h3>Section</h3>\n<p><b>Subsection</b></p>"
        );
        assert!(!normalized.contains("<h1>"));
        assert!(!normalized.contains("<h4>"));
    }

    #[test]
    fn preserves_bold_word_metadata_through_html_rendering() {
        let make_word = |text: &str, left: f32, weight: FontWeight| {
            let chars = text
                .chars()
                .enumerate()
                .map(|(index, ch)| {
                    let mut text_char = TextChar::simple(
                        ch,
                        Rect::new(left + index as f32 * 6.0, 20.0, 6.0, 12.0),
                        "Fixture".into(),
                        12.0,
                    );
                    text_char.font_weight = weight;
                    text_char
                })
                .collect();
            Word::from_chars(chars)
        };
        let words = vec![
            make_word("Слово", 0.0, FontWeight::Normal),
            make_word("важно", 42.0, FontWeight::Bold),
            make_word("здесь.", 84.0, FontWeight::Normal),
        ];
        let lines = text_lines_to_styled_lines(vec![TextLine::new(words)]);
        assert_eq!(lines[0].runs[1].text, " ");
        assert!(!lines[0].runs[1].bold);
        assert_eq!(lines[0].runs[2].text, "важно");
        assert!(lines[0].runs[2].bold);

        let html = lines_to_html(&[lines]);
        assert_eq!(html, "<p>Слово <strong>важно</strong> здесь.</p>");
    }

    #[test]
    fn renders_bold_italic_combined_and_unstyled_runs_safely() {
        let mut runs = Vec::new();
        push_styled_char(&mut runs, '<', true, false);
        let runs = vec![
            runs.pop()
                .map(|mut run| {
                    run.text.push_str("bold>");
                    run
                })
                .unwrap(),
            StyledRun {
                text: "italic".into(),
                bold: false,
                italic: true,
            },
            StyledRun {
                text: "both".into(),
                bold: true,
                italic: true,
            },
            StyledRun {
                text: "plain & safe".into(),
                bold: false,
                italic: false,
            },
        ];
        assert_eq!(
            styled_runs_html(&runs),
            "<strong>&lt;bold&gt;</strong><em>italic<strong>both</strong></em>plain &amp; safe"
        );
    }

    #[test]
    fn merges_same_style_runs_across_whitespace_only_run() {
        let runs = vec![
            StyledRun {
                text: "06.11.2026".into(),
                bold: true,
                italic: false,
            },
            StyledRun {
                text: " ".into(),
                bold: false,
                italic: false,
            },
            StyledRun {
                text: "12:12".into(),
                bold: true,
                italic: false,
            },
        ];
        assert_eq!(styled_runs_html(&runs), "<strong>06.11.2026 12:12</strong>");
    }

    #[test]
    fn merges_italic_runs_around_nested_bold_and_keeps_paragraph_breaks() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Attribution text".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "«Техас — крупнейший ".into(),
                    bold: false,
                    italic: true,
                }],
                size: 12.0,
                gap_before: 32.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![
                    StyledRun {
                        text: "красный".into(),
                        bold: true,
                        italic: true,
                    },
                    StyledRun {
                        text: " штат в стране.".into(),
                        bold: false,
                        italic: true,
                    },
                ],
                size: 12.0,
                gap_before: 16.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Демократ Джеймс Таларико".into(),
                    bold: false,
                    italic: true,
                }],
                size: 12.0,
                gap_before: 32.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        assert_eq!(
            lines_to_html(&[page]),
            "<p>Attribution text</p>\n<p><em>«Техас — крупнейший <strong>красный</strong> штат в стране.</em></p>\n<p><em>Демократ Джеймс Таларико</em></p>"
        );
    }

    #[test]
    fn wrapped_document_title_is_one_h2() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Ядерный Ливан. Путеводитель по".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "выборам и будущему США".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 27.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Сегодня для нас нет ничего актуальней сдвигов.".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 40.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert!(
            html.starts_with(
                "<h2><strong>Ядерный Ливан. Путеводитель по выборам и будущему США</strong></h2>"
            ),
            "{html}"
        );
        assert!(!html.contains("<h2><strong>выборам"), "{html}");
        assert!(
            html.contains("<p>Сегодня для нас нет ничего актуальней сдвигов.</p>"),
            "{html}"
        );
    }

    #[test]
    fn opening_title_merges_bold_continuation_and_keeps_lead_separate() {
        let mut bold_title_line = line("Трамп", 36.0);
        bold_title_line.runs[0].bold = true;
        bold_title_line.gap_before = 44.0;
        let mut lead = line("Сегодня для нас нет ничего актуальней судеб.", 23.0);
        lead.gap_before = 62.0;
        let html = lines_to_html(&[vec![
            line("Рухнувшие империи объясняют, зачем нужен", 36.0),
            bold_title_line,
            lead,
        ]]);

        assert_eq!(
            html,
            "<h2>Рухнувшие империи объясняют, зачем нужен <strong>Трамп</strong></h2>\n<p>Сегодня для нас нет ничего актуальней судеб.</p>"
        );
    }

    #[test]
    fn opening_title_does_not_merge_bold_block_after_large_gap() {
        let mut separate_block = line("Трамп", 36.0);
        separate_block.runs[0].bold = true;
        separate_block.gap_before = 70.0;
        let html = lines_to_html(&[vec![
            line("Рухнувшие империи объясняют, зачем нужен", 36.0),
            separate_block,
            line("Сегодня для нас нет ничего актуальней судеб.", 23.0),
            line(
                "Прекрасное утро, ув. друзья, чтобы спокойно порассуждать.",
                23.0,
            ),
        ]]);

        assert!(
            html.starts_with("<h2>Рухнувшие империи объясняют, зачем нужен</h2>"),
            "{html}"
        );
        assert!(html.contains("<h3><strong>Трамп</strong></h3>"), "{html}");
        assert!(
            html.contains("<p>Сегодня для нас нет ничего актуальней судеб."),
            "{html}"
        );
    }

    #[test]
    fn wrapped_bracketed_title_merges_across_style_changes_but_stops_before_disclaimer() {
        let title = "[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты";
        let mut first = line("[Новостной деск] Новый импичмент Трампу,", 22.0);
        first.runs[0].bold = true;
        let second = line(
            "дуализм позиции Путина, сколько и кому заплатили за «голову»",
            22.0,
        );
        let mut third = line(
            "Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники",
            22.0,
        );
        third.runs[0].italic = true;
        let fourth = line("гражданской войны внутри американской силовой элиты", 22.0);
        let mut disclaimer = line("**это не инвестиционные рекомендации**", 14.0);
        disclaimer.runs[0].bold = true;
        let lead = line("Сразу к делу, дорогие коллеги.", 12.0);
        let mut page = vec![first, second, third, fourth, disclaimer, lead];

        let html = lines_to_html(&[page.clone()]);
        assert_eq!(html.matches("<h2>").count(), 1, "{html}");
        assert!(!html.contains("<h1>"), "{html}");
        assert!(!html.contains("<h4>"), "{html}");
        let plain_html = strip_html_tags(&html);
        assert_eq!(plain_html.matches(title).count(), 1, "{html}");
        assert!(
            html.contains("<p><strong>**это не инвестиционные рекомендации**</strong></p>"),
            "{html}"
        );
        assert!(
            html.contains("<p>Сразу к делу, дорогие коллеги.</p>"),
            "{html}"
        );

        merge_wrapped_title_lines(std::slice::from_mut(&mut page));

        assert_eq!(page[0].text(), title);
        assert_eq!(page[1].text(), "**это не инвестиционные рекомендации**");
        assert_eq!(page[2].text(), "Сразу к делу, дорогие коллеги.");
    }

    #[test]
    fn wrapped_top_level_headline_is_one_h2() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "06.11.2026 12:12".into(),
                    bold: true,
                    italic: false,
                }],
                size: 14.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Дмитриев у Трампов, трудности у".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 35.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "танкеров, мегаполисы США у".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 26.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "социалистов".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 26.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "У Европы кризис жанра".into(),
                    bold: true,
                    italic: false,
                }],
                size: 16.0,
                gap_before: 40.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Body text".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 36.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert!(
            html.contains("<h2><strong>06.11.2026 12:12</strong></h2>"),
            "{html}"
        );
        assert!(html.contains("<h3><strong>Дмитриев у Трампов, трудности у танкеров, мегаполисы США у социалистов</strong></h3>"), "{html}");
        assert!(
            html.contains("<p><b>У Европы кризис жанра</b></p>"),
            "{html}"
        );
    }

    #[test]
    fn detects_heading_hierarchy_and_keeps_body_as_paragraphs() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Document title".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Section".into(),
                    bold: true,
                    italic: false,
                }],
                size: 16.0,
                gap_before: 16.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Body text".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 16.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert_eq!(
            html,
            "<h2><strong>Document title</strong></h2>\n<h3><strong>Section</strong></h3>\n<p>Body text</p>"
        );
        assert!(!html.contains("<h1>"), "{html}");
        assert!(!html.contains("<h4>"), "{html}");
    }

    #[test]
    fn prominent_prose_stays_a_paragraph_without_heading_typography() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Document title".into(),
                    bold: true,
                    italic: false,
                }],
                size: 24.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
            y: 0.0,

                quote_member: false,},
            line("Ordinary body text establishes the common font size.", 12.0),
            StyledLine {
                runs: vec![StyledRun {
                    text: "Здесь уместно вспомнить нашу собственную недавнюю историю, в ходе которой под занавес 90-х как бы из ниоткуда явился В. В. Путин, воспитанник специфической профессиональной школы.".into(),
                    bold: false,
                    italic: false,
                }],
                size: 14.0,
                gap_before: 36.0,
                left: 50.0,
                right: 250.0,
            y: 0.0,

                quote_member: false,},
            line("More ordinary body text follows the prominent paragraph.", 12.0),
        ];

        let html = lines_to_html(&[page]);
        assert!(
            html.starts_with("<h2><strong>Document title</strong></h2>"),
            "{html}"
        );
        assert!(
            html.contains("<p>Здесь уместно вспомнить нашу собственную недавнюю историю"),
            "{html}"
        );
        assert!(!html.contains("<h2>Здесь уместно вспомнить"), "{html}");
    }

    #[test]
    fn lowercase_continuation_is_not_promoted_to_a_bold_heading() {
        let previous = line(
            "Впрочем, главной новостью с международно-дипломатического фронта, за не имением лучших, нам представляется занятный призыв двух",
            12.0,
        );
        let continuation = line(
            "прокиевских европейских руководителей к Киеву. Согласно France24:",
            12.0,
        );
        let mut page = vec![line("Document title", 20.0)];
        page.extend([
            line("Common body size one", 10.0),
            line("Common body size two", 10.0),
            line("Common body size three", 10.0),
            previous.clone(),
            continuation.clone(),
        ]);

        let html = lines_to_html(&[page.clone()]);
        let joined = format!("{} {}", previous.text(), continuation.text());
        assert!(html.contains(&joined), "{html}");
        assert!(!html.contains("<h3>прокиевских"), "{html}");
        assert!(!html.contains("<p><b>прокиевских"), "{html}");
        assert!(!html.contains("<strong>прокиевских"), "{html}");

        let mut genuinely_bold = continuation.clone();
        genuinely_bold.runs[0].bold = true;
        let bold_html = lines_to_html(&[vec![
            line("Document title", 20.0),
            line("Common body size one", 10.0),
            line("Common body size two", 10.0),
            line("Common body size three", 10.0),
            previous.clone(),
            genuinely_bold,
        ]]);
        assert!(bold_html.contains("<strong>прокиевских"), "{bold_html}");
        assert!(!bold_html.contains("<p><b>прокиевских"), "{bold_html}");

        let plain_text = pages_to_text(&[page]);
        assert!(plain_text.contains(&joined), "{plain_text}");
        assert!(lowercase_prose_continuation(&previous, &continuation));

        let mut different_size = continuation.clone();
        different_size.size = 14.0;
        assert!(!lowercase_prose_continuation(&previous, &different_size));
        let mut different_alignment = continuation.clone();
        different_alignment.left = 60.0;
        assert!(!lowercase_prose_continuation(
            &previous,
            &different_alignment
        ));
        let mut different_italic_style = continuation;
        different_italic_style.runs[0].italic = true;
        assert!(!lowercase_prose_continuation(
            &previous,
            &different_italic_style
        ));
        let mut different_bold_style = line(
            "прокиевских европейских руководителей к Киеву. Согласно France24:",
            12.0,
        );
        different_bold_style.runs[0].bold = true;
        assert!(!lowercase_prose_continuation(
            &previous,
            &different_bold_style
        ));
    }

    #[test]
    fn lowercase_continuation_does_not_override_a_real_paragraph_boundary() {
        let previous = line("Завершённое предложение.", 12.0);
        let mut next = line("продолжение отдельной мысли.", 12.0);
        next.gap_before = 30.0;

        assert!(!lowercase_prose_continuation(&previous, &next));
        let html = lines_to_html(&[vec![previous, next]]);
        assert_eq!(
            html,
            "<p>Завершённое предложение.</p>\n<p>продолжение отдельной мысли.</p>"
        );
    }

    #[test]
    fn detects_nested_heading_levels() {
        let page = vec![
            StyledLine {
                runs: vec![StyledRun {
                    text: "Title".into(),
                    bold: true,
                    italic: false,
                }],
                size: 22.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Section".into(),
                    bold: true,
                    italic: false,
                }],
                size: 16.0,
                gap_before: 16.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Subsection".into(),
                    bold: true,
                    italic: false,
                }],
                size: 14.0,
                gap_before: 16.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Nested subsection".into(),
                    bold: false,
                    italic: true,
                }],
                size: 13.0,
                gap_before: 32.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
            StyledLine {
                runs: vec![StyledRun {
                    text: "Body".into(),
                    bold: false,
                    italic: false,
                }],
                size: 12.0,
                gap_before: 32.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            },
        ];
        let html = lines_to_html(&[page]);
        assert!(html.contains("<h2><strong>Title</strong></h2>"), "{html}");
        assert!(html.contains("<h3><strong>Section</strong></h3>"), "{html}");
        assert!(html.contains("<p><b>Subsection</b></p>"), "{html}");
        assert!(html_to_markdown(&html).contains("**Subsection**"));
        assert!(html.contains("<p><em>Nested subsection</em></p>"), "{html}");
        assert!(!html.contains("<h1>"), "{html}");
        assert!(!html.contains("<h4>"), "{html}");
        assert!(html.ends_with("<p>Body</p>"), "{html}");
    }
}
