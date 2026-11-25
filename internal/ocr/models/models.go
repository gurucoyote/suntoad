package models

// The OCR models.
//
// The weights are about 31 MB together. They do not belong in this repository
// (AGENTS.md: large binaries stay out), so they are fetched once into the
// profile and checked against the SHA-256 listed here: a download that arrives
// damaged is refused instead of producing nonsense text later.
//
// The character dictionary is not published as a file. It is a section of the
// model's own configuration, so it is downloaded as that configuration and cut
// out of it - and then checked like any other file.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"suntoad/profile"
)

// File is one file OCR needs: what it is called on disk, where it comes from,
// and what its bytes must hash to.
type File struct {
	Name string
	URL  string
	// SHA is the hex SHA-256 of the bytes as they are written to disk.
	SHA string
	// Size is the expected size, used only for the message before a download.
	Size int64
	// SourceSHA is the hash of the download before Extract runs, when the file
	// is cut out of another one.
	SourceSHA string
	// Extract cuts the file out of the download. Nil means the download is the
	// file.
	Extract func([]byte) ([]byte, error)
}

const (
	detURL = "https://huggingface.co/PaddlePaddle/PP-OCRv6_small_det_onnx/resolve/main/inference.onnx"
	recURL = "https://huggingface.co/PaddlePaddle/PP-OCRv6_small_rec_onnx/resolve/main/inference.onnx"
	ymlURL = "https://huggingface.co/PaddlePaddle/PP-OCRv6_small_rec_onnx/resolve/main/inference.yml"
)

// Files is the model set: detector, recogniser, dictionary. The order is the
// order of a download, smallest first so a broken connection shows early.
func Files() []File {
	return []File{
		{
			Name: "dict_small.txt",
			URL:  ymlURL,
			// The dictionary as cut from the configuration downloaded on
			// 2026-11-24. The hash is a regression check: the same
			// configuration has to give the same dictionary.
			SHA:       "bfec9a9b5ad8940f32f713676911d1bf952b0fa40830df03f59c552299b8393c",
			Size:      74948,
			SourceSHA: "ab078671bb49f06228eadccd34f1bb501e157f7a047095ffb943ba81512c77d1",
			Extract:   dictFromConfig,
		},
		{
			Name: "det_small.onnx",
			URL:  detURL,
			SHA:  "d73e0058b7a8086bbd57f3d10b8bcd4ff95363f67e06e2762b5e814fe9c9410e",
			Size: 9880512,
		},
		{
			Name: "rec_small.onnx",
			URL:  recURL,
			SHA:  "5435fd747c9e0efe15a96d0b378d5bd157e9492ed8fd80edf08f30d02fa24634",
			Size: 21159378,
		},
	}
}

// fontURL is Noto Sans SC, the face that carries Chinese, Japanese and Korean
// characters. It is not part of the OCR weights and not part of the program:
// 17.8 MB of typeface is a lot for the rare page that needs it, so it is fetched
// on demand - when a recognised character has no glyph in the embedded face
// (suntoad-dkj). The URL is a moving branch of google/fonts; the hash is what
// makes that safe, because a changed file is refused instead of used silently.
const fontURL = "https://github.com/google/fonts/raw/main/ofl/notosanssc/NotoSansSC%5Bwght%5D.ttf"

// Font is the face for scripts the embedded font does not cover. Everything
// about it is a File: same fetching, same checking, same folder.
func Font() File {
	return File{
		Name: "NotoSansSC.ttf",
		URL:  fontURL,
		SHA:  "a3041811a78c361b1de50f953c805e0244951c21c5bd412f7232ef0d899af0da",
		Size: 17772300,
	}
}

// EnsureFont returns the fallback face as bytes, fetching it first if it is not
// there. The file is cached in the model folder, so the download happens once in
// the life of a profile.
func EnsureFont(ctx context.Context, dir string, log func(string)) ([]byte, error) {
	f := Font()
	path := filepath.Join(dir, f.Name)
	if ok, _ := matches(path, f.SHA); ok {
		return os.ReadFile(path)
	}
	if log != nil {
		log(fmt.Sprintf("%s: a character has no glyph in the embedded font, fetching the fallback face", f.Name))
	}
	if err := fetch(ctx, dir, []File{f}, log); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// Dir is where the models live: the folder SUNTOAD_OCR_MODELS names, else ocr/
// in the profile's state home - the same root the cookies and the history use,
// so a test with its own state home also gets its own models.
func Dir() (string, error) {
	if dir := os.Getenv("SUNTOAD_OCR_MODELS"); dir != "" {
		return dir, nil
	}
	home, err := profile.StateHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "ocr"), nil
}

