// Package signin finds out who is using the site, and what they may do.
package signin

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
)

// Role is what a member may do.
type Role string

const (
	Preparer Role = "preparer" // works through the problems and proposes fixes
	Partner  Role = "partner"  // can also approve a fix, which changes the books
)

// Member is a person who signs in for the firm.
type Member struct {
	Email string `json:"email"`
	Role  Role   `json:"role"`
}

// Members are the people who were invited, by email address in lower case.
type Members map[string]Role

// ParseMembers reads a list such as "ada@example.com=partner, bo@example.com=preparer".
func ParseMembers(list string) (Members, error) {
	all := Members{}
	for entry := range strings.SplitSeq(list, ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		if !plain(entry) {
			return nil, fmt.Errorf("%q has letters that an email address here cannot have", entry)
		}
		email, role, _ := strings.Cut(entry, "=")
		email, role = clean(email), strings.TrimSpace(role)
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			return nil, fmt.Errorf("%q is not an email address", email)
		}
		if r := Role(role); r != Preparer && r != Partner {
			return nil, fmt.Errorf("%s needs to be a preparer or a partner, not %q", email, role)
		}
		if _, twice := all[email]; twice {
			return nil, fmt.Errorf("%s is listed twice", email)
		}
		all[email] = Role(role)
	}
	if len(all) == 0 {
		return nil, errors.New("nobody is invited")
	}
	return all, nil
}

// Find returns the member with an email address, if they were invited.
func (m Members) Find(email string) (Member, bool) {
	if !plain(email) {
		return Member{}, false
	}
	email = clean(email)
	role, ok := m[email]
	return Member{email, role}, ok
}

func clean(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// plain reports whether an address is only ASCII. Some other letters turn into
// ASCII ones in lower case, which could make one address look like another.
func plain(email string) bool {
	return !strings.ContainsFunc(email, func(r rune) bool { return r > 127 })
}
