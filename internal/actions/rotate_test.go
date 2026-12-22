package actions

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/D8-X/d8x-cli/internal/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func newTestKey(t *testing.T, comment string) ([]byte, ssh.PublicKey, string) {
	t.Helper()
	priv, pub, err := generateSSHKeyPair(comment)
	require.NoError(t, err)
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " " + comment
	return priv, pub, line
}

func TestGenerateSSHKeyPair(t *testing.T) {
	priv, pub, _ := newTestKey(t, "d8x-test")
	assert.Contains(t, string(priv), "OPENSSH PRIVATE KEY")
	assert.Equal(t, ssh.KeyAlgoED25519, pub.Type())

	parsed, err := publicKeyOfPrivate(priv)
	require.NoError(t, err)
	assert.True(t, sameKey(parsed, pub))

	_, other, _ := newTestKey(t, "other")
	assert.False(t, sameKey(pub, other))
}

func TestAuthorizedKeysWith(t *testing.T) {
	_, oldPub, oldLine := newTestKey(t, "old")
	_, newPub, _ := newTestKey(t, "new")
	content := "# managed by d8x\n" + oldLine + "\n"

	updated, changed := authorizedKeysWith(content, newPub, "d8x-prod")
	require.True(t, changed)
	assert.True(t, strings.HasPrefix(updated, content), "existing lines must stay untouched")
	assert.True(t, strings.HasSuffix(updated, " d8x-prod\n"))

	keys := 0
	for _, l := range parseAuthorizedKeys(updated) {
		if l.key != nil {
			keys++
		}
	}
	assert.Equal(t, 2, keys)

	again, changed := authorizedKeysWith(updated, newPub, "d8x-prod")
	assert.False(t, changed, "adding a key twice must be a no-op")
	assert.Equal(t, updated, again)

	fromEmpty, changed := authorizedKeysWith("", oldPub, "")
	assert.True(t, changed)
	assert.Equal(t, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldPub)))+"\n", fromEmpty)
}

func TestAuthorizedKeysWithout(t *testing.T) {
	_, oldPub, oldLine := newTestKey(t, "old")
	_, newPub, newLine := newTestKey(t, "new")
	_, _, otherLine := newTestKey(t, "someone@laptop")
	content := strings.Join([]string{
		"# comment",
		`from="10.0.0.1" ` + oldLine,
		newLine,
		"",
		otherLine,
		"not a key",
	}, "\n") + "\n"

	onlyOld, removed := authorizedKeysWithout(content, func(k ssh.PublicKey) bool { return sameKey(k, oldPub) })
	assert.Equal(t, 1, removed, "a key with options must still match")
	assert.NotContains(t, onlyOld, oldLine)
	assert.Contains(t, onlyOld, newLine)
	assert.Contains(t, onlyOld, otherLine)
	assert.Contains(t, onlyOld, "# comment")
	assert.Contains(t, onlyOld, "not a key")

	allButNew, removed := authorizedKeysWithout(content, func(k ssh.PublicKey) bool { return !sameKey(k, newPub) })
	assert.Equal(t, 2, removed)
	assert.Contains(t, allButNew, newLine)
	assert.NotContains(t, allButNew, otherLine)

	unchanged, removed := authorizedKeysWithout(content, func(ssh.PublicKey) bool { return false })
	assert.Equal(t, 0, removed)
	assert.Equal(t, content, unchanged)

	emptied, removed := authorizedKeysWithout(oldLine+"\n", func(ssh.PublicKey) bool { return true })
	assert.Equal(t, 1, removed)
	assert.Equal(t, "", emptied)
}

const linodeMainTfWithoutIgnore = `
resource "linode_instance" "manager" {
  label           = format("%s-%s", var.server_label_prefix, "manager")
  authorized_keys = var.authorized_keys
}

resource "linode_instance" "nodes" {
  count           = var.num_workers
  authorized_keys = var.authorized_keys
}

resource "linode_instance" "broker_server" {
  authorized_keys = var.authorized_keys
}

resource "linode_database_access_controls" "pgdb" {
  allow_list = []
}
`

