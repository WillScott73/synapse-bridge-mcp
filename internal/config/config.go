package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Profile            string
	ObservationProfile string
	Host               string
	Client             string
	RepoURL            string
	LocalPath          string
	SSHKeyPath         string
	KnownHostsPath     string
	StoreType          string // "git", "local", "obsidian"
}

func LoadConfig() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	profile := os.Getenv("MCP_PROFILE")
	if profile == "" {
		profile = "blueonion.gemini" // Default
	}

	parts := strings.Split(profile, ".")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid MCP_PROFILE: %s", profile)
	}
	host, client := parts[0], parts[1]

	storeType := os.Getenv("SYNAPSE_STORE_TYPE")
	if storeType == "" {
		storeType = "git" // Default
	}

	observationProfile := os.Getenv("SYNAPSE_OBSERVATION_PROFILE")
	if observationProfile == "" {
		observationProfile = "home-office-client"
	}

	configRoot := filepath.Join(home, ".config", "synapse-core")
	repoURL := os.Getenv("SYNAPSE_REPO_URL")
	if repoURL == "" {
		repoURL = "ssh://git@git.theblueonion.app:2222/will/synapse-core.git"
	}

	localPath := os.Getenv("SYNAPSE_LOCAL_PATH")
	if localPath == "" {
		if storeType == "obsidian" {
			localPath = "/opt/docker/syncthing/data/notes/agent-memory"
		} else {
			localPath = filepath.Join(home, "repos", "synapse-core")
		}
	}

	sshKeyPath := filepath.Join(configRoot, "keys", host, client, "id_ed25519")
	knownHostsPath := filepath.Join(configRoot, "known_hosts")

	return &Config{
		Profile:            profile,
		ObservationProfile: observationProfile,
		Host:               host,
		Client:             client,
		RepoURL:            repoURL,
		LocalPath:          localPath,
		SSHKeyPath:         sshKeyPath,
		KnownHostsPath:     knownHostsPath,
		StoreType:          storeType,
	}, nil
}
