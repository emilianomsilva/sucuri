package backend

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"sucuri/worker/internal/protocol"
)

func computeHash(ctx context.Context, path, algorithm string) (map[string]any, error) {
	if algorithm == "" {
		algorithm = "sha256"
	}
	if path == "" {
		return map[string]any{"digest": "", "algorithm": algorithm, "bytes_read": int64(0)}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return map[string]any{"digest": "", "algorithm": algorithm, "bytes_read": int64(0)}, nil
	}
	defer f.Close()
	var w io.Writer
	var h interface {
		io.Writer
		Sum([]byte) []byte
	}
	switch strings.ToLower(algorithm) {
	case "md5":
		h = md5.New()
	case "sha1":
		h = sha1.New()
	default:
		algorithm = "sha256"
		h = sha256.New()
	}
	w = h
	buf := make([]byte, 128*1024)
	var total int64
	for {
		select {
		case <-ctx.Done():
			return nil, errf(protocol.ErrCancelled, "hash cancelled")
		default:
		}
		n, rerr := f.Read(buf)
		if n > 0 {
			_, _ = w.Write(buf[:n])
			total += int64(n)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, rerr
		}
	}
	sum := h.Sum(nil)
	return map[string]any{
		"digest":     hex.EncodeToString(sum),
		"algorithm":  algorithm,
		"bytes_read": total,
	}, nil
}

func (s *Server) dispatchHash(method string, p Params) (any, error) {
	switch method {
	case "hash.file":
		return computeHash(s.ctx, p.Str("path"), p.Str("algorithm"))
	default:
		return nil, unsupported(method)
	}
}

// ---------- archive ----------

func archiveExtForFormat(format string) string {
	switch strings.ToLower(format) {
	case "tar.gz", "tgz":
		return ".tar.gz"
	case "tar.xz", "txz":
		return ".tar.xz"
	case "tar.bz2", "tbz2":
		return ".tar.bz2"
	case "7z":
		return ".7z"
	case "tar":
		return ".tar"
	default:
		return ".zip"
	}
}

func archiveFormatOf(path, explicit string) string {
	if explicit != "" {
		return strings.ToLower(explicit)
	}
	lower := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		return "tar.gz"
	case strings.HasSuffix(lower, ".tar.xz") || strings.HasSuffix(lower, ".txz"):
		return "tar.xz"
	case strings.HasSuffix(lower, ".tar.bz2") || strings.HasSuffix(lower, ".tbz2"):
		return "tar.bz2"
	case strings.HasSuffix(lower, ".tar"):
		return "tar"
	case strings.HasSuffix(lower, ".7z"):
		return "7z"
	default:
		return "zip"
	}
}

