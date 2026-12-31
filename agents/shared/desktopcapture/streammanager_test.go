package desktopcapture

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

type fakeStreamSink struct{}

func (fakeStreamSink) EmitStreamFrame(_ *agentv1.DesktopStreamFrame) {}
func (fakeStreamSink) EmitVideoFrame(_ *agentv1.DesktopVideoFrame)   {}
func (fakeStreamSink) EmitStreamState(_ *agentv1.DesktopStreamState) {}
func (fakeStreamSink) EmitAudioChunk(_ *agentv1.DesktopAudioChunk)   {}

// newFakeStreamProcess emula um helper bem-comportado: sai ao receber
// qualquer controle pelo stdin (no fluxo real o stop) ou ao ser morto.
// dieDelay emula a latência real de morte do processo — sem ela o teardown
// é instantâneo e o teste nunca exercita o caminho de espera do StartStream.
func newFakeStreamProcess(dieDelay time.Duration) *desktopStreamProcess {
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	stderrR, stderrW := io.Pipe()
	waitCh := make(chan struct{})
	var once sync.Once
	die := func() {
		once.Do(func() {
			_ = stdoutW.Close()
			_ = stderrW.Close()
			close(waitCh)
		})
	}
	go func() {
		buf := make([]byte, 256)
		for {
			if _, err := stdinR.Read(buf); err != nil {
				return
			}
			if dieDelay > 0 {
				time.AfterFunc(dieDelay, die)
			} else {
				die()
			}
		}
	}()
	return &desktopStreamProcess{
		Stdin:  stdinW,
		Stdout: stdoutR,
		Stderr: stderrR,
		Kill:   func() error { die(); return nil },
		Wait:   func() error { <-waitCh; return nil },
	}
}

func installFakeSpawn(t *testing.T, dieDelay time.Duration) {
	t.Helper()
	original := spawnDesktopStreamHelperFn
	spawnDesktopStreamHelperFn = func(_ context.Context, _ streamParams, _ string) (*desktopStreamProcess, string, error) {
		return newFakeStreamProcess(dieDelay), "fake_helper", nil
	}
	t.Cleanup(func() { spawnDesktopStreamHelperFn = original })
}

func startFakeStream(t *testing.T, streamer *DesktopStreamer, id string) error {
	t.Helper()
	return streamer.StartStream(context.Background(), &agentv1.DesktopStreamStart{
		StreamId: id, Codec: "jpeg-tiles", TargetFps: 5, JpegQuality: 60,
	}, fakeStreamSink{})
}

// Sessões concorrentes de alvos distintos são aceitas até o limite — o caso
// multi-operador em que técnicos acompanham sessões gráficas diferentes do
// mesmo dispositivo. O identificador continua único.
func TestStartStreamAceitaSessoesConcorrentesAteOLimite(t *testing.T) {
	installFakeSpawn(t, 0)
	streamer := NewDesktopStreamer()

	for index := 1; index <= maxConcurrentDesktopStreams; index++ {
		id := fmt.Sprintf("sessao-%d", index)
		if err := startFakeStream(t, streamer, id); err != nil {
			t.Fatalf("sessão %s deveria iniciar: %v", id, err)
		}
	}
	// Além do limite a sessão nova é recusada imediatamente.
	start := time.Now()
	err := startFakeStream(t, streamer, "sessao-extra")
	if err == nil || !strings.Contains(err.Error(), "limite") {
		t.Fatalf("sessão acima do limite deveria ser recusada, veio: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("a recusa deveria ser imediata, levou %v", time.Since(start))
	}
	// Mesmo identificador não é aceito duas vezes.
	if err := startFakeStream(t, streamer, "sessao-1"); err == nil {
		t.Fatal("stream_id duplicado deveria ser recusado")
	}
	streamer.StopAll()
}

// Um stop libera a vaga: depois que a sessão encerrada termina o teardown,
// uma sessão nova pode ocupar seu lugar — mesmo comportamento da
// substituição ordenada stop→start que o servidor envia no mesmo canal.
func TestStartStreamLiberaVagaAposTeardownDoStop(t *testing.T) {
	installFakeSpawn(t, 80*time.Millisecond)
	streamer := NewDesktopStreamer()

	for index := 1; index <= maxConcurrentDesktopStreams; index++ {
		if err := startFakeStream(t, streamer, fmt.Sprintf("sessao-%d", index)); err != nil {
			t.Fatalf("sessão %d deveria iniciar: %v", index, err)
		}
	}
	streamer.StopStream("sessao-1", "substituída")

	// A vaga só volta quando a goroutine da sessão conclui o teardown —
	// com o processo fake isso leva alguns milissegundos.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := startFakeStream(t, streamer, "sessao-nova"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a vaga da sessão encerrada não foi liberada a tempo")
		}
		time.Sleep(10 * time.Millisecond)
	}
	streamer.StopAll()
}

// StopStream com identificador encerra somente a sessão-alvo, deixando as
// demais vivas — a base da multi-sessão por dispositivo.
func TestStopStreamEncerraApenasASessaoAlvo(t *testing.T) {
	installFakeSpawn(t, 0)
	streamer := NewDesktopStreamer()

	if err := startFakeStream(t, streamer, "sessao-1"); err != nil {
		t.Fatalf("primeira sessão deveria iniciar: %v", err)
	}
	if err := startFakeStream(t, streamer, "sessao-2"); err != nil {
		t.Fatalf("segunda sessão deveria iniciar: %v", err)
	}
	streamer.StopStream("sessao-1", "teste")

	deadline := time.Now().Add(2 * time.Second)
	for {
		streamer.mu.Lock()
		_, gone := streamer.sessions["sessao-1"]
		_, alive := streamer.sessions["sessao-2"]
		streamer.mu.Unlock()
		if !gone && alive {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("esperava sessao-1 encerrada e sessao-2 viva, got gone=%v alive=%v", gone, alive)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
