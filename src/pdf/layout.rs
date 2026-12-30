use pdf_oxide::geometry::Rect;
use pdf_oxide::layout::{FontWeight, TextLine};
use spellbook::Dictionary;
use std::sync::OnceLock;

pub(super) const PROSE_ABBREVIATIONS: &[&str] = &["ув.", "т. д.", "т. п.", "т. е."];

pub(super) static RUSSIAN_DICTIONARY: OnceLock<Option<Dictionary>> = OnceLock::new();

pub(super) const RUSSIAN_AFFIXES: &str = include_str!("../../data/russian-hunspell/ru_RU.aff");
pub(super) const RUSSIAN_WORDS: &str = include_str!("../../data/russian-hunspell/ru_RU.dic");

#[derive(Clone, Debug)]
pub(super) struct StyledRun {
    pub(super) text: String,
    pub(super) bold: bool,
    pub(super) italic: bool,
}

#[derive(Clone, Debug)]
pub(super) struct StyledLine {
    pub(super) runs: Vec<StyledRun>,
    pub(super) size: f32,
    pub(super) gap_before: f32,
    pub(super) left: f32,
    pub(super) right: f32,
    pub(super) y: f32,
    pub(super) quote_member: bool,
}

#[derive(Clone, Debug)]
pub(super) struct PositionedImage {
    pub(super) y: Option<f32>,
    pub(super) html: String,
    pub(super) quote_member: bool,
}

impl StyledLine {
    pub(super) fn text(&self) -> String {
        self.runs.iter().map(|run| run.text.as_str()).collect()
    }
}

pub(super) fn is_orange_quote_rule(path: &pdf_oxide::elements::PathContent) -> bool {
    let bbox = path.rendered_bbox();
    let color = path.fill_color.or(path.stroke_color);
    bbox.width >= 1.0
        && bbox.width <= 5.0
        && bbox.height >= 12.0
        && bbox.height >= bbox.width * 3.0
        && color.is_some_and(|color| {
            color.r >= 0.9 && (0.45..=0.75).contains(&color.g) && (0.25..=0.65).contains(&color.b)
        })
}

pub(super) fn mark_lines_with_quote_rules(lines: &mut [StyledLine], rules: &[Rect]) {
    for line in lines {
        let line_top = line.y + line.size;
        line.quote_member = rules.iter().any(|rule| {
            line.left >= rule.x + rule.width - 1.0
                && line.y <= rule.y + rule.height
                && line_top >= rule.y
        });
    }
}

pub(super) fn rejoin_split_decimals(lines: &mut [TextLine], is_linked: impl Fn(Rect) -> bool) {
    for line in lines {
        let mut index = 0;
        let mut changed = false;
        while index + 1 < line.words.len() {
            if decimal_gap(&line.words, index)
                && !is_linked(line.words[index].bbox)
                && !is_linked(line.words[index + 1].bbox)
            {
                let mut right = line.words.remove(index + 1);
                let left = &mut line.words[index];
                let end = left.bbox.right();
                if let Some(last) = left.chars.last() {
                    let mut dot = last.clone();
                    dot.char = '.';
                    dot.synthetic = true;
                    dot.bbox.x = end;
                    dot.bbox.width = right.bbox.x - end;
                    left.chars.push(dot);
                    left.chars.append(&mut right.chars);
                }
                left.text.push('.');
                left.text.push_str(&right.text);
                if !left
                    .chars
                    .iter()
                    .map(|glyph| glyph.char)
                    .eq(left.text.chars())
                {
                    left.chars.clear();
                }
                left.bbox = left.bbox.union(&right.bbox);
                changed = true;
            }
            index += 1;
        }
        if changed {
            super::links::sync_line_text(line);
        }
    }
}

fn decimal_gap(words: &[pdf_oxide::layout::Word], index: usize) -> bool {
    let left = &words[index];
    let right = &words[index + 1];
    let size = left.avg_font_size;
    let other_size = right.avg_font_size;
    let gap = right.bbox.x - left.bbox.right();
    if left.text.is_empty()
        || !(1..=2).contains(&right.text.len())
        || !left
            .text
            .bytes()
            .chain(right.text.bytes())
            .all(|byte| byte.is_ascii_digit())
        || size.min(other_size) < size.max(other_size) * 0.85
        || !(gap > size * 0.4 && gap < size * 1.3)
    {
        return false;
    }

    let vertical = left.bbox.union(&right.bbox);
    let band = Rect::new(left.bbox.right(), vertical.y, gap, vertical.height);
    !words
        .iter()
        .enumerate()
        .any(|(i, word)| i != index && i != index + 1 && band.intersects(&word.bbox))
}

pub(super) fn text_lines_to_styled_lines(lines: Vec<TextLine>) -> Vec<StyledLine> {
    let mut styled = Vec::with_capacity(lines.len());
    let mut previous_top = None;
    let mut quote_stack = Vec::new();
    for line in lines {
        let mut runs: Vec<StyledRun> = Vec::new();
        let mut previous_right = 0.0;
        let mut previous_closed_quote = false;
        let mut size = 1.0_f32;
        let mut push_run = |text: &str, bbox: Rect, font_size: f32, bold: bool, italic: bool| {
            let text = text.trim();
            if text.is_empty() {
                return;
            }
            if let Some(previous) = runs.last()
                && (should_insert_word_space(
                    &previous.text,
                    text,
                    bbox.x - previous_right,
                    font_size,
                ) || (previous_closed_quote && text.starts_with(char::is_alphanumeric)))
            {
                runs.push(StyledRun {
                    text: " ".into(),
                    bold: previous.bold && bold,
                    italic: previous.italic && italic,
                });
            }
            runs.push(StyledRun {
                text: text.into(),
                bold,
                italic,
            });
            previous_closed_quote = update_quote_stack(text, &mut quote_stack);
            previous_right = bbox.right();
            size = size.max(font_size);
        };
        for word in &line.words {
            if word.chars.is_empty()
                || !word
                    .chars
                    .iter()
                    .map(|glyph| glyph.char)
                    .eq(word.text.chars())
            {
                push_run(
                    &word.text,
                    word.bbox,
                    word.avg_font_size,
                    word.is_bold,
                    word.is_italic,
                );
                continue;
            }

            // Recover span seams inside words merged by the upstream extractor.
            for glyphs in word.chars.chunk_by(|left, right| {
                left.sequence == right.sequence
                    && left.font_weight == right.font_weight
                    && left.is_italic == right.is_italic
                    && left.font_size.to_bits() == right.font_size.to_bits()
            }) {
                let first = &glyphs[0];
                let bbox = glyphs[1..]
                    .iter()
                    .fold(first.bbox, |bbox, glyph| bbox.union(&glyph.bbox));
                let text: String = glyphs.iter().map(|glyph| glyph.char).collect();
                push_run(
                    &text,
                    bbox,
                    first.font_size,
                    first.font_weight == FontWeight::Bold,
                    first.is_italic,
                );
            }
        }
        if runs.is_empty() {
            continue;
        }
        let gap_before = previous_top
            .map(|top: f32| (top - line.bbox.y).max(0.0))
            .unwrap_or(0.0);
        previous_top = Some(line.bbox.y);
        styled.push(StyledLine {
            runs,
            size,
            gap_before,
            left: line.bbox.x,
            right: line
                .words
                .iter()
                .filter(|word| !word.text.trim().is_empty())
                .map(|word| word.bbox.x + word.bbox.width)
                .fold(line.bbox.x, f32::max),
            y: line.bbox.y,

            quote_member: false,
        });
    }
    styled
}

pub(super) fn update_quote_stack(text: &str, quote_stack: &mut Vec<char>) -> bool {
    let mut closed_quote = false;
    for ch in text.chars() {
        if quote_stack.last() == Some(&ch) {
            quote_stack.pop();
            closed_quote = true;
        } else if let Some(close) = match ch {
            '„' => Some('“'),
            '«' => Some('»'),
            '“' => Some('”'),
            '‘' => Some('’'),
            _ => None,
        } {
            quote_stack.push(close);
        }
    }
    closed_quote
}

pub(super) fn should_insert_word_space(
    previous: &str,
    next: &str,
    gap: f32,
    font_size: f32,
) -> bool {
    let Some(first_next) = next.chars().next() else {
        return false;
    };
    if matches!(
        first_next,
        ',' | '.' | ';' | ':' | '!' | '?' | '»' | '”' | '’' | ')' | ']' | '}'
    ) || previous.ends_with(['-', '‐', '‑'])
        || previous.ends_with(['«', '“', '‘', '(', '[', '{'])
        || matches!(first_next, '-' | '‐' | '‑')
    {
        return false;
    }

    // Opening parentheses begin parenthetical prose and are normally
    // separated from the preceding word even when PDF geometry is tight.
    if first_next == '(' {
        return true;
    }

    // Opening guillemets belong to the following quoted word, not the one
    // before them. Preserve the separating space even when PDF geometry is tight.
    if matches!(first_next, '«' | '„') {
        return true;
    }

    if crosses_latin_cyrillic_word_boundary(previous, next) {
        return true;
    }

    if crosses_letter_digit_boundary(previous, next) {
        return true;
    }

    gap > font_size.max(1.0) * 0.18
}

pub(super) fn crosses_latin_cyrillic_word_boundary(previous: &str, next: &str) -> bool {
    let previous_char = previous
        .trim_end()
        .chars()
        .rev()
        .find(|ch| ch.is_alphanumeric());
    let next_char = next.chars().find(|ch| ch.is_alphanumeric());
    let (Some(previous_char), Some(next_char)) = (previous_char, next_char) else {
        return false;
    };

    (is_cyrillic(previous_char) && is_latin(next_char))
        || (is_latin(previous_char) && is_cyrillic(next_char))
}

pub(super) fn crosses_letter_digit_boundary(previous: &str, next: &str) -> bool {
    let previous_char = previous
        .trim_end()
        .chars()
        .rev()
        .find(|ch| ch.is_alphanumeric());
    let next_char = next.chars().find(|ch| ch.is_alphanumeric());
    let (Some(previous_char), Some(next_char)) = (previous_char, next_char) else {
        return false;
    };

    (previous_char.is_alphabetic() && next_char.is_numeric())
        || (previous_char.is_numeric() && next_char.is_alphabetic())
}

pub(super) fn is_latin(ch: char) -> bool {
    ch.is_ascii_alphabetic() || matches!(ch as u32, 0x00C0..=0x024F | 0x1E00..=0x1EFF)
}

pub(super) fn is_cyrillic(ch: char) -> bool {
    matches!(ch as u32, 0x0400..=0x052F | 0x1C80..=0x1C8F | 0x2DE0..=0x2DFF | 0xA640..=0xA69F)
}

pub(super) fn push_styled_char(runs: &mut Vec<StyledRun>, ch: char, bold: bool, italic: bool) {
    if let Some(run) = runs
        .last_mut()
        .filter(|run| run.bold == bold && run.italic == italic)
    {
        run.text.push(ch);
    } else {
        runs.push(StyledRun {
            text: ch.to_string(),
            bold,
            italic,
        });
    }
}

pub(super) fn strip_page_label_lines(lines: &mut Vec<StyledLine>, page_number: usize) {
    let expected = page_number.to_string();
    lines.retain(|line| line.text().trim() != expected);
}

pub(super) fn strip_page_labels_by_content_position(pages: &mut [Vec<StyledLine>]) {
    for (page_index, lines) in pages.iter_mut().enumerate() {
        strip_page_label_lines(lines, page_index + 1);
    }
}

pub(super) fn append_runs(target: &mut Vec<StyledRun>, runs: &[StyledRun]) {
    for run in runs {
        if let Some(last) = target
            .last_mut()
            .filter(|last| last.bold == run.bold && last.italic == run.italic)
        {
            last.text.push_str(&run.text);
        } else {
            target.push(run.clone());
        }
    }
}

pub(super) fn first_content_style(line: &StyledLine) -> Option<(bool, bool)> {
    line.runs
        .iter()
        .find(|run| !run.text.trim().is_empty())
        .map(|run| (run.bold, run.italic))
}

pub(super) fn last_content_style(line: &StyledLine) -> Option<(bool, bool)> {
    line.runs
        .iter()
        .rev()
        .find(|run| !run.text.trim().is_empty())
        .map(|run| (run.bold, run.italic))
}

