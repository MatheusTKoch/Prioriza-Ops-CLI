package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"prioriza-ops-cli/internal/winops"
)

const (
	FileName       = "config.yaml"
	DataDirName    = "PriorizaOps"
	DefaultLogsDir = "prioriza_ops_log"
)

// defaultTabPasswordHash is the bcrypt hash of the Utilitários tab password.
// The plaintext password is not stored in source.
const defaultTabPasswordHash = "$2a$10$MLqFcUU8iQjNe9S7XVqIou8E9Id31F/J35dMNKpU0IjOFvSe5IvEa"

var (
	userDataDirMu       sync.Mutex
	userDataDirOverride string
)

type Config struct {
	TabPasswordHash string   `yaml:"tab_password_hash"`
	Postgres        Postgres `yaml:"postgres"`
	Firebird        Firebird `yaml:"firebird"`
	OpenSSL         string   `yaml:"openssl"`
	PriorizaExeDir  string   `yaml:"prioriza_exe_dir"`
	SQLBackupDir    string   `yaml:"sql_backup_dir"`
	MonitorService  string   `yaml:"monitor_service"`
	Integrators     []string `yaml:"integrators"`
	LogsDir         string   `yaml:"logs_dir"`
}

type Postgres struct {
	Bin       string `yaml:"bin"`
	Data      string `yaml:"data"`
	Service   string `yaml:"service"`
	Host      string `yaml:"host"`
	Port      int    `yaml:"port"`
	User      string `yaml:"user"`
	Password  string `yaml:"password"`
	BackupDB  string `yaml:"backup_db"`
	RestoreDB string `yaml:"restore_db"`
}

type Firebird struct {
	Bin      string `yaml:"bin"`
	DataDir  string `yaml:"data_dir"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Database string `yaml:"database"`
}

// Default returns the decided foundation defaults.
func Default() Config {
	return Config{
		TabPasswordHash: defaultTabPasswordHash,
		Postgres: Postgres{
			Bin:       `C:\Program Files\PostgreSQL\17\bin`,
			Data:      `C:\Program Files\PostgreSQL\17\data`,
			Service:   "postgresql-x64-17",
			Host:      "localhost",
			Port:      5432,
			User:      "postgres",
			Password:  "masterkey",
			BackupDB:  "prioriza",
			RestoreDB: "correcao",
		},
		Firebird: Firebird{
			Bin:      `C:\Program Files\Firebird\Firebird_3_0`,
			DataDir:  `C:\Prioriza\dados`,
			User:     "SYSDBA",
			Password: "masterkey",
			Database: "loja_.FDB",
		},
		OpenSSL:        `C:\OpenSSL\SSL\openssl.exe`,
		PriorizaExeDir: `C:\Prioriza\exe`,
		SQLBackupDir:   `C:\GEN\Backup`,
		MonitorService: "prioriza_monitor_apps",
		Integrators:    []string{},
		LogsDir:        DefaultLogsDir,
	}
}

// SetUserDataDirOverride injects the PriorizaOps data folder.
// Tests must pass a temp dir and restore with "".
func SetUserDataDirOverride(dir string) {
	userDataDirMu.Lock()
	defer userDataDirMu.Unlock()
	userDataDirOverride = dir
}

// UserDataDir returns the PriorizaOps user data folder.
// Windows: %APPDATA%\PriorizaOps
// Linux: ~/.config/PriorizaOps
func UserDataDir() (string, error) {
	userDataDirMu.Lock()
	override := userDataDirOverride
	userDataDirMu.Unlock()
	if override != "" {
		return override, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return userDataDirFor(runtime.GOOS, os.Getenv("APPDATA"), home)
}

func userDataDirFor(goos, appData, home string) (string, error) {
	if goos == "windows" {
		if appData == "" {
			return "", fmt.Errorf("APPDATA não está definido")
		}
		return filepath.Join(appData, DataDirName), nil
	}
	if home == "" {
		return "", fmt.Errorf("não foi possível resolver a pasta do usuário")
	}
	return filepath.Join(home, ".config", DataDirName), nil
}

// ExecutableDir returns the directory that contains the running executable.
func ExecutableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	return filepath.Dir(resolved), nil
}

// Load reads config.yaml from dir. Missing keys keep Default values.
func Load(dir string) (*Config, error) {
	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	cfg := Default()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.Integrators == nil {
		cfg.Integrators = []string{}
	}
	return &cfg, nil
}

// LoadOrCreate loads config.yaml from dir, creating it with defaults when missing.
func LoadOrCreate(dir string) (*Config, error) {
	path := filepath.Join(dir, FileName)
	_, err := os.Stat(path)
	if err == nil {
		return Load(dir)
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}

	cfg := Default()
	if err := Save(dir, cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Save writes cfg as config.yaml in dir.
func Save(dir string, cfg Config) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// LogsPath resolves the logs directory inside the PriorizaOps data folder.
// Relative logs_dir values stay inside dataDir. Absolute Windows and Unix paths are used as-is.
// Relative values that would escape dataDir fall back to DefaultLogsDir inside dataDir.
func (c Config) LogsPath(dataDir string) string {
	if winops.IsAbsPath(c.LogsDir) {
		return winops.CleanPath(c.LogsDir)
	}
	name := relativeLogsDirName(c.LogsDir)
	resolved := filepath.Join(dataDir, name)
	if strings.TrimSpace(dataDir) != "" && !pathInsideDir(dataDir, resolved) {
		return filepath.Join(dataDir, DefaultLogsDir)
	}
	return resolved
}

// ValidateLogsDir rejects a relative logs_dir that would leave the PriorizaOps data folder.
// Empty values are accepted and later resolve to DefaultLogsDir. Absolute paths are allowed.
func ValidateLogsDir(logsDir, dataDir string) error {
	if winops.IsAbsPath(logsDir) {
		return nil
	}
	name := winops.CleanPath(logsDir)
	if name == "" {
		return nil
	}
	if strings.TrimSpace(dataDir) == "" {
		if relativeLogsDirEscapes(name) {
			return fmt.Errorf("a pasta de logs relativa deve permanecer dentro da pasta PriorizaOps")
		}
		return nil
	}
	resolved := filepath.Join(dataDir, name)
	if !pathInsideDir(dataDir, resolved) {
		return fmt.Errorf("a pasta de logs relativa deve permanecer dentro da pasta PriorizaOps")
	}
	return nil
}

func relativeLogsDirName(logsDir string) string {
	name := winops.CleanPath(logsDir)
	if name == "" || relativeLogsDirEscapes(name) {
		return DefaultLogsDir
	}
	return name
}

func relativeLogsDirEscapes(name string) bool {
	slash := filepath.ToSlash(name)
	return slash == ".." || strings.HasPrefix(slash, "../")
}

func pathInsideDir(base, target string) bool {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	slash := filepath.ToSlash(rel)
	if slash == ".." || strings.HasPrefix(slash, "../") {
		return false
	}
	return !filepath.IsAbs(rel)
}
