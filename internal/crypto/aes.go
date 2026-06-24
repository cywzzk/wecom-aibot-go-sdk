package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
)

// DecryptFile 使用 AES-256-CBC 解密文件数据。
//
// 行为对标 Python SDK crypto_utils.decrypt_file：
//   - aesKey 为 Base64 编码的密钥（可能缺少 '=' 补齐，这里自动补齐）；
//   - IV 取密钥解码后的前 16 字节；
//   - 密文若未对齐到 16 字节块，按 Python 实现补零后再解密；
//   - 末尾按 PKCS#7 去除填充（填充长度支持 1-32）。
func DecryptFile(encryptedData []byte, aesKey string) ([]byte, error) {
	if len(encryptedData) == 0 {
		return nil, fmt.Errorf("decrypt_file: encrypted_data is empty")
	}
	if aesKey == "" {
		return nil, fmt.Errorf("decrypt_file: aes_key must be a non-empty string")
	}

	// 补齐 base64 padding，与 Node.js Buffer.from(str, 'base64') 的容错行为一致。
	if m := len(aesKey) % 4; m != 0 {
		for i := 0; i < 4-m; i++ {
			aesKey += "="
		}
	}
	key, err := base64.StdEncoding.DecodeString(aesKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt_file: invalid base64 aes_key: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("decrypt_file: invalid aes key: %w", err)
	}

	iv := key[:aes.BlockSize]

	// 对齐到块大小（不足补零），对标 Python 实现。
	data := encryptedData
	if rem := len(data) % aes.BlockSize; rem != 0 {
		pad := make([]byte, aes.BlockSize-rem)
		data = append(append([]byte(nil), data...), pad...)
	}

	decrypted := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(decrypted, data)

	if len(decrypted) == 0 {
		return nil, fmt.Errorf("decrypt_file: decrypted data is empty")
	}

	// 去除 PKCS#7 填充（支持 1-32 字节）。
	padLen := int(decrypted[len(decrypted)-1])
	if padLen < 1 || padLen > 32 || padLen > len(decrypted) {
		return nil, fmt.Errorf("decrypt_file: invalid PKCS#7 padding value: %d", padLen)
	}
	for i := len(decrypted) - padLen; i < len(decrypted); i++ {
		if int(decrypted[i]) != padLen {
			return nil, fmt.Errorf("decrypt_file: invalid PKCS#7 padding: bytes mismatch")
		}
	}
	return decrypted[:len(decrypted)-padLen], nil
}
