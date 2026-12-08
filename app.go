package main

import (
	"context"
	"os/exec"
	"path/filepath"

	"Velt/internal/bridge"
	"Velt/internal/engine"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx context.Context
	mgr *engine.Manager
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.mgr = engine.NewManager(func(task engine.DownloadTask) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "download:update", task)
		}
	})
	bridge.Start(
		a.mgr,
		func() {
			flashTaskbarIcon()
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "bridge:received")
			}
		},
		func(targetURL string) {
			flashTaskbarIcon()
			if a.ctx != nil {
				runtime.WindowUnminimise(a.ctx)
				runtime.WindowShow(a.ctx)
				runtime.EventsEmit(a.ctx, "bridge:received")
				runtime.EventsEmit(a.ctx, "bridge:inspect", targetURL)
			}
		},
	)
}

func (a *App) ProbeURL(targetURL string) (*engine.MediaProbe, error) {
	return a.mgr.ProbeURL(a.ctx, targetURL)
}

func (a *App) StartDownload(req engine.DownloadRequest) engine.DownloadTask {
	return a.mgr.StartDownload(req)
}

func (a *App) CancelDownload(id string) {
	a.mgr.CancelDownload(id)
}

func (a *App) RemoveTask(id string) {
	a.mgr.RemoveTask(id)
}

func (a *App) ListTasks() []engine.DownloadTask {
	return a.mgr.ListTasks()
}

func (a *App) GetSettings() engine.AppSettings {
	return a.mgr.GetSettings()
}

func (a *App) SaveSettings(s engine.AppSettings) error {
	return a.mgr.SaveSettings(s)
}

func (a *App) ChooseDownloadDir() (string, error) {
	current := a.mgr.GetSettings().DownloadDir
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose Velt Download Folder",
		DefaultDirectory: current,
	})
	if err != nil || dir == "" {
		return current, err
	}
	s := a.mgr.GetSettings()
	s.DownloadDir = dir
	_ = a.mgr.SaveSettings(s)
	return dir, nil
}

func (a *App) OpenInExplorer(filePath string) error {
	if filePath == "" {
		return nil
	}
	return exec.Command("explorer", "/select,", filepath.Clean(filePath)).Start()
}

func (a *App) OpenDownloadFolder() error {
	dir := a.mgr.GetSettings().DownloadDir
	return exec.Command("explorer", filepath.Clean(dir)).Start()
}

func (a *App) GetToolStatus() map[string]string {
	return a.mgr.ToolStatus()
}

func (a *App) UpdateYtDlp() (string, error) {
	return a.mgr.UpdateYtDlp(a.ctx)
}
