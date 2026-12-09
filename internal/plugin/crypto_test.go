package plugin

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// NIST SP 800-38A F.2.1 的第一块：CBC 只依赖密钥和 IV，用它确认模式没接反。
func TestAESCBCMatchesNISTVector(t *testing.T) {
	key := mustHex(t, "2b7e151628aed2a6abf7158809cf4f3c")
	iv := mustHex(t, "000102030405060708090a0b0c0d0e0f")
	plain := mustHex(t, "6bc1bee22e409f96e93d7e117393172a")
	out, err := aesCBC(plain, key, iv)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(out)
	if err != nil {
		t.Fatal(err)
	}
	// PKCS#7 会多补一块；第一块仍应与标准向量一致。
	if got := hex.EncodeToString(raw[:16]); got != "7649abac8119b246cee98e9b12e9197d" {
		t.Fatalf("first block %s", got)
	}
	if len(raw) != 32 {
		t.Fatalf("padded length %d, want 32", len(raw))
	}
}

// 不做填充的 RSA 必须能被标准私钥还原；weapi 的会话密钥就靠这个等价。
func TestRSANoPaddingRoundTrips(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pub := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	text := "0123456789abcdef"
	out, err := rsaNoPadding(text, pub)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != key.Size() {
		t.Fatalf("ciphertext %d bytes, want %d", len(raw), key.Size())
	}
	// 密文就是 m^e mod n，私钥还原后去前导零即原文。
	m := new(big.Int).SetBytes(raw)
	dec := new(big.Int).Exp(m, key.D, key.N)
	if got := string(dec.Bytes()); got != text {
		t.Fatalf("round trip %q, want %q", got, text)
	}
}
