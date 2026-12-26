use pdf_oxide::PdfDocument;
use pdf_oxide::annotations::LinkAction;
use pdf_oxide::layout::TextLine;
use std::{collections::BTreeMap, ops::Range};

/// Recover a visibly printed URL split over two link rectangles. The visible
/// text must match the target closely, so ordinary linked labels stay intact.
pub(super) fn repair_wrapped_urls(document: &PdfDocument, page: usize, lines: &mut [TextLine]) {
    let Ok(annotations) = document.get_annotations(page) else {
        return;
    };
    let mut targets = BTreeMap::new();
    for annotation in annotations {
        let (Some(LinkAction::Uri(uri)), Some(rect)) = (annotation.action, annotation.rect) else {
            continue;
        };
        if uri.len() <= 2048 && uri.bytes().all(|byte| byte.is_ascii_graphic()) {
            targets.entry(uri).or_insert_with(Vec::new).push(rect);
        }
    }

    for (uri, rects) in targets {
        let Some((first, upper, lower)) = wrapped_word_ranges(lines, &rects) else {
            continue;
        };
        let left = joined_words(&lines[first], upper.clone());
        let right = joined_words(&lines[first + 1], lower.clone());
        let Some(target) = corrected_url(&uri, &left, &right) else {
            continue;
        };
        let Some(punctuation) = lines[first + 1].words.get(lower.end) else {
            continue;
        };
        if !punctuation
            .text
            .chars()
            .all(|ch| matches!(ch, ')' | ']' | ',' | '.' | ';'))
        {
            continue;
        }
        let text = format!("{target}{}", punctuation.text);
        replace_words(&mut lines[first], upper, &text);
        lines[first + 1].words.drain(..=lower.end);
    }
}

fn wrapped_word_ranges(
    lines: &[TextLine],
    rects: &[[f64; 4]],
) -> Option<(usize, Range<usize>, Range<usize>)> {
    let mut hits = BTreeMap::<usize, Range<usize>>::new();
    for [x1, y1, x2, y2] in rects.iter().copied() {
        for (line_idx, line) in lines.iter().enumerate() {
            for (index, word) in line.words.iter().enumerate() {
                let x = f64::from(word.bbox.x + word.bbox.width / 2.0);
                let y = f64::from(word.bbox.y);
                if (x1..=x2).contains(&x) && (y1..=y2).contains(&y) {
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
    line.words.drain(range.start + 1..range.end);
}
