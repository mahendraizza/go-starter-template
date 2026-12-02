// Package migrations menyediakan akses embed ke seluruh berkas migrasi Goose.
package migrations

import "embed"

//go:embed orders/*.sql platform/*.sql
var FS embed.FS
