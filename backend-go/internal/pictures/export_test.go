package pictures

// InsertOrStored is the insert past the lookup, for the test of two requests storing the same picture at once.
var InsertOrStored = insertOrStored

// WhileProcessing runs f inside the processing slot of every Process from now on, until the returned restore.
func WhileProcessing(f func()) (restore func()) {
	whileProcessing = f
	return func() { whileProcessing = nil }
}
