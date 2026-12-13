package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func saveView(a *App, target string, input []string, body []byte) error {
	file, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if info, e := os.Lstat(file); e == nil {
		if !info.Mode().IsRegular() {
			return errors.New("output must be a regular file")
		}
		if len(input) > 0 && input[0] != "-" {
			if src, e := os.Stat(input[0]); e == nil && os.SameFile(info, src) {
				return errors.New("input and output must be different files")
			}
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	temp, err := os.CreateTemp(filepath.Dir(file), ".kreida-view-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(body); err == nil {
		err = temp.Sync()
	}
	if e := temp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temp.Name(), file); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.Out, file)
	return err
}
