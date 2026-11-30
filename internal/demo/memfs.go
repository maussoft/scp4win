package demo

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
)

var (
	errIsFolder  = errors.New("is a folder")
	errNotFolder = errors.New("not a folder")
	errNotEmpty  = errors.New("folder is not empty")
)

// memFS is the demo server's file system: a tree in memory, served over SFTP
// with the rename rules of OpenSSH (a plain rename never replaces its target,
// a posix rename does). A sample file has a size but no content: it reads as
// zeros. Paths are absolute server paths.
type memFS struct {
	mu   sync.Mutex
	root *node
}

type node struct {
	fs    *memFS
	name  string
	mtime time.Time
	kids  map[string]*node // of a folder; nil for a file
	size  int64
	data  []byte // content written so far; the rest up to size is zeros
}

func newMemFS() *memFS {
	m := &memFS{}
	m.root = m.newFolder("/")
	return m
}

func (m *memFS) newFolder(name string) *node {
	return &node{fs: m, name: name, mtime: time.Now(), kids: map[string]*node{}}
}

func (n *node) isDir() bool { return n.kids != nil }

// find returns the node at a path. The caller holds mu.
func (m *memFS) find(p string) (*node, error) {
	n := m.root
	for _, part := range strings.Split(path.Clean("/"+p), "/") {
		if part == "" {
			continue
		}
		if n = n.kids[part]; n == nil {
			return nil, os.ErrNotExist
		}
	}
	return n, nil
}

// parent returns the folder a path is in and the path's name there. The
// caller holds mu.
func (m *memFS) parent(p string) (*node, string, error) {
	p = path.Clean("/" + p)
	if p == "/" {
		return nil, "", os.ErrInvalid
	}
	dir, err := m.find(path.Dir(p))
	if err != nil {
		return nil, "", err
	}
	if !dir.isDir() {
		return nil, "", errNotFolder
	}
	return dir, path.Base(p), nil
}

// add puts a sample file in the tree and creates the folders it is in. A
// folder gets the modification time of its newest file.
func (m *memFS) add(p string, size int64, data []byte, mtime time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	parts := strings.Split(strings.Trim(path.Clean("/"+p), "/"), "/")
	dir := m.root
	for _, part := range parts[:len(parts)-1] {
		next := dir.kids[part]
		if next == nil {
			next = m.newFolder(part)
			next.mtime = mtime
			dir.kids[part] = next
		}
		if mtime.After(next.mtime) {
			next.mtime = mtime
		}
		dir = next
	}
	name := parts[len(parts)-1]
	dir.kids[name] = &node{fs: m, name: name, mtime: mtime, size: max(size, int64(len(data))), data: data}
}

// copy copies a file on the server, like the copy-data extension that the
// SFTP server of this package does not have. The target must not exist.
func (m *memFS) copy(_ context.Context, from, to string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, err := m.find(from)
	if err != nil {
		return err
	}
	if src.isDir() {
		return errIsFolder
	}
	dir, name, err := m.parent(to)
	if err != nil {
		return err
	}
	if dir.kids[name] != nil {
		return os.ErrExist
	}
	dir.kids[name] = &node{fs: m, name: name, mtime: time.Now(), size: src.size, data: slices.Clone(src.data)}
	return nil
}

func (m *memFS) rename(from, to string, replace bool) error {
	from, to = path.Clean("/"+from), path.Clean("/"+to)
	fromDir, fromName, err := m.parent(from)
	if err != nil {
		return err
	}
	n := fromDir.kids[fromName]
	if n == nil {
		return os.ErrNotExist
	}
	if from == to {
		return nil
	}
	if strings.HasPrefix(to, from+"/") {
		return os.ErrInvalid
	}
	toDir, toName, err := m.parent(to)
	if err != nil {
		return err
	}
	if old := toDir.kids[toName]; old != nil && (!replace || old.isDir() || n.isDir()) {
		return os.ErrExist
	}
	delete(fromDir.kids, fromName)
	n.name = toName
	toDir.kids[toName] = n
	return nil
}

// --- sftp.Handlers ---

func (m *memFS) handlers() sftp.Handlers {
	return sftp.Handlers{FileGet: m, FilePut: m, FileCmd: m, FileList: m}
}

func (m *memFS) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, err := m.find(r.Filepath)
	if err != nil {
		return nil, err
	}
	if n.isDir() {
		return nil, errIsFolder
	}
	return n, nil
}