pub(super) fn push_line_separator(target: &mut Vec<StyledRun>, next_runs: &[StyledRun]) {
    let Some(previous) = target.last() else {
        return;
    };
    let next = next_runs.first();
    let previous_has_space = previous
        .text
        .chars()
        .last()
        .is_some_and(char::is_whitespace);
    let previous_bold = previous.bold;
    let previous_italic = previous.italic;
    let next_has_space = next
        .and_then(|run| run.text.chars().next())
        .is_some_and(char::is_whitespace);
    let next_bold = next.is_some_and(|run| run.bold);
    let next_italic = next.is_some_and(|run| run.italic);
    let previous_text = target
        .iter()
        .map(|run| run.text.as_str())
        .collect::<String>();
    let next_text = next_runs
        .iter()
        .map(|run| run.text.as_str())
        .collect::<String>();
    if hyphenated_line_continuation(&previous_text, &next_text) {
        if discretionary_line_hyphen(&previous_text, &next_text) {
            remove_line_ending_hyphen_from_runs(target);
        }
        return;
    }
    if previous_has_space || next_has_space {
        return;
    }
    let bold = previous_bold && next_bold;
    let italic = previous_italic && next_italic;
    push_styled_char(target, ' ', bold, italic);
}

pub(super) fn remove_line_ending_hyphen_from_runs(runs: &mut Vec<StyledRun>) {
    if let Some(last) = runs.last_mut() {
        let content_end = last.text.trim_end().len();
        last.text.truncate(content_end);
        if last
            .text
            .chars()
            .next_back()
            .is_some_and(|ch| matches!(ch, '-' | '‐' | '‑'))
        {
            last.text.pop();
        }
    }
    while runs.last().is_some_and(|run| run.text.is_empty()) {
        runs.pop();
    }
}

pub(super) fn remove_line_ending_hyphen(text: &mut String) {
    let content_end = text.trim_end().len();
    text.truncate(content_end);
    if text
        .chars()
        .next_back()
        .is_some_and(|ch| matches!(ch, '-' | '‐' | '‑'))
    {
        text.pop();
    }
}

pub(super) fn hyphenated_line_continuation(previous: &str, next: &str) -> bool {
    let previous = previous.trim_end();
    let next = next.trim_start();
    let ends_with_hyphen = previous
        .chars()
        .next_back()
        .is_some_and(|ch| matches!(ch, '-' | '‐' | '‑'));
    ends_with_hyphen
        && (next.chars().next().is_some_and(char::is_lowercase)
            || lexical_line_hyphen(previous, next))
}

fn line_hyphen_fragments<'a>(previous: &'a str, next: &'a str) -> Option<(&'a str, &'a str)> {
    let left = previous
        .trim_end()
        .strip_suffix(['-', '‐', '‑'])?
        .rsplit(|ch: char| !ch.is_alphabetic())
        .next()?;
    let right = next
        .trim_start()
        .split(|ch: char| !ch.is_alphabetic())
        .next()?;
    Some((left, right))
}

fn russian_dictionary() -> Option<&'static Dictionary> {
    RUSSIAN_DICTIONARY
        .get_or_init(|| Dictionary::new(RUSSIAN_AFFIXES, RUSSIAN_WORDS).ok())
        .as_ref()
}

pub(super) fn lexical_line_hyphen(previous: &str, next: &str) -> bool {
    let Some((left, right)) = line_hyphen_fragments(previous, next) else {
        return false;
    };
    if !is_russian_word(left) || !is_russian_word(right) {
        return false;
    }
    let Some(dictionary) = russian_dictionary() else {
        return true;
    };
    let joined_is_word = dictionary.check(&format!("{left}{right}").to_lowercase());
    let hyphenated_is_word = dictionary.check(&format!("{left}-{right}").to_lowercase());

    preserve_russian_hyphen(joined_is_word, hyphenated_is_word)
}

pub(super) fn preserve_russian_hyphen(joined_is_word: bool, hyphenated_is_word: bool) -> bool {
    !joined_is_word || hyphenated_is_word
}

pub(super) fn is_russian_word(word: &str) -> bool {
    !word.is_empty()
        && word
            .chars()
            .all(|ch| matches!(ch, 'а'..='я' | 'А'..='Я' | 'ё' | 'Ё'))
}

pub(super) fn discretionary_line_hyphen(previous: &str, next: &str) -> bool {
    let Some((left, right)) = line_hyphen_fragments(previous, next) else {
        return false;
    };
    if !is_russian_word(left) || !is_russian_word(right) {
        return false;
    }
    let Some(dictionary) = russian_dictionary() else {
        return false;
    };

    dictionary.check(&format!("{left}{right}").to_lowercase())
        && !dictionary.check(&format!("{left}-{right}").to_lowercase())
}

pub(super) fn body_text_size(pages: &[Vec<StyledLine>]) -> f32 {
    let mut sizes = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .map(|line| line.size)
        .collect::<Vec<_>>();
    sizes.sort_by(f32::total_cmp);
    let mut size_counts = Vec::<(f32, usize)>::new();
    for size in sizes {
        if let Some((_, count)) = size_counts
            .iter_mut()
            .find(|(known, _)| (size - *known).abs() < 0.5)
        {
            *count += 1;
        } else {
            size_counts.push((size, 1));
        }
    }
    size_counts
        .iter()
        .max_by(|(left_size, left_count), (right_size, right_count)| {
            left_count
                .cmp(right_count)
                .then_with(|| right_size.total_cmp(left_size))
        })
        .map(|(size, _)| *size)
        .unwrap_or(12.0)
        .max(1.0)
}

pub(super) fn body_right_edge(pages: &[Vec<StyledLine>], body_size: f32) -> Option<f32> {
    let mut rights = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .filter(|line| (line.size - body_size).abs() <= body_size * 0.05)
        .filter(|line| line.right - line.left >= 20.0 * body_size)
        .map(|line| line.right)
        .collect::<Vec<_>>();
    if rights.len() < 8 {
        return None;
    }
    rights.sort_by(f32::total_cmp);
    let index = ((rights.len() as f32) * 0.9).ceil() as usize - 1;
    rights.get(index).copied()
}

pub(super) fn is_heading_candidate(line: &StyledLine, body_size: f32) -> bool {
    let text_length = line.text().chars().count();
    if text_length > 160 {
        return false;
    }

    let content_runs = line
        .runs
        .iter()
        .filter(|run| run.text.chars().any(|ch| !ch.is_whitespace()))
        .collect::<Vec<_>>();
    let fully_bold = !content_runs.is_empty() && content_runs.iter().all(|run| run.bold);
    let short_colon_heading = text_length <= 80 && line.text().trim_end().ends_with(':');
    let emphasized_heading = line.size >= body_size * 1.08 && (fully_bold || short_colon_heading);
    let prominent_and_isolated =
        line.size >= body_size * 1.35 && line.gap_before >= body_size * 1.5 && text_length <= 80;

    emphasized_heading || prominent_and_isolated
}

