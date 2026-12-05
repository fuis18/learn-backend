package auth

import "errors"

// ErrTokenReuse is returned by RotateRefreshToken when the presented
// token is no longer in the refresh_tokens table. The service turns it
// into a 401 and clears the cookie: the legitimate client must log in
// again, and a stolen refresh cookie stops working after the first
// legitimate rotation.
var ErrTokenReuse = errors.New("refresh token reuse detected")
