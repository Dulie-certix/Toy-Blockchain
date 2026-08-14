package node

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
)

type KeyPair struct {
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
}

type keyPairJSON struct {
	PublicKey  string `json:"public_key"`
	PrivateKey string `json:"private_key"`
}

func GenerateKeyPair() (KeyPair, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return KeyPair{}, err
	}
	return KeyPair{PrivateKey: priv, PublicKey: pub}, nil
}

func SaveKeyPair(kp KeyPair, path string) error {
	data, err := json.MarshalIndent(keyPairJSON{
		PublicKey:  hex.EncodeToString(kp.PublicKey),
		PrivateKey: hex.EncodeToString(kp.PrivateKey),
	}, "", "    ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func LoadKeyPair(path string) (KeyPair, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return KeyPair{}, err
	}
	var raw keyPairJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return KeyPair{}, errors.New("identity file is corrupt: " + err.Error())
	}
	pub, err := hex.DecodeString(raw.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return KeyPair{}, errors.New("invalid public key in identity file")
	}
	priv, err := hex.DecodeString(raw.PrivateKey)
	if err != nil || len(priv) != ed25519.PrivateKeySize {
		return KeyPair{}, errors.New("invalid private key in identity file")
	}
	return KeyPair{PrivateKey: ed25519.PrivateKey(priv), PublicKey: ed25519.PublicKey(pub)}, nil
}

func InitializeKeyPair(path string) (KeyPair, error) {
	kp, err := LoadKeyPair(path)
	if err == nil {
		return kp, nil
	}
	if !os.IsNotExist(err) {
		return KeyPair{}, err
	}
	kp, err = GenerateKeyPair()
	if err != nil {
		return KeyPair{}, err
	}
	return kp, SaveKeyPair(kp, path)
}
