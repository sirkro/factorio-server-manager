package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLatestReleaseAPI(t *testing.T) {
	assert.Contains(t, latestReleaseAPI("docker"), "/repos/sirkro/factorio-server-manager/")
	assert.Contains(t, latestReleaseAPI("linux"), "/repos/joey00797-cell/factorio-server-manager/")
	assert.Contains(t, latestReleaseAPI("windows"), "/repos/joey00797-cell/factorio-server-manager/")
}