pub(super) fn lowercase_prose_continuation_shape(previous: &StyledLine, next: &StyledLine) -> bool {
    let previous_text = previous.text();
    let previous_end = previous_text.trim_end_matches(|character: char| {
        character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let next_text = next.text();
    let Some(last_character) = previous_end.chars().next_back() else {
        return false;
    };
    let Some(first_character) = next_text.trim_start().chars().next() else {
        return false;
    };
    if matches!(last_character, '.' | '!' | '?' | '…') || !first_character.is_lowercase() {
        return false;
    }

    let similar_size = (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
    let compatible_position = (previous.left - next.left).abs() <= previous.size * 0.5;
    similar_size && compatible_position
}

pub(super) fn lowercase_prose_continuation(previous: &StyledLine, next: &StyledLine) -> bool {
    let compatible_style = last_content_style(previous)
        .zip(first_content_style(next))
        .is_some_and(|(previous_style, next_style)| previous_style == next_style);
    lowercase_prose_continuation_shape(previous, next) && compatible_style
}

/// The first content line of a document has no preceding gap, so an opening
/// title is identified from its larger type and position instead of spacing.
pub(super) fn is_opening_title_candidate(line: &StyledLine, body_size: f32, index: usize) -> bool {
    index == 0
        && (line.text().chars().count() <= 160
            || (line.text().trim_start().starts_with('[') && line.text().chars().count() <= 500))
        && line.size >= body_size * 1.35
}

pub(super) fn is_opening_quote(character: char) -> bool {
    matches!(character, '«' | '„' | '“' | '‘' | '"' | '\'')
}

pub(super) fn opening_quote_continues_unfinished_text(
    previous_text: &str,
    next_text: &str,
) -> bool {
    let previous_end = previous_text.trim_end_matches(|character: char| {
        character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let next_start = next_text.trim_start();
    let Some(first_character) = next_start.chars().next() else {
        return false;
    };

    is_opening_quote(first_character)
        && next_start
            .chars()
            .skip(1)
            .find(|character| !character.is_whitespace())
            .is_some_and(char::is_lowercase)
        && previous_end
            .chars()
            .next_back()
            .is_some_and(|character| !matches!(character, '.' | '!' | '?' | '…' | ':' | ';'))
}

pub(super) fn opening_quote_uppercase_continues_unfinished_text(
    previous_text: &str,
    next_text: &str,
) -> bool {
    let previous_end = previous_text.trim_end_matches(|character: char| {
        character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let next_start = next_text.trim_start();
    let Some(opening_quote) = next_start.chars().next() else {
        return false;
    };
    let Some(first_quoted_character) = next_start
        .chars()
        .skip(1)
        .find(|character| !character.is_whitespace())
    else {
        return false;
    };

    is_opening_quote(opening_quote)
        && first_quoted_character.is_uppercase()
        && previous_end
            .chars()
            .next_back()
            .is_some_and(|character| !matches!(character, '.' | '!' | '?' | '…' | ':' | ';'))
}

pub(super) fn has_unclosed_parenthesis(text: &str) -> bool {
    let mut depth = 0usize;
    for character in text.chars() {
        match character {
            '(' => depth += 1,
            ')' => depth = depth.saturating_sub(1),
            _ => {}
        }
    }
    depth > 0
}

pub(super) fn has_unclosed_guillemet(text: &str) -> bool {
    let mut depth = 0usize;
    for character in text.chars() {
        match character {
            '«' => depth += 1,
            '»' => depth = depth.saturating_sub(1),
            _ => {}
        }
    }
    depth > 0
}

pub(super) fn ends_with_genitive_modifier(text: &str) -> bool {
    let last_word = text
        .split_whitespace()
        .next_back()
        .unwrap_or_default()
        .trim_matches(|character: char| !character.is_alphabetic())
        .to_lowercase();
    last_word.ends_with("ого") || last_word.ends_with("его")
}

/// A page ending in a masculine modifier, an honorific abbreviation, and an
/// instrumental personal name is still waiting for its noun (for example,
/// "в упомянутом ув. Петром Риме").
pub(super) fn ends_with_honorific_modifier_phrase(text: &str) -> bool {
    let words = text.split_whitespace().collect::<Vec<_>>();
    if words.len() < 3 {
        return false;
    }

    let modifier = words[words.len() - 3]
        .trim_matches(|character: char| !character.is_alphabetic())
        .to_lowercase();
    let honorific = words[words.len() - 2]
        .trim_matches(|character: char| !character.is_alphabetic())
        .to_lowercase();
    let name = words[words.len() - 1].trim_matches(|character: char| !character.is_alphabetic());
    let name_first = name.chars().next();
    let name = name.to_lowercase();

    honorific == "ув"
        && (modifier.ends_with("ом") || modifier.ends_with("ем"))
        && name_first.is_some_and(char::is_uppercase)
        && (name.ends_with("ом") || name.ends_with("ем"))
}

pub(super) fn is_capitalized_name_part(token: &str) -> bool {
    let token = token.trim_matches(|character: char| {
        !character.is_alphabetic() && !matches!(character, '-' | '\'' | '’')
    });
    let mut characters = token.chars();
    characters.next().is_some_and(char::is_uppercase)
        && characters.any(char::is_lowercase)
        && characters
            .all(|character| character.is_alphabetic() || matches!(character, '-' | '\'' | '’'))
}

pub(super) fn capitalized_name_parts_at_end(text: &str) -> usize {
    text.split_whitespace()
        .rev()
        .take_while(|word| is_capitalized_name_part(word))
        .count()
}

pub(super) fn capitalized_name_parts_at_start(text: &str) -> usize {
    text.split_whitespace()
        .take_while(|word| is_capitalized_name_part(word))
        .count()
}

pub(super) fn proper_name_continues_across_page(previous: &str, next: &str) -> bool {
    let trailing_name_parts = capitalized_name_parts_at_end(previous);
    let leading_name_parts = capitalized_name_parts_at_start(next);

    trailing_name_parts > 0 && leading_name_parts > 0
}

pub(super) fn page_boundary_continues(
    previous: &StyledLine,
    next: &StyledLine,
    body_size: f32,
    body_right: Option<f32>,
) -> bool {
    page_boundary_continues_with_position(previous, next, body_size, body_right, true)
}

pub(super) fn page_boundary_quote_continues(
    previous: &StyledLine,
    next: &StyledLine,
    body_size: f32,
    body_right: Option<f32>,
) -> bool {
    page_boundary_continues_with_position(previous, next, body_size, body_right, false)
}

pub(super) fn page_boundary_continues_with_position(
    previous: &StyledLine,
    next: &StyledLine,
    body_size: f32,
    body_right: Option<f32>,
    require_compatible_position: bool,
) -> bool {
    let previous_text = previous.text();
    let next_text = next.text();
    let previous_end = previous_text.trim_end_matches(|ch: char| {
        ch.is_whitespace() || matches!(ch, '"' | '\'' | '»' | '”' | '’' | ')')
    });
    let Some(last_char) = previous_end.chars().next_back() else {
        return false;
    };
    let abbreviation_continuation = abbreviation_continues(&previous_text, &next_text);
    if matches!(last_char, '.' | '!' | '?' | '…' | ':' | ';') && !abbreviation_continuation {
        return false;
    }
    let Some(first_char) = next_text.trim_start().chars().next() else {
        return false;
    };
    // A leading em dash can continue unfinished prose across a page break
    // (for example, an inserted parenthetical or explanatory phrase).
    let em_dash_continuation = first_char == '—';
    let continuation_char = if first_char == '(' {
        next_text
            .trim_start()
            .strip_prefix('(')
            .and_then(|text| text.trim_start().chars().next())
    } else {
        Some(first_char)
    };
    let hyphenated_continuation = hyphenated_line_continuation(&previous_text, &next_text);
    let lowercase_continuation = continuation_char.is_some_and(char::is_lowercase);
    let lowercase_prose_continuation = lowercase_prose_continuation(previous, next);
    let quoted_continuation = opening_quote_continues_unfinished_text(&previous_text, &next_text);
    let quoted_uppercase_continuation =
        opening_quote_uppercase_continues_unfinished_text(&previous_text, &next_text);
    let proper_name_continuation = proper_name_continues_across_page(&previous_text, &next_text);
    let full_line_continuation = body_right.is_some_and(|right_edge| {
        right_edge > previous.left
            && (previous.right - previous.left) >= 0.85 * (right_edge - previous.left)
            && previous_text
                .trim_end_matches(|ch: char| {
                    ch.is_whitespace()
                        || matches!(ch, '"' | '\'' | '»' | '”' | '’' | ')' | ']' | '}')
                })
                .chars()
                .next_back()
                .is_some_and(char::is_alphabetic)
    });
    let uppercase_continuation = continuation_char.is_some_and(char::is_uppercase)
        && (has_unclosed_parenthesis(&previous_text)
            || has_unclosed_guillemet(&previous_text)
            || previous_end.to_lowercase().ends_with("группы")
            || previous_end.to_lowercase().ends_with("бояться")
            || previous_end
                .split_whitespace()
                .next_back()
                .is_some_and(|word| word.to_lowercase() == "если")
            || ends_with_genitive_modifier(previous_end)
            || ends_with_honorific_modifier_phrase(previous_end)
            || proper_name_continuation
            || full_line_continuation);
    if (!lowercase_continuation
        && !uppercase_continuation
        && !abbreviation_continuation
        && !em_dash_continuation
        && !quoted_continuation
        && !quoted_uppercase_continuation
        && !hyphenated_continuation)
        || is_heading_candidate(previous, body_size)
        || (is_heading_candidate(next, body_size)
            && !lowercase_prose_continuation
            && !quoted_uppercase_continuation)
    {
        return false;
    }

    let similar_size = (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
    let matching_style = last_content_style(previous).is_some_and(|before| {
        first_content_style(next) == Some(before)
            || next
                .runs
                .iter()
                .filter(|run| !run.text.trim().is_empty())
                .any(|run| (run.bold, run.italic) == before)
    });
    let compatible_position = (previous.left - next.left).abs() <= previous.size * 0.5;
    similar_size && matching_style && (!require_compatible_position || compatible_position)
}

pub(super) fn abbreviation_continues(previous: &str, next: &str) -> bool {
    let previous = previous
        .trim_end_matches(|character: char| {
            character.is_whitespace() || matches!(character, '"' | '\'' | '»' | '”' | '’' | ')')
        })
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .to_lowercase();
    let Some(abbreviation) = PROSE_ABBREVIATIONS.iter().find(|abbreviation| {
        previous
            .strip_suffix(**abbreviation)
            .is_some_and(|prefix| prefix.chars().next_back().is_none_or(char::is_whitespace))
    }) else {
        return false;
    };
    let Some(first_next) = next.trim_start().chars().next() else {
        return false;
    };

    first_next.is_lowercase() || (*abbreviation == "ув." && first_next.is_uppercase())
}

pub(super) fn large_gap_continues_sentence(previous: &StyledLine, next: &StyledLine) -> bool {
    if lowercase_prose_continuation(previous, next) {
        return true;
    }

    let previous_text = previous.text();
    let next_text = next.text();
    let previous_end = previous_text.trim_end();
    let Some(first_char) = next_text.trim_start().chars().next() else {
        return false;
    };

    let continues_after_punctuation = previous_end
        .chars()
        .next_back()
        .is_some_and(|last_char| matches!(last_char, ',' | ';' | ':'))
        && first_char.is_lowercase();
    let continues_after_abbreviation = abbreviation_continues(&previous_text, &next_text);
    let continues_before_quote =
        opening_quote_continues_unfinished_text(&previous_text, &next_text);
    if !continues_after_punctuation && !continues_after_abbreviation && !continues_before_quote {
        return false;
    }

    let similar_size = (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
    let matching_style = last_content_style(previous)
        .zip(first_content_style(next))
        .is_some_and(|(before, after)| before == after);
    let compatible_position = (previous.left - next.left).abs() <= previous.size * 0.5;
    similar_size && matching_style && compatible_position
}

pub(super) fn large_gap_starts_paragraph(previous: &StyledLine, next: &StyledLine) -> bool {
    next.gap_before > next.size.max(previous.size) * 1.8
        && !large_gap_continues_sentence(previous, next)
}

pub(super) fn pages_to_text(pages: &[Vec<StyledLine>]) -> String {
    let body_size = body_text_size(pages);
    let body_right = body_right_edge(pages, body_size);
    let mut text = String::new();
    let mut previous_page_last: Option<&StyledLine> = None;
    for page in pages {
        let lines = page
            .iter()
            .filter(|line| !line.text().trim().is_empty())
            .collect::<Vec<_>>();
        let Some(first) = lines.first() else {
            previous_page_last = None;
            continue;
        };
        if let Some(previous) = previous_page_last
            && !text.is_empty()
        {
            let separator = if page_boundary_continues(previous, first, body_size, body_right) {
                "\n"
            } else {
                "\n\n"
            };
            if hyphenated_line_continuation(&previous.text(), &first.text()) {
                if discretionary_line_hyphen(&previous.text(), &first.text()) {
                    remove_line_ending_hyphen(&mut text);
                }
            } else {
                text.push_str(separator);
            }
        }
        if !text.is_empty() && previous_page_last.is_none() {
            text.push_str("\n\n");
        }
        for (index, line) in lines.iter().enumerate() {
            if index > 0 {
                let previous = lines[index - 1];
                if hyphenated_line_continuation(&previous.text(), &line.text()) {
                    if discretionary_line_hyphen(&previous.text(), &line.text()) {
                        remove_line_ending_hyphen(&mut text);
                    }
                } else if lowercase_prose_continuation(previous, line) {
                    text.push(' ');
                } else if large_gap_starts_paragraph(previous, line) {
                    text.push_str("\n\n");
                } else {
                    text.push('\n');
                }
            }
            text.push_str(&line.text());
        }
        previous_page_last = lines.last().copied();
    }
    text
}

pub(super) fn merge_wrapped_title_lines(pages: &mut [Vec<StyledLine>]) {
    let all_lines = pages
        .iter()
        .flatten()
        .filter(|line| !line.text().trim().is_empty())
        .collect::<Vec<_>>();
    if all_lines.is_empty() {
        return;
    }

    let mut sizes = all_lines.iter().map(|line| line.size).collect::<Vec<_>>();
    sizes.sort_by(f32::total_cmp);
    let mut size_counts = Vec::<(f32, usize)>::new();
    for size in sizes {
        if let Some((_, count)) = size_counts
            .iter_mut()
            .find(|(known, _)| (size - *known).abs() < 0.5)
        {
            *count += 1;
        } else {
            size_counts.push((size, 1));
        }
    }
    let body_size = size_counts
        .iter()
        .map(|(size, _)| *size)
        .min_by(f32::total_cmp)
        .unwrap_or(12.0)
        .max(1.0);

    for page in pages {
        let mut line_index = 0;
        while line_index + 1 < page.len() {
            let previous = &page[line_index];
            let next = &page[line_index + 1];
            let title_continuation = previous.text().trim_start().starts_with('[');
            let opening_title_continuation =
                line_index == 0 && is_opening_title_candidate(previous, body_size, line_index);
            let is_heading_sized = |line: &StyledLine| {
                (line.text().chars().count() <= 160
                    || (title_continuation && line.text().chars().count() <= 500))
                    && line.size >= body_size * 1.08
            };
            let similar_size =
                (previous.size - next.size).abs() <= previous.size.max(next.size) * 0.05;
            let tight_leading = next.gap_before <= previous.size * 1.55;
            let matching_style = last_content_style(previous)
                .zip(first_content_style(next))
                .is_some_and(|(before, after)| before == after);
            if !(is_heading_sized(previous)
                && is_heading_sized(next)
                && similar_size
                && tight_leading
                && (matching_style || title_continuation || opening_title_continuation))
            {
                line_index += 1;
                continue;
            }

            let next = page.remove(line_index + 1);
            let previous = &mut page[line_index];
            push_line_separator(&mut previous.runs, &next.runs);
            append_runs(&mut previous.runs, &next.runs);
            previous.size = previous.size.max(next.size);
            previous.right = previous.right.max(next.right);
            previous.quote_member |= next.quote_member;
        }
    }
}

#[derive(Clone, Copy)]
pub(super) enum QuoteSpanEvent {
    Line { page: usize, line: usize },
    Image { page: usize, image: usize },
}

pub(super) fn expand_quote_spans(
    pages: &mut [Vec<StyledLine>],
    page_images: &mut [Vec<PositionedImage>],
) {
    let mut events = Vec::new();
    for (page_index, page) in pages.iter().enumerate() {
        let mut images = (0..page_images[page_index].len()).collect::<Vec<_>>();
        images.sort_by(|left, right| {
            match (
                page_images[page_index][*left].y,
                page_images[page_index][*right].y,
            ) {
                (Some(left_y), Some(right_y)) => right_y.total_cmp(&left_y),
                (Some(_), None) => std::cmp::Ordering::Less,
                (None, Some(_)) => std::cmp::Ordering::Greater,
                (None, None) => std::cmp::Ordering::Equal,
            }
        });
        let mut next_image = 0;
        for (line_index, line) in page
            .iter()
            .enumerate()
            .filter(|(_, line)| !line.text().trim().is_empty())
        {
            while images
                .get(next_image)
                .and_then(|image| page_images[page_index][*image].y)
                .is_some_and(|image_y| image_y >= line.y)
            {
                events.push(QuoteSpanEvent::Image {
                    page: page_index,
                    image: images[next_image],
                });
                next_image += 1;
            }
            events.push(QuoteSpanEvent::Line {
                page: page_index,
                line: line_index,
            });
        }
        while next_image < images.len() {
            events.push(QuoteSpanEvent::Image {
                page: page_index,
                image: images[next_image],
            });
            next_image += 1;
        }
    }

    let marker_events = events
        .iter()
        .enumerate()
        .filter_map(|(event_index, event)| match *event {
            QuoteSpanEvent::Line { page, line } if pages[page][line].quote_member => {
                Some(event_index)
            }
            _ => None,
        })
        .collect::<Vec<_>>();
    if marker_events.is_empty() {
        return;
    }

    let mut spans = Vec::new();
    let mut span_start = marker_events[0];
    let mut previous_marker = marker_events[0];
    for &marker in &marker_events[1..] {
        let between_markers = &events[previous_marker + 1..marker];
        let intervening_text_lines = between_markers
            .iter()
            .filter(|event| match **event {
                QuoteSpanEvent::Line { page, line } => !pages[page][line].quote_member,
                QuoteSpanEvent::Image { .. } => false,
            })
            .count();
        let has_intervening_image = between_markers
            .iter()
            .any(|event| matches!(event, QuoteSpanEvent::Image { .. }));
        if intervening_text_lines > 1 || (intervening_text_lines == 1 && !has_intervening_image) {
            spans.push((span_start, previous_marker));
            span_start = marker;
        }
        previous_marker = marker;
    }
    spans.push((span_start, previous_marker));

    for (start, end) in spans {
        for event in &events[start..=end] {
            match *event {
                QuoteSpanEvent::Line { page, line } => pages[page][line].quote_member = true,
                QuoteSpanEvent::Image { page, image } => {
                    page_images[page][image].quote_member = true
                }
            }
        }
    }
}

#[cfg(test)]
#[allow(unused_imports)]
mod tests {
    fn test_word(text: &str, x: f32, size: f32) -> pdf_oxide::layout::Word {
        use pdf_oxide::layout::{TextChar, Word};
        Word::from_chars(
            text.chars()
                .enumerate()
                .map(|(index, ch)| {
                    TextChar::simple(
                        ch,
                        Rect::new(x + index as f32 * 5.0, 0.0, 5.0, size),
                        "Fixture".into(),
                        size,
                    )
                })
                .collect(),
        )
    }

    #[test]
    fn merged_word_restores_styles_size_spacing_and_uses_word_fallback() {
        let mut glyphs = test_word("AbC", 0.0, 10.0).chars;
        glyphs[0].font_weight = FontWeight::Bold;
        glyphs[0].font_size = 12.0;
        glyphs[1].bbox.x += 3.0;
        glyphs[2].bbox.x += 3.0;
        glyphs[2].font_weight = FontWeight::Bold;
        glyphs[2].is_italic = true;
        let word = pdf_oxide::layout::Word::from_chars(glyphs);
        let mut stale_word = word.clone();
        stale_word.text = "replacement".into();
        stale_word.is_bold = true;
        let lines = text_lines_to_styled_lines(vec![
            TextLine::new(vec![word]),
            TextLine::new(vec![stale_word]),
        ]);
        assert_eq!(lines[0].text(), "A bC");
        assert_eq!(lines[0].size, 12.0);
        assert!(lines[0].runs[0].bold);
        assert!(!lines[0].runs[2].bold);
        assert!(lines[0].runs[3].bold && lines[0].runs[3].italic);
        assert_eq!(lines[1].text(), "replacement");
        assert!(lines[1].runs[0].bold);
    }

    #[test]
    fn joins_decimal_digits_only_at_a_clear_compatible_gap() {
        let left = test_word("12", 0.0, 10.0);
        let right = test_word("34", 16.0, 10.0);
        let mut line = TextLine::new(vec![left.clone(), right.clone()]);
        rejoin_split_decimals(std::slice::from_mut(&mut line), |bbox| bbox.x == 16.0);
        assert_eq!(line.text, "12 34");
        rejoin_split_decimals(std::slice::from_mut(&mut line), |_| false);
        assert_eq!(line.text, "12.34");
        assert!(
            line.words[0]
                .chars
                .iter()
                .map(|glyph| glyph.char)
                .eq(line.text.chars())
        );
        for rest in [
            vec![test_word("34", 25.0, 10.0)],
            vec![test_word("34", 16.0, 8.0)],
            vec![test_word("ab", 16.0, 10.0)],
            vec![right, test_word("x", 11.0, 10.0)],
        ] {
            let mut words = vec![left.clone()];
            words.extend(rest);
            let mut line = TextLine::new(words);
            let expected = line.text.clone();
            rejoin_split_decimals(std::slice::from_mut(&mut line), |_| false);
            assert_eq!(line.text, expected);
        }
    }

    use super::*;
    use crate::pdf::ExtractedText;
    use crate::pdf::extract::*;
    use crate::pdf::images::*;
    use crate::pdf::render::*;
    use crate::pdf::site::crimsonanalytics::*;
    use crate::pdf::site::newsdesk::*;
    use crate::pdf::site::skladchik::*;
    use crate::pdf::site::snmi::*;
    use crate::pdf::site::sponsr::*;
    use crate::pdf::site::*;
    use crate::pdf::test_support::*;
    use base64::Engine as _;
    use pdf_oxide::extractors::{ColorSpace, ImageData, PdfImage, PixelFormat};
    use pdf_oxide::geometry::Rect;
    use pdf_oxide::layout::{FontWeight, TextChar, TextLine, Word};
    use rand::{Rng, RngCore, SeedableRng, rngs::StdRng};
    use spellbook::Dictionary;

    #[test]
    fn body_right_edge_returns_none_for_sparse_pages_and_narrow_fragments() {
        assert_eq!(body_right_edge(&[], 12.0), None);
        assert_eq!(body_right_edge(&[Vec::new(), Vec::new()], 12.0), None);

        let mut narrow_only = Vec::new();
        for _ in 0..12 {
            let mut label = line("123", 12.0);
            label.left = 300.0;
            label.right = 320.0;
            narrow_only.push(label);
        }
        assert_eq!(body_right_edge(&[narrow_only], 12.0), None);

        let seven_wide = (0..7)
            .map(|_| {
                let mut body = line("Full-width body line", 12.0);
                body.left = 60.0;
                body.right = 548.0;
                body
            })
            .collect::<Vec<_>>();
        assert_eq!(body_right_edge(&[seven_wide], 12.0), None);
    }

    #[test]
    fn body_right_edge_uses_ninetieth_percentile_of_wide_body_lines() {
        let mut lines = (0..10)
            .map(|_| {
                let mut body = line("Full-width body line", 12.0);
                body.left = 60.0;
                body.right = 540.0;
                body
            })
            .collect::<Vec<_>>();
        let mut outlier = line("Protruding wide line", 12.0);
        outlier.left = 60.0;
        outlier.right = 620.0;
        lines.push(outlier);

        let mut page_number = line("4", 12.0);
        page_number.left = 295.0;
        page_number.right = 305.0;
        let mut heading = line("1. Introduction", 22.0);
        heading.left = 60.0;
        heading.right = 600.0;
        let mut footer = line("Small print footer note with width", 9.0);
        footer.left = 60.0;
        footer.right = 600.0;
        lines.extend([page_number, heading, footer]);

        assert_eq!(body_right_edge(&[lines], 12.0), Some(540.0));
    }

    #[test]
    fn page_boundary_full_line_continues_uppercase_after_unpunctuated_prose() {
        let cases = [
            (
                "... государствах, все их рано или поздно поглотило вечное проклятие",
                "Востока — вечная варварская угроза и вечный ответ на неё в виде рабства и деспотизма.",
            ),
            (
                "... преобладающее большинство в Сенате [через превращение]",
                "Вашингтона и Пуэрто-Рико в штаты [прим. Кримсон]",
            ),
            (
                "... президентских выборов, о которых говорил",
                "Маск для того, чтобы успеть сбежать из страны.",
            ),
        ];
        for (first, second) in cases {
            let mut previous = supplied_pdf_body_line(first);
            previous.left = 85.0;
            previous.right = 508.0;
            let mut next = supplied_pdf_body_line(second);
            next.left = 85.0;
            assert!(
                page_boundary_continues(&previous, &next, 12.0, Some(550.0)),
                "expected full-line continuation for {first:?} / {second:?}"
            );
            assert!(
                !page_boundary_continues(&previous, &next, 12.0, None),
                "expected no full-line continuation without body_right for {first:?}"
            );
        }
    }

    #[test]
    fn page_boundary_full_line_rejects_short_lines_punctuation_and_bad_layout() {
        let mut short_previous = supplied_pdf_body_line("3. Ему нравился вкус колы");
        short_previous.left = 85.0;
        short_previous.right = 227.0;
        let mut list_next =
            supplied_pdf_body_line("Даже в периоды экономических сложностей, Монро докупал акции");
        list_next.left = 85.0;
        assert!(!page_boundary_continues(
            &short_previous,
            &list_next,
            12.0,
            Some(550.0)
        ));

        let context_lines = (0..9)
            .map(|_| {
                let mut body = supplied_pdf_body_line("Full width context line in body text");
                body.left = 85.0;
                body.right = 548.0;
                body
            })
            .collect::<Vec<_>>();
        let pages = vec![context_lines, vec![short_previous.clone()]];
        let derived_right = body_right_edge(&pages, 12.0);
        assert_eq!(derived_right, Some(548.0));
        assert!(!page_boundary_continues(
            &short_previous,
            &list_next,
            12.0,
            derived_right
        ));

        let mut period_previous = supplied_pdf_body_line(
            "... государствах, все их рано или поздно поглотило вечное проклятие.",
        );
        period_previous.left = 85.0;
        period_previous.right = 508.0;
        let next = supplied_pdf_body_line("Востока — вечная варварская угроза");
        assert!(!page_boundary_continues(
            &period_previous,
            &next,
            12.0,
            Some(550.0)
        ));

        let mut url_previous =
            supplied_pdf_body_line("... апдейт тут -> sponsr.ru/crimsonanalytics/172225");
        url_previous.left = 85.0;
        url_previous.right = 508.0;
        let url_next = supplied_pdf_body_line("Традиционно напоминаю несколько моментов:");
        assert!(!page_boundary_continues(
            &url_previous,
            &url_next,
            12.0,
            Some(550.0)
        ));

        let mut previous = supplied_pdf_body_line("... поглотило вечное проклятие");
        previous.left = 85.0;
        previous.right = 508.0;
        let mut indented_next = supplied_pdf_body_line("Востока — вечная варварская угроза");
        indented_next.left = 85.0 + 12.0;
        assert!(!page_boundary_continues(
            &previous,
            &indented_next,
            12.0,
            Some(550.0)
        ));

        let mut different_size_next = supplied_pdf_body_line("Востока — вечная варварская угроза");
        different_size_next.left = 85.0;
        different_size_next.size = 14.0;
        assert!(!page_boundary_continues(
            &previous,
            &different_size_next,
            12.0,
            Some(550.0)
        ));

        let mut different_style_next = supplied_pdf_body_line("Востока — вечная варварская угроза");
        different_style_next.left = 85.0;
        for run in &mut different_style_next.runs {
            run.bold = true;
        }
        assert!(!page_boundary_continues(
            &previous,
            &different_style_next,
            12.0,
            Some(550.0)
        ));

        let mut heading_next = supplied_pdf_body_line("Востока");
        heading_next.left = 85.0;
        heading_next.size = 13.0;
        for run in &mut heading_next.runs {
            run.bold = true;
        }
        assert!(!page_boundary_continues(
            &previous,
            &heading_next,
            12.0,
            Some(550.0)
        ));
    }

    #[test]
    fn full_line_page_continuations_join_in_text_html_and_markdown_only_when_full_width() {
        fn positioned(text: &str, right: f32) -> StyledLine {
            let mut line = line(text, 12.0);
            line.left = 85.0;
            line.right = right;
            line.gap_before = 18.0;
            line
        }
        fn context_lines() -> Vec<StyledLine> {
            (0..10)
                .map(|index| {
                    positioned(
                        &format!(
                            "Обычная строка основного текста номер {index} продолжает повествование"
                        ),
                        545.0 + (index % 4) as f32,
                    )
                })
                .collect()
        }

        let mut positive_first_page = context_lines();
        positive_first_page.push(positioned(
            "государствах, все их рано или поздно поглотило вечное проклятие",
            508.0,
        ));
        let positive_pages = vec![
            positive_first_page,
            vec![
                positioned(
                    "Востока — вечная варварская угроза и вечный ответ на неё в виде",
                    504.0,
                ),
                positioned("рабства и деспотизма.", 227.0),
            ],
        ];
        let joined_phrase = "поглотило вечное проклятие Востока — вечная варварская угроза и вечный ответ на неё в виде рабства и деспотизма.";

        let positive_text = normalize_text(&pages_to_text(&positive_pages));
        assert!(positive_text.contains(joined_phrase), "{positive_text}");
        let positive_html =
            lines_and_images_to_html(&positive_pages, &vec![Vec::new(); positive_pages.len()]);
        assert!(
            positive_html.contains(joined_phrase),
            "expected one joined paragraph in HTML, got: {positive_html}"
        );
        assert!(!positive_html.contains("проклятие</p>"), "{positive_html}");
        let positive_markdown = html_to_markdown(&positive_html);
        assert!(
            positive_markdown
                .split("\n\n")
                .any(|paragraph| paragraph.contains(joined_phrase)),
            "expected one joined Markdown paragraph, got: {positive_markdown}"
        );

        let mut negative_first_page = context_lines();
        negative_first_page.push(positioned("3. Ему нравился вкус колы", 227.0));
        let negative_pages = vec![
            negative_first_page,
            vec![
                positioned(
                    "Даже в периоды экономических сложностей, Монро докупал акции.",
                    450.0,
                ),
                positioned("Ставка себя оправдала.", 200.0),
            ],
        ];
        let negative_text = normalize_text(&pages_to_text(&negative_pages));
        assert!(
            negative_text
                .contains("3. Ему нравился вкус колы\n\nДаже в периоды экономических сложностей"),
            "{negative_text}"
        );
        let negative_html = lines_to_html(&negative_pages);
        assert!(
            negative_html.contains("колы</p>\n<p>Даже в периоды"),
            "{negative_html}"
        );
        let negative_markdown = html_to_markdown(&negative_html);
        assert!(
            !negative_markdown
                .split("\n\n")
                .any(|paragraph| paragraph.contains("вкус колы")
                    && paragraph.contains("Даже в периоды")),
            "expected separate Markdown paragraphs, got: {negative_markdown}"
        );
    }

    #[test]
    fn expands_orange_quote_markers_over_intervening_paragraphs_and_images() {
        let mut quote_start = line("Goldman Sachs: We expect prices to rise,", 12.0);
        quote_start.left = 75.0;
        quote_start.y = 400.0;
        quote_start.quote_member = true;
        let mut intervening_first = line("The first ordinary-aligned paragraph.", 12.0);
        intervening_first.left = 75.0;
        intervening_first.y = 350.0;
        intervening_first.gap_before = 32.0;
        let mut quote_end = line("continuing to the final quoted sentence.", 12.0);
        quote_end.left = 75.0;
        quote_end.y = 300.0;
        quote_end.gap_before = 32.0;
        quote_end.quote_member = true;
        let mut body_after = line("Ordinary text after the quote.", 12.0);
        body_after.y = 250.0;
        body_after.gap_before = 32.0;
        let mut pages = vec![vec![quote_start, intervening_first, quote_end, body_after]];
        let mut page_images = vec![vec![PositionedImage {
            y: Some(325.0),
            html: "<img src=\"data:image/jpeg;base64,chart\" alt=\"\">".into(),
            quote_member: false,
        }]];

        expand_quote_spans(&mut pages, &mut page_images);
        let html = lines_and_images_to_html(&pages, &page_images);

        assert!(
            html.contains(
                "<blockquote><p>Goldman Sachs: We expect prices to rise,</p>\n<p>The first ordinary-aligned paragraph.</p>\n<img src=\"data:image/jpeg;base64,chart\" alt=\"\">\n<p>continuing to the final quoted sentence.</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.contains("</blockquote>\n<p>Ordinary text after the quote.</p>"));
    }

    #[test]
    fn preserves_quote_across_page_continuation_and_closes_at_body_alignment() {
        let mut body_before = line("Ordinary text before the quote.", 12.0);
        body_before.y = 400.0;
        let mut quote_before_page_break = line("Quoted passage begins,", 12.0);
        quote_before_page_break.left = 60.0;
        quote_before_page_break.y = 300.0;
        let mut quote_after_page_break = line("continues on the next page.", 12.0);
        quote_after_page_break.left = 54.0;
        quote_after_page_break.y = 400.0;
        let mut body_after = line("Ordinary text after the quote.", 12.0);
        body_after.y = 300.0;
        let html = lines_to_html(&[
            vec![body_before, quote_before_page_break],
            vec![quote_after_page_break, body_after],
        ]);

        assert!(
            html.contains(
                "<blockquote><p>Quoted passage begins, continues on the next page.</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.contains("</blockquote>\n<p>Ordinary text after the quote.</p>"));
    }

    #[test]
    fn backfills_quote_to_unindented_text_before_indented_page_continuation() {
        let mut quote_before_page_break = line("Поддержав рост", 12.0);
        quote_before_page_break.y = 100.0;
        let mut quote_after_page_break = line(
            "до 5600 долларов за унцию к концу 2028 года (рис. 1).",
            12.0,
        );
        quote_after_page_break.left = 70.0;
        quote_after_page_break.y = 400.0;
        let mut body_after = line("Выводы — самостоятельно.", 12.0);
        body_after.y = 300.0;
        let html = lines_to_html(&[
            vec![quote_before_page_break],
            vec![quote_after_page_break, body_after],
        ]);

        assert!(
            html.contains(
                "<blockquote><p>Поддержав рост до 5600 долларов за унцию к концу 2028 года (рис. 1).</p></blockquote>"
            ),
            "{html}"
        );
        assert!(html.contains("</blockquote>\n<p>Выводы — самостоятельно.</p>"));
    }

    #[test]
    fn large_gap_continuation_requires_continuation_punctuation() {
        let previous = line(
            "Нужно всей планетой платить очень много денег зелёным спасителям,",
            15.0,
        );
        let next = line(
            "а доказательством их эффективности будет то, что напророченная",
            15.0,
        );
        assert!(large_gap_continues_sentence(&previous, &next));

        let completed = line("Первый абзац закончен.", 15.0);
        assert!(!large_gap_continues_sentence(&completed, &next));
    }

    #[test]
    fn large_gap_continuation_recognizes_honorific_before_uppercase_text() {
        for (previous, next) in [
            (
                "Понедельник, ув. друзья, и в кабине «Орбитального экспресса» ув.",
                "Александр Романов с захватывающим вопросом о вопросах.",
            ),
            (
                "В первую очередь стоит отметить ценность стартового тезиса ув.",
                "Собеседника. Идея «геноцида неизвестности» соответствует.",
            ),
        ] {
            assert!(large_gap_continues_sentence(
                &line(previous, 15.0),
                &line(next, 15.0)
            ));
        }

        assert!(!large_gap_continues_sentence(
            &line("Первый абзац полностью завершен.", 15.0),
            &line("Следующий абзац начинается здесь.", 15.0),
        ));
        assert!(!large_gap_continues_sentence(
            &line("Составное слово содержитнеув.", 15.0),
            &line("Продолжение начинается здесь.", 15.0),
        ));
    }

    #[test]
    fn large_gap_continuation_rejects_incompatible_alignment_and_style() {
        let previous = line("A sentence continues,", 15.0);
        let mut next = line("with matching layout.", 15.0);

        next.left = 60.0;
        assert!(!large_gap_continues_sentence(&previous, &next));

        next.left = previous.left;
        next.runs[0].bold = true;
        assert!(!large_gap_continues_sentence(&previous, &next));
    }

    #[test]
    fn strips_matching_page_number_wherever_it_appears_in_extracted_order() {
        let mut leading = vec![line("  2  ", 10.0), line("Article starts here", 12.0)];
        strip_page_label_lines(&mut leading, 2);
        assert_eq!(
            leading.iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Article starts here"]
        );

        let mut later = vec![line("Article", 12.0), line("2", 10.0), line("More", 12.0)];
        strip_page_label_lines(&mut later, 2);
        assert_eq!(
            later.iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Article", "More"]
        );
    }

    #[test]
    fn preserves_nonmatching_or_body_numbers() {
        let mut lines = vec![line("3", 10.0), line("Page 2", 12.0), line("2 items", 12.0)];
        strip_page_label_lines(&mut lines, 2);
        assert_eq!(
            lines.iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["3", "Page 2", "2 items"]
        );
    }

    #[test]
    fn strips_labels_by_content_position_when_leading_ad_shifts_printed_numbering() {
        let mut pages = vec![
            vec![line("1", 11.0), line("Title", 22.0)],
            vec![
                line("First content page body", 12.0),
                line("2 items", 12.0),
                line("2", 11.0),
            ],
            vec![line("3", 11.0), line("Second content page body", 12.0)],
        ];

        strip_page_labels_by_content_position(&mut pages);

        assert_eq!(
            pages[0].iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Title"]
        );
        assert_eq!(
            pages[1].iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["First content page body", "2 items"]
        );
        assert_eq!(
            pages[2].iter().map(StyledLine::text).collect::<Vec<_>>(),
            ["Second content page body"]
        );
    }

    #[test]
    fn line_end_hyphen_reconstruction_preserves_source_text() {
        let extracted = finalize_pages(
            vec![vec![
                line("Стоит начать жить по-", 12.0),
                line("своему, как это бывает", 12.0),
            ]],
            1,
        )
        .unwrap();
        assert!(!extracted.full_text.contains("[исправлено:"));
        assert!(!extracted.html.contains("[исправлено:"));
        assert!(!extracted.markdown.contains("[исправлено:"));
    }

    #[test]
    fn reconstructs_spacing_before_parentheses_even_with_narrow_geometry() {
        let first = line_from_words(&[
            ("элите", 0.0, false),
            ("(если", 0.0, false),
            ("судить", 4.0, false),
            ("по", 4.0, false),
            ("заявлениям", 4.0, false),
            ("президента,", 4.0, false),
            ("например)", 4.0, false),
        ]);
        assert_eq!(
            first.text(),
            "элите (если судить по заявлениям президента, например)"
        );

        let second = line_from_words(&[
            ("руководства", 0.0, false),
            ("и", 4.0, false),
            ("(возможно)", 0.0, false),
            ("в головах", 4.0, false),
            ("политиков,", 4.0, false),
        ]);
        assert_eq!(
            second.text(),
            "руководства и (возможно) в головах политиков,"
        );

        let acronym_parenthetical = line_from_words(&[
            ("Tasnim,", 4.0, false),
            ("Корпус", 4.0, false),
            ("стражей", 4.0, false),
            ("исламской", 4.0, false),
            ("революции", 4.0, false),
            ("Ирана", 4.0, false),
            ("(КСИР)", 0.0, false),
            ("сообщил,", 4.0, false),
        ]);
        assert_eq!(
            acronym_parenthetical.text(),
            "Tasnim, Корпус стражей исламской революции Ирана (КСИР) сообщил,"
        );

        let saudi_oil_report = line_from_words(&[
            ("Саудовская", 4.0, false),
            ("Аравия", 4.0, false),
            ("сообщила", 4.0, false),
            ("Организации", 4.0, false),
            ("стран-экспортёров", 4.0, false),
            ("нефти", 4.0, false),
            ("(ОПЕК),", 0.0, false),
            ("что", 4.0, false),
            ("в", 4.0, false),
            ("октябре", 4.0, false),
            ("она", 4.0, false),
            ("добывала", 4.0, false),
            ("10,6", 4.0, false),
            ("млн", 4.0, false),
            ("баррелей", 4.0, false),
            ("нефти", 4.0, false),
            ("в", 4.0, false),
            ("сутки", 4.0, false),
            ("(б/с),", 0.0, false),
            ("по", 4.0, false),
            ("сравнению", 4.0, false),
            ("с", 4.0, false),
            ("8,372", 0.0, false),
            ("млн", 4.0, false),
            ("б/с", 4.0, false),
            ("в", 4.0, false),
            ("сентябре.", 4.0, false),
        ]);
        assert_eq!(
            saudi_oil_report.text(),
            "Саудовская Аравия сообщила Организации стран-экспортёров нефти (ОПЕК), что в октябре она добывала 10,6 млн баррелей нефти в сутки (б/с), по сравнению с 8,372 млн б/с в сентябре."
        );

        let reported = line_from_words(&[
            ("раз", 4.0, false),
            ("(", 0.0, false),
            ("с", 0.0, false),
            ("точки", 4.0, false),
            ("зрения", 4.0, false),
            ("её", 4.0, false),
            ("авторов", 4.0, false),
            (")", 0.0, false),
            ("находилась", 4.0, false),
        ]);
        assert_eq!(
            reported.text(),
            "раз (с точки зрения её авторов) находилась"
        );

        let second_reported = line_from_words(&[
            ("В", 4.0, false),
            ("этом", 4.0, false),
            ("смысле", 4.0, false),
            ("эффект", 4.0, false),
            ("наглядности", 4.0, false),
            ("должен", 4.0, false),
            ("был", 4.0, false),
            ("(", 0.0, false),
            ("и", 0.0, false),
            ("мог", 4.0, false),
            ("бы)", 4.0, false),
            ("сработать", 4.0, false),
        ]);
        assert_eq!(
            second_reported.text(),
            "В этом смысле эффект наглядности должен был (и мог бы) сработать"
        );

        let third_reported = line_from_words(&[
            ("горящие", 4.0, false),
            ("НПЗ", 4.0, false),
            ("и", 4.0, false),
            ("взорванные", 4.0, false),
            ("мосты", 4.0, false),
            ("—", 4.0, false),
            ("это", 4.0, false),
            ("очень", 4.0, false),
            ("круто", 4.0, false),
            ("(", 0.0, false),
            ("с", 0.0, false),
            ("точки", 4.0, false),
            ("зрения", 4.0, false),
            ("наших", 4.0, false),
            ("оппонентов)", 4.0, false),
            (",", 0.0, false),
            ("но", 4.0, false),
        ]);
        assert_eq!(
            third_reported.text(),
            "горящие НПЗ и взорванные мосты — это очень круто (с точки зрения наших оппонентов), но"
        );

        let punctuation = line_from_words(&[
            ("атаки,", 0.0, false),
            ("например", 4.0, false),
            (")", 0.0, false),
        ]);
        assert_eq!(punctuation.text(), "атаки, например)");

        let language_boundary = line_from_words(&[
            ("Посмотрите", 4.0, false),
            ("(", 0.0, false),
            ("это", 4.0, false),
            ("цитата", 4.0, false),
            ("из", 4.0, false),
            ("Rаpporteur,", 0.0, false),
            ("т.", 4.0, false),
            ("е.", 4.0, false),
            ("самый", 4.0, false),
            ("мейнстримный", 4.0, false),
        ]);
        assert_eq!(
            language_boundary.text(),
            "Посмотрите (это цитата из Rаpporteur, т. е. самый мейнстримный"
        );

        let quoted_boundary = line_from_words(&[
            ("[Прим.", 4.0, false),
            ("Кримсон:", 4.0, false),
            ("под", 4.0, false),
            ("„", 4.0, false),
            ("миром", 0.0, false),
            ("“", 0.0, false),
            ("подразумевается", 0.0, false),
            ("„", 4.0, false),
            ("мир", 0.0, false),
            ("“", 0.0, false),
            ("на", 0.0, false),
            ("лондских", 4.0, false),
            ("условиях],", 4.0, false),
        ]);
        assert_eq!(
            quoted_boundary.text(),
            "[Прим. Кримсон: под „миром“ подразумевается „мир“ на лондских условиях],"
        );

        let quote_before_word = line_from_words(&[
            ("а", 4.0, false),
            ("другой", 4.0, false),
            ("стороне", 4.0, false),
            ("—", 4.0, false),
            ("„ехать“", 4.0, false),
            ("из", 0.0, false),
            ("известного", 4.0, false),
            ("советского", 4.0, false),
            ("анекдота». ", 4.0, false),
        ]);
        assert_eq!(
            quote_before_word.text(),
            "а другой стороне — „ехать“ из известного советского анекдота»."
        );

        let quote_before_words_in_report = line_from_words(&[
            ("Тегеран", 4.0, false),
            ("разрабатывает", 4.0, false),
            ("планы", 4.0, false),
            ("по", 4.0, false),
            ("возможному", 4.0, false),
            ("подрыву", 4.0, false),
            ("„грязной", 4.0, false),
            ("бомбы“", 4.0, false),
            ("в", 0.0, false),
            ("столице", 4.0, false),
            ("США.", 4.0, false),
            ("„Грязная", 4.0, false),
            ("бомба“", 4.0, false),
            ("использует", 0.0, false),
            ("обычные", 4.0, false),
            ("взрывчатые", 4.0, false),
            ("вещества", 4.0, false),
            ("для", 4.0, false),
            ("рассеивания", 4.0, false),
            ("радиоактивных", 4.0, false),
            ("материалов.", 4.0, false),
        ]);
        assert_eq!(
            quote_before_words_in_report.text(),
            "Тегеран разрабатывает планы по возможному подрыву „грязной бомбы“ в столице США. „Грязная бомба“ использует обычные взрывчатые вещества для рассеивания радиоактивных материалов."
        );

        let opening_guillemet = line_from_words(&[
            ("или", 4.0, false),
            ("готовность", 4.0, false),
            ("к", 4.0, false),
            ("отступлению", 4.0, false),
            ("и", 4.0, false),
            ("вообще", 4.0, false),
            ("в", 4.0, false),
            ("целом", 4.0, false),
            ("как", 4.0, false),
            ("«сопливость»,", 0.0, false),
            ("а", 4.0, false),
            ("не", 4.0, false),
            ("благородство", 4.0, false),
            ("или", 4.0, false),
            ("гуманизм.", 4.0, false),
        ]);
        assert_eq!(
            opening_guillemet.text(),
            "или готовность к отступлению и вообще в целом как «сопливость», а не благородство или гуманизм."
        );

        let opening_guillemet_after_preposition = line_from_words(&[
            ("Вот", 4.0, false),
            ("это", 4.0, false),
            ("получается", 4.0, false),
            ("про", 4.0, false),
            ("«суть». ", 0.0, false),
        ]);
        assert_eq!(
            opening_guillemet_after_preposition.text(),
            "Вот это получается про «суть»."
        );

        let opening_guillemet_after_preposition_in_phrase = line_from_words(&[
            ("идущие", 4.0, false),
            ("по", 4.0, false),
            ("«несанкционированным»", 0.0, false),
            ("маршрутам,", 4.0, false),
        ]);
        assert_eq!(
            opening_guillemet_after_preposition_in_phrase.text(),
            "идущие по «несанкционированным» маршрутам,"
        );

        let opening_low_quote = line_from_words(&[
            ("и", 4.0, false),
            ("кто", 4.0, false),
            ("будет", 4.0, false),
            ("платить", 4.0, false),
            ("за", 4.0, false),
            ("„фонды", 0.0, false),
            ("поддержки“", 4.0, false),
            ("новопринятого", 0.0, false),
            ("члена,", 4.0, false),
        ]);
        assert_eq!(
            opening_low_quote.text(),
            "и кто будет платить за „фонды поддержки“ новопринятого члена,"
        );

        let month_year_boundary = line_from_words(&[
            ("Его", 4.0, false),
            ("запустили", 4.0, false),
            ("в", 4.0, false),
            ("марте", 4.0, false),
            ("2026", 0.0, false),
            ("года,", 4.0, false),
        ]);
        assert_eq!(
            month_year_boundary.text(),
            "Его запустили в марте 2026 года,"
        );

        let war_date_boundary = line_from_words(&[
            ("С", 4.0, false),
            ("начала", 4.0, false),
            ("войны", 4.0, false),
            ("28", 0.0, false),
            ("февраля,", 4.0, false),
            ("когда", 4.0, false),
            ("США", 4.0, false),
            ("и", 4.0, false),
            ("Израиль", 4.0, false),
            ("нанесли", 4.0, false),
            ("удары,", 4.0, false),
        ]);
        assert_eq!(
            war_date_boundary.text(),
            "С начала войны 28 февраля, когда США и Израиль нанесли удары,"
        );

        let wildberries = line_from_words(&[
            ("инфраструктуру,", 4.0, false),
            ("такую", 4.0, false),
            ("как", 4.0, false),
            ("Wildberries,", 0.0, false),
            ("на", 4.0, false),
            ("самом", 4.0, false),
            ("деле,", 4.0, false),
            ("вероятно,", 4.0, false),
        ]);
        assert_eq!(
            wildberries.text(),
            "инфраструктуру, такую как Wildberries, на самом деле, вероятно,"
        );

        let number_boundary = line_from_words(&[
            ("Причина,", 4.0, false),
            ("по", 4.0, false),
            ("которой", 4.0, false),
            ("высокопоставленные", 4.0, false),
            ("чиновники", 4.0, false),
            ("Пентагона", 4.0, false),
            ("только", 4.0, false),
            ("после", 4.0, false),
            ("4", 0.0, false),
            ("(!)", 0.0, false),
            ("лет", 4.0, false),
            ("СВО", 4.0, false),
            ("открыли", 4.0, false),
        ]);
        assert_eq!(
            number_boundary.text(),
            "Причина, по которой высокопоставленные чиновники Пентагона только после 4 (!) лет СВО открыли"
        );
    }

    #[test]
    fn reconstructs_reported_russian_spacing_and_preserves_italic_quote() {
        let first = line_from_words(&[
            ("У", 4.0, false),
            ("современной", 4.0, false),
            ("поп", 4.0, false),
            ("-", 0.0, false),
            ("психологии", 0.0, false),
            ("на", 4.0, false),
            ("эту", 4.0, false),
            ("тему", 4.0, false),
            ("имеется", 4.0, false),
            ("сколько", 4.0, false),
            ("угодно", 4.0, false),
            ("воркования", 4.0, false),
            ("вида", 4.0, false),
            ("«надо", 4.0, false),
            ("понять", 4.0, false),
            ("и", 4.0, false),
            ("учесть»,", 4.0, false),
            ("«инерция", 4.0, false),
            ("восприятия»,", 4.0, false),
            ("«привычка", 4.0, false),
            ("к", 4.0, false),
            ("прежнему", 4.0, false),
            ("распределению", 4.0, false),
            ("ролей", 4.0, false),
            ("спаситель", 4.0, true),
            ("—", 4.0, true),
            ("заколдованная", 4.0, true),
            ("жертва", 4.0, true),
            ("»", 0.0, true),
            ("и", 4.0, false),
            ("всё", 4.0, false),
            ("такое.", 4.0, false),
        ]);
        let text = first.text();
        assert_eq!(
            text,
            "У современной поп-психологии на эту тему имеется сколько угодно воркования вида «надо понять и учесть», «инерция восприятия», «привычка к прежнему распределению ролей спаситель — заколдованная жертва» и всё такое."
        );
        let html = lines_to_html(&[vec![first]]);
        assert_eq!(
            html,
            "<p>У современной поп-психологии на эту тему имеется сколько угодно воркования вида «надо понять и учесть», «инерция восприятия», «привычка к прежнему распределению ролей <em>спаситель — заколдованная жертва»</em> и всё такое.</p>"
        );

        let second = line_from_words(&[
            ("Звучит", 4.0, false),
            ("абсолютно", 4.0, false),
            ("по", 4.0, false),
            ("-", 0.0, false),
            ("идиотски,", 0.0, false),
            ("бессмысленно,", 4.0, false),
            ("беспощадно,", 4.0, false),
            ("ужасно", 4.0, false),
            ("и", 4.0, false),
            ("отвратительно.", 4.0, false),
            ("Но", 4.0, false),
            ("именно", 4.0, false),
            ("этим", 4.0, false),
            ("занимались", 4.0, false),
            ("примитивные", 4.0, false),
            ("племена", 4.0, false),
            ("Австралии", 4.0, false),
            ("до", 4.0, false),
            ("самого", 4.0, false),
            ("прихода", 4.0, false),
            ("европейцев", 4.0, false),
            ("(и,", 4.0, false),
            ("возможно,", 4.0, false),
            ("мы", 4.0, false),
            ("не", 4.0, false),
            ("погрешим", 4.0, false),
            ("против", 4.0, false),
            ("истины,", 4.0, false),
            ("предположив,", 4.0, false),
            ("что", 4.0, false),
            ("не", 4.0, false),
            ("в", 4.0, false),
            ("последнюю", 4.0, false),
            ("очередь", 4.0, false),
            ("благодаря", 4.0, false),
            ("этому", 4.0, false),
            ("идиотизму", 4.0, false),
            ("европейцы", 4.0, false),
            ("застали", 4.0, false),
            ("аборигенов", 4.0, false),
            ("в", 4.0, false),
            ("худшем,", 4.0, false),
            ("кажется,", 4.0, false),
            ("культурно", 4.0, false),
            ("-", 0.0, false),
            ("техническом", 0.0, false),
            ("состоянии,", 4.0, false),
            ("чем", 4.0, false),
            ("кого", 4.0, false),
            ("бы", 4.0, false),
            ("то", 4.0, false),
            ("ни", 4.0, false),
            ("было", 4.0, false),
            ("из", 4.0, false),
            ("встретившихся", 4.0, false),
            ("им", 4.0, false),
            ("дикарей).", 4.0, false),
        ]);
        assert_eq!(
            second.text(),
            "Звучит абсолютно по-идиотски, бессмысленно, беспощадно, ужасно и отвратительно. Но именно этим занимались примитивные племена Австралии до самого прихода европейцев (и, возможно, мы не погрешим против истины, предположив, что не в последнюю очередь благодаря этому идиотизму европейцы застали аборигенов в худшем, кажется, культурно-техническом состоянии, чем кого бы то ни было из встретившихся им дикарей)."
        );
        assert_eq!(
            lines_to_html(&[vec![second]]),
            "<p>Звучит абсолютно по-идиотски, бессмысленно, беспощадно, ужасно и отвратительно. Но именно этим занимались примитивные племена Австралии до самого прихода европейцев (и, возможно, мы не погрешим против истины, предположив, что не в последнюю очередь благодаря этому идиотизму европейцы застали аборигенов в худшем, кажется, культурно-техническом состоянии, чем кого бы то ни было из встретившихся им дикарей).</p>"
        );
    }

    #[test]
    fn word_separator_uses_layout_for_spaces_and_text_for_punctuation() {
        assert_eq!(
            line_from_words(&[("два", 0.0, false), ("слова", 3.0, false)]).text(),
            "два слова"
        );
        assert_eq!(
            line_from_words(&[("слово", 8.0, false), (",", 0.0, false), ("»", 0.0, false)]).text(),
            "слово,»"
        );
        assert_eq!(
            line_from_words(&[
                ("по", 8.0, false),
                ("-", 8.0, false),
                ("идиотски", 0.0, false)
            ])
            .text(),
            "по-идиотски"
        );
        assert_eq!(
            line_from_words(&[("«", 8.0, false), ("слово", 0.0, false)]).text(),
            "«слово"
        );
    }

    #[test]
    fn wraps_indented_technical_notice_blocks_in_one_blockquote() {
        let mut notice = line("Традиционные технические предуведомления:", 12.0);
        notice.left = 70.0;
        let mut continuation = line("Для новых читателей: начинайте с этого текста.", 12.0);
        continuation.left = 70.0;
        continuation.gap_before = 32.0;
        let mut following = line("Обычный текст после предуведомления.", 12.0);
        following.left = 50.0;
        following.gap_before = 32.0;
        let html = lines_to_html(&[vec![
            line("Начало статьи.", 12.0),
            notice,
            continuation,
            following,
        ]]);
        assert!(html.contains(
            "<blockquote><p>Традиционные технические предуведомления:</p>\n<p>Для новых читателей: начинайте с этого текста.</p></blockquote>"
        ), "{html}");
        assert!(
            html.ends_with("<p>Обычный текст после предуведомления.</p>"),
            "{html}"
        );
    }

    #[test]
    fn preserves_compounds_split_across_lines_and_ordinary_wrapped_spaces() {
        let pages = vec![vec![
            line(
                "В конце спича рассказчик предложил добавить ему и совместно, по-",
                12.0,
            ),
            line("товарищески, приобрести и употребить беленькую.", 12.0),
            line("То есть, как бы героя ни кидало по жизни, чем-", 12.0),
            line(
                "нибудь нужным он занимался неизменно — в любую погоду.",
                12.0,
            ),
            line("В качестве объяснения-", 12.0),
            line("мастерключа напечатана формула.", 12.0),
            line("который ему обещали проповедники-", 12.0),
            line("фундаменталисты (диспенсационалисты).", 12.0),
            line("Обычный перенос строки", 12.0),
            line("должен сохранить пробел.", 12.0),
        ]];
        let expected = "В конце спича рассказчик предложил добавить ему и совместно, по-товарищески, приобрести и употребить беленькую. То есть, как бы героя ни кидало по жизни, чем-нибудь нужным он занимался неизменно — в любую погоду. В качестве объяснения-мастерключа напечатана формула. который ему обещали проповедники-фундаменталисты (диспенсационалисты). Обычный перенос строки должен сохранить пробел.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn preserves_reported_lexical_hyphens_across_same_page_and_page_boundary_wraps() {
        let compounds = [
            ("во", "вторых", "во-вторых"),
            ("какой", "либо", "какой-либо"),
            ("государств", "членов", "государств-членов"),
            ("Украина", "Россия", "Украина-Россия"),
            ("Косиняк", "Камыш", "Косиняк-Камыш"),
            ("Эр", "Рияде", "Эр-Рияде"),
        ];

        for (left, right, compound) in compounds {
            let first_line = format!("В тексте {left}-");
            let second_line = format!("{right} встречается далее.");
            let expected = format!("В тексте {compound} встречается далее.");

            let same_page = vec![vec![line(&first_line, 12.0), line(&second_line, 12.0)]];
            assert_eq!(normalize_text(&pages_to_text(&same_page)), expected);
            assert_eq!(lines_to_html(&same_page), format!("<p>{expected}</p>"));

            let page_boundary = vec![
                vec![line(&first_line, 12.0)],
                vec![line(&second_line, 12.0)],
            ];
            assert_eq!(normalize_text(&pages_to_text(&page_boundary)), expected);
            assert_eq!(lines_to_html(&page_boundary), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn russian_lexicon_classifies_only_confirmed_discretionary_hyphens() {
        let dictionary =
            RUSSIAN_DICTIONARY.get_or_init(|| Dictionary::new(RUSSIAN_AFFIXES, RUSSIAN_WORDS).ok());
        let Some(dictionary) = dictionary.as_ref() else {
            panic!("bundled Russian Hunspell dictionary must parse");
        };
        assert!(dictionary.check("пристрастились"));
        assert!(!dictionary.check("пристрасти-лись"));
        assert!(discretionary_line_hyphen("пристрасти-", "лись"));
        assert!(dictionary.check("достопримечательностями"));
        assert!(discretionary_line_hyphen("достопримечатель-", "ностями"));

        // The joined spelling is not in the lexicon, so preserve the boundary
        // hyphen instead of corrupting an unknown word.
        assert!(!dictionary.check("вовторых"));
        assert!(!discretionary_line_hyphen("во-", "вторых"));
        assert!(lexical_line_hyphen("неизвестнослово-", "неизвестнаячасть"));
        assert!(!discretionary_line_hyphen("frozen-", "thawed"));
        assert!(!discretionary_line_hyphen("Rаpporteur-", "other"));
        assert!(!discretionary_line_hyphen("18-", "летняя"));
        assert!(!discretionary_line_hyphen("PDF-", "файл"));
        assert!(!discretionary_line_hyphen("18‐", "летняя"));
        assert!(!discretionary_line_hyphen("18‑", "летняя"));

        assert!(!preserve_russian_hyphen(true, false));
        assert!(preserve_russian_hyphen(false, true));
        assert!(preserve_russian_hyphen(true, true));
        assert!(preserve_russian_hyphen(false, false));
    }

    #[test]
    fn removes_discretionary_hyphens_from_reported_line_endings_in_text_and_html() {
        let extracted = finalize_pages(
            vec![vec![
                line_from_words(&[("пристрасти", 0.0, false), ("-", 0.0, false)]),
                line_from_words(&[
                    ("лись", 0.0, false),
                    ("к", 4.0, false),
                    ("портикам,", 4.0, false),
                    ("термам", 4.0, false),
                    ("и", 4.0, false),
                    ("изысканным", 4.0, false),
                    ("пиршествам.", 4.0, false),
                ]),
                line_from_words(&[("неискушен", 0.0, false), ("-", 0.0, false)]),
                line_from_words(&[
                    ("ными", 0.0, false),
                    ("и", 4.0, false),
                    ("простодушными,", 4.0, false),
                    ("образованностью", 4.0, false),
                    ("и", 4.0, false),
                    ("просвещённостью.", 4.0, false),
                ]),
            ]],
            1,
        )
        .unwrap();

        for text in ["пристрастились", "неискушенными"] {
            assert!(
                extracted.full_text.contains(text),
                "{}",
                extracted.full_text
            );
            assert!(extracted.html.contains(text), "{}", extracted.html);
        }
        assert!(!extracted.full_text.contains("пристрасти-лись"));
        assert!(!extracted.full_text.contains("неискушен-ными"));
    }

    #[test]
    fn preserves_unclassified_line_hyphens_in_text_and_html() {
        let cases = [
            (
                "В районе Закамск погибла 18-",
                "летняя девица.",
                "В районе Закамск погибла 18-летняя девица.",
            ),
            (
                "Откройте документ в формате PDF-",
                "файл для чтения.",
                "Откройте документ в формате PDF-файл для чтения.",
            ),
            (
                "Встретилось слово неизвестнослово-",
                "неизвестнаячасть в тексте.",
                "Встретилось слово неизвестнослово-неизвестнаячасть в тексте.",
            ),
        ];

        for (first, second, expected) in cases {
            let same_page = vec![vec![line(first, 12.0), line(second, 12.0)]];
            let page_boundary = vec![vec![line(first, 12.0)], vec![line(second, 12.0)]];
            for pages in [same_page, page_boundary] {
                assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
                assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));

                let page_count = pages.len();
                let extracted = finalize_pages(pages, page_count).unwrap();
                assert!(
                    extracted.full_text.contains(expected),
                    "{}",
                    extracted.full_text
                );
                assert!(extracted.html.contains(expected), "{}", extracted.html);
            }
        }

        let non_continuation = vec![vec![
            line("Версия 18-", 12.0),
            line("Следующий абзац.", 12.0),
        ]];
        let text = normalize_text(&pages_to_text(&non_continuation));
        assert!(text.contains("18-"), "{text}");
        assert!(!text.contains("18-Следующий"), "{text}");
    }

    #[test]
    fn joins_the_reported_explanation_wrap_in_final_extracted_text_and_html() {
        // Captured line split from the supplied PDF: page 138 ends the line after "объяснения-".
        let extracted = finalize_pages(
            vec![vec![
                line("в качестве объяснения-", 12.0),
                line("мастерключа её следующая формула:", 12.0),
                line("Обычная строка продолжается", 12.0),
                line("следующим словом.", 12.0),
            ]],
            1,
        )
        .unwrap();

        assert!(
            extracted
                .full_text
                .contains("объяснения-мастерключа её следующая формула:")
        );
        assert!(
            extracted
                .html
                .contains("объяснения-мастерключа её следующая формула:")
        );
        assert!(
            extracted
                .full_text
                .contains("Обычная строка продолжается следующим словом.")
        );
        assert!(
            extracted
                .html
                .contains("Обычная строка продолжается следующим словом.")
        );
    }

    #[test]
    fn joins_a_prose_paragraph_continuing_across_pages() {
        let pages = vec![
            vec![line(
                "Вот такой-то псих с накаченной на него поверх системой ложных представлений о себе — это третий вариант",
                12.0,
            )],
            vec![line(
                "возможного гражданина вашей утопии. Или антиутопии, или хрен вас знает, сами разбирайтесь.",
                12.0,
            )],
        ];
        let expected = "Вот такой-то псих с накаченной на него поверх системой ложных представлений о себе — это третий вариант возможного гражданина вашей утопии. Или антиутопии, или хрен вас знает, сами разбирайтесь.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn joins_em_dash_continuation_across_pages_in_text_and_html() {
        let pages = vec![
            vec![supplied_pdf_body_line("Копить деньги и бриться")],
            vec![supplied_pdf_body_line(
                "— вещи в равной степени необходимые",
            )],
        ];
        let expected = "Копить деньги и бриться — вещи в равной степени необходимые";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn joins_recognized_abbreviation_continuations_across_pages() {
        let cases = [
            (
                "Также почти 70% этих ув.",
                "россиян приобрели в среднем каждый по три игрули",
            ),
            (
                "Можно использовать и другие способы, т. д.",
                "если они продолжают ту же мысль.",
            ),
            (
                "В первую очередь стоит отметить ценность стартового тезиса ув.",
                "Собеседника. Идея продолжает прежнюю мысль.",
            ),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }

        let completed_pages = vec![
            vec![supplied_pdf_body_line("Первый абзац полностью завершен.")],
            vec![supplied_pdf_body_line("Следующий абзац начинается здесь.")],
        ];
        assert_eq!(
            normalize_text(&pages_to_text(&completed_pages)),
            "Первый абзац полностью завершен.\n\nСледующий абзац начинается здесь."
        );
        assert_eq!(
            lines_to_html(&completed_pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>Следующий абзац начинается здесь.</p>"
        );
    }

    #[test]
    fn joins_uppercase_quoted_continuation_across_pages_and_preserves_bold() {
        let first = StyledLine {
            runs: vec![
                StyledRun {
                    text: "ранняя весна. ".into(),
                    bold: false,
                    italic: false,
                },
                StyledRun {
                    text: "Автору в этом случае 18 лет. Автор имеет погоняло".into(),
                    bold: true,
                    italic: false,
                },
            ],
            size: 12.0,
            gap_before: 0.0,
            left: 50.0,
            right: 250.0,
            y: 0.0,

            quote_member: false,
        };
        let second = StyledLine {
            runs: vec![
                StyledRun {
                    text: "«Сверчок»".into(),
                    bold: true,
                    italic: false,
                },
                StyledRun {
                    text: " по причине своей неугомонной говорливости.".into(),
                    bold: false,
                    italic: false,
                },
            ],
            size: 12.0,
            gap_before: 0.0,
            left: 50.0,
            right: 250.0,
            y: 0.0,

            quote_member: false,
        };
        let pages = vec![vec![first], vec![second]];

        let html = lines_and_images_to_html(&pages, &[vec![], vec![]]);
        assert_eq!(
            html,
            "<p>ранняя весна. <strong>Автору в этом случае 18 лет. Автор имеет погоняло «Сверчок»</strong> по причине своей неугомонной говорливости.</p>"
        );
        let plain_text = normalize_text(&pages_to_text(&pages));
        assert!(
            plain_text.contains("погоняло «Сверчок» по причине"),
            "{plain_text}"
        );

        let completed = vec![
            vec![line("Законченное предложение.", 12.0)],
            vec![line("«Новая мысль» начинается здесь.", 12.0)],
        ];
        let separated_html = lines_and_images_to_html(&completed, &[vec![], vec![]]);
        assert_eq!(
            separated_html,
            "<p>Законченное предложение.</p>\n<p>«Новая мысль» начинается здесь.</p>"
        );
        assert!(normalize_text(&pages_to_text(&completed)).contains("\n\n"));
    }

    #[test]
    fn joins_page_continuation_when_first_word_is_emphasized() {
        let pages = vec![
            vec![line("уже отвечалось, потому что", 15.0)],
            vec![StyledLine {
                runs: vec![
                    StyledRun {
                        text: "любой".into(),
                        bold: false,
                        italic: true,
                    },
                    StyledRun {
                        text: " вопрос есть вопрос добра и зла.".into(),
                        bold: false,
                        italic: false,
                    },
                ],
                size: 15.0,
                gap_before: 0.0,
                left: 50.0,
                right: 250.0,
                y: 0.0,

                quote_member: false,
            }],
        ];
        let expected = "уже отвечалось, потому что любой вопрос есть вопрос добра и зла.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(
            lines_to_html(&pages),
            "<p>уже отвечалось, потому что <em>любой</em> вопрос есть вопрос добра и зла.</p>"
        );
    }

    #[test]
    fn preserves_a_real_paragraph_boundary_across_pages() {
        let pages = vec![
            vec![line("Первый абзац полностью завершен.", 12.0)],
            vec![line("Следующий абзац начинается здесь.", 12.0)],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Первый абзац полностью завершен.\n\nСледующий абзац начинается здесь."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>Следующий абзац начинается здесь.</p>"
        );
    }

    #[test]
    fn joins_parenthetical_continuation_across_pages_but_keeps_completed_boundary() {
        let continuation_pages = vec![
            vec![line(
                "Это по идее не служение, а самообслуживание — и на практике",
                12.0,
            )],
            vec![line(
                "(просто напоминаю статистику) данный лайфстайл приводит к росту тревог.",
                12.0,
            )],
        ];
        let expected = "Это по идее не служение, а самообслуживание — и на практике (просто напоминаю статистику) данный лайфстайл приводит к росту тревог.";
        assert_eq!(
            normalize_text(&pages_to_text(&continuation_pages)),
            expected
        );
        assert_eq!(
            lines_to_html(&continuation_pages),
            format!("<p>{expected}</p>")
        );

        let completed_pages = vec![
            vec![line("Первый абзац полностью завершен.", 12.0)],
            vec![line("(Это отдельное пояснение.)", 12.0)],
        ];
        assert_eq!(
            normalize_text(&pages_to_text(&completed_pages)),
            "Первый абзац полностью завершен.\n\n(Это отдельное пояснение.)"
        );
        assert_eq!(
            lines_to_html(&completed_pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>(Это отдельное пояснение.)</p>"
        );
    }

    #[test]
    fn joins_reported_parenthetical_page_continuation_in_text_and_html() {
        let first_page = "Осознанность&Саморазвитие же суть россыпь полутерапевтических- полуколдуских (соотношение может сильно варьироваться) практик, чья финальная задача, она же высшая ценность, состоит в «чувствовать себя хорошо». Это по идее не служение, а самообслуживание — и на практике";
        let second_page = "(просто напоминаю статистику) данный лайфстайл приводит не к снижению, а к росту тревог и случаев душевных расстройств.";
        let pages = vec![vec![line(first_page, 12.0)], vec![line(second_page, 12.0)]];
        let expected = format!("{first_page} {second_page}");

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(
            lines_to_html(&pages),
            format!("<p>{}</p>", expected.replace('&', "&amp;"))
        );
    }

    #[test]
    fn joins_uppercase_page_continuations_in_text_and_html() {
        let cases = [
            (
                "... посадить некоторых и напугать многих представителей группы",
                "Вэнса, Тиля, Маска и всех остальных «прагматиков».",
            ),
            (
                "... случае реализации конкретных действий или бездействий в адрес Пекина (Москвы,",
                "Тегерана и т. д., причём нужно ещё понимать...",
            ),
            (
                "... ибо если вы помогаете Его",
                "Превосходительству Генерал-Адмиралу Аладдину",
            ),
            (
                "... «самое безопасное место для форсирования",
                "Мары» (спойлер — это участок на границе Кении и Танзании",
            ),
            (
                "... в интернете наш король контента — не ежегодные послания покойного",
                "Баффетта акционерам и не уроки китайского",
            ),
            (
                "...что в упомянутом ув. Петром",
                "Риме. Речь, естественно, об Акта Диурна",
            ),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn joins_multi_part_proper_names_across_page_boundaries() {
        let cases = [
            (
                "Как мы знаем из фильма, Гай Юлий Цезарь",
                "Август Германик пришёл к власти.",
            ),
            (
                "В музыке особенно известен Иоганн Себастьян",
                "Бах, родившийся в Германии.",
            ),
            (
                "Работы французского художника Пьер",
                "Огюст Ренуар выставлялись во многих музеях.",
            ),
            ("В русской литературе известен поэт Александр", "Пушкин."),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn keeps_page_boundary_when_capitalized_words_do_not_form_name_sequence() {
        let cases = [(
            "Предыдущий абзац завершил Гай Юлий Цезарь.",
            "Август Германик пришёл к власти.",
        )];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first}\n\n{second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(
                lines_to_html(&pages),
                format!("<p>{first}</p>\n<p>{second}</p>")
            );
        }

        let previous = supplied_pdf_body_line("Предыдущий рассказчик упомянул Пушкин");
        let mut next = supplied_pdf_body_line("Но началась новая тема.");
        next.left += next.size;
        let pages = vec![vec![previous], vec![next]];
        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий рассказчик упомянул Пушкин\n\nНо началась новая тема."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий рассказчик упомянул Пушкин</p>\n<p>Но началась новая тема.</p>"
        );
    }

    #[test]
    fn joins_unfinished_uppercase_complement_across_pages_but_keeps_completed_sentence_separate() {
        let first = "Конечно, на Балтике давненько не видали цунами. Конечно, бояться";
        let second = "Фукусимы-на-Одере примерно то же, что бояться крокодилов в Енисее.";
        let pages = vec![
            vec![supplied_pdf_body_line(first)],
            vec![supplied_pdf_body_line(second)],
        ];
        let expected = format!("{first} {second}");

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));

        let completed_pages = vec![
            vec![supplied_pdf_body_line(
                "Предыдущий абзац полностью завершён.",
            )],
            vec![supplied_pdf_body_line(
                "Фукусимы-на-Одере начинается новый абзац.",
            )],
        ];
        assert_eq!(
            normalize_text(&pages_to_text(&completed_pages)),
            "Предыдущий абзац полностью завершён.\n\nФукусимы-на-Одере начинается новый абзац."
        );
        assert_eq!(
            lines_to_html(&completed_pages),
            "<p>Предыдущий абзац полностью завершён.</p>\n<p>Фукусимы-на-Одере начинается новый абзац.</p>"
        );
    }

    #[test]
    fn conditional_clause_across_pages() {
        let clause = "Гавана предпримет ответные меры.";
        for (first, offset, joins) in [
            ("Он пригрозил ударом, если", 0.0, true),
            ("Они это перенесли", 0.0, false),
            ("Он завершил выступление.", 0.0, false),
            ("Он пригрозил ударом, если", 20.0, false),
        ] {
            let mut next = supplied_pdf_body_line(clause);
            next.left += offset;
            let pages = vec![vec![supplied_pdf_body_line(first)], vec![next]];
            let (text, html) = if joins {
                (
                    format!("{first} {clause}"),
                    format!("<p>{first} {clause}</p>"),
                )
            } else {
                (
                    format!("{first}\n\n{clause}"),
                    format!("<p>{first}</p>\n<p>{clause}</p>"),
                )
            };
            assert_eq!(normalize_text(&pages_to_text(&pages)), text);
            assert_eq!(lines_to_html(&pages), html);
        }
    }

    #[test]
    fn joins_reported_quoted_page_boundary_continuations_in_text_and_html() {
        let cases = [
            (
                "Суть: в американской элите (и это транспартийный феномен) есть два крупных",
                "«идеологических» течения в зависимости от того, какую стратегию они хотят реализовать в отношении",
            ),
            (
                "В практическом смысле это очень хорошая ситуация для нас с вами, потому что в американском элитном (медийном, экспертном) сознании не могут одновременно",
                "«гореть» несколько тем. Всегда главные конфликты, «темки», бабки, привилегии, карьерные риски и карьерные перспективы",
            ),
        ];

        for (first, second) in cases {
            let pages = vec![
                vec![supplied_pdf_body_line(first)],
                vec![supplied_pdf_body_line(second)],
            ];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn preserves_page_boundary_before_new_quoted_paragraph_after_completed_sentence() {
        let pages = vec![
            vec![supplied_pdf_body_line(
                "Предыдущий абзац полностью завершен.",
            )],
            vec![supplied_pdf_body_line("«Это новая тема.»")],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий абзац полностью завершен.\n\n«Это новая тема.»"
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий абзац полностью завершен.</p>\n<p>«Это новая тема.»</p>"
        );
    }

    #[test]
    fn preserves_page_boundary_before_em_dash_paragraph_after_completed_sentence() {
        let pages = vec![
            vec![supplied_pdf_body_line(
                "Предыдущий абзац полностью завершён.",
            )],
            vec![supplied_pdf_body_line("— Это новая мысль.")],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий абзац полностью завершён.\n\n— Это новая мысль."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий абзац полностью завершён.</p>\n<p>— Это новая мысль.</p>"
        );
    }

    #[test]
    fn preserves_page_boundary_after_completed_link_before_uppercase_paragraph() {
        let pages = vec![
            vec![line(
                "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225",
                12.0,
            )],
            vec![line("Традиционно напоминаю несколько моментов:", 12.0)],
        ];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Предыдущий апдейт тут -> sponsr.ru/crimsonanalytics/172225\n\nТрадиционно напоминаю несколько моментов:"
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Предыдущий апдейт тут -&gt; sponsr.ru/crimsonanalytics/172225</p>\n<p>Традиционно напоминаю несколько моментов:</p>"
        );
    }

    #[test]
    fn joins_sentence_continuation_across_large_within_page_gap_in_text_and_html() {
        let first = line(
            "Нужно всей планетой платить очень много денег зелёным спасителям,",
            15.0,
        );
        let mut continuation = line(
            "а доказательством их эффективности будет то, что напророченная ими же всеобщая гибель не состоится.",
            15.0,
        );
        continuation.gap_before = 39.0;
        let pages = vec![vec![first, continuation]];
        let expected = "Нужно всей планетой платить очень много денег зелёным спасителям, а доказательством их эффективности будет то, что напророченная ими же всеобщая гибель не состоится.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
    }

    #[test]
    fn joins_quoted_continuations_across_large_within_page_gaps_in_text_and_html() {
        let cases = [
            (
                "... есть два крупных",
                "«идеологических» течения в зависимости от того, какую стратегию они хотят реализовать в отношении",
            ),
            (
                "... потому что в американском элитном (медийном, экспертном) сознании не могут одновременно",
                "«гореть» несколько тем. Всегда главные конфликты, «темки», бабки, привилегии, карьерные риски и карьерные",
            ),
        ];

        for (first, second) in cases {
            let mut continuation = line(second, 15.0);
            continuation.gap_before = 39.0;
            let pages = vec![vec![line(first, 15.0), continuation]];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn joins_reported_honorific_continuations_in_text_and_html() {
        let cases = [
            (
                "Понедельник, ув. друзья, и в кабине «Орбитального экспресса» ув.",
                "Александр Романов с захватывающим вопросом о вопросах.",
            ),
            (
                "В первую очередь стоит отметить ценность стартового тезиса ув.",
                "Собеседника. Идея «геноцида неизвестности», наступившего сейчас, безусловно соответствует",
            ),
        ];

        for (first, second) in cases {
            let mut continuation = line(second, 15.0);
            continuation.gap_before = 39.0;
            let pages = vec![vec![line(first, 15.0), continuation]];
            let expected = format!("{first} {second}");

            assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
            assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));
        }
    }

    #[test]
    fn joins_abbreviation_continuation_across_large_gap_only_with_compatible_layout() {
        let first = line("Также почти 70% этих ув.", 15.0);
        let mut continuation = line("россиян приобрели в среднем каждый по три игрули.", 15.0);
        continuation.gap_before = 39.0;
        let pages = vec![vec![first.clone(), continuation.clone()]];
        let expected = "Также почти 70% этих ув. россиян приобрели в среднем каждый по три игрули.";

        assert_eq!(normalize_text(&pages_to_text(&pages)), expected);
        assert_eq!(lines_to_html(&pages), format!("<p>{expected}</p>"));

        let mut mismatched_style = continuation.clone();
        mismatched_style.runs[0].bold = true;
        assert!(!large_gap_continues_sentence(&first, &mismatched_style));

        let mut mismatched_alignment = continuation;
        mismatched_alignment.left += 60.0;
        assert!(!large_gap_continues_sentence(&first, &mismatched_alignment));
    }

    #[test]
    fn keeps_large_gap_after_completed_sentence_as_paragraph_boundary() {
        let first = line("Первый абзац полностью завершен.", 15.0);
        let mut next_paragraph = line("Следующий абзац начинается здесь.", 15.0);
        next_paragraph.gap_before = 39.0;
        let pages = vec![vec![first, next_paragraph]];

        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Первый абзац полностью завершен.\n\nСледующий абзац начинается здесь."
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>Следующий абзац начинается здесь.</p>"
        );

        let mut quoted_new_paragraph = line("«Это отдельная мысль.»", 15.0);
        quoted_new_paragraph.gap_before = 39.0;
        let pages = vec![vec![
            line("Первый абзац полностью завершен.", 15.0),
            quoted_new_paragraph,
        ]];
        assert_eq!(
            normalize_text(&pages_to_text(&pages)),
            "Первый абзац полностью завершен.\n\n«Это отдельная мысль.»"
        );
        assert_eq!(
            lines_to_html(&pages),
            "<p>Первый абзац полностью завершен.</p>\n<p>«Это отдельная мысль.»</p>"
        );
    }
}
