package agentcore

import (
	"testing"

	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// newTestReporter constrói o reporter sem a goroutine de escrita: o teste
// controla o consumo da fila diretamente para exercitar a lógica de descarte.
func newTestReporter() *desktopStreamChannelReporter {
	return &desktopStreamChannelReporter{
		queue: make(chan *agentv1.ClientEnvelope, 6),
		done:  make(chan struct{}),
	}
}

func videoFrame(seq uint64, keyframe bool) *agentv1.DesktopVideoFrame {
	return &agentv1.DesktopVideoFrame{StreamId: "s", Sequence: seq, Keyframe: keyframe, Annexb: []byte{0x00}}
}

func drainQueue(r *desktopStreamChannelReporter) []*agentv1.ClientEnvelope {
	var out []*agentv1.ClientEnvelope
	for {
		select {
		case e := <-r.queue:
			out = append(out, e)
		default:
			return out
		}
	}
}

func TestEmitVideoFrameDropEntraEmRecuperacaoEPedeKeyframe(t *testing.T) {
	r := newTestReporter()
	// Enche a fila com quadros não-keyframe até a capacidade.
	for i := uint64(1); i <= 6; i++ {
		r.EmitVideoFrame(videoFrame(i, false))
	}
	if len(r.queue) != 6 {
		t.Fatalf("fila deveria estar cheia: %d", len(r.queue))
	}
	// O sétimo quadro estoura a fila: todos os quadros de vídeo pendentes
	// devem ser descartados (descarte de GOP inteiro) e a recuperação ativada.
	r.EmitVideoFrame(videoFrame(7, false))
	if len(r.queue) != 0 {
		t.Fatalf("quadros de vídeo deveriam ter sido drenados, restaram %d", len(r.queue))
	}
	if !r.videoRecovery.Load() {
		t.Fatal("recuperação deveria estar ativa após descarte")
	}
	if !r.ConsumeKeyframeRecoveryRequest() {
		t.Fatal("pedido de keyframe deveria ter sido registrado")
	}
	if r.ConsumeKeyframeRecoveryRequest() {
		t.Fatal("pedido de keyframe deve ser consumido uma única vez")
	}
	// Durante a recuperação, não-keyframes são descartados silenciosamente.
	r.EmitVideoFrame(videoFrame(8, false))
	if len(r.queue) != 0 {
		t.Fatalf("não-keyframe em recuperação não pode ser encaminhado, fila: %d", len(r.queue))
	}
	// O keyframe encerra a recuperação e volta a trafegar.
	r.EmitVideoFrame(videoFrame(9, true))
	if len(r.queue) != 1 {
		t.Fatalf("keyframe deveria ter sido enfileirado, fila: %d", len(r.queue))
	}
	if r.videoRecovery.Load() {
		t.Fatal("recuperação deveria ter encerrado no keyframe")
	}
	// Após a cura, não-keyframes voltam a fluir normalmente.
	r.EmitVideoFrame(videoFrame(10, false))
	if len(r.queue) != 2 {
		t.Fatalf("fluxo normal não retomou, fila: %d", len(r.queue))
	}
}

func TestEmitVideoFrameKeyframeNoEstouroCuraImediatamente(t *testing.T) {
	r := newTestReporter()
	for i := uint64(1); i <= 6; i++ {
		r.EmitVideoFrame(videoFrame(i, false))
	}
	// O quadro que estoura a fila é keyframe: ele mesmo cura a cadeia e deve
	// ser enfileirado, sem entrar em recuperação.
	r.EmitVideoFrame(videoFrame(7, true))
	if r.videoRecovery.Load() {
		t.Fatal("keyframe no estouro não deveria ativar recuperação")
	}
	frames := drainQueue(r)
	if len(frames) != 1 || !frames[0].GetDesktopVideoFrame().GetKeyframe() {
		t.Fatalf("apenas o keyframe deveria restar na fila: %v", frames)
	}
}

func TestEmitVideoFramePreservaEstadosNoDreno(t *testing.T) {
	r := newTestReporter()
	for i := uint64(1); i <= 5; i++ {
		r.EmitVideoFrame(videoFrame(i, false))
	}
	// Um estado ocupando o último slot — simula o "started" em trânsito.
	r.EmitStreamState(&agentv1.DesktopStreamState{StreamId: "s", State: "started"})
	// Estouro por quadro não-keyframe.
	r.EmitVideoFrame(videoFrame(6, false))
	envelopes := drainQueue(r)
	if len(envelopes) != 1 || envelopes[0].GetDesktopStreamState() == nil {
		t.Fatalf("estado deveria ter sido preservado no dreno: %v", envelopes)
	}
}
