// Package demo is the sample cloud behind the -demo flag, made for taking
// screenshots: an SSH server in this process that serves made-up folders and
// files from memory, with sample connections and their transfer lists in a
// temporary settings folder. The user's own settings, known_hosts and servers
// are not touched.
package demo

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"time"

	"github.com/mevdschee/scp4win/internal/config"
	"github.com/mevdschee/scp4win/internal/remote"
	"github.com/mevdschee/scp4win/internal/transferlog"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Demo is a running sample cloud.
type Demo struct {
	Dir    string         // temporary settings folder
	Config *config.Config // the sample connections

	ln         net.Listener
	fs         *memFS
	keyFile    string
	knownHosts string
}

// Start starts the server on a free local port and fills the temporary
// settings folder. Close removes it again.
func Start() (d *Demo, err error) {
	dir, err := os.MkdirTemp("", "scp4win-demo-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()

	hostKey, _, err := newKey()
	if err != nil {
		return nil, err
	}
	clientKey, clientPEM, err := newKey()
	if err != nil {
		return nil, err
	}
	// Only this process can log in: the key never leaves the settings folder.
	sshCfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), clientKey.PublicKey().Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	sshCfg.AddHostKey(hostKey)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			ln.Close()
		}
	}()

	d = &Demo{
		Dir:        dir,
		Config:     &config.Config{LastProfile: connections[0].profile.ID},
		ln:         ln,
		fs:         newMemFS(),
		keyFile:    filepath.Join(dir, "id_ed25519"),
		knownHosts: filepath.Join(dir, "known_hosts"),
	}
	if err := os.WriteFile(d.keyFile, clientPEM, 0o600); err != nil {
		return nil, err
	}
	// The server is known already, so connecting does not ask to trust it.
	line := knownhosts.Line([]string{knownhosts.Normalize(ln.Addr().String())}, hostKey.PublicKey())
	if err := os.WriteFile(d.knownHosts, []byte(line+"\n"), 0o600); err != nil {
		return nil, err
	}
	now := time.Now()
	for _, c := range connections {
		d.Config.Profiles = append(d.Config.Profiles, c.profile)
		if err := d.seed(c, now); err != nil {
			return nil, err
		}
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go d.serve(conn, sshCfg)
		}
	}()
	return d, nil
}

// Close stops the server and removes the temporary settings folder.
func (d *Demo) Close() {
	d.ln.Close()
	os.RemoveAll(d.Dir)
}

// RemoteConfig is how a connection reaches the sample cloud: whatever server
// it names, it gets its remote folder on the server in this process.
func (d *Demo) RemoteConfig(p config.Profile) remote.Config {
	addr := d.ln.Addr().(*net.TCPAddr)
	return remote.Config{
		Host:           addr.IP.String(),
		Port:           addr.Port,
		User:           p.User,
		Root:           p.Root,
		Auth:           remote.AuthKeyFile,
		KeyFile:        d.keyFile,
		KnownHostsFile: d.knownHosts,
		CopyData:       d.fs.copy,
	}
}

// seed puts the files of a sample connection on the server and writes the
// transfer list that gives them their status.
func (d *Demo) seed(c connection, now time.Time) error {
	var entries []transferlog.Entry
	for _, s := range c.files {
		clock, err := time.Parse("15:04", s.at)
		if err != nil {
			return err
		}
		y, m, day := now.AddDate(0, 0, -s.days).Date()
		mtime := time.Date(y, m, day, clock.Hour(), clock.Minute(), 0, 0, now.Location())
		size := s.size
		if s.text != "" {
			size = int64(len(s.text))
		}
		d.fs.add(path.Join(c.profile.Root, s.path), size, []byte(s.text), mtime)

		hash := sha256.Sum256([]byte(s.path))
		e := transferlog.Entry{RemotePath: s.path, Size: size, Hash: hex.EncodeToString(hash[:]), Result: transferlog.Done}
		switch s.status {
		case untouched:
			continue
		case uploaded:
			e.Direction, e.Time, e.Mtime = transferlog.Upload, mtime.Add(2*time.Second), mtime.Unix()
			e.LocalPath = `C:\Users\Alice\Documents\` + path.Base(s.path)
		case downloaded:
			e.Direction, e.Time, e.Mtime = transferlog.Download, mtime.Add(3*time.Hour), mtime.Unix()
			e.LocalPath = `C:\Users\Alice\Downloads\` + path.Base(s.path)
		case changed:
			// The version that was downloaded is older than the one on the server.
			old := mtime.AddDate(0, 0, -3)
			e.Direction, e.Time, e.Mtime = transferlog.Download, old.Add(3*time.Hour), old.Unix()
			e.LocalPath = `C:\Users\Alice\Downloads\` + path.Base(s.path)
		}
		if e.Time.After(now) {
			e.Time = now
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Time.Before(entries[j].Time) })

	log, err := transferlog.Open(c.profile.TransferLogFile(d.Dir))
	if err != nil {
		return err
	}
	defer log.Close()
	for _, e := range entries {
		if err := log.Add(e); err != nil {
			return err
		}
	}
	return nil
}

// newKey generates an ed25519 key and returns it as signer and as PEM.
func newKey() (ssh.Signer, []byte, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, nil, err
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return nil, nil, err
	}
	return signer, pem.EncodeToMemory(block), nil
}

// serve handles one SSH connection: it only offers the SFTP subsystem.
func (d *Demo) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	sc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		conn.Close()
		return
	}
	defer sc.Close()
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			nc.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}
		ch, chReqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range chReqs {
				ok := req.Type == "subsystem" && len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp"
				req.Reply(ok, nil)
				if ok {
					go func() {
						defer ch.Close()
						sftp.NewRequestServer(ch, d.fs.handlers()).Serve()
					}()
				}
			}
		}()
	}
}
