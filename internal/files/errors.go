package files

import "errors"

// ErrFileAccessDenied indicates a stored file is not owned by the authenticated user.
var ErrFileAccessDenied = errors.New("stored file does not belong to the authenticated user")
