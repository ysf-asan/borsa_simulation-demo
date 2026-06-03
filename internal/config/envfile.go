package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LoadLocalEnvFiles borsa.env ve .env dosyalarını okur.
// Önce çalışma dizininde, yoksa üst dizinlerde (go.mod veya borsa.env olana kadar) arar;
// böylece "go run ./cmd/server" proje kökünden veya "cd cmd/server && go run ." ile de çalışır.
// Sistem ortamında zaten tanımlı (boş olmayan) anahtarların üzerine yazılmaz.
func LoadLocalEnvFiles() {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	modRoot := findGoModDir(wd)
	dirs := []string{wd, modRoot}
	seenPath := map[string]struct{}{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, name := range []string{"borsa.env", ".env"} {
			path := filepath.Join(dir, name)
			if _, dup := seenPath[path]; dup {
				continue
			}
			if _, err := os.Stat(path); err != nil {
				continue
			}
			seenPath[path] = struct{}{}
			if err := loadEnvFile(path); err != nil {
				fmt.Printf("⚠️  %s okunamadı: %v\n", path, err)
				continue
			}
			fmt.Printf("📝 Ortam değişkenleri yüklendi: %s\n", path)
		}
	}
}

func findGoModDir(start string) string {
	for d := start; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return start
		}
	}
}

func loadEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.IndexByte(line, '=')
		if i <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key == "" {
			continue
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return nil
}
