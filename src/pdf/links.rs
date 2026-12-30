use pdf_oxide::PdfDocument;
use pdf_oxide::annotations::LinkAction;
use pdf_oxide::geometry::Rect;
use pdf_oxide::layout::{FontWeight, TextChar, TextLine, Word};
use std::{collections::BTreeMap, ops::Range};

/// Recover split decimal boxes and wrapped links using the page annotations
/// to keep numeric URL fragments out of decimal reconstruction.
pub(super) fn repair_page_text(document: &PdfDocument, page: usize, lines: &mut [TextLine]) {
    let annotations = document.get_annotations(page).unwrap_or_default();
    let mut targets = BTreeMap::new();
    for annotation in annotations {
        let (Some(LinkAction::Uri(uri)), Some(rect)) = (annotation.action, annotation.rect) else {
            continue;
        };
        if uri.len() <= 2048 && uri.bytes().all(|byte| byte.is_ascii_graphic()) {
            targets.entry(uri).or_insert_with(Vec::new).push(rect);
        }
    }

    super::layout::rejoin_split_decimals(lines, |bbox| {
        targets
            .values()
            .flatten()
            .any(|&rect| rect_contains(rect, bbox))
    });
    repair_wrapped_urls(lines, targets);
}

fn repair_wrapped_urls(lines: &mut [TextLine], targets: BTreeMap<String, Vec<[f64; 4]>>) {
    for (uri, rects) in targets {
        if try_repair_wrapped_url(lines, &uri, &rects) {
            continue;
        }

        if !rects.windows(2).any(|pair| pair[0][1] != pair[1][1]) {
            continue;
        }

        // A merged word can include glyphs on both sides of the annotation
        // boundary. Keep a split only on lines changed by a validated repair.
        let mut candidate = lines.to_vec();
        for line in &mut candidate {
            let words = std::mem::take(&mut line.words);
            for word in words {
                let inside =
                    |glyph: &TextChar| rects.iter().any(|rect| rect_contains(*rect, glyph.bbox));
                if word
                    .chars
                    .iter()
                    .map(|glyph| glyph.char)
                    .eq(word.text.chars())
                    && word
                        .chars
                        .windows(2)
                        .any(|pair| inside(&pair[0]) != inside(&pair[1]))
                {
                    line.words.extend(
                        word.chars
                            .chunk_by(|a, b| inside(a) == inside(b))
                            .map(|glyphs| Word::from_chars(glyphs.to_vec())),
                    );
                } else {
                    line.words.push(word);
                }
            }
        }
        if try_repair_wrapped_url(&mut candidate, &uri, &rects) {
            for (line, repaired) in lines.iter_mut().zip(candidate) {
                if line.text != repaired.text {
                    *line = repaired;
                }
            }
        }
    }
}

fn try_repair_wrapped_url(lines: &mut [TextLine], uri: &str, rects: &[[f64; 4]]) -> bool {
    let Some((first, upper, lower)) = wrapped_word_ranges(lines, rects) else {
        return false;
    };
    let left = joined_words(&lines[first], upper.clone());
    let right = joined_words(&lines[first + 1], lower.clone());
    let Some(target) = corrected_url(uri, &left, &right) else {
        return false;
    };
    let Some(punctuation) = lines[first + 1].words.get(lower.end) else {
        return false;
    };
    if !punctuation
        .text
        .chars()
        .all(|ch| matches!(ch, ')' | ']' | ',' | '.' | ';'))
    {
        return false;
    }

    let text = format!("{target}{}", punctuation.text);
    replace_words(&mut lines[first], upper, &text);
    lines[first + 1].words.drain(..=lower.end);
    sync_line_text(&mut lines[first + 1]);
    true
}

fn rect_contains([x1, y1, x2, y2]: [f64; 4], bbox: Rect) -> bool {
    let x = f64::from(bbox.x + bbox.width / 2.0);
    let y = f64::from(bbox.y);
    (x1..=x2).contains(&x) && (y1..=y2).contains(&y)
}

fn wrapped_word_ranges(
    lines: &[TextLine],
    rects: &[[f64; 4]],
) -> Option<(usize, Range<usize>, Range<usize>)> {
    let mut hits = BTreeMap::<usize, Range<usize>>::new();
    for &rect in rects {
        for (line_idx, line) in lines.iter().enumerate() {
            for (index, word) in line.words.iter().enumerate() {
                if rect_contains(rect, word.bbox) {
                    let hit = hits.entry(line_idx).or_insert(index..index);
                    hit.start = hit.start.min(index);
                    hit.end = hit.end.max(index + 1);
                }
            }
        }
    }
    let mut hits = hits.into_iter();
    let (first, upper) = hits.next()?;
    let (second, lower) = hits.next()?;
    (hits.next().is_none()
        && second == first + 1
        && upper.end == lines[first].words.len()
        && lower.start == 0)
        .then_some((first, upper, lower))
}

