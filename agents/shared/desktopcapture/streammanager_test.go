package desktopcapture

import (
	"context"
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

// A substituição de sessão pelo servidor envia stop e start ordenados no
// mesmo canal; o start não pode ser recusado pela agonia da sessão anterior
// — regressão da corrida observada em campo no fallback ICE→jpeg-tiles.
func TestStartStreamAguardaTeardownDaSessaoEmEncerramento(t *testing.T) {
	installFakeSpawn(t, 80*time.Millisecond)
	streamer := NewDesktopStreamer()

	if err := startFakeStream(t, streamer, "sessao-1"); err != nil {
		t.Fatalf("primeira sessão deveria iniciar: %v", err)
	}

	// Sem stop, a segunda sessão é recusada imediatamente.
	if err := startFakeStream(t, streamer, "sessao-2"); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Fatalf("sessão concorrente sem stop deveria ser recusada, veio: %v", err)
	}

	// Com o stop processado, o start seguinte aguarda o teardown e inicia —
	// antes da correção era recusado com "já existe uma sessão de streaming
	// ativa neste agente", matando a sessão nova no nascimento.
	streamer.StopStream("sessao-1", "substituída")
	if err := startFakeStream(t, streamer, "sessao-3"); err != nil {
		t.Fatalf("start na esteira do stop deveria aguardar o teardown e iniciar: %v", err)
	}

	streamer.StopAll()
}

// Sessão saudável (sem stop) nunca é deslocada por um start concorrente.
func TestStartStreamRecusaQuandoSessaoNaoEstaParando(t *testing.T) {
	installFakeSpawn(t, 0)
	streamer := NewDesktopStreamer()

	if err := startFakeStream(t, streamer, "sessao-1"); err != nil {
		t.Fatalf("primeira sessão deveria iniciar: %v", err)
	}
	start := time.Now()
	err := startFakeStream(t, streamer, "sessao-2")
	if err == nil {
		t.Fatal("segunda sessão deveria ser recusada enquanto a primeira está ativa")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("a recusa deveria ser imediata, levou %v", time.Since(start))
	}
	streamer.StopAll()
}
