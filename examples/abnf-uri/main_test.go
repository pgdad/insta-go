package main

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	for uri, want := range map[string][]part{
		"https://user@127.0.0.1:8080/a/b?q=1#top": {
			{"scheme", "https"}, {"userinfo", "user"}, {"host (IPv4address)", "127.0.0.1"},
			{"port", "8080"}, {"path", "/a/b"}, {"query", "q=1"}, {"fragment", "top"}},
		"http://www.example.org": {
			{"scheme", "http"}, {"host (reg-name)", "www.example.org"}, {"path", ""}},
		"ldap://[2001:db8::7]/c=GB?objectClass?one": {
			{"scheme", "ldap"}, {"host (IP-literal)", "[2001:db8::7]"},
			{"path", "/c=GB"}, {"query", "objectClass?one"}},
		"mailto:John.Doe@example.com": {
			{"scheme", "mailto"}, {"path", "John.Doe@example.com"}},
		"file:///etc/fstab": {
			{"scheme", "file"}, {"host (reg-name)", ""}, {"path", "/etc/fstab"}},
	} {
		if got, err := split(uri); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s:\ngot  %v, %v\nwant %v", uri, got, err, want)
		}
	}
	for _, uri := range []string{"", "no-scheme", "http://a b/", "http://[::1/", "http://x/%zz"} {
		if got, err := split(uri); err == nil {
			t.Errorf("%q: got %v, want an error", uri, got)
		}
	}
}
