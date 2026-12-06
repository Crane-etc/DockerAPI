package dockerapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/distribution/reference"
	"github.com/tidwall/gjson"
	"resty.dev/v3"
)

var StoragePath = filepath.Join(os.Getenv("HOME"), "imagestore")


/* Pull an image from the Docker registry
| image: the image to pull (name:tag)
*/
func Pull(image string) error {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return err
	}

	named = reference.TagNameOnly(named)
	repository := reference.Path(named)
	tag := named.(reference.Tagged).Tag()

	url := "https://registry-1.docker.io/v2/" + repository + "/manifests/" + tag

	token, err := GetToken(repository)
	if err != nil {
		return err
	}

	manifestlist, err := GetmanifestList(url, token)
	if err != nil {
		return err
	}

	digest, err := FindCompatible(manifestlist)
	if err != nil {
		return err
	}

	imageDir, err := DownloadImage(repository, digest, token)
	if err != nil {
		return err
	}

	rootfs := filepath.Join(imageDir, "rootfs")

	if err := ExtractImage(imageDir, rootfs); err != nil {
		return err
	}

	return nil
}

/* Get an authentication token from the Docker registry for a given repository
*  repository: the repository to get the token for.
*/
func GetToken(repository string) (string, error) {
	resp, err := resty.New().
		R().
		SetQueryParams(map[string]string{
			"service": "registry.docker.io",
			"scope":   "repository:" + repository + ":pull",
		}).
		Get("https://auth.docker.io/token")

	if err != nil {
		return "", err
	}

	if resp.StatusCode() != 200 {
		return "", fmt.Errorf("failed to get authentication token: %s", resp.Status())
	}

	var result struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}

	if err := json.Unmarshal(resp.Bytes(), &result); err != nil {
		return "", err
	}

	if result.Token != "" {
		return result.Token, nil
	}

	if result.AccessToken != "" {
		return result.AccessToken, nil
	}

	return "", fmt.Errorf("authentication response does not contain a token")
}

/* Get the manifest list for a given image
* url: the URL to retrieve the manifest list from.
*/
func GetmanifestList(url string, token string) ([]byte, error) {
	resp, err := resty.New().
		R().
		SetHeader("Authorization", "Bearer "+token).
		SetHeader("Accept", strings.Join([]string{
			"application/vnd.oci.image.index.v1+json",
			"application/vnd.oci.image.manifest.v1+json",
			"application/vnd.docker.distribution.manifest.list.v2+json",
			"application/vnd.docker.distribution.manifest.v2+json",
		}, ", ")).
		Get(url)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != 200 {
		return nil, fmt.Errorf("failed to retrieve manifest list: %s", resp.Status())
	}

	return resp.Bytes(), nil
}

/* Find a compatible manifest for the current platform
  data: the manifest list data (JSON).
*/
func FindCompatible(data []byte) (string, error) {
	for _, manifest := range gjson.GetBytes(data, "manifests").Array() {
		if manifest.Get("platform.os").String() == runtime.GOOS &&
			manifest.Get("platform.architecture").String() == runtime.GOARCH {
			digest := manifest.Get("digest").String()
			if digest == "" {
				return "", fmt.Errorf("compatible manifest does not contain a digest")
			}
			return digest, nil
		}
	}

	return "", fmt.Errorf("no compatible manifest found for %s/%s", runtime.GOOS, runtime.GOARCH)
}

/* Get a specific manifest
* digest: the digest of the manifest to retrieve.
* token: the authentication token to use.
* repository: the repository to retrieve the manifest from.
*/
func GetManifest(digest string, token string, repository string) ([]byte, error) {
	manifestURL := "https://registry-1.docker.io/v2/" + repository + "/manifests/" + digest

	resp, err := resty.New().
		R().
		SetHeader("Authorization", "Bearer "+token).
		SetHeader("Accept", "application/vnd.oci.image.manifest.v1+json").
		Get(manifestURL)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode() != 200 {
		return nil, fmt.Errorf("failed to retrieve manifest: %s", resp.Status())
	}

	return resp.Bytes(), nil
}

