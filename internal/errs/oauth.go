package errs

import "errors"

var OAuthScopeNotGranted = errors.New("oauth scope not granted for client credentials")