func (s *Server) archiveCreate(p Params) (map[string]any, error) {
	archivePath := p.FirstStr("archive_path", "outPath")
	baseDir := p.FirstStr("dest_dir", "baseDir")
	format := p.Str("format")
	passphrase := p.Str("passphrase")
	srcs := p.Strings("srcs")
	if archivePath == "" {
		name := p.Str("name")
		if name == "" {
			name = "archive"
		}
		if !strings.Contains(name, ".") {
			name += archiveExtForFormat(format)
		}
		if baseDir == "" {
			return nil, invalidf("archive.create requires dest_dir or archive_path")
		}
		archivePath = filepath.Join(baseDir, name)
	}
	if format == "" {
		format = archiveFormatOf(archivePath, "")
	}
	if baseDir == "" {
		baseDir = filepath.Dir(archivePath)
	}
	if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
		return nil, err
	}

	members := srcs
	if len(members) == 0 {
		des, err := os.ReadDir(baseDir)
		if err != nil {
			return nil, err
		}
		for _, de := range des {
			members = append(members, filepath.Join(baseDir, de.Name()))
		}
	}
	// Determine member names relative to baseDir where possible. Selections
	// outside baseDir keep their top-level basename so directories remain
	// intact instead of being flattened into the archive root.
	relNameFor := func(root, path string) string {
		if rel, err := filepath.Rel(baseDir, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
		if rel, err := filepath.Rel(filepath.Dir(root), path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
		return filepath.Base(path)
	}
	relName := func(src string) string { return relNameFor(src, src) }

	switch format {
	case "zip":
		if passphrase != "" {
			return nil, invalidf("passphrase-protected zip requires external zip tool")
		}
		f, err := os.Create(archivePath)
		if err != nil {
			return nil, err
		}
		zw := zip.NewWriter(f)
		addErr := error(nil)
		for _, src := range members {
			fi, err := os.Lstat(src)
			if err != nil {
				addErr = err
				break
			}
			if fi.IsDir() {
				err = filepath.WalkDir(src, func(path string, d os.DirEntry, e error) error {
					if e != nil {
						return e
					}
					if d.IsDir() {
						if path == src {
							return nil
						}
						// Ensure directory entries exist in zip.
						_, e = zw.Create(relName(path) + "/")
						return e
					}
					return addZipFile(zw, path, relNameFor(src, path))
				})
			} else {
				err = addZipFile(zw, src, relName(src))
			}
			if err != nil {
				addErr = err
				break
			}
		}
		if cerr := zw.Close(); addErr == nil {
			addErr = cerr
		}
		if cerr := f.Close(); addErr == nil {
			addErr = cerr
		}
		if addErr != nil {
			_ = os.Remove(archivePath)
			return nil, addErr
		}
	case "tar", "tar.gz":
		f, err := os.Create(archivePath)
		if err != nil {
			return nil, err
		}
		var w io.Writer = f
		var gz *gzip.Writer
		if format == "tar.gz" {
			gz = gzip.NewWriter(f)
			w = gz
		}
		tw := tar.NewWriter(w)
		addErr := error(nil)
		for _, src := range members {
			fi, err := os.Lstat(src)
			if err != nil {
				addErr = err
				break
			}
			if fi.IsDir() {
				addErr = filepath.WalkDir(src, func(path string, d os.DirEntry, e error) error {
					if e != nil {
						return e
					}
					return addTarPath(tw, path, relNameFor(src, path))
				})
			} else {
				addErr = addTarPath(tw, src, relName(src))
			}
			if addErr != nil {
				break
			}
		}
		if err := tw.Close(); addErr == nil {
			addErr = err
		}
		if gz != nil {
			if err := gz.Close(); addErr == nil {
				addErr = err
			}
		}
		if err := f.Close(); addErr == nil {
			addErr = err
		}
		if addErr != nil {
			_ = os.Remove(archivePath)
			return nil, addErr
		}
	default:
		// Delegate tar.xz/tar.bz2/7z/passphrase formats to system tools.
		var cmd *exec.Cmd
		args := []string{}
		joinedMembers := make([]string, 0, len(members))
		for _, src := range members {
			joinedMembers = append(joinedMembers, relName(src))
		}
		switch format {
		case "tar.xz", "tar.bz2", "tar":
			flag := "-cf"
			if format == "tar.xz" {
				flag = "-cJf"
			} else if format == "tar.bz2" {
				flag = "-cjf"
			}
			args = append(args, flag, archivePath, "-C", baseDir)
			args = append(args, joinedMembers...)
			cmd = exec.CommandContext(s.ctx, "tar", args...)
		case "7z":
			args = append(args, "a", "-y")
			if passphrase != "" {
				args = append(args, "-p"+passphrase)
			}
			args = append(args, archivePath)
			for _, src := range members {
				args = append(args, src)
			}
			cmd = exec.CommandContext(s.ctx, "7z", args...)
		default:
			return nil, invalidf("unsupported archive format %q", format)
		}
		cmd.Dir = baseDir
		prepareCmd(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, errf(protocol.ErrIOError, "archive create failed: %s", strings.TrimSpace(string(out)))
		}
	}
	return map[string]any{"path": archivePath, "ok": true}, nil
}

func addZipFile(zw *zip.Writer, src, name string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	hdr, err := zip.FileInfoHeader(fi)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(name)
	hdr.Method = zip.Deflate
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

func addTarPath(tw *tar.Writer, src, name string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		hdr := &tar.Header{Name: filepath.ToSlash(name), Typeflag: tar.TypeSymlink, Linkname: target, Mode: 0o777}
		return tw.WriteHeader(hdr)
	}
	if fi.IsDir() {
		hdr := &tar.Header{Name: filepath.ToSlash(name) + "/", Mode: int64(fi.Mode().Perm()), Typeflag: tar.TypeDir, ModTime: fi.ModTime()}
		return tw.WriteHeader(hdr)
	}
	hdr, err := tar.FileInfoHeader(fi, "")
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(name)
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(tw, f)
	return err
}

func safeExtractPath(dest, name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errf(protocol.ErrInvalidPath, "unsafe archive entry %q", name)
	}
	target := filepath.Join(dest, clean)
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errf(protocol.ErrInvalidPath, "unsafe archive entry %q", name)
	}
	return target, nil
}

