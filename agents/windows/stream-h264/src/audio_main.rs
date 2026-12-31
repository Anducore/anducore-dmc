// dmc-stream-audio — helper de áudio do streaming de desktop DMC (Windows).
//
// Captura o som REPRODUZIDO pelo dispositivo via WASAPI loopback (saída do
// sistema — nunca microfone nem chamada) e emite PCM s16le mono 24 kHz bruto
// em stdout, no formato do contrato DesktopAudioChunk. O agente lê em blocos
// de ~40ms e encaminha pelo canal da sessão. stdin EOF ou morte do pai
// encerram a captura.

use std::io::{Read, Write};
use std::process::exit;
use std::thread;
use std::time::Duration;

use windows::core::GUID;
use windows::Win32::Media::Audio::{
    eConsole, eRender, IAudioCaptureClient, IAudioClient, IMMDeviceEnumerator,
    MMDeviceEnumerator, AUDCLNT_BUFFERFLAGS_SILENT, AUDCLNT_SHAREMODE_SHARED,
    AUDCLNT_STREAMFLAGS_LOOPBACK, WAVEFORMATEXTENSIBLE,
};
use windows::Win32::Media::KernelStreaming::{
    KSDATAFORMAT_SUBTYPE_PCM, WAVE_FORMAT_EXTENSIBLE,
};
use windows::Win32::Media::Multimedia::KSDATAFORMAT_SUBTYPE_IEEE_FLOAT;
use windows::Win32::System::Com::{
    CoCreateInstance, CoInitializeEx, CLSCTX_ALL, COINIT_MULTITHREADED,
};

const OUTPUT_RATE: u32 = 24000;
const BUFFER_DURATION_100NS: i64 = 2_000_000; // 200ms

fn fail(message: &str) -> ! {
    eprintln!("dmc-stream-audio: {}", message);
    exit(3)
}

// downmix_to_mono converte um pacote de amostras f32 intercaladas em mono.
fn downmix_to_mono(samples: &[f32], channels: usize, out: &mut Vec<f32>) {
    if channels <= 1 {
        out.extend_from_slice(samples);
        return;
    }
    let inv = 1.0f32 / channels as f32;
    for frame in samples.chunks_exact(channels) {
        let mut sum = 0.0f32;
        for s in frame {
            sum += *s;
        }
        out.push(sum * inv);
    }
}

// resample_to_24k consome amostras mono na taxa de origem e produz s16le em
// 24 kHz com interpolação linear contínua entre pacotes — suficiente para
// inteligibilidade de som de sistema sem custo de biblioteca de resample.
struct Resampler {
    ratio: f64,
    prev: Option<f32>,
    frac: f64,
}

impl Resampler {
    fn new(src_rate: u32) -> Self {
        Resampler { ratio: src_rate as f64 / OUTPUT_RATE as f64, prev: None, frac: 0.0 }
    }
    fn feed(&mut self, samples: &[f32], out: &mut Vec<i16>) {
        for &sample in samples {
            if let Some(prev) = self.prev {
                while self.frac < 1.0 {
                    let value = prev + (sample - prev) * self.frac as f32;
                    let scaled = (value * 32767.0).clamp(-32768.0, 32767.0);
                    out.push(scaled as i16);
                    self.frac += self.ratio;
                }
                self.frac -= 1.0;
            }
            self.prev = Some(sample);
        }
    }
}

