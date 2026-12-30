// Package russianhunspell embeds the existing Russian spelling dictionary.
package russianhunspell

import "embed"

// FS contains the Russian affix and dictionary files.
//
//go:embed ru_RU.aff ru_RU.dic
var FS embed.FS
