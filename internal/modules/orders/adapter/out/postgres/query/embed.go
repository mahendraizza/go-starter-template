// Package query menyediakan akses embed ke sumber query sqlc untuk tooling
// seperti gate EXPLAIN, sehingga tool tidak perlu menduplikasi teks SQL.
package query

import _ "embed"

// OrdersSQL adalah isi orders.sql apa adanya.
//
//go:embed orders.sql
var OrdersSQL string
