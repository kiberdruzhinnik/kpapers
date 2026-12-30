#![no_main]
#![allow(dead_code)]

#[allow(unused_imports)]
#[path = "../../src/pdf/mod.rs"]
mod pdf;
#[path = "../../src/pdf_processing.rs"]
mod pdf_processing;

use std::{cell::Cell, panic};

thread_local! {
    static EXTRACTING_PDF: Cell<bool> = const { Cell::new(false) };
}

libfuzzer_sys::fuzz_target!(init: {
    // libFuzzer's default hook aborts before catch_unwind can run.
    let fuzzer_hook = panic::take_hook();
    panic::set_hook(Box::new(move |info| {
        if !EXTRACTING_PDF.get() {
            fuzzer_hook(info);
        }
    }));
}, |data: &[u8]| {
    const MAX_PDF_BYTES: usize = 2 * 1024 * 1024;
    EXTRACTING_PDF.set(true);
    let result = panic::catch_unwind(|| pdf_processing::extract_pdf(data, MAX_PDF_BYTES));
    EXTRACTING_PDF.set(false);
    drop(result);
});
