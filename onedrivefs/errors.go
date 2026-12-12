package onedrivefs

import (
	"errors"
	"net/http"

	"unger.software/go-fs"
)

// isConflict reports whether err is a Graph API error indicating that a name
// is already in use, including from a copy monitor (which reports the error
// code without a 409 status).
func isConflict(err error) bool {
	e := apiErrorOf(err)
	return e != nil && (e.StatusCode == http.StatusConflict || e.Code == "nameAlreadyExists")
}

// wrapErr translates Graph API error responses for clean path p into go-fs
// error types:
//   - 404 Not Found -> fs.ErrDoesNotExist,
//   - 403 Forbidden -> fs.ErrPermission joined with err (preserving Graph's reason),
//   - name conflict -> fs.ErrAlreadyExists.
//
// Other errors—including transport errors, expired tokens, throttling, and
// responses from pre-authenticated upload-session or copy-monitor URLs—are
// returned unchanged so they are never mistaken for a missing file.
func (f *fileSystem) wrapErr(p string, err error) error {
	switch e := apiErrorOf(err); {
	case e == nil, e.preAuthenticated:
		return err
	case e.StatusCode == http.StatusNotFound:
		return fs.NewErrDoesNotExist(f.file(p))
	case e.StatusCode == http.StatusForbidden:
		if errors.Is(err, fs.ErrPermission{}) {
			return err // Already converted
		}
		return errors.Join(fs.NewErrPermission(f.file(p)), err)
	case isConflict(err):
		return fs.NewErrAlreadyExists(f.file(p))
	}
	return err
}