func (m *memFS) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	flags := r.Pflags()
	dir, name, err := m.parent(r.Filepath)
	if err != nil {
		return nil, err
	}
	n := dir.kids[name]
	switch {
	case n == nil && !flags.Creat:
		return nil, os.ErrNotExist
	case n == nil:
		n = &node{fs: m, name: name, mtime: time.Now()}
		dir.kids[name] = n
	case flags.Creat && flags.Excl:
		return nil, os.ErrExist
	case n.isDir():
		return nil, errIsFolder
	case flags.Trunc:
		n.truncate(0)
	}
	return n, nil
}

func (m *memFS) Filecmd(r *sftp.Request) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch r.Method {
	case "Setstat":
		n, err := m.find(r.Filepath)
		if err != nil {
			return err
		}
		if r.AttrFlags().Size && !n.isDir() {
			n.truncate(int64(r.Attributes().Size))
		}
		if r.AttrFlags().Acmodtime {
			n.mtime = time.Unix(int64(r.Attributes().Mtime), 0)
		}
		return nil
	case "Rename":
		return m.rename(r.Filepath, r.Target, false)
	case "Mkdir":
		dir, name, err := m.parent(r.Filepath)
		if err != nil {
			return err
		}
		if dir.kids[name] != nil {
			return os.ErrExist
		}
		dir.kids[name] = m.newFolder(name)
		return nil
	case "Rmdir", "Remove":
		dir, name, err := m.parent(r.Filepath)
		if err != nil {
			return err
		}
		n := dir.kids[name]
		switch {
		case n == nil:
			return os.ErrNotExist
		case n.isDir() && r.Method == "Remove":
			return errIsFolder
		case !n.isDir() && r.Method == "Rmdir":
			return errNotFolder
		case len(n.kids) > 0:
			return errNotEmpty
		}
		delete(dir.kids, name)
		return nil
	}
	return sftp.ErrSSHFxOpUnsupported
}

func (m *memFS) PosixRename(r *sftp.Request) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rename(r.Filepath, r.Target, true)
}

func (m *memFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, err := m.find(r.Filepath)
	if err != nil {
		return nil, err
	}
	switch r.Method {
	case "List":
		if !n.isDir() {
			return nil, errNotFolder
		}
		list := make(listing, 0, len(n.kids))
		for _, k := range n.kids {
			list = append(list, k.info())
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
		return list, nil
	case "Stat":
		return listing{n.info()}, nil
	}
	return nil, sftp.ErrSSHFxOpUnsupported
}

func (m *memFS) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, err := m.find(r.Filepath)
	if err != nil {
		return nil, err
	}
	return listing{n.info()}, nil
}

// --- file content ---

func (n *node) ReadAt(b []byte, off int64) (int, error) {
	n.fs.mu.Lock()
	defer n.fs.mu.Unlock()
	if off < 0 {
		return 0, os.ErrInvalid
	}
	if off >= n.size {
		return 0, io.EOF
	}
	count := int(min(int64(len(b)), n.size-off))
	clear(b[:count])
	if off < int64(len(n.data)) {
		copy(b[:count], n.data[off:])
	}
	if count < len(b) {
		return count, io.EOF
	}
	return count, nil
}

func (n *node) WriteAt(b []byte, off int64) (int, error) {
	n.fs.mu.Lock()
	defer n.fs.mu.Unlock()
	if off < 0 {
		return 0, os.ErrInvalid
	}
	end := off + int64(len(b))
	if grow := end - int64(len(n.data)); grow > 0 {
		n.data = append(n.data, make([]byte, grow)...)
	}
	copy(n.data[off:], b)
	n.size = max(n.size, end)
	n.mtime = time.Now()
	return len(b), nil
}

// truncate sets the size of a file. The caller holds mu.
func (n *node) truncate(size int64) {
	n.size = size
	if size < int64(len(n.data)) {
		n.data = slices.Clone(n.data[:size])
	}
	n.mtime = time.Now()
}

// info is a snapshot of a node. The caller holds mu.
func (n *node) info() info {
	return info{name: n.name, size: n.size, mtime: n.mtime, dir: n.isDir()}
}

type info struct {
	name  string
	size  int64
	mtime time.Time
	dir   bool
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) ModTime() time.Time { return i.mtime }
func (i info) IsDir() bool        { return i.dir }
func (i info) Sys() any           { return nil }
func (i info) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o755
	}
	return 0o644
}

type listing []os.FileInfo

func (l listing) ListAt(out []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(out, l[offset:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}
