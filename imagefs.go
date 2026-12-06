package dockerapi

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tidwall/gjson"
)

/* Extract an image into its root filesystem
| imageDir: the directory containing the downloaded image.
| path: the directory where the image layers will be extracted.
*/
func ExtractImage(imageDir string, path string) error {
	manifestData, err := os.ReadFile(filepath.Join(imageDir, "manifest.json"))
	if err != nil {
		return fmt.Errorf("failed to read image manifest: %w", err)
	}

	if !gjson.ValidBytes(manifestData) {
		return fmt.Errorf("failed to parse image manifest: invalid JSON")
	}

	layers := gjson.GetBytes(manifestData, "layers").Array()

	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("failed to create rootfs: %w", err)
	}

	for _, layer := range layers {
		digest := layer.Get("digest").String()

		if digest == "" {
			return fmt.Errorf("manifest contains layer without digest")
		}

		blobName := strings.ReplaceAll(digest, ":", "-")
		blobPath := filepath.Join(imageDir, "blobs", blobName)

		if err := extractLayer(blobPath, path); err != nil {
			return fmt.Errorf("failed to extract layer %s: %w", digest, err)
		}
	}

	return nil
}

/* Extract a compressed or uncompressed tar layer into the root filesystem
| blobPath: the path to the layer archive.
| path: the directory to extract the layer into.
*/
func extractLayer(blobPath, path string) error {
	file, err := os.Open(blobPath)
	if err != nil {
		return err
	}
	defer file.Close()

	var reader io.Reader = file

	gz, err := gzip.NewReader(file)
	if err == nil {
		defer gz.Close()
		reader = gz
	} else if err != gzip.ErrHeader {
		return fmt.Errorf("invalid layer compression: %w", err)
	}

	tr := tar.NewReader(reader)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target := filepath.Join(path, filepath.Clean(header.Name))
		relative, err := filepath.Rel(path, target)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("layer contains path outside rootfs: %s", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(header.Mode)); err != nil {
				return fmt.Errorf("failed to create directory %s: %w", target, err)
			}

		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return fmt.Errorf("failed to create directory %s: %w", filepath.Dir(target), err)
			}

			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(header.Mode))
			if err != nil {
				return fmt.Errorf("failed to create file %s: %w", target, err)
			}

			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()

			if copyErr != nil {
				return fmt.Errorf("failed to copy layer data to %s: %w", target, copyErr)
			}
			if closeErr != nil {
				return fmt.Errorf("failed to close file %s: %w", target, closeErr)
			}

		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return fmt.Errorf("failed to create directory %s: %w", filepath.Dir(target), err)
			}
			if err := os.Symlink(header.Linkname, target); err != nil {
				return fmt.Errorf("failed to create symlink %s: %w", target, err)
			}

		case tar.TypeLink:
			linkTarget := filepath.Join(path, filepath.Clean(header.Linkname))
			relative, err := filepath.Rel(path, linkTarget)
			if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
				return fmt.Errorf("hard link points outside rootfs: %s", header.Linkname)
			}
			if err := os.Link(linkTarget, target); err != nil {
				return fmt.Errorf("failed to create hard link %s: %w", target, err)
			}
		}
	}

	return nil
}
