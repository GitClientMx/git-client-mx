package git

// shortHashLength is hoeveel tekens een afgekorte hash heeft.
const shortHashLength = 7

// ShortHash is hash afgekort, zoals de app hem toont.
func ShortHash(hash string) string {
	if len(hash) > shortHashLength {
		return hash[:shortHashLength]
	}

	return hash
}
