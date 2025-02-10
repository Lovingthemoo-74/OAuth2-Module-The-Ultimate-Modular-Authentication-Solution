package tokens

import (
    "crypto"
    "crypto/ecdsa"
    "crypto/hmac"
    "crypto/rsa"
    "crypto/x509"
    "encoding/base64"
    "encoding/pem"
    "fmt"
    "strings"
)

// signHMAC signs the payload using HMAC
func (f *CustomTokenFormatter) signHMAC(payload string) (string, error) {
    key, ok := f.format.Signature.Keys["secret"]
    if !ok {
        return "", fmt.Errorf("HMAC secret key not found")
    }

    var hash crypto.Hash
    switch f.format.Signature.Algorithm {
    case "HS256":
        hash = crypto.SHA256
    case "HS384":
        hash = crypto.SHA384
    case "HS512":
        hash = crypto.SHA512
    default:
        return "", fmt.Errorf("unsupported HMAC algorithm: %s", f.format.Signature.Algorithm)
    }

    h := hmac.New(hash.New, []byte(key))
    h.Write([]byte(payload))
    signature := base64.URLEncoding.EncodeToString(h.Sum(nil))

    return fmt.Sprintf("%s.%s", payload, signature), nil
}

// verifyHMAC verifies the HMAC signature
func (f *CustomTokenFormatter) verifyHMAC(tokenString string) (string, error) {
    parts := strings.Split(tokenString, ".")
    if len(parts) != 2 {
        return "", fmt.Errorf("invalid token format")
    }

    payload := parts[0]
    signature := parts[1]

    key, ok := f.format.Signature.Keys["secret"]
    if !ok {
        return "", fmt.Errorf("HMAC secret key not found")
    }

    var hash crypto.Hash
    switch f.format.Signature.Algorithm {
    case "HS256":
        hash = crypto.SHA256
    case "HS384":
        hash = crypto.SHA384
    case "HS512":
        hash = crypto.SHA512
    default:
        return "", fmt.Errorf("unsupported HMAC algorithm: %s", f.format.Signature.Algorithm)
    }

    h := hmac.New(hash.New, []byte(key))
    h.Write([]byte(payload))
    expectedSig := base64.URLEncoding.EncodeToString(h.Sum(nil))

    if !hmac.Equal([]byte(signature), []byte(expectedSig)) {
        return "", fmt.Errorf("invalid signature")
    }

    return payload, nil
}

// signRSA signs the payload using RSA
func (f *CustomTokenFormatter) signRSA(payload string) (string, error) {
    keyPEM, ok := f.format.Signature.Keys["private"]
    if !ok {
        return "", fmt.Errorf("RSA private key not found")
    }

    block, _ := pem.Decode([]byte(keyPEM))
    if block == nil {
        return "", fmt.Errorf("failed to decode PEM block")
    }

    privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
    if err != nil {
        return "", fmt.Errorf("failed to parse private key: %w", err)
    }

    var hash crypto.Hash
    switch f.format.Signature.Algorithm {
    case "RS256":
        hash = crypto.SHA256
    case "RS384":
        hash = crypto.SHA384
    case "RS512":
        hash = crypto.SHA512
    default:
        return "", fmt.Errorf("unsupported RSA algorithm: %s", f.format.Signature.Algorithm)
    }

    h := hash.New()
    h.Write([]byte(payload))
    signature, err := rsa.SignPKCS1v15(nil, privateKey, hash, h.Sum(nil))
    if err != nil {
        return "", fmt.Errorf("failed to sign payload: %w", err)
    }

    return fmt.Sprintf("%s.%s", payload, base64.URLEncoding.EncodeToString(signature)), nil
}

