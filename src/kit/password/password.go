package password

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	algorithm  = "pbkdf2-sha256"
	iterations = 210_000
	saltLength = 16
	keyLength  = 32
	// maxIterations 防止被篡改的哈希串拖垮校验。
	maxIterations = 1_000_000
)

var errMalformed = errors.New("password hash is malformed")

// Hash 使用随机盐和 PBKDF2-HMAC-SHA256 生成可持久化的密码哈希串。
func Hash(plain string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	key := derive([]byte(plain), salt, iterations, keyLength)
	return strings.Join([]string{
		algorithm,
		strconv.Itoa(iterations),
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	}, "$"), nil
}

// Verify 报告明文是否匹配哈希串；哈希串非法与密码错误同样返回 false。
func Verify(encoded, plain string) bool {
	rounds, salt, want, err := parse(encoded)
	if err != nil {
		return false
	}
	got := derive([]byte(plain), salt, rounds, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func parse(encoded string) (int, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != algorithm {
		return 0, nil, nil, errMalformed
	}
	rounds, err := strconv.Atoi(parts[1])
	if err != nil || rounds <= 0 || rounds > maxIterations {
		return 0, nil, nil, errMalformed
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return 0, nil, nil, errMalformed
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(key) == 0 {
		return 0, nil, nil, errMalformed
	}
	return rounds, salt, key, nil
}

func derive(plain, salt []byte, rounds, length int) []byte {
	prf := hmac.New(sha256.New, plain)
	digestLength := prf.Size()
	blocks := (length + digestLength - 1) / digestLength
	key := make([]byte, 0, blocks*digestLength)
	u := make([]byte, digestLength)
	t := make([]byte, digestLength)
	var index [4]byte

	for block := 1; block <= blocks; block++ {
		prf.Reset()
		prf.Write(salt)
		index[0] = byte(block >> 24)
		index[1] = byte(block >> 16)
		index[2] = byte(block >> 8)
		index[3] = byte(block)
		prf.Write(index[:])
		u = prf.Sum(u[:0])
		copy(t, u)
		for round := 1; round < rounds; round++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for i := range t {
				t[i] ^= u[i]
			}
		}
		key = append(key, t...)
	}
	return key[:length]
}
