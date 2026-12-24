package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// rclone syncs a directory with david's files tree, once as plain files and once through a crypt remote, and fails
// unless each sync reproduces the directory.
func rclone(david, work string) error {
	source := work + "/source"
	if err := makeDirectories(work, "data", "source/nested/deeper", "source/empty", "restored", "restored-crypt"); err != nil {
		return err
	}
	stop, err := serve(david, work, sharedPort)
	if err != nil {
		return err
	}
	defer stop()
	random := make([]byte, 5000000)
	rand.Read(random)
	if err := write(source, map[string]string{"a.txt": "first\n", "nested/b.txt": "second\n", "nested/deeper/random.bin": string(random)}); err != nil {
		return err
	}
	if err := os.Setenv("RCLONE_CONFIG", work+"/rclone.conf"); err != nil {
		return err
	}
	obscured, err := exec.Command("rclone", "obscure", password).Output()
	if err != nil {
		return err
	}
	if err := write(work, map[string]string{"rclone.conf": fmt.Sprintf("[files]\ntype = webdav\nurl = http://127.0.0.1:%[2]s/files\nvendor = other\nuser = tester\npass = %[1]s\n"+
		"[crypt]\ntype = crypt\nremote = files:crypt\npassword = %[1]s\n", strings.TrimRight(string(obscured), "\n"), sharedPort)}); err != nil {
		return err
	}
	rcloneCommand := func(arguments ...string) error { return run("", nil, nil, "rclone", arguments...) }
	// david stores each upload with the time of its arrival, so a size comparison decides what rclone changes.
	synchronize := func(remote string) error {
		if err := rcloneCommand("sync", "--create-empty-src-dirs", "--size-only", source, remote); err != nil {
			return err
		}
		return rcloneCommand("check", "--download", source, remote)
	}
	remotes := []string{"files:plain", "crypt:"}
	for _, remote := range remotes {
		if err := rcloneCommand("mkdir", remote); err != nil {
			return err
		}
		if err := synchronize(remote); err != nil {
			return err
		}
	}
	stored, err := names(work + "/data/files/plain")
	if err != nil {
		return err
	}
	local, err := names(source)
	if err != nil {
		return err
	}
	if stored != local {
		return fmt.Errorf("the server holds %q, and the source holds %q", stored, local)
	}
	if err := write(source, map[string]string{"a.txt": "edited and longer\n"}); err != nil {
		return err
	}
	if err := os.Remove(source + "/nested/b.txt"); err != nil {
		return err
	}
	for _, remote := range remotes {
		if err := synchronize(remote); err != nil {
			return err
		}
	}
	for _, restore := range [][]string{{"files:plain", work + "/restored"}, {"crypt:", work + "/restored-crypt"}} {
		if err := rcloneCommand("copy", "--create-empty-src-dirs", restore[0], restore[1]); err != nil {
			return err
		}
	}
	for _, restored := range []string{work + "/restored", work + "/restored-crypt"} {
		if err := run("", nil, nil, "diff", "--recursive", source, restored); err != nil {
			return err
		}
	}
	if err := absent(work + "/data/files/plain/nested/b.txt"); err != nil {
		return err
	}
	err = filepath.WalkDir(work+"/data/files/crypt", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil && bytes.Contains(content, []byte("edited and longer")) {
			err = errors.New(path + " holds a file's text in plain form")
		}
		return err
	})
	if err != nil {
		return err
	}
	fmt.Println("rclone synced the files tree in both forms")
	return nil
}