// MissingError names the files that are not there and what to do about it. A
// bare "no such file" leaves the reader without the one command that helps.
type MissingError struct {
	Dir   string
	Names []string
}

func (e *MissingError) Error() string {
	return fmt.Sprintf("OCR models missing in %s: %s - run `st -fetch-ocr-models` (or set SUNTOAD_OCR_MODELS to a folder that has them)",
		e.Dir, strings.Join(e.Names, ", "))
}

// Check reports whether every file is present where OCR expects it.
func Check(dir string) error {
	var missing []string
	for _, f := range Files() {
		if _, err := os.Stat(filepath.Join(dir, f.Name)); err != nil {
			missing = append(missing, f.Name)
		}
	}
	if len(missing) > 0 {
		return &MissingError{Dir: dir, Names: missing}
	}
	return nil
}

// Fetch downloads what is missing or damaged and checks every file it writes.
// A file that is already there with the right hash is left alone, so a second
// call costs nothing but reading.
func Fetch(ctx context.Context, dir string, log func(string)) error {
	return fetch(ctx, dir, Files(), log)
}

// fetch is Fetch with the file list as a parameter, so a test can point it at
// its own server instead of the model repository.
func fetch(ctx context.Context, dir string, files []File, log func(string)) error {
	if log == nil {
		log = func(string) {}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Minute}
	for _, f := range files {
		path := filepath.Join(dir, f.Name)
		if ok, err := matches(path, f.SHA); err != nil {
			return err
		} else if ok {
			log(f.Name + ": already there")
			continue
		}
		log(fmt.Sprintf("%s: fetching %.1f MB", f.Name, float64(f.Size)/(1<<20)))
		body, err := download(ctx, client, f.URL)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		if f.SourceSHA != "" {
			if got := hash(body); got != f.SourceSHA {
				return fmt.Errorf("%s: the download from %s hashes to %s, expected %s - not written",
					f.Name, f.URL, got, f.SourceSHA)
			}
		}
		data := body
		if f.Extract != nil {
			data, err = f.Extract(body)
			if err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
		}
		if got := hash(data); got != f.SHA {
			return fmt.Errorf("%s: hashes to %s, expected %s - not written", f.Name, got, f.SHA)
		}
		if err := writeFile(path, data); err != nil {
			return err
		}
		log(fmt.Sprintf("%s: %d bytes, checksum ok", f.Name, len(data)))
	}
	return nil
}

// download reads a whole answer into memory: the largest file is 21 MB, and a
// streamed write would leave a half file behind on a broken connection.
func download(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// writeFile writes through a temporary name, so an interrupted write never
// leaves a file that looks complete.
func writeFile(path string, data []byte) error {
	tmp := path + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func matches(path, want string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return hash(data) == want, nil
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// dictFromConfig cuts the character dictionary out of the model's
// configuration: the section "character_dict" is a list, one character per
// entry, and becomes one character per line.
//
// Entries are single quoted, a doubled quote inside would be an escape - none
// of them is used, and the one entry that is two quotes long really is two
// characters. Escapes of the form \uXXXX are decoded, because one entry is a
// full width space written that way.
func dictFromConfig(data []byte) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "character_dict:" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("the configuration has no character_dict section")
	}
	var out []string
	for _, line := range lines[start+1:] {
		if !strings.HasPrefix(line, "  - ") {
			break
		}
		out = append(out, unquoteEntry(line[4:]))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the character_dict section is empty")
	}
	return []byte(strings.Join(out, "\n") + "\n"), nil
}

var uEscape = regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)

func unquoteEntry(v string) string {
	if len(v) >= 2 && ((v[0] == '\'' && v[len(v)-1] == '\'') || (v[0] == '"' && v[len(v)-1] == '"')) {
		v = v[1 : len(v)-1]
	}
	return uEscape.ReplaceAllStringFunc(v, func(m string) string {
		var r rune
		for _, c := range m[2:] {
			r = r*16 + rune(strings.IndexRune("0123456789abcdef", c|0x20))
		}
		return string(r)
	})
}