/* Download a blob from the Docker registry
	repository: the repository to download the blob from.
	digest: the digest of the blob to download.
	token: the authentication token to use.
*/
func DownloadBlob(repository, digest, token string) ([]byte, error) {
	url := "https://registry-1.docker.io/v2/" + repository + "/blobs/" + digest

	resp, err := resty.New().
		R().
		SetHeader("Authorization", "Bearer "+token).
		Get(url)

	if err != nil {
		return nil, fmt.Errorf("failed to download blob %s: %w", digest, err)
	}

	if resp.StatusCode() != 200 {
		return nil, fmt.Errorf("failed to download blob %s: %s", digest, resp.Status())
	}

	data := resp.Bytes()

	algorithm, expectedDigest, found := strings.Cut(digest, ":")
	if !found || algorithm != "sha256" {
		return nil, fmt.Errorf("unsupported or invalid digest: %s", digest)
	}

	hash := sha256.Sum256(data)
	actualDigest := hex.EncodeToString(hash[:])

	if actualDigest != expectedDigest {
		return nil, fmt.Errorf("digest mismatch for %s: got sha256:%s", digest, actualDigest)
	}

	return data, nil
}

/* Download an image from the Docker registry
* repository: the repository to download the image from.
* manifestDigest: the digest of the manifest to download.
* token: the authentication token to use.
*
* To customize the storage path, modify the StoragePath variable.
*/
func DownloadImage(repository, manifestDigest, token string) (string, error) {
	manifestcontent, err := GetManifest(manifestDigest, token, repository)
	if err != nil {
		return "", fmt.Errorf("failed to retrieve image manifest: %w", err)
	}

	if len(manifestcontent) == 0 {
		return "", fmt.Errorf("image manifest is empty")
	}

	imageDir := filepath.Join(
		StoragePath,
		"images",
		filepath.FromSlash(repository),
		strings.ReplaceAll(manifestDigest, ":", "-"),
	)

	blobDir := filepath.Join(imageDir, "blobs")

	if err := os.MkdirAll(blobDir, 0755); err != nil {
		return imageDir, fmt.Errorf("creating image directory failed: %w", err)
	}

	if err := os.WriteFile(filepath.Join(imageDir, "manifest.json"), manifestcontent, 0644); err != nil {
		return imageDir, fmt.Errorf("failed to save image manifest: %w", err)
	}

	configDigest := gjson.GetBytes(manifestcontent, "config.digest").String()
	if configDigest == "" {
		return imageDir, fmt.Errorf("image manifest does not contain a config digest")
	}

	configData, err := DownloadBlob(repository, configDigest, token)
	if err != nil {
		return imageDir, fmt.Errorf("failed to download image config: %w", err)
	}

	if err := os.WriteFile(filepath.Join(imageDir, "config.json"), configData, 0644); err != nil {
		return imageDir, fmt.Errorf("failed to save image config: %w", err)
	}

	for _, layer := range gjson.GetBytes(manifestcontent, "layers").Array() {
		layerDigest := layer.Get("digest").String()
		if layerDigest == "" {
			return imageDir, fmt.Errorf("image manifest contains a layer without a digest")
		}

		layerData, err := DownloadBlob(repository, layerDigest, token)
		if err != nil {
			return imageDir, fmt.Errorf("failed to download layer %s: %w", layerDigest, err)
		}

		layerFilename := strings.ReplaceAll(layerDigest, ":", "-")
		layerPath := filepath.Join(blobDir, layerFilename)

		if err := os.WriteFile(layerPath, layerData, 0644); err != nil {
			return imageDir, fmt.Errorf("failed to save layer %s: %w", layerDigest, err)
		}
	}

	return imageDir, nil
}
