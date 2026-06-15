package backup

import (
	"archive/tar"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// validateTarPath checks archive entry names stay inside restoreRoot.
func validateTarPath(name, restoreRoot string) error {
	if strings.Contains(name, "..") || filepath.IsAbs(name) {
		return fmt.Errorf("path traversal detected: %s", name)
	}
	target := filepath.Join(restoreRoot, name)
	cleanRoot := filepath.Clean(restoreRoot)
	cleanTarget := filepath.Clean(target)
	if cleanTarget != cleanRoot && !strings.HasPrefix(cleanTarget, cleanRoot+string(os.PathSeparator)) {
		return fmt.Errorf("path traversal detected: %s", name)
	}
	return nil
}

// validateSymlinkTarget ensures symlink linknames cant escape restoreRoot.
func validateSymlinkTarget(linkname, restoreRoot string) error {
	if linkname == "" {
		return fmt.Errorf("empty symlink target")
	}
	if strings.Contains(linkname, "..") || filepath.IsAbs(linkname) {
		return fmt.Errorf("symlink traversal detected: %s", linkname)
	}
	resolved := filepath.Join(restoreRoot, linkname)
	cleanRoot := filepath.Clean(restoreRoot)
	cleanResolved := filepath.Clean(resolved)
	if cleanResolved != cleanRoot && !strings.HasPrefix(cleanResolved, cleanRoot+string(os.PathSeparator)) {
		return fmt.Errorf("symlink traversal detected: %s", linkname)
	}
	return nil
}

// ExtractTar extracts a tar stream into restorePath with path safety checks.
func ExtractTar(r io.Reader, restorePath string) (int, error) {
	tr := tar.NewReader(r)
	var extracted int
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return extracted, fmt.Errorf("tar read error: %w", err)
		}

		if err := validateTarPath(header.Name, restorePath); err != nil {
			return extracted, err
		}

		target := filepath.Join(restorePath, header.Name)

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(header.Mode)); err != nil {
				return extracted, fmt.Errorf("create directory %s: %w", target, err)
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return extracted, fmt.Errorf("create parent directory %s: %w", target, err)
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return extracted, fmt.Errorf("create file %s: %w", target, err)
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return extracted, fmt.Errorf("write file %s: %w", target, err)
			}
			f.Close()
		case tar.TypeSymlink:
			if err := validateSymlinkTarget(header.Linkname, restorePath); err != nil {
				return extracted, err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return extracted, fmt.Errorf("create parent directory %s: %w", filepath.Dir(target), err)
			}
			if err := os.Symlink(header.Linkname, target); err != nil {
				if os.IsExist(err) {
					existing, _ := os.Readlink(target)
					if existing != header.Linkname {
						os.Remove(target)
						if err := os.Symlink(header.Linkname, target); err != nil {
							return extracted, fmt.Errorf("replace symlink %s: %w", target, err)
						}
					}
				} else {
					return extracted, fmt.Errorf("create symlink %s -> %s: %w", target, header.Linkname, err)
				}
			}
		default:
			log.Printf("Warning: skipping unsupported file type %d for %s", header.Typeflag, target)
		}
		extracted++
	}
	return extracted, nil
}

// CopyDirTree copies src into dst.
func CopyDirTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			os.Remove(target)
			return os.Symlink(link, target)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}
