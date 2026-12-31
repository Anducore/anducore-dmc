package desktopcapture

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	agentv1 "github.com/anducore/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
)

// Controles avançados de sessão remota (roadmap R2, agente 0.9.1): bloqueio
// temporário de input físico local, cortina opaca de privacidade e áudio de
// saída opt-in. Cada efeito vive num processo helper separado dentro da
// sessão gráfica — a morte do processo sempre libera o efeito (BlockInput e
// grabs XI2 são estado por-cliente; a janela da cortina desaparece com o
// dono). A esse failsafe somam-se o deadline interno do helper de bloqueio e
// o watchdog do servidor.

// Formato de áudio entregue pelos helpers em todas as plataformas: PCM s16le
// mono 24 kHz bruto em stdout — taxa escolhida como equilíbrio entre
// inteligibilidade de som do sistema e banda (~384 kbps sem compressão).
const (
	sessionAudioSampleRate = 24000
	sessionAudioChannels   = 1
	// sessionAudioChunkBytes ≈ 40ms de áudio por bloco encaminhado.
	sessionAudioChunkBytes = 1920
)

// sessionControls administra os helpers auxiliares de uma sessão de
// streaming. Todos os processos são filhos do serviço na sessão gráfica
// alvo; o closeAll garante que nenhum efeito sobreviva ao fim da sessão.
type sessionControls struct {
	// sessionSel é a seleção WTS pedida pelo operador (vazio = automática) —
	// os helpers precisam nascer na mesma sessão que o helper de captura.
	sessionSel string

	mu       sync.Mutex
	block    *desktopStreamProcess
	curtain  *desktopStreamProcess
	audio    *desktopStreamProcess
	audioErr string
}

// Pontos de injeção dos spawns para testes — as implementações reais vivem
// nos arquivos de plataforma.
var (
	spawnInputBlockHelperFn = spawnInputBlockHelper
	spawnCurtainHelperFn    = spawnCurtainHelper
	spawnAudioHelperFn      = spawnAudioHelper
)

// applyInputBlock liga/desliga o bloqueio de input físico local. Na
// habilitação um helper novo nasce já com o deadline failsafe embutido;
// na desabilitação o processo morre e o efeito é liberado com ele.
func (c *sessionControls) applyInputBlock(enabled bool, timeoutSeconds int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopInputBlockLocked()
	if !enabled {
		return
	}
	process, err := spawnInputBlockHelperFn(c.sessionSel, timeoutSeconds)
	if err != nil {
		// Falha de spawn não bloqueia a sessão — o operador segue vendo;
		// o erro vai ao log do agente pelo stderr do serviço.
		return
	}
	c.block = process
	go func() { _ = process.Wait() }()
}

func (c *sessionControls) stopInputBlockLocked() {
	if c.block == nil {
		return
	}
	// Liberação graciosa primeiro (EOF no stdin desfaz o bloqueio sem esperar
	// o deadline); o kill é a contingência — a morte do processo também
	// libera porque o bloqueio é estado por-processo.
	_ = c.block.Stdin.Close()
	process := c.block
	c.block = nil
	go func() {
		time.Sleep(400 * time.Millisecond)
		_ = process.Kill()
	}()
}

// applyCurtain liga/desliga a cortina opaca de privacidade.
func (c *sessionControls) applyCurtain(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.curtain != nil {
		_ = c.curtain.Stdin.Close()
		process := c.curtain
		c.curtain = nil
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = process.Kill()
		}()
	}
	if !enabled {
		return
	}
	process, err := spawnCurtainHelperFn(c.sessionSel)
	if err != nil {
		return
	}
	c.curtain = process
	go func() { _ = process.Wait() }()
}

// applyAudio liga/desliga a captura do som reproduzido pelo dispositivo.
// Os blocos PCM do helper viram DesktopAudioChunk no canal do agente.
func (c *sessionControls) applyAudio(enabled bool, streamID string, sink DesktopStreamSink) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.audio != nil {
		_ = c.audio.Stdin.Close()
		process := c.audio
		c.audio = nil
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = process.Kill()
		}()
	}
	if !enabled {
		return
	}
	process, err := spawnAudioHelperFn(c.sessionSel)
	if err != nil {
		c.audioErr = fmt.Sprintf("áudio remoto indisponível: %v", err)
		return
	}
	c.audio = process
	c.audioErr = ""
	go func() { _ = process.Wait() }()
	go c.pumpAudioChunks(process.Stdout, streamID, sink)
}

// pumpAudioChunks lê PCM bruto do helper de áudio e emite blocos de ~40ms.
// Falhas de leitura apenas encerram a bomba — a sessão de vídeo continua.
func (c *sessionControls) pumpAudioChunks(reader io.Reader, streamID string, sink DesktopStreamSink) {
	buffer := make([]byte, sessionAudioChunkBytes)
	var sequence uint64
	for {
		if _, err := io.ReadFull(reader, buffer); err != nil {
			return
		}
		sequence++
		chunk := make([]byte, len(buffer))
		copy(chunk, buffer)
		sink.EmitAudioChunk(&agentv1.DesktopAudioChunk{
			StreamId: streamID, Sequence: sequence, PcmS16Le: chunk,
			SampleRate: sessionAudioSampleRate, Channels: sessionAudioChannels,
			TimestampMs: time.Now().UnixMilli(),
		})
	}
}

// lastAudioState resume o destino do áudio opt-in para o estado terminal da
// sessão: "active" quando o helper viveu, a mensagem de erro quando o spawn
// falhou, vazio quando o operador nunca pediu áudio.
func (c *sessionControls) lastAudioState() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.audio != nil {
		return "active"
	}
	return c.audioErr
}

// closeAll encerra todos os helpers ativos — chamado na saída da sessão.
func (c *sessionControls) closeAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopInputBlockLocked()
	if c.curtain != nil {
		_ = c.curtain.Stdin.Close()
		_ = c.curtain.Kill()
		c.curtain = nil
	}
	if c.audio != nil {
		_ = c.audio.Stdin.Close()
		_ = c.audio.Kill()
		c.audio = nil
	}
}

// sessionHelperControlMessage é o protocolo de controle stdin dos helpers de
// sessão (block/curtain/audio): linhas JSON; EOF sempre libera e encerra.
type sessionHelperControlMessage struct {
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	Stop           bool `json:"stop,omitempty"`
}

func sendSessionHelperControl(writer io.Writer, message sessionHelperControlMessage) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	_, err = writer.Write(append(data, '\n'))
	return err
}

func decodeSessionHelperLine(line []byte, message *sessionHelperControlMessage) bool {
	return json.Unmarshal(line, message) == nil
}
