package factorio

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadURLStaysOnModPortal(t *testing.T) {
	c := Credentials{Username: "u&x", Userkey: "tok"}
	got, err := c.DownloadURL("/download/mod/123")
	require.NoError(t, err)
	assert.Equal(t, "https://mods.factorio.com/download/mod/123?token=tok&username=u%26x", got)

	for _, path := range []string{"", "@evil.example/x", ".evil.example/x", ":8080/x", "x", "https://evil.example/"} {
		_, err := c.DownloadURL(path)
		assert.Error(t, err, path)
	}
}

func TestErrorsDoNotContainToken(t *testing.T) {
	_, err := http.Get("http://127.0.0.1:1/x?token=s3cret")
	require.Error(t, err)
	assert.NotContains(t, withoutURL(err).Error(), "s3cret")
}

func TestRenameBackupStaysInFolder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "backups", "1")
	require.NoError(t, os.MkdirAll(dir, 0755))
	server := &Server{Paths: InstancePaths{BackupsDir: dir}}
	backup := filepath.Join(dir, "a.zip")
	require.NoError(t, os.WriteFile(backup, []byte("x"), 0644))

	for _, name := range []string{"../../setup.conf", "../b.zip", "/tmp/b.zip", "pinned.json", ""} {
		assert.Error(t, RenameBackup(server, "a.zip", name), name)
	}
	assert.Error(t, RenameBackup(server, "../1/a.zip", "b.zip"))
	assert.FileExists(t, backup)
	require.NoError(t, RenameBackup(server, "a.zip", "b.zip"))
	assert.FileExists(t, filepath.Join(dir, "b.zip"))
}

func TestModNamesStayInFolder(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../x", "a/b.zip", `a\b.zip`} {
		assert.Error(t, ValidateFileName(name), name)
	}
	assert.NoError(t, ValidateFileName("my mod_1.0.0.zip"))

	packs := ModPackMap{}
	assert.Error(t, packs.CreateModPack("../../escaped"))
	assert.Error(t, packs.CreateEmptyModPack("../../escaped"))
	mods := Mods{}
	assert.Error(t, mods.createMod("m", "../m.zip", nil))
}