fn run() -> Result<(), String> {
    unsafe { CoInitializeEx(None, COINIT_MULTITHREADED) }
        .ok()
        .map_err(|e| format!("CoInitializeEx: {e}"))?;

    // stdin EOF = fim da sessão: encerra sem depender do kill do pai.
    thread::spawn(|| {
        let mut buffer = [0u8; 256];
        let mut stdin = std::io::stdin();
        loop {
            match stdin.read(&mut buffer) {
                Ok(0) | Err(_) => exit(0),
                Ok(_) => {}
            }
        }
    });

    let enumerator: IMMDeviceEnumerator = unsafe {
        CoCreateInstance(&MMDeviceEnumerator, None, CLSCTX_ALL)
            .map_err(|e| format!("enumerador de dispositivos: {e}"))?
    };
    let device = unsafe { enumerator.GetDefaultAudioEndpoint(eRender, eConsole) }
        .map_err(|e| format!("endpoint de saída padrão: {e}"))?;
    let client: IAudioClient = unsafe { device.Activate(CLSCTX_ALL, None) }
        .map_err(|e| format!("ativar IAudioClient: {e}"))?;
    let mix_format_ptr = unsafe { client.GetMixFormat() }
        .map_err(|e| format!("formato do mix: {e}"))?;
    let format = unsafe { *mix_format_ptr };
    let mut format_tag = format.wFormatTag as u32;
    let src_rate = format.nSamplesPerSec;
    let channels = format.nChannels as usize;
    if format_tag == WAVE_FORMAT_EXTENSIBLE {
        let ext = unsafe { *(mix_format_ptr as *const WAVEFORMATEXTENSIBLE) };
        // WAVEFORMATEXTENSIBLE.SubFormat é uma union no windows-rs — o GUID
        // fica no membro SubFormat.
        let sub: GUID = ext.SubFormat;
        format_tag = if sub == KSDATAFORMAT_SUBTYPE_IEEE_FLOAT {
            3
        } else if sub == KSDATAFORMAT_SUBTYPE_PCM {
            1
        } else {
            u32::MAX
        };
    }
    if format_tag != 1 && format_tag != 3 {
        return Err(format!("formato de mix {format_tag} não suportado (só PCM/float)"));
    }

    unsafe {
        client.Initialize(
            AUDCLNT_SHAREMODE_SHARED,
            AUDCLNT_STREAMFLAGS_LOOPBACK,
            BUFFER_DURATION_100NS,
            0,
            mix_format_ptr,
            None,
        )
    }
    .map_err(|e| format!("inicializar captura loopback: {e}"))?;
    let capture: IAudioCaptureClient = unsafe { client.GetService::<IAudioCaptureClient>() }
        .map_err(|e| format!("serviço de captura: {e}"))?;
    unsafe { client.Start() }.map_err(|e| format!("iniciar captura: {e}"))?;

    let stdout = std::io::stdout();
    let mut writer = std::io::BufWriter::with_capacity(64 * 1024, stdout.lock());
    let mut resampler = Resampler::new(src_rate);
    let mut mono: Vec<f32> = Vec::with_capacity(8192);
    let mut out_pcm: Vec<i16> = Vec::with_capacity(8192);

    loop {
        thread::sleep(Duration::from_millis(8));
        loop {
            let packet_frames = unsafe { capture.GetNextPacketSize() }
                .map_err(|e| format!("GetNextPacketSize: {e}"))?;
            if packet_frames == 0 {
                break;
            }
            let mut data = std::ptr::null_mut::<u8>();
            let mut frames = 0u32;
            let mut flags = 0u32;
            unsafe {
                capture
                    .GetBuffer(&mut data, &mut frames, &mut flags, None, None)
                    .map_err(|e| format!("GetBuffer: {e}"))?;
            }
            mono.clear();
            if flags & AUDCLNT_BUFFERFLAGS_SILENT.0 as u32 != 0 || data.is_null() {
                mono.resize(frames as usize, 0.0);
            } else {
                match format_tag {
                    3 => {
                        let samples = unsafe {
                            std::slice::from_raw_parts(data as *const f32, frames as usize * channels)
                        };
                        downmix_to_mono(samples, channels, &mut mono);
                    }
                    _ => {
                        let samples = unsafe {
                            std::slice::from_raw_parts(data as *const i16, frames as usize * channels)
                        };
                        mono.reserve(frames as usize);
                        if channels <= 1 {
                            mono.extend(samples.iter().map(|&s| s as f32 / 32768.0));
                        } else {
                            for frame in samples.chunks_exact(channels) {
                                let mut sum = 0.0f32;
                                for s in frame {
                                    sum += *s as f32 / 32768.0;
                                }
                                mono.push(sum / channels as f32);
                            }
                        }
                    }
                }
            }
            unsafe { capture.ReleaseBuffer(frames) }
                .map_err(|e| format!("ReleaseBuffer: {e}"))?;
            out_pcm.clear();
            resampler.feed(&mono, &mut out_pcm);
            if !out_pcm.is_empty() {
                let mut bytes = Vec::with_capacity(out_pcm.len() * 2);
                for sample in &out_pcm {
                    bytes.extend_from_slice(&sample.to_le_bytes());
                }
                writer
                    .write_all(&bytes)
                    .map_err(|_| "stdout fechado".to_string())?;
                writer.flush().map_err(|_| "stdout fechado".to_string())?;
            }
        }
    }
}

fn main() {
    if let Err(err) = run() {
        fail(&err);
    }
}
