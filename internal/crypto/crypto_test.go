package crypto

import (
	"bytes"
	"testing"
)

func TestIdentitySignAndVerifyIdPk(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	boxPub, _, err := GenerateBoxKeypair()
	if err != nil {
		t.Fatal(err)
	}

	signed := SignIdPk("123456789", boxPub, KxVersion0, id.PrivateKey)
	parsed, err := VerifyIdPk(signed, id.PublicKey)
	if err != nil {
		t.Fatalf("VerifyIdPk failed: %v", err)
	}
	if parsed.ID != "123456789" {
		t.Fatalf("got ID %q, want 123456789", parsed.ID)
	}
	if !bytes.Equal(parsed.PK, boxPub[:]) {
		t.Fatalf("box public key mismatch")
	}

	// Tampering must fail signature verification.
	signed[len(signed)-1] ^= 0xFF
	if _, err := VerifyIdPk(signed, id.PublicKey); err == nil {
		t.Fatal("expected tampered SignedId to fail verification")
	}
}

func TestNaClKeyExchangeAndStreamCipher(t *testing.T) {
	hostPub, hostPriv, err := GenerateBoxKeypair()
	if err != nil {
		t.Fatal(err)
	}

	cliPub, sealed, cliKey, err := CreateSymmetricKeyMsg(hostPub)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, err := DecodeSymmetricKeyMsg(sealed, cliPub, hostPriv)
	if err != nil {
		t.Fatalf("DecodeSymmetricKeyMsg failed: %v", err)
	}
	if cliKey != hostKey {
		t.Fatal("derived symmetric keys do not match")
	}

	for _, kx := range []uint32{KxVersion0, KxVersion1} {
		tr := &KxTranscript{
			InitiatorPK: cliPub,
			ResponderPK: hostPub[:],
			Advertised:  kx,
			Picked:      kx,
		}
		clientCipher := NewStreamCipher(cliKey, true, tr)
		hostCipher := NewStreamCipher(hostKey, false, tr)

		plain := []byte("godesk secret frame payload")
		ct := clientCipher.Encrypt(plain)
		got, err := hostCipher.Decrypt(ct)
		if err != nil {
			t.Fatalf("kx=%d decrypt failed: %v", kx, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("kx=%d plaintext mismatch", kx)
		}

		// Tampered ciphertext must fail Poly1305 authentication.
		ct2 := clientCipher.Encrypt(plain)
		ct2[0] ^= 0x01
		if _, err := hostCipher.Decrypt(ct2); err == nil {
			t.Fatalf("kx=%d expected tampered ciphertext to fail", kx)
		}
	}
}

func TestSaltedChallengePasswordAuth(t *testing.T) {
	salt := "s4lt99"
	challenge := "ch4ll1"
	pw := "MinhaSenhaSuperSecreta!"

	digest := HashPassword(pw, salt, challenge)
	if !VerifyPassword(pw, salt, challenge, digest) {
		t.Fatal("expected valid password digest to pass")
	}
	if VerifyPassword("SenhaErrada", salt, challenge, digest) {
		t.Fatal("expected wrong password to fail")
	}
	if VerifyPassword(pw, salt, "other", digest) {
		t.Fatal("expected different challenge to fail")
	}
}