func TestLinodeInstancesWithoutKeyIgnore(t *testing.T) {
	missing, err := linodeInstancesWithoutKeyIgnore(linodeMainTfWithoutIgnore)
	require.NoError(t, err)
	assert.Equal(t, []string{"manager", "nodes", "broker_server"}, missing)

	withIgnore := strings.ReplaceAll(linodeMainTfWithoutIgnore,
		"  authorized_keys = var.authorized_keys\n",
		"  authorized_keys = var.authorized_keys\n  lifecycle {\n    ignore_changes = [\n      authorized_keys,\n    ]\n  }\n",
	)
	missing, err = linodeInstancesWithoutKeyIgnore(withIgnore)
	require.NoError(t, err)
	assert.Empty(t, missing)

	// An ignore in a later, unrelated resource must not count for the instances.
	onlyDb := strings.Replace(linodeMainTfWithoutIgnore,
		"  allow_list = []\n",
		"  allow_list = []\n  lifecycle { ignore_changes = [authorized_keys] }\n", 1)
	missing, err = linodeInstancesWithoutKeyIgnore(onlyDb)
	require.NoError(t, err)
	assert.Len(t, missing, 3)

	commented := strings.Replace(linodeMainTfWithoutIgnore,
		"  authorized_keys = var.authorized_keys\n}\n\nresource \"linode_instance\" \"nodes\"",
		"  authorized_keys = var.authorized_keys\n  # lifecycle { ignore_changes = [authorized_keys] }\n}\n\nresource \"linode_instance\" \"nodes\"", 1)
	missing, err = linodeInstancesWithoutKeyIgnore(commented)
	require.NoError(t, err)
	assert.Contains(t, missing, "manager", "a commented out lifecycle block must not count")

	_, err = linodeInstancesWithoutKeyIgnore(`resource "aws_instance" "x" {}`)
	assert.Error(t, err)
}

func TestRotationHosts(t *testing.T) {
	hostsCfg := `
[managers]
172.105.1.10 manager_private_ip=192.168.1.10 hostname=manager-1

[workers]
172.105.1.11 worker_private_ip=192.168.1.11 hostname=worker-01
172.105.1.12 worker_private_ip=192.168.1.12 hostname=worker-02

[broker]
172.105.1.20 private_ip=192.168.1.20
`
	hosts, err := rotationHosts(files.NewMemHostsFileInteractor([]byte(hostsCfg), nil))
	require.NoError(t, err)
	assert.Equal(t, []rotateHost{
		{name: "manager", ip: "172.105.1.10"},
		{name: "worker-01", ip: "192.168.1.11", viaManager: true},
		{name: "worker-02", ip: "192.168.1.12", viaManager: true},
		{name: "broker", ip: "172.105.1.20"},
	}, hosts)

	brokerOnly := "[broker]\n172.105.1.20 private_ip=192.168.1.20\n"
	hosts, err = rotationHosts(files.NewMemHostsFileInteractor([]byte(brokerOnly), nil))
	require.NoError(t, err)
	assert.Equal(t, []rotateHost{{name: "broker", ip: "172.105.1.20"}}, hosts)

	_, err = rotationHosts(files.NewMemHostsFileInteractor(nil, nil))
	assert.Error(t, err)
}

// The read and write commands run on the servers through sh; run them here
// against a temporary HOME to check the quoting and the atomic replace.
func TestAuthorizedKeysShellCommands(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("servers run Linux; base64 flags differ elsewhere")
	}
	home := t.TempDir()
	run := func(cmd string) string {
		c := exec.Command("sh", "-c", cmd)
		c.Env = append(os.Environ(), "HOME="+home)
		out, err := c.CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}

	assert.Equal(t, "", run(readAuthorizedKeysCmd(userAuthorizedKeys)), "a missing file reads as empty")

	_, _, line := newTestKey(t, "it's a 'quoted' comment")
	content := "# header\n" + line + "\n"
	run(writeAuthorizedKeysCmd(userAuthorizedKeys, content))

	path := filepath.Join(home, ".ssh", "authorized_keys")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	dirInfo, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0700), dirInfo.Mode().Perm())

	assert.Equal(t, content, run(readAuthorizedKeysCmd(userAuthorizedKeys)))
	_, err = os.Stat(path + ".d8x-tmp")
	assert.True(t, os.IsNotExist(err), "the temp file must be renamed away")

	run(writeAuthorizedKeysCmd(userAuthorizedKeys, ""))
	assert.Equal(t, "", run(readAuthorizedKeysCmd(userAuthorizedKeys)))
}

func TestSudoCmdReadsPasswordFromStdin(t *testing.T) {
	cmd := sudoCmd("usermod -p 'x' d8xtrader")
	assert.True(t, strings.HasPrefix(cmd, "sudo -k -S -p '' "))
	assert.NotContains(t, cmd, "printf", "the password must not be on the command line")
}