func (s *Server) archiveList(p Params) (map[string]any, error) {
	path := p.FirstStr("path", "archive", "archive_path")
	if path == "" {
		return nil, invalidf("archive path is required")
	}
	format := archiveFormatOf(path, "")
	if format == "zip" {
		zr, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		entries := make([]map[string]any, 0, len(zr.File))
		for _, f := range zr.File {
			entries = append(entries, map[string]any{
				"name": f.Name, "size": int64(f.UncompressedSize64),
				"isDir": strings.HasSuffix(f.Name, "/") || f.FileInfo().IsDir(),
			})
		}
		return map[string]any{"entries": entries}, nil
	}
	if format == "tar" || format == "tar.gz" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		var r io.Reader = f
		if format == "tar.gz" {
			gz, err := gzip.NewReader(f)
			if err != nil {
				return nil, err
			}
			defer gz.Close()
			r = gz
		}
		tr := tar.NewReader(r)
		entries := []map[string]any{}
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			entries = append(entries, map[string]any{
				"name": hdr.Name, "size": hdr.Size,
				"isDir": hdr.Typeflag == tar.TypeDir || strings.HasSuffix(hdr.Name, "/"),
			})
		}
		return map[string]any{"entries": entries}, nil
	}
	var out []byte
	var err error
	if format == "tar.xz" || format == "tar.bz2" {
		cmd := exec.CommandContext(s.ctx, "tar", "-tf", path)
		prepareCmd(cmd)
		out, err = cmd.Output()
	} else {
		cmd := exec.CommandContext(s.ctx, "7z", "l", "-slt", path)
		prepareCmd(cmd)
		out, err = cmd.Output()
	}
	if err != nil {
		return nil, errf(protocol.ErrIOError, "cannot list archive")
	}
	entries := []map[string]any{}
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			entries = append(entries, map[string]any{"name": name, "size": int64(0), "isDir": strings.HasSuffix(name, "/")})
		}
	}
	return map[string]any{"entries": entries}, nil
}

func (s *Server) archiveExtract(p Params) (map[string]any, error) {
	archivePath := p.FirstStr("archive", "archive_path", "archivePath")
	dest := p.FirstStr("dest_dir", "destDir")
	if archivePath == "" || dest == "" {
		return nil, invalidf("archive.extract requires archive and dest_dir")
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	format := archiveFormatOf(archivePath, "")
	switch format {
	case "zip":
		zr, err := zip.OpenReader(archivePath)
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		for _, f := range zr.File {
			target, err := safeExtractPath(dest, f.Name)
			if err != nil {
				return nil, err
			}
			if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
				if err := os.MkdirAll(target, 0o755); err != nil {
					return nil, err
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			mode := f.Mode().Perm()
			if mode == 0 {
				mode = 0o644
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				_ = rc.Close()
				return nil, err
			}
			_, err = io.Copy(out, rc)
			_ = rc.Close()
			cerr := out.Close()
			if err != nil {
				return nil, err
			}
			if cerr != nil {
				return nil, cerr
			}
		}
	case "tar", "tar.gz":
		f, err := os.Open(archivePath)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		var r io.Reader = f
		if format == "tar.gz" {
			gz, err := gzip.NewReader(f)
			if err != nil {
				return nil, err
			}
			defer gz.Close()
			r = gz
		}
		tr := tar.NewReader(r)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			target, err := safeExtractPath(dest, hdr.Name)
			if err != nil {
				return nil, err
			}
			switch hdr.Typeflag {
			case tar.TypeDir:
				if err := os.MkdirAll(target, hdr.FileInfo().Mode().Perm()); err != nil {
					return nil, err
				}
			case tar.TypeReg, tar.TypeRegA:
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return nil, err
				}
				mode := hdr.FileInfo().Mode().Perm()
				if mode == 0 {
					mode = 0o644
				}
				out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
				if err != nil {
					return nil, err
				}
				_, copyErr := io.Copy(out, tr)
				closeErr := out.Close()
				if copyErr != nil {
					return nil, copyErr
				}
				if closeErr != nil {
					return nil, closeErr
				}
			case tar.TypeSymlink:
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return nil, err
				}
				_ = os.Remove(target)
				if err := os.Symlink(hdr.Linkname, target); err != nil {
					return nil, err
				}
			}
		}
	default:
		var cmd *exec.Cmd
		switch format {
		case "tar.xz", "tar.bz2":
			cmd = exec.CommandContext(s.ctx, "tar", "-xf", archivePath, "-C", dest)
		case "7z":
			cmd = exec.CommandContext(s.ctx, "7z", "x", "-y", "-o"+dest, archivePath)
		default:
			return nil, invalidf("unsupported archive format %q", format)
		}
		prepareCmd(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, errf(protocol.ErrIOError, "archive extract failed: %s", strings.TrimSpace(string(out)))
		}
	}
	return map[string]any{"path": dest, "ok": true}, nil
}

func (s *Server) dispatchArchive(method string, p Params) (any, error) {
	switch method {
	case "archive.list":
		return s.archiveList(p)
	case "archive.create":
		return s.archiveCreate(p)
	case "archive.extract":
		return s.archiveExtract(p)
	default:
		return nil, unsupported(method)
	}
}
