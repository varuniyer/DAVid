package main

import (
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The files tree is the URL's first segment "files" and the data directory's subdirectory of that name.
const (
	filesHome   = "files"
	filesPrefix = "/" + filesHome
	// An upload's temporary file starts with this prefix, which requests refuse to name and listings omit.
	uploadPrefix = ".david-upload-"
)

func isUpload(name string) bool { return strings.HasPrefix(name, uploadPrefix) }

func isFilesPath(urlPath string) bool {
	return urlPath == filesPrefix || strings.HasPrefix(urlPath, filesPrefix+"/")
}

// filesName returns the slash-separated name of the path inside the files tree, which is "." for the tree itself.
func filesName(urlPath string) (string, bool) {
	var kept []string
	for _, segment := range strings.Split(strings.TrimPrefix(urlPath, filesPrefix), "/") {
		if segment == ".." || segment == "." || strings.ContainsRune(segment, 0) || isUpload(segment) {
			return "", false
		}
		if segment != "" {
			kept = append(kept, segment)
		}
	}
	return path.Join(append([]string{"."}, kept...)...), true
}

// entityTagFromStat names a file by its size and modification time, because a tag from the content of a large file would read it whole.
func entityTagFromStat(information fs.FileInfo) string {
	return `"` + strconv.FormatInt(information.ModTime().UnixNano(), 16) + "-" + strconv.FormatInt(information.Size(), 16) + `"`
}

// storeFile keeps the temporary file in the target's directory, because a rename within one directory replaces the target atomically.
func storeFile(files *os.Root, name string, content io.Reader) error {
	temporary := path.Join(path.Dir(name), uploadPrefix+hex.EncodeToString(randomBytes(8)))
	file, err := files.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = files.Rename(temporary, name)
	}
	if err != nil {
		files.Remove(temporary)
	}
	return err
}

func failFiles(w http.ResponseWriter, err error) {
	if errors.Is(err, syscall.ENOSPC) {
		http.Error(w, "The disk holds no room for the file.", http.StatusInsufficientStorage)
		return
	}
	fail(w, err)
}

// serveFiles answers the files tree's requests without the server's mutex, because a transfer of a large
// file would hold every calendar request.
func (s *server) serveFiles(w http.ResponseWriter, r *http.Request) {
	name, isName := filesName(r.URL.Path)
	if !isName {
		fail(w, fs.ErrNotExist)
		return
	}
	// The server's read and write timeouts end a transfer that takes a minute, which a large file needs.
	controller := http.NewResponseController(w)
	controller.SetReadDeadline(time.Time{})
	controller.SetWriteDeadline(time.Time{})
	if err := os.MkdirAll(filepath.Join(s.dataDirectory, filesHome), 0o700); err != nil {
		fail(w, err)
		return
	}
	files, err := os.OpenRoot(filepath.Join(s.dataDirectory, filesHome))
	if err != nil {
		fail(w, err)
		return
	}
	defer files.Close()
	switch r.Method {
	case http.MethodOptions:
		w.Header().Set("DAV", "1")
		w.Header().Set("Allow", "COPY, DELETE, GET, HEAD, MKCOL, MOVE, OPTIONS, PROPFIND, PUT")
	case "PROPFIND":
		filesPropfind(w, r, files, name)
	case http.MethodGet, http.MethodHead:
		filesGet(w, r, files, name)
	case http.MethodPut:
		filesPut(w, r, files, name)
	case "MKCOL":
		filesMakeDirectory(w, r, files, name)
	case http.MethodDelete:
		filesDelete(w, r, files, name)
	case "COPY", "MOVE":
		filesCopyOrMove(w, r, files, name)
	default:
		http.Error(w, "The answer to OPTIONS lists the methods that the files tree supports.", http.StatusMethodNotAllowed)
	}
}

type fileProperty struct {
	name  string
	value func(name string, information fs.FileInfo) *element
}

