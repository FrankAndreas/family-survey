// Package limits holds the survey limits in one place (port of backend/app/limits.py): the rules, the import schema
// and the page (the picture limits through /api/config) all take them from here.
package limits

const (
	MaxTitle = 120
	MaxItem  = 200
	MaxItems = 30
	MinItems = 1
	// Headings between the entries (or pairs) of a round
	MaxSections     = 10
	MaxSectionTitle = 60

	// Picture surveys
	MaxQuestion = 120
	MaxLabel    = 40
	MaxCategory = 30
	MaxPairs    = 20
	// An upload (or a fetched link) before processing
	MaxUploadBytes = 15 * 1024 * 1024
	// The long side of a stored picture and of its thumbnail, in pixels
	PictureEdge = 1600
	ThumbEdge   = 400
)
