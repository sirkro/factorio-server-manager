package factorio

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

const modPortalURL = "https://mods.factorio.com"

// ValidateFileName makes sure a name stays inside the directory it is joined with.
func ValidateFileName(name string) error {
	if strings.TrimSpace(name) == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\\x00") || filepath.IsAbs(name) {
		return fmt.Errorf("invalid file name %q", name)
	}
	return nil
}

// withoutURL drops the URL from errors of net/http. URLs of the mod portal
// contain the token, and these errors end up in the log and in responses.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("request to the mod portal failed: %w", urlErr.Err)
	}
	return err
}
