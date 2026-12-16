package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"
)

// KeychainService is the service name every secret is stored under
// (SPEC §4.3).
const KeychainService = "com.mark7888.openapplocalizer"

// openRouterKeyName is the OpenRouter API key's entry.
const openRouterKeyName = "openrouter-api-key"

// ErrKeychainUnavailable reports an OS keychain that cannot be used, such as
// Linux without a Secret Service. The app works without AI then (SPEC §4.3).
var ErrKeychainUnavailable = errors.New("the OS keychain is not available")

// ErrSecretNotFound reports a secret that is not stored.
var ErrSecretNotFound = errors.New("secret not found in the keychain")

// Keychain stores secrets. Secrets never pass through a file or a log.
type Keychain interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

// OSKeychain is the OS keychain: Keychain on macOS, Credential Manager on
// Windows, the Secret Service (libsecret) on Linux.
type OSKeychain struct{}

// Get implements Keychain.
func (OSKeychain) Get(name string) (string, error) {
	v, err := keyring.Get(KeychainService, name)
	return v, keychainError("read", name, err)
}

// Set implements Keychain.
func (OSKeychain) Set(name, value string) error {
	return keychainError("save", name, keyring.Set(KeychainService, name, value))
}

// Delete implements Keychain. Deleting a secret that is not stored is not an
// error.
func (OSKeychain) Delete(name string) error {
	err := keyring.Delete(KeychainService, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return keychainError("delete", name, err)
}

// keychainError maps the keyring library's errors to this package's. The
// library's own message never includes the secret.
func keychainError(op, name string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keyring.ErrNotFound):
		return fmt.Errorf("%s %s: %w", op, name, ErrSecretNotFound)
	default:
		return fmt.Errorf("%s %s: %w: %s", op, name, ErrKeychainUnavailable, strings.TrimSpace(err.Error()))
	}
}

// OpenRouterKey reads the OpenRouter API key. Not stored → ErrSecretNotFound.
func OpenRouterKey(k Keychain) (string, error) {
	return k.Get(openRouterKeyName) //nolint:wrapcheck // Keychain implementations wrap their own errors.
}

// SetOpenRouterKey stores the OpenRouter API key.
func SetOpenRouterKey(k Keychain, key string) error {
	return k.Set(openRouterKeyName, key) //nolint:wrapcheck // Keychain implementations wrap their own errors.
}

// DeleteOpenRouterKey removes the OpenRouter API key.
func DeleteOpenRouterKey(k Keychain) error {
	return k.Delete(openRouterKeyName) //nolint:wrapcheck // Keychain implementations wrap their own errors.
}
