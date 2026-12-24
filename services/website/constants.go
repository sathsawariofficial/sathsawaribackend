package website

import "time"

const (
	DefaultPath = "website/dist/"

	assetCache = "public, max-age=31536000, immutable"
	pageCache  = "no-cache"

	contactType      = "contact"
	maxContactLength = 16000

	// one message an hour from an address, and from a phone number
	contactWindow    = time.Hour
	contactKeyPrefix = "website:contact:"
)
