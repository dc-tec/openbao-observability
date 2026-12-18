package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

func redactFixture(text string) string {
	return strings.NewReplacer(splunkPassword, "[synthetic-password]", fixtureToken, "[synthetic-token]").Replace(text)
}

// Ignore image environment variables, build arguments and unrelated repository tags.
func imageIdentity(raw []byte, ref string) ([]byte, error) {
	var items []struct {
		ID      string   `json:"Id"`
		OS      string   `json:"Os"`
		Arch    string   `json:"Architecture"`
		Digests []string `json:"RepoDigests"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	if len(items) != 1 || items[0].OS != "linux" || items[0].Arch != "amd64" ||
		!strings.HasPrefix(items[0].ID, "sha256:") || len(items[0].ID) != len("sha256:")+64 {
		return nil, errors.New("expected one Linux amd64 image")
	}
	image, hash, ok := strings.Cut(ref, "@sha256:")
	if !ok || len(hash) != 64 {
		return nil, errors.New("image is not pinned")
	}
	repository, _, _ := strings.Cut(image, ":")
	expected := repository + "@sha256:" + hash
	for _, resolved := range items[0].Digests {
		if strings.TrimPrefix(resolved, "docker.io/") == expected {
			return json.Marshal(map[string]string{
				"id": items[0].ID, "platform": "linux/amd64", "reference": ref, "resolved": resolved,
			})
		}
	}
	return nil, errors.New("the local image does not have the requested digest")
}

func (f *fixture) recordImage(ctx context.Context, ref, file string) error {
	data, err := docker(ctx, "image", "inspect", ref)
	if err != nil {
		return err
	}
	identity, err := imageIdentity(data, ref)
	if err != nil {
		return err
	}
	return f.write(file, identity)
}
