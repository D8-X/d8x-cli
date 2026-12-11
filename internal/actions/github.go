package actions

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// clearFetchedTerraformFiles removes what a previous ghFetchDir put in dir, so
// a .tf file deleted upstream does not linger. It removes only terraform
// config files (*.tf, *.tf.json, *.tfvars, *.tfvars.json) and module
// subdirectories. Everything else stays: state and its backups, workspace
// state (terraform.tfstate.d), .terraform and its lock file, override files
// written by hand, and files terraform writes as output, such as the RDS
// credentials file.
func clearFetchedTerraformFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if !isFetchedTerraformEntry(e) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("removing stale %s: %w", e.Name(), err)
		}
	}
	return nil
}

func isFetchedTerraformEntry(e os.DirEntry) bool {
	name := e.Name()
	if e.IsDir() {
		return !strings.HasPrefix(name, ".") && name != "terraform.tfstate.d"
	}
	if !e.Type().IsRegular() {
		return false
	}
	base := strings.TrimSuffix(name, ".json")
	if base == "override.tf" || strings.HasSuffix(base, "_override.tf") {
		return false
	}
	return strings.HasSuffix(base, ".tf") || strings.HasSuffix(base, ".tfvars")
}

func ghFetchDir(token, repoPath, localDir string) error {
	url := fmt.Sprintf("https://api.github.com/repos/%s/contents/%s", getGhRepo(), repoPath)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("GitHub API %d: %s", resp.StatusCode, string(body))
	}

	var entries []struct {
		Name string `json:"name"`
		Type string `json:"type"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return err
	}

	if err := os.MkdirAll(localDir, 0755); err != nil {
		return fmt.Errorf("creating %s: %w", localDir, err)
	}

	for _, e := range entries {
		localPath := filepath.Join(localDir, e.Name)
		if e.Type == "dir" {
			if err := ghFetchDir(token, e.Path, localPath); err != nil {
				return err
			}
		} else {
			file, err := ghReadFile(token, e.Path)
			if err != nil {
				return fmt.Errorf("fetching %s: %w", e.Path, err)
			}
			if err := os.WriteFile(localPath, []byte(file.Content), 0600); err != nil {
				return fmt.Errorf("writing %s: %w", localPath, err)
			}
		}
	}
	return nil
}
