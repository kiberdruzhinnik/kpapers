# Spec Delta

## MODIFIED Requirements

### Requirement: Preserve lexical hyphens across visual line wraps
The system SHALL retain lexical hyphens when a hyphenated word or compound wraps across lines or pages without whitespace. A line-ending hyphen is a word hyphenation break only if the last non-space character before it is a letter or digit; a standalone hyphen after punctuation or space follows normal line and paragraph separation rules. Remove the hyphen only when Russian lexical data confirms the joined word and rejects the hyphenated form; otherwise preserve it and join without whitespace.

#### Scenario: Russian lexical compound wraps between its components
- **WHEN** a PDF line ends with `проповедники-` and the next line begins with `фундаменталисты`
- **THEN** reconstructed text joins the lines as `проповедники-фундаменталисты`

#### Scenario: Russian hyphenated adverb wraps between its components
- **WHEN** a visual line or page ends with `во-` and the next begins with `вторых`
- **THEN** extracted text and published HTML preserve the hyphen and contain `во-вторых`

#### Scenario: Other lowercase Russian lexical compounds wrap within a page or across a page boundary
- **WHEN** a visual line or page ends with `какой-` before `либо`, or `государств-` before `членов`
- **THEN** extracted text and published HTML preserve the lexical hyphen and join each continuation without whitespace, as `какой-либо` and `государств-членов`

#### Scenario: Capitalized Russian lexical compounds wrap across visual lines
- **WHEN** a visual line ends with `Украина-` before `Россия`, `Косиняк-` before `Камыш`, or `Эр-` before `Рияде`
- **THEN** extracted text and published HTML preserve the lexical hyphen and join the components without whitespace as `Украина-Россия`, `Косиняк-Камыш`, and `Эр-Рияде`

#### Scenario: Russian discretionary word hyphens wrap across a visual line
- **WHEN** a visual line ends with `пристрасти-` before `лись` or `неискушен-` before `ными`, and Russian lexical data identifies the joined word without a hyphen
- **THEN** extracted text and published HTML join the word fragments without a hyphen or whitespace as `пристрастились` and `неискушенными`

#### Scenario: Russian lexical data identifies a discretionary hyphen in an unlisted word
- **WHEN** a visual line ends with a Russian word fragment and a hyphen before a continuation, and Russian lexical data identifies the concatenated form as a word while the hyphenated form is not lexical
- **THEN** extracted text and published HTML remove the discretionary hyphen and join the fragments without whitespace

#### Scenario: Russian lexical data identifies a lexical hyphen in an unlisted compound
- **WHEN** a visual line ends with a Russian lexical component and a hyphen before a continuation, and Russian lexical data identifies the hyphenated form as lexical
- **THEN** extracted text and published HTML preserve the hyphen and join the components without whitespace

#### Scenario: Hyphen reconstruction works across a page boundary
- **WHEN** a lexical or discretionary Russian hyphen break occurs between adjacent PDF pages
- **THEN** extracted text and published HTML apply the same lexical classification and joining behavior as for a break within a page

#### Scenario: Numeric prefix hyphen before a lowercase Cyrillic continuation
- **WHEN** a visual line or page ends with `18-` and the next begins with `летняя`
- **THEN** extracted text and published HTML preserve the hyphen and contain `18-летняя` without whitespace around the hyphen

#### Scenario: Latin or mixed-script stem hyphen before a lowercase continuation
- **WHEN** a visual line ends with a stem containing non-Cyrillic letters or digits followed by a hyphen, such as `PDF-` or `18-` with Latin continuation, and Russian lexical data does not confirm a discretionary join
- **THEN** extracted text and published HTML preserve the hyphen and join the fragments without whitespace

#### Scenario: Unrecognized Russian fragments retain their hyphen
- **WHEN** a visual line ends with Cyrillic fragments joined by a hyphen whose concatenated and hyphenated forms are both unrecognized by Russian lexical data
- **THEN** extracted text and published HTML preserve the hyphen and join the fragments without whitespace

#### Scenario: Line hyphen is not removed when next fragment is not a lexical continuation
- **WHEN** a line ends with a non-Russian or numeric stem and hyphen and the next line begins with an uppercase or non-letter character that does not establish a hyphenated line continuation
- **THEN** the hyphen is preserved and normal line or paragraph separation rules apply without stripping the hyphen

#### Scenario: Standalone trailing hyphen after punctuation does not merge a following paragraph
- **WHEN** an italic line ends with `— Мир может быть непознаваем, но быть при этом вполне материален? -` separated from a following non-italic line beginning `но, если будем` by a large vertical paragraph gap
- **THEN** extracted text and published HTML keep the italic line and the following non-italic line in separate paragraphs with no glued `?-но` or `?но` junction

#### Scenario: Standalone trailing hyphen is not treated as word hyphenation on a normal line gap
- **WHEN** a line ends with a punctuation mark or closing quote followed by a hyphen token such as `? -` and the next line begins with lowercase text on a normal line gap
- **THEN** the hyphen is not classified as a word hyphenation break and the lines are joined according to ordinary continuation and paragraph rules rather than stripping or gluing the hyphen

#### Scenario: Standalone trailing hyphen keeps a separator from following lowercase text
- **WHEN** a line ends with a standalone hyphen token after punctuation such as `? -` and the following line begins with lowercase text
- **THEN** reconstructed text and published HTML separate the hyphen and the following text with a paragraph break or a space and never produce a glued `?-но` or `?но` junction

## ADDED Requirements

### Requirement: Preserve fill-and-stroke PDF emphasis on non-bold font faces
When a PDF paints text using a fill-and-stroke text rendering mode (Tr 2 or 6) on a font face whose metadata is not bold, the system SHALL treat that stroked run as bold emphasis even though font metadata alone leaves it regular. Stroked runs SHALL be emitted inside `<strong>` (and corresponding bold Markdown), merged with adjacent runs of the same bold state and leaving surrounding regular text unwrapped. Invisible text rendering modes (Tr 3 and 7) SHALL remain excluded.

#### Scenario: Inline fill-and-stroke bold phrase within regular prose
- **WHEN** a PDF paragraph mixes non-stroked regular runs with fill-and-stroke runs on the same non-bold font face, as `А как я могу сравнивать` followed by stroked `свой нынешний труд с собственным трудом 30-`
- **THEN** published HTML wraps only the stroked phrase in `<strong>` and leaves `А как я могу сравнивать` unwrapped

#### Scenario: Fill-and-stroke bold phrase in a numbered paragraph
- **WHEN** a PDF numbered paragraph begins with `1) ` in non-stroked mode followed by a fill-and-stroke span `что такое материя-то — мы уж точно познали` on the same light font face and then non-stroked regular prose
- **THEN** published HTML and Markdown preserve `что такое материя-то — мы уж точно познали` inside `<strong>` / `**...**` and keep the `1) ` label and remainder of the paragraph regular

#### Scenario: Font-metadata bold continues to be preserved without duplication
- **WHEN** a text run already carries bold font metadata and is also painted with a fill-and-stroke rendering mode
- **THEN** the run is rendered with a single `<strong>` element and adjacent runs with identical style are merged without duplicate nested tags
