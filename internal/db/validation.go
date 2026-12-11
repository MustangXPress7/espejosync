package db

// ValidateUsernameForTest exposes validateUsername for testing.
func ValidateUsernameForTest(username string) error {
	return validateUsername(username)
}

// ValidateDisplayNameForTest exposes validateDisplayName for testing.
func ValidateDisplayNameForTest(name string) error {
	return validateDisplayName(name)
}