// verifyRSA verifies the RSA signature
func (f *CustomTokenFormatter) verifyRSA(tokenString string) (string, error) {
    parts := strings.Split(tokenString, ".")
    if len(parts) != 2 {
        return "", fmt.Errorf("invalid token format")
    }

    payload := parts[0]
    signature, err := base64.URLEncoding.DecodeString(parts[1])
    if err != nil {
        return "", fmt.Errorf("failed to decode signature: %w", err)
    }

    keyPEM, ok := f.format.Signature.Keys["public"]
    if !ok {
        return "", fmt.Errorf("RSA public key not found")
    }

    block, _ := pem.Decode([]byte(keyPEM))
    if block == nil {
        return "", fmt.Errorf("failed to decode PEM block")
    }

    publicKey, err := x509.ParsePKIXPublicKey(block.Bytes)
    if err != nil {
        return "", fmt.Errorf("failed to parse public key: %w", err)
    }

    rsaKey, ok := publicKey.(*rsa.PublicKey)
    if !ok {
        return "", fmt.Errorf("not an RSA public key")
    }

    var hash crypto.Hash
    switch f.format.Signature.Algorithm {
    case "RS256":
        hash = crypto.SHA256
    case "RS384":
        hash = crypto.SHA384
    case "RS512":
        hash = crypto.SHA512
    default:
        return "", fmt.Errorf("unsupported RSA algorithm: %s", f.format.Signature.Algorithm)
    }

    h := hash.New()
    h.Write([]byte(payload))
    if err := rsa.VerifyPKCS1v15(rsaKey, hash, h.Sum(nil), signature); err != nil {
        return "", fmt.Errorf("invalid signature: %w", err)
    }

    return payload, nil
}

// signECDSA signs the payload using ECDSA
func (f *CustomTokenFormatter) signECDSA(payload string) (string, error) {
    keyPEM, ok := f.format.Signature.Keys["private"]
    if !ok {
        return "", fmt.Errorf("ECDSA private key not found")
    }

    block, _ := pem.Decode([]byte(keyPEM))
    if block == nil {
        return "", fmt.Errorf("failed to decode PEM block")
    }

    privateKey, err := x509.ParseECPrivateKey(block.Bytes)
    if err != nil {
        return "", fmt.Errorf("failed to parse private key: %w", err)
    }

    var hash crypto.Hash
    switch f.format.Signature.Algorithm {
    case "ES256":
        hash = crypto.SHA256
    case "ES384":
        hash = crypto.SHA384
    case "ES512":
        hash = crypto.SHA512
    default:
        return "", fmt.Errorf("unsupported ECDSA algorithm: %s", f.format.Signature.Algorithm)
    }

    h := hash.New()
    h.Write([]byte(payload))
    r, s, err := ecdsa.Sign(nil, privateKey, h.Sum(nil))
    if err != nil {
        return "", fmt.Errorf("failed to sign payload: %w", err)
    }

    signature := append(r.Bytes(), s.Bytes()...)
    return fmt.Sprintf("%s.%s", payload, base64.URLEncoding.EncodeToString(signature)), nil
}

// verifyECDSA verifies the ECDSA signature
func (f *CustomTokenFormatter) verifyECDSA(tokenString string) (string, error) {
    parts := strings.Split(tokenString, ".")
    if len(parts) != 2 {
        return "", fmt.Errorf("invalid token format")
    }

    payload := parts[0]
    signature, err := base64.URLEncoding.DecodeString(parts[1])
    if err != nil {
        return "", fmt.Errorf("failed to decode signature: %w", err)
    }

    keyPEM, ok := f.format.Signature.Keys["public"]
    if !ok {
        return "", fmt.Errorf("ECDSA public key not found")
    }

    block, _ := pem.Decode([]byte(keyPEM))
    if block == nil {
        return "", fmt.Errorf("failed to decode PEM block")
    }

    publicKey, err := x509.ParsePKIXPublicKey(block.Bytes)
    if err != nil {
        return "", fmt.Errorf("failed to parse public key: %w", err)
    }

    ecKey, ok := publicKey.(*ecdsa.PublicKey)
    if !ok {
        return "", fmt.Errorf("not an ECDSA public key")
    }

    var hash crypto.Hash
    switch f.format.Signature.Algorithm {
    case "ES256":
        hash = crypto.SHA256
    case "ES384":
        hash = crypto.SHA384
    case "ES512":
        hash = crypto.SHA512
    default:
        return "", fmt.Errorf("unsupported ECDSA algorithm: %s", f.format.Signature.Algorithm)
    }

    h := hash.New()
    h.Write([]byte(payload))

    sigLen := len(signature)
    if sigLen%2 != 0 {
        return "", fmt.Errorf("invalid signature length")
    }

    r := new(big.Int).SetBytes(signature[:sigLen/2])
    s := new(big.Int).SetBytes(signature[sigLen/2:])

    if !ecdsa.Verify(ecKey, h.Sum(nil), r, s) {
        return "", fmt.Errorf("invalid signature")
    }

    return payload, nil
}