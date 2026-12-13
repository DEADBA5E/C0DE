package exempt

import _ "embed"

// ! schema: frozen format written by other tools
//
//go:embed schema.sql
var Schema string
