package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/hkdf"
)

var secret []byte

func init() {
	secret = []byte(configuration.ConfigurationData.Auth.Secrect)
}

// Secret key for signing the token (use a secure key in production)

// CreateJWT generates a JWT token with a driver_id claim
func CreateJWT(sessionId string, tokenClaims map[string]string) (string, error) {
	logger.LogInfo("Request received in CreateJWT", sessionId)

	// Define the token expiration time
	expirationTime := time.Now().Add(time.Duration(configuration.ConfigurationData.Auth.ExpirationTime) * time.Second)

	// Create the claims
	claims := jwt.MapClaims{
		"exp": expirationTime.Unix(),
		"iat": time.Now().Unix(),
	}

	for key, val := range tokenClaims {
		claims[key] = val
	}

	// Create the token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	logger.LogInfo("Response returned from CreateJWT", sessionId)

	// Sign the token with the secret key
	return token.SignedString(secret)
}

// TokenClaims is what a token says about its holder. There is one signed in token
// for the whole platform now, so instead of a type per kind of user it carries the
// roles the holder actually has, and the middleware asks whether the role a route
// needs is among them.
//
// ActiveRole is the role they chose at login, empty when they chose none. Empty means
// the token is good for every role they hold, which is what a single app showing both
// sides of the product wants. Setting it narrows the token to one role, so a token
// minted for the driver app cannot be turned around and used to act as a passenger.
type TokenClaims struct {
	EncryptedUserId string
	Roles           []string
	ActiveRole      string
	TokenType       string
}

// Allows says whether this token may act in a role: the holder has to hold it, and
// the token must not have been narrowed to a different one.
func (claims TokenClaims) Allows(role string) bool {
	if claims.ActiveRole != "" && claims.ActiveRole != role {
		return false
	}

	for _, held := range claims.Roles {
		if held == role {
			return true
		}
	}

	return false
}

// NewUserTokenClaims is what CreateJWT is handed for a signed in user. Roles travel
// as one comma separated claim because a JWT claim map is string to string here.
func NewUserTokenClaims(encryptedUserId string, roles []string, activeRole string) map[string]string {
	return map[string]string{
		"userId":     encryptedUserId,
		"roles":      strings.Join(roles, ","),
		"activeRole": activeRole,
		"tokenType":  constants.USER_TOKEN,
	}
}

// VerifyJWT validates a token and reads who it belongs to and what they may do.
func VerifyJWT(sessionId, tokenString string) (claims TokenClaims, err error) {
	logger.LogInfo("Request received in VerifyJWT", sessionId)

	// Parse the token
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Ensure the signing method is HMAC
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}

		return secret, nil
	})

	if err != nil {
		logger.LogError(sessionId, err)
		// Handle specific error for expired token
		if err.Error() == "token is expired" {
			err = fmt.Errorf("token has expired")
			return
		}

		err = fmt.Errorf("error parsing token: %w", err)
		return
	}

	mapClaims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		err = fmt.Errorf("invalid token")
		logger.LogError(sessionId, err)
		return
	}

	claims.TokenType, ok = mapClaims["tokenType"].(string)
	if !ok {
		err = fmt.Errorf("token type not found")
		logger.LogError(sessionId, err)
		return
	}

	switch claims.TokenType {
	case constants.OPEN_TOKEN:
		return
	case constants.USER_TOKEN:
		claims.EncryptedUserId, ok = mapClaims["userId"].(string)
		if !ok {
			err = fmt.Errorf("userId not found or invalid")
			logger.LogError(sessionId, err)
			return
		}

		if roles, found := mapClaims["roles"].(string); found && roles != "" {
			claims.Roles = strings.Split(roles, ",")
		}

		claims.ActiveRole, _ = mapClaims["activeRole"].(string)

		logger.LogInfo("Response returned from VerifyJWT", sessionId)

		return
	default:
		err = fmt.Errorf("invalid token type")
		logger.LogError(sessionId, err)
		return
	}
}

func HashPassword(sessionId, password string) (string, error) {
	hashedBytes, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("failed to hash password: %w", err)
	}

	return string(hashedBytes), nil
}

func ComparePassword(hashedPassword, plainPassword string) error {
	return bcrypt.CompareHashAndPassword(
		[]byte(hashedPassword),
		[]byte(plainPassword),
	)
}

// The user id inside a token is encrypted so a token holder cannot read or alter it.
// It uses AES-256-GCM, which also authenticates, so a changed or forged value is
// refused instead of decrypting to something.
//
// The same id has to give the same value every time, because that value is the key
// of the person's one session in redis and a new login finds and replaces the old
// session by it. So the nonce is not random but derived from the id with a keyed
// hash: the same id repeats the same nonce and the same ciphertext, and different
// ids never share a nonce, which is the property GCM needs. All it reveals is
// whether two values are for the same id.
//
// The encryption key and the nonce key are both derived from one master secret with
// HKDF, so the master is never used directly and neither key is the other.
const (
	aesNonceSize   = 12
	aesKeyInfo     = "sathsawari/user-id/aes-256-gcm/v1"
	aesNonceKeyInf = "sathsawari/user-id/nonce/v1"
)

func masterSecret() []byte {
	auth := configuration.ConfigurationData.Auth
	if auth.EncryptionKey != "" {
		return []byte(auth.EncryptionKey)
	}

	return []byte(auth.IV16)
}

func deriveKey(master []byte, info string) ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, master, nil, []byte(info)), key); err != nil {
		return nil, err
	}

	return key, nil
}

func newUserIdAEAD() (aead cipher.AEAD, nonceKey []byte, err error) {
	master := masterSecret()
	if len(master) < 16 {
		return nil, nil, errors.New("encryption key must be at least 16 bytes long")
	}

	encKey, err := deriveKey(master, aesKeyInfo)
	if err != nil {
		return nil, nil, err
	}

	nonceKey, err = deriveKey(master, aesNonceKeyInf)
	if err != nil {
		return nil, nil, err
	}

	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, nil, err
	}

	aead, err = cipher.NewGCM(block)

	return aead, nonceKey, err
}

// EncryptAES encrypts the plaintext and returns it base64 encoded, nonce first.
func EncryptAES(sessionId, plaintext string) (string, error) {
	logger.LogInfo("Request received in EncryptAES", sessionId)

	aead, nonceKey, err := newUserIdAEAD()
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("error creating cipher: %w", err)
	}

	mac := hmac.New(sha256.New, nonceKey)
	mac.Write([]byte(plaintext))
	nonce := mac.Sum(nil)[:aesNonceSize]

	sealed := aead.Seal(nonce, nonce, []byte(plaintext), nil)

	logger.LogInfo("Response returned from EncryptAES", sessionId)

	return base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptAES reverses EncryptAES and fails on anything that was not produced by it
// with this key, whether it was changed, cut short or made up.
func DecryptAES(sessionId, encrypted string) (string, error) {
	logger.LogInfo("Request received in DecryptAES", sessionId)

	aead, _, err := newUserIdAEAD()
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("error creating cipher: %w", err)
	}

	sealed, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("error decoding ciphertext: %w", err)
	}

	if len(sealed) < aesNonceSize+aead.Overhead() {
		err = errors.New("ciphertext is too short")
		logger.LogError(sessionId, err)
		return "", err
	}

	plaintext, err := aead.Open(nil, sealed[:aesNonceSize], sealed[aesNonceSize:], nil)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", errors.New("ciphertext failed authentication")
	}

	logger.LogInfo("Response returned from DecryptAES", sessionId)

	return string(plaintext), nil
}
