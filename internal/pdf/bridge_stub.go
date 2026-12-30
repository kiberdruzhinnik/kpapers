//go:build !pdf_oxide_native || !cgo

package pdf

// Initialize reports that this build does not carry the stock CGo bridge.
func Initialize() error { return ErrNativeUnavailable }

// OpenDocument is available only in the native build used by application
// images and the dedicated GitHub Actions PDF bridge checks.
func OpenDocument([]byte) (*Document, error) { return nil, ErrNativeUnavailable }