// fileProperties lists the properties that a file or a directory has, and a property that its resource lacks answers nil.
var fileProperties = []fileProperty{
	{"resourcetype", func(_ string, information fs.FileInfo) *element {
		if information.IsDir() {
			return &element{Children: []*element{dav("collection")}}
		}
		return &element{}
	}},
	{"displayname", func(name string, _ fs.FileInfo) *element { return &element{Text: path.Base(name)} }},
	{"getlastmodified", func(_ string, information fs.FileInfo) *element {
		return &element{Text: information.ModTime().UTC().Format(http.TimeFormat)}
	}},
	{"getcontentlength", func(_ string, information fs.FileInfo) *element {
		if information.IsDir() {
			return nil
		}
		return &element{Text: strconv.FormatInt(information.Size(), 10)}
	}},
	{"getetag", func(_ string, information fs.FileInfo) *element {
		if information.IsDir() {
			return nil
		}
		return &element{Text: entityTagFromStat(information)}
	}},
	{"getcontenttype", func(name string, information fs.FileInfo) *element {
		if information.IsDir() {
			return nil
		}
		if kind := mime.TypeByExtension(path.Ext(name)); kind != "" {
			return &element{Text: kind}
		}
		return &element{Text: "application/octet-stream"}
	}},
}

// filesResponse answers for one file or directory with the properties that the prop element names, or all of them without one.
func filesResponse(name string, information fs.FileInfo, prop *element) *element {
	var requested []xml.Name
	if prop == nil {
		for _, known := range fileProperties {
			requested = append(requested, davName(known.name))
		}
	} else {
		for _, listed := range prop.Children {
			requested = append(requested, listed.Name)
		}
	}
	found, missing := dav("prop"), dav("prop")
	for _, wanted := range requested {
		index := slices.IndexFunc(fileProperties, func(known fileProperty) bool { return davName(known.name) == wanted })
		if index >= 0 {
			if content := fileProperties[index].value(name, information); content != nil {
				content.Name = wanted
				found.Children = append(found.Children, content)
				continue
			}
		}
		missing.Children = append(missing.Children, named(wanted))
	}
	urlPath := filesPrefix + "/"
	if name != "." {
		urlPath += name
		if information.IsDir() {
			urlPath += "/"
		}
	}
	return propertyResponse(urlPath, found, missing)
}

