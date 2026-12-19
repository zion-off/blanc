package plugindist

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

const (
	maxArchiveBytes   = 256 << 20
	maxChecksumsBytes = 1 << 20
)

var errMemberMissing = errors.New("the archive does not contain the program")

func checksumFor(sums io.Reader, archive string) (string, error) {
	scanner := bufio.NewScanner(io.LimitReader(sums, maxChecksumsBytes))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == archive {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("no checksum is published for %s", archive)
}

func copyHashed(dst io.Writer, src io.Reader) (string, error) {
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, maxArchiveBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxArchiveBytes {
		return "", fmt.Errorf("the archive is larger than %d MiB", maxArchiveBytes>>20)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func extractProgram(archivePath, program string, dst io.Writer) (int64, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return 0, errMemberMissing
		}
		if err != nil {
			return 0, err
		}
		if header.Typeflag != tar.TypeReg || path.Base(header.Name) != program {
			continue
		}
		n, err := io.Copy(dst, io.LimitReader(tr, maxArchiveBytes+1))
		if err == nil && n > maxArchiveBytes {
			err = fmt.Errorf("%s is larger than %d MiB", program, maxArchiveBytes>>20)
		}
		return n, err
	}
}
