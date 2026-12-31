//go:build tools

// Package dependencies keeps the migration's selected modules visible to go mod tidy.
package dependencies

import (
	_ "github.com/documatrix/go-hunspell"
	_ "github.com/gin-gonic/gin"
	_ "github.com/yfedoseev/pdf_oxide/go"
	_ "golang.org/x/crypto/argon2"
	_ "golang.org/x/image/draw"
	_ "modernc.org/sqlite"
)
