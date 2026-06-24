package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"strings"
	"testing"
)

// encryptForTest 使用与 DecryptFile 对应的 AES-256-CBC + PKCS#7 加密，用于往返测试。
func encryptForTest(t *testing.T, plaintext, key []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	// PKCS#7 填充
	padLen := aes.BlockSize - len(plaintext)%aes.BlockSize
	padded := append(append([]byte(nil), plaintext...), bytes.Repeat([]byte{byte(padLen)}, padLen)...)

	iv := key[:aes.BlockSize]
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out
}

func TestDecryptFileRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef") // 32 字节 AES-256 密钥
	keyB64 := base64.StdEncoding.EncodeToString(key)

	cases := []struct {
		name      string
		plaintext string
	}{
		{"short", "hello"},
		{"exact-block", "0123456789abcdef"},
		{"multi-block", strings.Repeat("A", 50)},
		{"empty", ""},
		{"utf8", "你好，世界！这是一段中文测试。"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enc := encryptForTest(t, []byte(tc.plaintext), key)
			got, err := DecryptFile(enc, keyB64)
			if err != nil {
				t.Fatalf("DecryptFile error: %v", err)
			}
			if string(got) != tc.plaintext {
				t.Errorf("got %q, want %q", got, tc.plaintext)
			}
		})
	}
}

func TestDecryptFileBase64PaddingFix(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	keyB64 := base64.StdEncoding.EncodeToString(key)
	// 去掉末尾 '=' 补齐符，验证 DecryptFile 能容错补齐。
	trimmed := strings.TrimRight(keyB64, "=")
	if trimmed == keyB64 {
		t.Skip("test key has no padding to trim")
	}
	enc := encryptForTest(t, []byte("padding-test"), key)
	got, err := DecryptFile(enc, trimmed)
	if err != nil {
		t.Fatalf("DecryptFile with trimmed key error: %v", err)
	}
	if string(got) != "padding-test" {
		t.Errorf("got %q, want %q", got, "padding-test")
	}
}

func TestDecryptFileErrors(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	keyB64 := base64.StdEncoding.EncodeToString(key)

	if _, err := DecryptFile(nil, keyB64); err == nil {
		t.Error("expected error for empty encrypted data")
	}
	if _, err := DecryptFile([]byte("data"), ""); err == nil {
		t.Error("expected error for empty aes key")
	}
}
