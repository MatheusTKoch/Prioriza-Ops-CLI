package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"prioriza-ops-cli/internal/winops"
)

const FileName = "config.yaml"

// defaultTabPasswordHash is the bcrypt hash of the Utilitários tab password.
// The plaintext password is not stored in source.
const defaultTabPasswordHash = "$2a$10$MLqFcUU8iQjNe9S7XVqIou8E9Id31F/J35dMNKpU0IjOFvSe5IvEa"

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
		LogsDir:        "logs",
	}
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

// LogsPath resolves the logs directory next to the executable directory.
func (c Config) LogsPath(exeDir string) string {
	if winops.IsAbsPath(c.LogsDir) {
		return winops.CleanPath(c.LogsDir)
	}
	name := winops.CleanPath(c.LogsDir)
	if name == "" {
		name = "logs"
	}
	return filepath.Join(exeDir, name)
}
