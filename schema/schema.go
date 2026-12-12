// Package schema embeds the canonical natigen worker contract schemas.
// natigen-kotlin and natigen-dart vendor these files byte for byte.
package schema

import _ "embed"

// Request is schema/request.schema.json.
//
//go:embed request.schema.json
var Request []byte

// Response is schema/response.schema.json.
//
//go:embed response.schema.json
var Response []byte
