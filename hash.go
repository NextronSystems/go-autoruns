package autoruns

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// hashFile returns the hex-encoded MD5, SHA1 and SHA256 digests of the file at
// path, reading it once. All three are empty if the file cannot be read.
func hashFile(path string) (md5Sum, sha1Sum, sha256Sum string) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", ""
	}
	defer file.Close()

	md5Hash, sha1Hash, sha256Hash := md5.New(), sha1.New(), sha256.New()
	if _, err := io.Copy(io.MultiWriter(md5Hash, sha1Hash, sha256Hash), file); err != nil {
		return "", "", ""
	}
	return hex.EncodeToString(md5Hash.Sum(nil)),
		hex.EncodeToString(sha1Hash.Sum(nil)),
		hex.EncodeToString(sha256Hash.Sum(nil))
}
