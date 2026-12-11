package app

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

const appDirName = "orcawave"

// Paths 按规格书 §10.3 组织本地目录：
//
//	AppData/
//	├── database/asmr-desktop.sqlite
//	├── cache/{covers,subtitles,media-buffer}
//	├── downloads/
//	├── logs/
//	└── backups/
type Paths struct {
	AppDataDir   string
	ConfigDir    string
	DatabaseDir  string
	CacheDir     string
	CoverDir     string
	SubtitleDir  string
	MediaBufDir  string
	DownloadDir  string
	LogDir       string
	BackupDir    string
	DBPath       string
	LegacyDBPath string
}

func ResolvePaths() (Paths, error) {
	appDataDir := filepath.Join(xdg.DataHome, appDirName)
	configDir := filepath.Join(xdg.ConfigHome, appDirName)

	databaseDir := filepath.Join(appDataDir, "database")
	cacheDir := filepath.Join(appDataDir, "cache")
	coverDir := filepath.Join(cacheDir, "covers")
	subtitleDir := filepath.Join(cacheDir, "subtitles")
	mediaBufDir := filepath.Join(cacheDir, "media-buffer")
	downloadDir := filepath.Join(appDataDir, "downloads")
	logDir := filepath.Join(appDataDir, "logs")
	backupDir := filepath.Join(appDataDir, "backups")

	for _, dir := range []string{
		configDir,
		appDataDir,
		databaseDir,
		cacheDir,
		coverDir,
		subtitleDir,
		mediaBufDir,
		downloadDir,
		logDir,
		backupDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Paths{}, fmt.Errorf("create directory %s: %w", dir, err)
		}
	}

	paths := Paths{
		AppDataDir:   appDataDir,
		ConfigDir:    configDir,
		DatabaseDir:  databaseDir,
		CacheDir:     cacheDir,
		CoverDir:     coverDir,
		SubtitleDir:  subtitleDir,
		MediaBufDir:  mediaBufDir,
		DownloadDir:  downloadDir,
		LogDir:       logDir,
		BackupDir:    backupDir,
		DBPath:       filepath.Join(databaseDir, "asmr-desktop.sqlite"),
		LegacyDBPath: filepath.Join(appDataDir, "orcawave.db"),
	}
	if err := paths.migrateLegacyDatabase(); err != nil {
		return Paths{}, err
	}
	return paths, nil
}

// migrateLegacyDatabase 把旧版平铺数据库搬到 §10.3 规定的 database 目录，
// 保证升级用户不丢收藏、历史与进度。
func (p Paths) migrateLegacyDatabase() error {
	if p.LegacyDBPath == "" || p.DBPath == "" {
		return nil
	}
	if _, err := os.Stat(p.DBPath); err == nil {
		return nil
	}
	if _, err := os.Stat(p.LegacyDBPath); err != nil {
		return nil
	}
	if err := os.Rename(p.LegacyDBPath, p.DBPath); err != nil {
		return fmt.Errorf("migrate legacy database: %w", err)
	}
	return nil
}
