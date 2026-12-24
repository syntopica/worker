package auth

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// RevokePrincipal removes a principal, whose token stops authenticating at
// once, and then its token file. A file left by an interrupted revocation is
// removed too.
func RevokePrincipal(dir, name string) error {
	if !validName.MatchString(name) {
		return ErrInvalidName
	}

	principals, err := loadPrincipals(dir)
	if err != nil {
		return err
	}

	_, known := principals[name]
	if known {
		delete(principals, name)

		err = writePrincipals(dir, principals)
		if err != nil {
			return err
		}
	}

	err = os.Remove(tokenPath(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		if !known {
			return ErrUnknownPrincipal
		}

		return nil // the token was only ever kept elsewhere
	}

	if err != nil {
		return fmt.Errorf("remove token: %w", err)
	}

	return nil
}
