package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type FileMeta struct {
	SHA   string `json:"sha256"`
	Bytes uint64 `json:"bytes"`
}
type PackageMeta struct {
	SHA   string              `json:"sha256"`
	Bytes int64               `json:"bytes"`
	Files map[string]FileMeta `json:"files"`
}
type sourceFile struct {
	archive string
	entry   *zip.File
	meta    FileMeta
	name    string
}

func safeName(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	clean := path.Clean(name)
	if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." || path.IsAbs(clean) || strings.Contains(clean, ":") || strings.ContainsRune(clean, 0) {
		return "", errors.New("caminho inseguro no pacote")
	}
	if clean != name || strings.ContainsAny(name, "<>\"|?*") {
		return "", errors.New("caminho ambíguo no pacote")
	}
	for _, s := range strings.Split(clean, "/") {
		stem := strings.ToUpper(strings.TrimRight(strings.SplitN(s, ".", 2)[0], " "))
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" ||
			((strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && len([]rune(stem)) == 4 && strings.ContainsRune("123456789¹²³", []rune(stem)[3])) {
			return "", errors.New("nome reservado pelo Windows")
		}
		if strings.TrimRight(s, ". ") != s {
			return "", errors.New("nome ambíguo no pacote")
		}
	}
	return clean, nil
}
func planFiles(id string) ([]sourceFile, []fs.File, error) {
	b, e := bundled.ReadFile("packages/catalog.json")
	if e != nil {
		return nil, nil, e
	}
	catalog := map[string]PackageMeta{}
	if e = json.Unmarshal(b, &catalog); e != nil {
		return nil, nil, e
	}
	if id != runtimeID {
		return nil, nil, errors.New("Build não autorizada.")
	}
	packs := []string{"dependencies"}
	files := map[string]sourceFile{}
	handles := []fs.File{}
	fail := func(e error) ([]sourceFile, []fs.File, error) {
		for _, f := range handles {
			f.Close()
		}
		return nil, nil, e
	}
	for _, key := range packs {
		f, e := bundled.Open("packages/" + key + ".zip")
		if e != nil {
			return fail(e)
		}
		handles = append(handles, f)
		info, e := f.Stat()
		if e != nil {
			return fail(e)
		}
		h := sha256.New()
		if _, e = io.Copy(h, f); e != nil {
			return fail(e)
		}
		if hex.EncodeToString(h.Sum(nil)) != catalog[key].SHA || info.Size() != catalog[key].Bytes {
			return fail(fmt.Errorf("o pacote %s não passou no SHA-256; obtenha novamente este executável", key))
		}
		ra, ok := f.(io.ReaderAt)
		if !ok {
			return fail(errors.New("pacote não pode ser lido aleatoriamente"))
		}
		z, e := zip.NewReader(ra, info.Size())
		if e != nil {
			return fail(e)
		}
		for _, entry := range z.File {
			if entry.FileInfo().IsDir() {
				continue
			}
			name, e := safeName(entry.Name)
			if e != nil {
				return fail(e)
			}
			if entry.Mode()&os.ModeSymlink != 0 || entry.UncompressedSize64 > 1<<30 {
				return fail(errors.New("entrada inválida no pacote"))
			}
			meta, ok := catalog[key].Files[name]
			if !ok || meta.Bytes != entry.UncompressedSize64 {
				return fail(errors.New("catálogo e pacote divergentes"))
			}
			files[name] = sourceFile{key, entry, meta, name}
		}
	}
	result := make([]sourceFile, 0, len(files))
	for _, v := range files {
		result = append(result, v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].name < result[j].name })
	return result, handles, nil
}
func noLinks(root, target string) error {
	rel, e := filepath.Rel(root, target)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("caminho fora da instalação")
	}
	p := root
	for _, part := range append([]string{""}, strings.Split(rel, string(os.PathSeparator))...) {
		p = filepath.Join(p, part)
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("link não permitido na pasta de componentes: %s", p)
		}
	}
	return nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
		return r.r.Read(b)
	}
}
func installOne(ctx context.Context, root, backup string, s sourceFile, repair bool) (bool, error) {
	target := filepath.Join(root, filepath.FromSlash(s.name))
	if e := noLinks(root, target); e != nil {
		return false, e
	}
	if e := ctx.Err(); e != nil {
		return false, e
	}
	existing, e := os.Stat(target)
	if e == nil && !existing.IsDir() && uint64(existing.Size()) == s.meta.Bytes {
		hash, er := fileSHA(target)
		if er == nil && hash == s.meta.SHA {
			return false, nil
		}
	}
	newArtwork := s.name == "lucky.ico" && os.IsNotExist(e)
	if !repair && !newArtwork {
		return false, fmt.Errorf("Componente ausente ou alterado: %s. Use Reparar instalação.", s.name)
	}
	if e := os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		return false, e
	}
	src, e := s.entry.Open()
	if e != nil {
		return false, e
	}
	defer src.Close()
	tmp, e := os.CreateTemp(filepath.Dir(target), ".install-*")
	if e != nil {
		return false, e
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	_, e = io.Copy(io.MultiWriter(tmp, hash), contextReader{ctx, src})
	if e != nil {
		tmp.Close()
		return false, e
	}
	if e = tmp.Sync(); e != nil {
		tmp.Close()
		return false, e
	}
	if e = tmp.Close(); e != nil {
		return false, e
	}
	if hex.EncodeToString(hash.Sum(nil)) != s.meta.SHA {
		return false, fmt.Errorf("Integridade inválida: %s", s.name)
	}
	if existing != nil {
		if existing.IsDir() {
			return false, fmt.Errorf("Há uma pasta no lugar de %s", s.name)
		}
		bp := filepath.Join(backup, filepath.FromSlash(s.name))
		if e = os.MkdirAll(filepath.Dir(bp), 0700); e != nil {
			return false, e
		}
		if e = copyFile(target, bp); e != nil {
			return false, e
		}
	}
	if e = replaceFile(tmp.Name(), target); e != nil {
		return false, fmt.Errorf("Não foi possível substituir %s (arquivo em uso ou bloqueado): %w", s.name, e)
	}
	return true, nil
}
func copyFile(src, dst string) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
		return e
	}
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	if e != nil {
		out.Close()
		os.Remove(dst)
		return e
	}
	if e = out.Sync(); e != nil {
		out.Close()
		return e
	}
	return out.Close()
}
func (a *App) components(ctx context.Context, id string, repair bool) error {
	files, handles, e := planFiles(id)
	if e != nil {
		return e
	}
	defer func() {
		for _, h := range handles {
			h.Close()
		}
	}()
	root := a.runtimeDir(id)
	backup := filepath.Join(a.data, "backups", time.Now().Format("20060102-150405.000000000"), id)
	restored := 0
	for i, s := range files {
		changed, e := installOne(ctx, root, backup, s, repair)
		if e != nil {
			return e
		}
		if changed {
			restored++
			a.log("info", "Preparado: "+s.name)
		}
		a.progress(int64(i+1), int64(len(files)), "Conferindo "+s.name)
	}
	a.log("success", fmt.Sprintf("%d componentes conferidos; %d preparados ou reparados. Saves preservados.", len(files), restored))
	a.mu.Lock()
	v := a.p.Installed[id]
	v.Version = runtimeVersions[id]
	v.Verified = true
	v.Time = time.Now().Unix()
	a.p.Installed[id] = v
	e = a.saveLocked()
	a.mu.Unlock()
	return e
}
