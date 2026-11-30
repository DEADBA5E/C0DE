package schema

import "embed"

//go:embed schema.sql
var Schema string

//go:embed all:migrations
var Migrations embed.FS
