package security

import "fmt"

// Authority constants used throughout the application.

type Authority string

const (
	Admin     Authority = "ROLE_ADMIN"
	User      Authority = "ROLE_USER"
	Moderator Authority = "ROLE_MODERATOR"
)

// Authorities returns the set of all defined authority names.
// This can be used, for example, to validate authority names when
// users request new authorities.
func Authorities() map[Authority]struct{} {
	return map[Authority]struct{}{
		Admin:     {},
		User:      {},
		Moderator: {},
	}
}

// IsValidAuthority reports whether name is one of the defined authorities.
func IsValidAuthority(name Authority) bool {
	_, ok := Authorities()[name]
	return ok
}

// ParseAuthority converts a string name to a defined Authority.
// It returns an error if the name is not a known authority.
func ParseAuthority(name string) (Authority, error) {
	a := Authority(name)
	if !IsValidAuthority(a) {
		return "", fmt.Errorf("unknown authority: %q", name)
	}
	return a, nil
}

// String implements fmt.Stringer.
func (a Authority) String() string { return string(a) }
