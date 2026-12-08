//go:build windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
)

type dmcWindowsService struct{}

func serviceConfigPath() string {
	for index, value := range os.Args {
		if value == "-config" && index+1 < len(os.Args) {
			return os.Args[index+1]
		}
		if strings.HasPrefix(value, "-config=") {
			return strings.TrimPrefix(value, "-config=")
		}
	}
	return ""
}

func redirectServiceOutput() func() {
	programData := os.Getenv("ProgramData")
	if programData == "" {
		return func() {}
	}
	directory := filepath.Join(programData, "Anducore", "DMC", "Server", "logs")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return func() {}
	}
	file, err := os.OpenFile(filepath.Join(directory, "dmc-server.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return func() {}
	}
	os.Stdout = file
	os.Stderr = file
	return func() { _ = file.Close() }
}

func (service *dmcWindowsService) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (ssec bool, errno uint32) {
	changes <- svc.Status{State: svc.StartPending}
	cleanupOutput := redirectServiceOutput()
	defer cleanupOutput()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resultChannel := make(chan int, 1)
	go func() {
		resultChannel <- runServer(ctx, serviceConfigPath())
	}()

	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case code := <-resultChannel:
			changes <- svc.Status{State: svc.Stopped}
			if code != 0 {
				return false, uint32(code)
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-resultChannel:
				case <-time.After(10 * time.Second):
				}
				changes <- svc.Status{State: svc.Stopped}
				return false, 0
			}
		}
	}
}

func runMaybeWindowsService() (bool, int) {
	isService, err := svc.IsWindowsService()
	if err != nil || !isService {
		return false, 0
	}
	if err := svc.Run("DMCServer", &dmcWindowsService{}); err != nil {
		return true, 1
	}
	return true, 0
}
