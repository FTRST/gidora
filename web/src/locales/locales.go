// Package locales gives the server the web app's translations, for emails.
package locales

import "embed"

// Files has one file for each language, such as pt-BR.json.
//
//go:embed *.json
var Files embed.FS
