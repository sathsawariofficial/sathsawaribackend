package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"rideshare/pkgs/configuration"
	"rideshare/pkgs/constants"
	"rideshare/pkgs/logger"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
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

// Encrypt encrypts the plaintext using AES with the provided key
func EncryptAES(sessionId, plaintext string) (string, error) {
	logger.LogInfo("Request received in EncryptAES", sessionId)

	// Convert key and plaintext to byte slices
	keyBytes := []byte(configuration.ConfigurationData.Auth.IV16)
	plaintextBytes := []byte(plaintext)

	// Ensure key is 16, 24, or 32 bytes for AES-128, AES-192, or AES-256
	if len(keyBytes) != 16 && len(keyBytes) != 24 && len(keyBytes) != 32 {
		err := fmt.Errorf("key must be 16, 24, or 32 bytes long")
		logger.LogError(sessionId, err)
		return "", err
	}

	// Create AES block cipher
	block, err := aes.NewCipher(keyBytes)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("error creating cipher: %w", err)
	}

	// Generate a random initialization vector (IV)
	ciphertext := make([]byte, aes.BlockSize+len(plaintextBytes))
	// Use a fixed IV (insecure but deterministic)
	iv := []byte(configuration.ConfigurationData.Auth.IV16) // 16 bytes
	if len(iv) != aes.BlockSize {
		err = errors.New("IV must be 16 bytes long")
		logger.LogError(sessionId, err)
		return "", err
	}

	// Encrypt the plaintext
	stream := cipher.NewCFBEncrypter(block, iv)
	stream.XORKeyStream(ciphertext[aes.BlockSize:], plaintextBytes)

	logger.LogInfo("Response returned from EncryptAES", sessionId)

	// Return the base64-encoded ciphertext
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts the base64-encoded ciphertext using AES with the provided key
func DecryptAES(sessionId, encrypted string) (string, error) {
	logger.LogInfo("Request received in DecryptAES", sessionId)

	// Convert key to byte slice
	keyBytes := []byte(configuration.ConfigurationData.Auth.IV16)

	// Ensure key is 16, 24, or 32 bytes for AES-128, AES-192, or AES-256
	if len(keyBytes) != 16 && len(keyBytes) != 24 && len(keyBytes) != 32 {
		err := fmt.Errorf("key must be 16, 24, or 32 bytes long")
		logger.LogError(sessionId, err)
		return "", err
	}

	// Decode the base64-encoded ciphertext
	ciphertext, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("error decoding ciphertext: %w", err)
	}

	// Create AES block cipher
	block, err := aes.NewCipher(keyBytes)
	if err != nil {
		logger.LogError(sessionId, err)
		return "", fmt.Errorf("error creating cipher: %w", err)
	}

	// Extract the IV
	iv := []byte(configuration.ConfigurationData.Auth.IV16) // 16 bytes
	if len(iv) != aes.BlockSize {
		err = errors.New("IV must be 16 bytes long")
		logger.LogError(sessionId, err)
		return "", err
	}
	ciphertext = ciphertext[aes.BlockSize:]

	// Decrypt the ciphertext
	stream := cipher.NewCFBDecrypter(block, iv)
	stream.XORKeyStream(ciphertext, ciphertext)

	logger.LogInfo("Response returned from DecryptAES", sessionId)

	// Return the decrypted plaintext as a string
	return string(ciphertext), nil
}
