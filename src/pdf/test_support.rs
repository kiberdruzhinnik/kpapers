use pdf_oxide::geometry::Rect;
use pdf_oxide::layout::{TextChar, TextLine, Word};

use super::layout::{StyledLine, StyledRun, text_lines_to_styled_lines};

pub(super) const AD: &str = "skladchik.ORG\nТы еще\nне в Клубе?\nЧто такое Клуб «Складчик»?";

pub(super) fn representative_skladchik_banner(background: [u8; 3]) -> image::DynamicImage {
    let mut image = image::RgbImage::from_pixel(645, 57, image::Rgb(background));
    let colors = [
        [230, 35, 40],
        [245, 120, 10],
        [240, 220, 20],
        [25, 170, 65],
        [20, 170, 210],
        [30, 70, 200],
        [170, 40, 180],
    ];
    for y in 0..57i32 {
        for x in 0..57i32 {
            let dx = x - 28;
            let dy = y - 28;
            if dx * dx + dy * dy <= 26 * 26 {
                let angle = (dy as f32).atan2(dx as f32);
                let sector = (((angle + std::f32::consts::PI) / (2.0 * std::f32::consts::PI)
                    * colors.len() as f32) as usize)
                    .min(colors.len() - 1);
                image.put_pixel(x as u32, y as u32, image::Rgb(colors[sector]));
            }
        }
    }
    for (x, y, width, height) in [
        (80, 3, 54, 51),
        (142, 3, 43, 51),
        (196, 3, 55, 51),
        (264, 3, 54, 51),
        (327, 3, 53, 51),
        (390, 3, 57, 51),
        (458, 3, 48, 51),
        (516, 3, 55, 51),
        (580, 3, 60, 51),
    ] {
        for py in y..y + height {
            for px in x..x + width {
                if (px + py) % 4 != 0 {
                    image.put_pixel(px, py, image::Rgb([255, 145, 0]));
                }
            }
        }
    }
    image::DynamicImage::ImageRgb8(image)
}

pub(super) fn line(text: &str, size: f32) -> StyledLine {
    StyledLine {
        runs: vec![StyledRun {
            text: text.into(),
            bold: false,
            italic: false,
        }],
        size,
        gap_before: 0.0,
        left: 50.0,
        right: 50.0 + text.chars().count() as f32 * size * 0.5,
        y: 0.0,

        quote_member: false,
    }
}

pub(super) fn supplied_pdf_body_line(text: &str) -> StyledLine {
    let mut line = line(text, 12.0);
    line.left = 60.0;
    line
}

pub(super) fn simple_pdf_pages(texts: &[&str]) -> Vec<u8> {
    let font_id = 3 + 2 * texts.len();
    let mut objects = vec![
        "<< /Type /Catalog /Pages 2 0 R >>".to_owned(),
        format!(
            "<< /Type /Pages /Kids [{}] /Count {} >>",
            (0..texts.len())
                .map(|index| format!("{} 0 R", 3 + 2 * index))
                .collect::<Vec<_>>()
                .join(" "),
            texts.len()
        ),
    ];
    for (index, text) in texts.iter().enumerate() {
        let page_id = 3 + 2 * index;
        let content_id = page_id + 1;
        objects.push(format!(
                "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 {font_id} 0 R >> >> /Contents {content_id} 0 R >>"
            ));
        let content = format!("BT /F1 12 Tf 50 700 Td ({text}) Tj ET");
        objects.push(format!(
            "<< /Length {} >>\nstream\n{content}\nendstream",
            content.len() + 1
        ));
    }
    objects.push("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>".to_owned());
    let mut output = b"%PDF-1.4\n".to_vec();
    let mut offsets = Vec::new();
    for (index, object) in objects.iter().enumerate() {
        offsets.push(output.len());
        output.extend(format!("{} 0 obj\n{object}\nendobj\n", index + 1).as_bytes());
    }
    let xref = output.len();
    output.extend(format!("xref\n0 {}\n0000000000 65535 f \n", objects.len() + 1).as_bytes());
    for offset in offsets {
        output.extend(format!("{offset:010} 00000 n \n").as_bytes());
    }
    output.extend(
        format!(
            "trailer\n<< /Size {} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n",
            objects.len() + 1
        )
        .as_bytes(),
    );
    output
}

pub(super) fn styled_pdf_page(lines: &[(&str, f32, f32)]) -> Vec<u8> {
    let mut stream = String::from("BT\n");
    for (text, size, y) in lines {
        let encoded = text
            .bytes()
            .map(|byte| format!("{byte:02x}"))
            .collect::<String>();
        stream.push_str(&format!("1 0 0 1 50 {y} Tm /F1 {size} Tf <{encoded}> Tj\n"));
    }
    stream.push_str("ET");
    let objects = [
            "<< /Type /Catalog /Pages 2 0 R >>".to_owned(),
            "<< /Type /Pages /Kids [3 0 R] /Count 1 >>".to_owned(),
            "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>".to_owned(),
            format!(
                "<< /Length {} >>\nstream\n{stream}\nendstream",
                stream.len() + 1
            ),
            "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>".to_owned(),
        ];
    let mut output = b"%PDF-1.4\n".to_vec();
    let mut offsets = Vec::new();
    for (index, object) in objects.iter().enumerate() {
        offsets.push(output.len());
        output.extend(format!("{} 0 obj\n{object}\nendobj\n", index + 1).as_bytes());
    }
    let xref = output.len();
    output.extend(format!("xref\n0 {}\n0000000000 65535 f \n", objects.len() + 1).as_bytes());
    for offset in offsets {
        output.extend(format!("{offset:010} 00000 n \n").as_bytes());
    }
    output.extend(
        format!(
            "trailer\n<< /Size {} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n",
            objects.len() + 1
        )
        .as_bytes(),
    );
    output
}

pub(super) fn line_from_words(words: &[(&str, f32, bool)]) -> StyledLine {
    let mut positioned_words = Vec::new();
    let mut left = 0.0;
    for (text, gap_before, italic) in words {
        left += *gap_before;
        let mut chars = Vec::new();
        for (index, ch) in text.chars().enumerate() {
            let mut text_char = TextChar::simple(
                ch,
                Rect::new(left + index as f32 * 6.0, 20.0, 6.0, 12.0),
                "Fixture".into(),
                12.0,
            );
            text_char.is_italic = *italic;
            chars.push(text_char);
        }
        let word = Word::from_chars(chars);
        left += word.bbox.width;
        positioned_words.push(word);
    }
    text_lines_to_styled_lines(vec![TextLine::new(positioned_words)])
        .into_iter()
        .next()
        .expect("fixture has words")
}
