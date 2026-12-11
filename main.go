package main

import (
	"context"
	"embed"
	"log"
	"log/slog"
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"

	"orcawave/internal/app"
	"orcawave/internal/errs"
	"orcawave/internal/logging"
	"orcawave/internal/player"
	"orcawave/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	paths, err := app.ResolvePaths()
	if err != nil {
		log.Fatal(err)
	}

	logger, logFile, err := logging.Open(paths.LogDir, slog.LevelInfo)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if cerr := logFile.Close(); cerr != nil {
			log.Printf("close log file: %v", cerr)
		}
	}()

	db, err := store.Open(context.Background(), paths.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if cerr := db.Close(); cerr != nil {
			logger.Error("close store", "err", cerr)
		}
	}()

	library := app.NewLibraryService()
	library.AttachStore(db)
	settings := app.NewSettingsService(db, library)
	settings.AttachPaths(paths)
	controller := player.NewController()
	playerService := app.NewPlayerService(controller, db, library, func() bool {
		return settings.Get().HistoryEnabled
	})
	playerService.SetAutoResume(func() bool {
		return settings.Get().AutoResume != "off"
	})

	if _, err := settings.Load(context.Background()); err != nil {
		logger.Error("load settings", "err", err)
	}
	if username, password, err := settings.LoadCredentials(); err == nil && username != "" {
		library.SetCredentials(username, password)
	}
	downloads := app.NewDownloadService(db, library, paths)
	if err := downloads.MarkInterrupted(context.Background()); err != nil {
		logger.Error("mark interrupted downloads", "err", err)
	}

	controller.SetVolume(settings.Get().Volume)

	slog.SetDefault(logger)

	appInstance := application.New(application.Options{
		Name:         "OrcaWave",
		Description:  "ASMR desktop player",
		Logger:       logger,
		MarshalError: errs.Marshal,
		Services: []application.Service{
			application.NewService(library),
			application.NewService(playerService),
			application.NewService(settings),
			application.NewService(downloads),
		},
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			Middleware:     mediaMiddleware(library),
			DisableLogging: true,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	application.RegisterEvent[player.State]("player:state")
	application.RegisterEvent[player.State]("player:track")
	application.RegisterEvent[player.State]("player:sleep-ended")
	application.RegisterEvent[app.DownloadTaskDTO]("download:progress")

	go bridgePlayerEvents(appInstance, controller)

	appInstance.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "OrcaWave",
		Width:     1240,
		Height:    780,
		MinWidth:  960,
		MinHeight: 640,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 48,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(23, 25, 31),
		URL:              "/",
	})

	if err := appInstance.Run(); err != nil {
		log.Fatal(err)
	}
}

func bridgePlayerEvents(appInstance *application.App, c *player.Controller) {
	id, ch := c.Subscribe()
	defer c.Unsubscribe(id)
	for evt := range ch {
		switch evt.Type {
		case player.EventStateChanged:
			appInstance.Event.Emit("player:state", evt.State)
		case player.EventTrackChanged:
			appInstance.Event.Emit("player:track", evt.State)
		case player.EventSleepEnded:
			appInstance.Event.Emit("player:sleep-ended", evt.State)
		}
	}
}

func mediaMiddleware(library *app.LibraryService) application.Middleware {
	proxy := app.NewMediaProxyHandler(library)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/media" || r.URL.Path == "/cover" {
				proxy.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
