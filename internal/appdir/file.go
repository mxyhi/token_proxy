package appdir

import "os"

// WriteNew writes b to path, a new file that is its user's alone to open
// whatever folder it is in: a sign-in exported, a token saved to a file.
// One there already is os.ErrExist and stays as it is. A file that couldn't
// be written whole is taken away again.
func WriteNew(path string, b []byte) error {
	f, err := CreatePrivate(path)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