fn joined_words(line: &TextLine, range: Range<usize>) -> String {
    line.words[range]
        .iter()
        .map(|word| word.text.as_str())
        .collect()
}

fn corrected_url<'a>(uri: &'a str, left: &str, right: &str) -> Option<&'a str> {
    let bare = uri
        .strip_prefix("https://")
        .or_else(|| uri.strip_prefix("http://"))?;
    let target = if left.contains("://") { uri } else { bare };
    let (host, _) = bare.split_once('/')?;
    let visible_bare = left
        .strip_prefix("https://")
        .or_else(|| left.strip_prefix("http://"))
        .unwrap_or(left);
    let (_, visible_path) = visible_bare.split_once('/')?;
    if !left.contains(&host[host.find('.')?..]) || visible_path.len() < 8 || !left.ends_with('-') {
        return None;
    }
    let split = target.find(visible_path)? + visible_path.len();
    let (prefix, suffix) = target.split_at(split);
    let mut remaining = suffix.bytes().filter(u8::is_ascii_alphanumeric);
    let mut visible = right.bytes().filter(u8::is_ascii_alphanumeric);
    let missing = remaining
        .clone()
        .count()
        .checked_sub(visible.clone().count())?;
    if missing > 5 || !visible.all(|byte| remaining.any(|c| c == byte)) {
        return None;
    }
    let skipped = prefix.len().checked_sub(left.len())?;
    (skipped <= 8 && prefix.ends_with(left) && (prefix != left || suffix != right))
        .then_some(target)
}

fn replace_words(line: &mut TextLine, range: Range<usize>, text: &str) {
    let right = line.words[range.end - 1].bbox.right();
    let word = &mut line.words[range.start];
    word.bbox.width = right - word.bbox.x;
    word.text = text.to_owned();
    // The replacement includes characters from the lower line and the link
    // target. Give it the original upper word's style and display bounds.
    let width = word.bbox.width / text.chars().count() as f32;
    word.chars = text
        .chars()
        .enumerate()
        .map(|(index, ch)| {
            let mut glyph = TextChar::simple(
                ch,
                Rect::new(
                    word.bbox.x + index as f32 * width,
                    word.bbox.y,
                    width,
                    word.bbox.height,
                ),
                word.dominant_font.clone(),
                word.avg_font_size,
            );
            glyph.font_weight = if word.is_bold {
                FontWeight::Bold
            } else {
                FontWeight::Normal
            };
            glyph.is_italic = word.is_italic;
            glyph.synthetic = true;
            glyph
        })
        .collect();
    line.words.drain(range.start + 1..range.end);
    sync_line_text(line);
}

pub(super) fn sync_line_text(line: &mut TextLine) {
    line.text = line
        .words
        .iter()
        .map(|word| word.text.as_str())
        .collect::<Vec<_>>()
        .join(" ");
}

#[cfg(test)]
mod tests {
    use super::*;

    fn word(text: &str, x: f32, y: f32) -> Word {
        Word::from_chars(
            text.chars()
                .enumerate()
                .map(|(index, ch)| {
                    TextChar::simple(
                        ch,
                        Rect::new(x + index as f32, y, 1.0, 10.0),
                        "Fixture".into(),
                        10.0,
                    )
                })
                .collect(),
        )
    }

    #[test]
    fn repaired_wrapped_url_keeps_word_characters_and_line_text_in_sync() {
        let uri = "https://example.com/long-path-part-end";
        let mut lines = [
            TextLine::new(vec![
                word("See", 0.0, 20.0),
                word("example.com/", 10.0, 20.0),
                word("long-path-", 22.0, 20.0),
            ]),
            TextLine::new(vec![
                word("part", 0.0, 0.0),
                word("end)", 4.0, 0.0),
                word("after", 12.0, 0.0),
            ]),
        ];
        let targets = BTreeMap::from([(
            uri.to_owned(),
            vec![[9.0, 19.0, 32.0, 21.0], [0.0, 0.0, 7.0, 1.0]],
        )]);
        repair_wrapped_urls(&mut lines, targets);

        assert_eq!(lines[0].words.len(), 2);
        assert_eq!(lines[0].words[1].text, "example.com/long-path-part-end)");
        assert_eq!(lines[0].text, "See example.com/long-path-part-end)");
        assert_eq!(lines[1].text, "after");
        for word in lines.iter().flat_map(|line| &line.words) {
            assert!(
                word.chars
                    .iter()
                    .map(|glyph| glyph.char)
                    .eq(word.text.chars())
            );
        }
    }
}
