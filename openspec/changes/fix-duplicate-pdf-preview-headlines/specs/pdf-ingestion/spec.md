# Spec Delta

## MODIFIED Requirements

### Requirement: Preserve the complete wrapped CrimsonAnalytics headline
The system SHALL combine the visual lines of a supplied CrimsonAnalytics headline into one `<h2>`, prefer that complete headline over a shorter filename preview that repeats its beginning, omit publication date/time and reading-duration metadata between the preview and complete headline, and keep the following literal Markdown disclaimer in its own bold paragraph.

#### Scenario: Parse the supplied Coffee with a Banker headline and disclaimer
- **WHEN** the PDF contains the headline beginning `[Кофе с банкиром] Последствия поражения Трампа` and ending `заработках на деклассированных элементах и спонсорах Демпартии.` across wrapped lines, followed by `**это не инвестиционные рекомендации**`
- **THEN** published HTML begins with the complete headline in one `<h2>`, followed by `<p><strong>**это не инвестиционные рекомендации**</strong></p>`

#### Scenario: Reconstruct the supplied Novostnoy Desk headline
- **WHEN** the PDF headline begins `[Новостной деск] Новый импичмент Трампу` and continues on visually continuous lines through `гражданской войны внутри американской силовой элиты`
- **THEN** published HTML begins with the complete headline `[Новостной деск] Новый импичмент Трампу, дуализм позиции Путина, сколько и кому заплатили за «голову» Дженсена Хуанга, вендетта против Nvidia и конспирологические хроники гражданской войны внутри американской силовой элиты` in one `<h2>`, followed by the disclaimer in its own bold paragraph

#### Scenario: Prefer the full Russian List headline over its filename preview
- **WHEN** the PDF filename preview is `[Новостной деск] Апдейты по бумагам «Русского списка»` and the article headline continues with `: акции, коммерческая недвига, золото… Плюс: последствия выборов в США, отставка Лагард, уход главного защитника российских ЗВР, а также «ГУЛАГ-202» и прочие интересности с неприятностями`
- **THEN** published HTML begins with the complete expanded headline in one `<h2>` and does not emit the shorter preview as a separate heading

#### Scenario: Prefer the full Crimean Bridge headline over its filename preview
- **WHEN** the PDF filename preview is `[Новостной деск] Последствия ударов по Крымскому мосту` and the article headline continues with `, контуры «плана Кушнера» по продаже «украинского будущего» лондонским покровителям Зеленского и пять причин в пользу возобновления «горячей» войны с Ираном`
- **THEN** published HTML begins with the complete expanded headline in one `<h2>` and does not emit the shorter preview as a separate heading

#### Scenario: Omit metadata between the Coffee with a Banker preview and full headline
- **WHEN** the PDF contains the short preview `[Кофе с банкиром] Последствия поражения Трампа`, followed by publication time `11 нояб 0:33`, reading duration `1 минута`, and the expanded headline
- **THEN** published HTML begins with only the expanded headline in one `<h2>` and omits the preview, timestamp, and reading duration from the leading publication content

#### Scenario: Preserve the article when no expanded headline follows a preview
- **WHEN** a PDF contains a filename preview but no following headline that clearly extends that preview
- **THEN** the preview and subsequent article content remain available without unrelated leading content being removed
