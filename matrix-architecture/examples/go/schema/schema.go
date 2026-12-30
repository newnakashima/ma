// Package schema holds the database definition shared by all capabilities.
package schema

import _ "embed"

//go:embed schema.sql
var SQL string
