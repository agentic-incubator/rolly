// Package rolly holds the two licence files, so they are built into the program and every copy of
// it carries them. The program itself is in cmd/rolly.
//
// THIRD_PARTY_NOTICES.txt is made by `go run ./internal/notices/gen`; a test in internal/notices
// fails when it is out of date.
package rolly

import _ "embed"

// License is rolly's own licence.
//
//go:embed LICENSE
var License string

// ThirdPartyNotices holds the licences of everything else built into rolly: the Go libraries, Go
// itself, the typefaces and the sorting table.
//
//go:embed THIRD_PARTY_NOTICES.txt
var ThirdPartyNotices string
