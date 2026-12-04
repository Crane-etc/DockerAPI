package image

import (
	"Crane/src/registry"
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

/* Pull an image from the docker registry
| image: the image to pull( name:tag )
*/
func Pull(image string) {
	named, err := reference.ParseNormalizedNamed(image)
	repository := reference.Path(named)

	tag :=  strings.Split(image, ":")[1] 

	url := "https://registry-1.docker.io/v2/" + repository +  "/manifests/" + tag 

	if err != nil {} 
	token, err:= GetToken(repository)

	manifestlist := GetmanifestList(url, token)

	digest := FindCompatible(manifestlist)

	imageDir, err := DownloadImage(repository, digest, token)
		if err != nil {
			fmt.Println(err)
			return
		}

		rootfs := filepath.Join(imageDir, "rootfs")

		if err := ExtractImage(imageDir, rootfs); err != nil {
			fmt.Println(err)
			return
		}
		
		registry.Addimage(digest, image, url, imageDir)

	}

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

    return result.AccessToken, nil
}

func GetmanifestList(url string, token string) ([]byte) {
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

		if err != nil {}

		fmt.Println("Status:", resp.Status())

		return resp.Bytes()
}

func FindCompatible(data []byte) string {
	var digest string

	for _, manifest := range gjson.GetBytes(data, "manifests").Array() {
		if manifest.Get("platform.os").String() == runtime.GOOS &&
			manifest.Get("platform.architecture").String() == runtime.GOARCH {
			digest = manifest.Get("digest").String()
			fmt.Println(digest)
			break
	}
}

	return digest
}

func GetManifest(digest string, token string, repository string) []byte {
	manifestURL := "https://registry-1.docker.io/v2/" + repository + "/manifests/" + digest

	resp, err := resty.New().
    R().
    SetHeader("Authorization", "Bearer "+token).
    SetHeader("Accept", "application/vnd.oci.image.manifest.v1+json").
    Get(manifestURL)

if err != nil {}

if resp.StatusCode() != 200 {
	fmt.Println("[FAIL] ", resp.Status())
}

return resp.Bytes()
}


func DownloadBlob(repository, digest, token string) ([]byte, error) {
	url := "https://registry-1.docker.io/v2/" + repository + "/blobs/" + digest

	resp, err := resty.New().
		R().
		SetHeader("Authorization", "Bearer "+token).
		Get(url)

	if err != nil {
		return nil, fmt.Errorf("[FATAL] failed to download blob %s: %w", digest, err)
	}

	if resp.StatusCode() != 200 {
		return nil, fmt.Errorf("[FATAL] failed to download blob %s: %s", digest, resp.Status())
	}

	data := resp.Bytes()

	algorithm, expectedDigest, found := strings.Cut(digest, ":")
	if !found || algorithm != "sha256" {
		return nil, fmt.Errorf("[FATAL] unsupported or invalid digest: %s", digest)
	}

	hash := sha256.Sum256(data)
	actualDigest := hex.EncodeToString(hash[:])

	if actualDigest != expectedDigest {
		return nil, fmt.Errorf("[FATAL] digest mismatch for %s: got sha256:%s", digest, actualDigest)
	}

	return data, nil
}


func DownloadImage(repository, manifestDigest, token string) (string,error) {
	manifestcontent := GetManifest(manifestDigest, token, repository)

	if len(manifestcontent) == 0 {
		return "", fmt.Errorf("failed to retrieve image manifest")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to locate home directory: %w", err)
	}

	imageDir := filepath.Join(
		home,
		".crane",
		"images",
		filepath.FromSlash(repository),
		strings.ReplaceAll(manifestDigest, ":", "-"),
	)

	blobDir := filepath.Join(imageDir, "blobs")

	if err := os.MkdirAll(blobDir, 0755); err != nil {
		return imageDir, fmt.Errorf("[FATAL] creating image directory failed: %w", err)
	}

	if err := os.WriteFile(filepath.Join(imageDir, "manifest.json"), manifestcontent, 0644); err != nil {
		return imageDir, fmt.Errorf("[FATAL] failed to save image manifest: %w", err)
	}

	configDigest := gjson.GetBytes(manifestcontent, "config.digest").String()
	if configDigest == "" {
		return imageDir, fmt.Errorf("[FATAL] image manifest does not contain a config digest")
	}

	configData, err := DownloadBlob(repository, configDigest, token)
	if err != nil {
		return imageDir, fmt.Errorf("[FATAL] failed to download image config: %w", err)
	}

	if err := os.WriteFile(filepath.Join(imageDir, "config.json"), configData, 0644); err != nil {
		return imageDir, fmt.Errorf("[FATAL] failed to save image config: %w", err)
	}

	for _, layer := range gjson.GetBytes(manifestcontent, "layers").Array() {
		layerDigest := layer.Get("digest").String()
		if layerDigest == "" {
			return imageDir, fmt.Errorf("[FATAL] image manifest contains a layer without a digest")
		}

		layerData, err := DownloadBlob(repository, layerDigest, token)
		if err != nil {
			return imageDir, fmt.Errorf("[FATAL] failed to download layer %s: %w", layerDigest, err)
		}

		layerFilename := strings.ReplaceAll(layerDigest, ":", "-")
		layerPath := filepath.Join(blobDir, layerFilename)

		if err := os.WriteFile(layerPath, layerData, 0644); err != nil {
			return imageDir, fmt.Errorf("[FATAL] failed to save layer %s: %w", layerDigest, err)
		}
	}

	fmt.Printf("[OK] image downloaded.\n")

	return imageDir, nil
}