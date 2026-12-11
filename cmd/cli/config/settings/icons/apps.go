package icons

import "strings"

// LookupApp resolves an exact app name before trying upstream prefix mappings.
func LookupApp(name string) (string, bool) {
	if icon, ok := App[name]; ok {
		return icon, true
	}
	// The generated prefixes are ordered longest first.
	for _, mapping := range appPrefixes {
		if strings.HasPrefix(name, mapping.prefix) {
			return mapping.icon, true
		}
	}
	return "", false
}