func filesPropfind(w http.ResponseWriter, r *http.Request, files *os.Root, name string) {
	body, err := parseXML(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	depth := r.Header.Get("Depth")
	if depth != "0" && depth != "1" {
		writeXML(w, http.StatusForbidden, dav("error", dav("propfind-finite-depth")))
		return
	}
	information, err := files.Stat(name)
	if err != nil {
		fail(w, err)
		return
	}
	responses := []*element{filesResponse(name, information, body.child("prop"))}
	if depth == "1" && information.IsDir() {
		members, err := fs.ReadDir(files.FS(), name)
		if err != nil {
			fail(w, err)
			return
		}
		for _, member := range members {
			memberInformation, err := member.Info()
			if err != nil || isUpload(member.Name()) || !memberInformation.Mode().IsRegular() && !memberInformation.IsDir() {
				continue
			}
			responses = append(responses, filesResponse(path.Join(name, member.Name()), memberInformation, body.child("prop")))
		}
	}
	writeXML(w, http.StatusMultiStatus, dav("multistatus", responses...))
}

func filesGet(w http.ResponseWriter, r *http.Request, files *os.Root, name string) {
	file, err := files.Open(name)
	if err != nil {
		fail(w, err)
		return
	}
	defer file.Close()
	information, err := file.Stat()
	if err != nil {
		fail(w, err)
		return
	}
	if !information.Mode().IsRegular() {
		http.Error(w, "GET takes a file.", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("ETag", entityTagFromStat(information))
	http.ServeContent(w, r, name, information.ModTime(), file)
}

// storedFileTag is the entity tag of the file at the name, which is nil for a name without one.
func storedFileTag(files *os.Root, name string) (*string, fs.FileInfo, error) {
	information, err := files.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	tag := entityTagFromStat(information)
	return &tag, information, nil
}

func filesPut(w http.ResponseWriter, r *http.Request, files *os.Root, name string) {
	storedTag, information, err := storedFileTag(files, name)
	if err != nil {
		fail(w, err)
		return
	}
	if name == "." || (information != nil && information.IsDir()) {
		http.Error(w, "PUT takes a file.", http.StatusMethodNotAllowed)
		return
	}
	if parent, err := files.Stat(path.Dir(name)); err != nil || !parent.IsDir() {
		http.Error(w, "The file's directory is missing.", http.StatusConflict)
		return
	}
	if !meetsConditions(w, r, storedTag) {
		return
	}
	if err := storeFile(files, name, r.Body); err != nil {
		failFiles(w, err)
		return
	}
	if stored, err := files.Stat(name); err == nil {
		w.Header().Set("ETag", entityTagFromStat(stored))
	}
	if storedTag == nil {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
}

func filesMakeDirectory(w http.ResponseWriter, r *http.Request, files *os.Root, name string) {
	if r.ContentLength != 0 {
		http.Error(w, "MKCOL takes no body.", http.StatusUnsupportedMediaType)
		return
	}
	if parent, err := files.Stat(path.Dir(name)); err != nil || !parent.IsDir() {
		http.Error(w, "The directory's parent is missing.", http.StatusConflict)
		return
	}
	if err := files.Mkdir(name, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			http.Error(w, "The path exists.", http.StatusMethodNotAllowed)
			return
		}
		failFiles(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func filesDelete(w http.ResponseWriter, r *http.Request, files *os.Root, name string) {
	storedTag, information, err := storedFileTag(files, name)
	if err != nil {
		fail(w, err)
		return
	}
	if storedTag == nil {
		fail(w, fs.ErrNotExist)
		return
	}
	if name == "." {
		http.Error(w, "DELETE takes a file or a directory inside the files tree.", http.StatusForbidden)
		return
	}
	if !information.IsDir() && !meetsConditions(w, r, storedTag) {
		return
	}
	if err := files.RemoveAll(name); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// filesCopyOrMove takes the Destination header's path in the files tree. A destination that exists is replaced unless Overwrite is F.
func filesCopyOrMove(w http.ResponseWriter, r *http.Request, files *os.Root, name string) {
	destination, isDestination := "", false
	if destinationURL, err := url.Parse(r.Header.Get("Destination")); err == nil && isFilesPath(destinationURL.Path) {
		destination, isDestination = filesName(destinationURL.Path)
	}
	if !isDestination || destination == "." || name == "." || destination == name || strings.HasPrefix(destination, name+"/") {
		http.Error(w, r.Method+" takes a path of the files tree and another path that no directory of it holds.", http.StatusForbidden)
		return
	}
	storedTag, information, err := storedFileTag(files, name)
	if err != nil {
		fail(w, err)
		return
	}
	if storedTag == nil {
		fail(w, fs.ErrNotExist)
		return
	}
	if parent, err := files.Stat(path.Dir(destination)); err != nil || !parent.IsDir() {
		http.Error(w, "The destination's directory is missing.", http.StatusConflict)
		return
	}
	if !information.IsDir() && !meetsConditions(w, r, storedTag) {
		return
	}
	_, destinationError := files.Lstat(destination)
	isReplacement := destinationError == nil
	if isReplacement && r.Header.Get("Overwrite") == "F" {
		http.Error(w, "The destination exists and the request's Overwrite is F.", http.StatusPreconditionFailed)
		return
	}
	if isReplacement {
		if err := files.RemoveAll(destination); err != nil {
			fail(w, err)
			return
		}
	}
	if r.Method == "MOVE" {
		err = files.Rename(name, destination)
	} else {
		// A copy takes regular files and directories and leaves out every other type of file.
		err = fs.WalkDir(files.FS(), name, func(member string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			target := path.Join(destination, strings.TrimPrefix(strings.TrimPrefix(member, name), "/"))
			switch {
			case entry.IsDir():
				return files.Mkdir(target, 0o700)
			case entry.Type().IsRegular() && !isUpload(entry.Name()):
				file, err := files.Open(member)
				if err != nil {
					return err
				}
				defer file.Close()
				return storeFile(files, target, file)
			}
			return nil
		})
	}
	if err != nil {
		failFiles(w, err)
		return
	}
	if isReplacement {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
}
