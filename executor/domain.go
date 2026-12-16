package executor

import (
	"strings"

	"golang.org/x/net/publicsuffix"
)

// ICANNRegisteredDomain returns the registrable domain for a validated,
// lowercase name. Private and unknown suffixes do not imply a DNS zone.
func ICANNRegisteredDomain(domain string) string {
	if _, icann := publicsuffix.PublicSuffix(domain); !icann {
		return ""
	}
	registered, err := publicsuffix.EffectiveTLDPlusOne(domain)
	if err != nil {
		return ""
	}
	return registered
}

// SuggestDomainAlias pairs a public registrable domain and its www form.
func SuggestDomainAlias(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if !IsValidDomain(domain) {
		return ""
	}
	registered := ICANNRegisteredDomain(domain)
	if registered == "" {
		return ""
	}
	www := "www." + registered
	if domain == www {
		return registered
	}
	if domain == registered && IsValidDomain(www) {
		return www
	}
	return ""
}
