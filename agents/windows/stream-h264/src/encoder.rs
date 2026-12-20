//! Encoder H.264 por Media Foundation. Nesta primeira etapa usa o encoder de
//! software da Microsoft (CLSID_CMSH264EncoderMFT), presente em todo Windows
//! 10/11 e licenciado como parte do sistema operacional — zero distribuição de
//! codec e zero custo de royalties para o produto. MFTs de hardware
//! (Intel/NVIDIA/AMD) são assíncronas e exigem o modelo de eventos da MF; a
//! integração com elas é evolução planejada, documentada no ADR 0004.

use std::mem::size_of;

use windows::core::{GUID, Interface};
use windows::Win32::Media::MediaFoundation::*;
use windows::Win32::System::Com::CoCreateInstance;
use windows::Win32::System::Com::CLSCTX_INPROC_SERVER;
use windows::Win32::System::Variant::{VARIANT, VT_BOOL, VT_UI4};

pub struct EncodedAccessUnit {
    pub data: Vec<u8>,
    pub keyframe: bool,
}

pub struct H264Encoder {
    transform: IMFTransform,
    codec_api: Option<ICodecAPI>,
    width: u32,
    height: u32,
    fps: u32,
    frame_duration_hns: i64,
    next_timestamp_hns: i64,
    bitrate_kbps: u32,
    force_keyframe: bool,
    stream_started: bool,
}

fn variant_ui4(value: u32) -> VARIANT {
    let mut variant = VARIANT::default();
    unsafe {
        let inner = &mut variant.Anonymous.Anonymous;
        inner.vt = VT_UI4;
        inner.Anonymous.ulVal = value;
    }
    variant
}

fn variant_bool(value: bool) -> VARIANT {
    let mut variant = VARIANT::default();
    unsafe {
        let inner = &mut variant.Anonymous.Anonymous;
        inner.vt = VT_BOOL;
        inner.Anonymous.boolVal = windows::Win32::Foundation::VARIANT_BOOL(if value { -1 } else { 0 });
    }
    variant
}

fn pack_size(width: u32, height: u32) -> u64 {
    ((width as u64) << 32) | height as u64
}

fn pack_ratio(numerator: u32, denominator: u32) -> u64 {
    ((numerator as u64) << 32) | denominator as u64
}

impl H264Encoder {
    pub fn create(width: u32, height: u32, fps: u32, bitrate_kbps: u32) -> Result<Self, String> {
        unsafe {
            // CLSID do encoder H.264 Microsoft — software, síncrono, sempre
            // presente no Windows 10/11.
            let clsid = GUID::from_u128(0x6ca50344_051a_4ded_9779_a43305165e35);
            let transform: IMFTransform = CoCreateInstance(&clsid, None, CLSCTX_INPROC_SERVER)
                .map_err(|e| format!("criar encoder H.264 Media Foundation: {e}"))?;
            Self::configure(transform, width, height, fps, bitrate_kbps)
        }
    }

    unsafe fn configure(
        transform: IMFTransform,
        width: u32,
        height: u32,
        fps: u32,
        bitrate_kbps: u32,
    ) -> Result<Self, String> {
        let fps = fps.clamp(1, 60);
        let bitrate_kbps = bitrate_kbps.clamp(200, 20000);

        // Tipo de saída: H.264 com bitrate alvo.
        let output_type: IMFMediaType = MFCreateMediaType().map_err(|e| format!("MFCreateMediaType: {e}"))?;
        output_type
            .SetGUID(&MF_MT_MAJOR_TYPE, &MFMediaType_Video)
            .map_err(|e| format!("major type saída: {e}"))?;
        output_type
            .SetGUID(&MF_MT_SUBTYPE, &MFVideoFormat_H264)
            .map_err(|e| format!("subtype saída: {e}"))?;
        output_type
            .SetUINT64(&MF_MT_FRAME_SIZE, pack_size(width, height))
            .map_err(|e| format!("frame size saída: {e}"))?;
        output_type
            .SetUINT64(&MF_MT_FRAME_RATE, pack_ratio(fps, 1))
            .map_err(|e| format!("frame rate saída: {e}"))?;
        output_type
            .SetUINT32(&MF_MT_AVG_BITRATE, bitrate_kbps * 1000)
            .map_err(|e| format!("bitrate saída: {e}"))?;
        output_type
            .SetUINT32(&MF_MT_INTERLACE_MODE, MFVideoInterlace_Progressive.0 as u32)
            .map_err(|e| format!("interlace saída: {e}"))?;
        // Constrained Baseline é o perfil da comunicação em tempo real:
        // B-frames não existem nele, o que elimina estruturalmente a
        // reordenação temporal que o RTP/WebRTC não consegue representar —
        // empiricamente o encoder ignorava AVEncMPVDefaultBPictureCount=0
        // e produzia fatias B intercaladas, exibidas fora de ordem pelo
        // navegador ("vai e vem" em conteúdo animado).
        output_type
            .SetUINT32(&MF_MT_MPEG2_PROFILE, eAVEncH264VProfile_ConstrainedBase.0 as u32)
            .map_err(|e| format!("perfil saída: {e}"))?;
        transform
            .SetOutputType(0, &output_type, 0)
            .map_err(|e| format!("SetOutputType H264: {e}"))?;

        // Tipo de entrada: NV12 — aceito por todos os encoders H.264 da MF.
        let input_type: IMFMediaType = MFCreateMediaType().map_err(|e| format!("MFCreateMediaType entrada: {e}"))?;
        input_type
            .SetGUID(&MF_MT_MAJOR_TYPE, &MFMediaType_Video)
            .map_err(|e| format!("major type entrada: {e}"))?;
        input_type
            .SetGUID(&MF_MT_SUBTYPE, &MFVideoFormat_NV12)
            .map_err(|e| format!("subtype entrada: {e}"))?;
        input_type
            .SetUINT64(&MF_MT_FRAME_SIZE, pack_size(width, height))
            .map_err(|e| format!("frame size entrada: {e}"))?;
        input_type
            .SetUINT64(&MF_MT_FRAME_RATE, pack_ratio(fps, 1))
            .map_err(|e| format!("frame rate entrada: {e}"))?;
        input_type
            .SetUINT32(&MF_MT_INTERLACE_MODE, MFVideoInterlace_Progressive.0 as u32)
            .map_err(|e| format!("interlace entrada: {e}"))?;
        input_type
            .SetUINT32(&MF_MT_DEFAULT_STRIDE, width)
            .map_err(|e| format!("stride entrada: {e}"))?;
        transform
            .SetInputType(0, &input_type, 0)
            .map_err(|e| format!("SetInputType NV12: {e}"))?;

        // Propriedades de codec: baixa latência, CBR, GOP de ~2s, sem B-frames.
        let codec_api = transform.cast::<ICodecAPI>().ok();
        if let Some(api) = &codec_api {
            let _ = api.SetValue(&CODECAPI_AVEncCommonLowLatency, &variant_bool(true));
            let _ = api.SetValue(&CODECAPI_AVEncCommonRateControlMode, &variant_ui4(0)); // CBR
            let gop = (fps * 2).max(2);
            let _ = api.SetValue(&CODECAPI_AVEncMPVGOPSize, &variant_ui4(gop));
            let _ = api.SetValue(&CODECAPI_AVEncMPVDefaultBPictureCount, &variant_ui4(0));
        }

        Ok(Self {
            transform,
            codec_api,
            width,
            height,
            fps,
            frame_duration_hns: 10_000_000 / fps as i64,
            next_timestamp_hns: 0,
            bitrate_kbps,
            force_keyframe: true, // primeiro quadro sempre IDR
            stream_started: false,
        })
    }

    pub fn width(&self) -> u32 {
        self.width
    }

    pub fn height(&self) -> u32 {
        self.height
    }

    pub fn bitrate_kbps(&self) -> u32 {
        self.bitrate_kbps
    }

    /// Ajuste de bitrate ao vivo — o encoder Microsoft aceita reconfiguração
    /// do AVG_BITRATE pela codec API sem reinicializar o fluxo.
    pub fn set_bitrate_kbps(&mut self, bitrate_kbps: u32) {
        let bitrate_kbps = bitrate_kbps.clamp(200, 20000);
        self.bitrate_kbps = bitrate_kbps;
        unsafe {
            if let Some(api) = &self.codec_api {
                let _ = api.SetValue(&CODECAPI_AVEncCommonMeanBitRate, &variant_ui4(bitrate_kbps * 1000));
            }
        }
    }

    pub fn request_keyframe(&mut self) {
        self.force_keyframe = true;
    }

    unsafe fn start_stream(&mut self) -> Result<(), String> {
        if self.stream_started {
            return Ok(());
        }
        self.transform
            .ProcessMessage(MFT_MESSAGE_NOTIFY_BEGIN_STREAMING, 0)
            .map_err(|e| format!("begin streaming: {e}"))?;
        self.transform
            .ProcessMessage(MFT_MESSAGE_NOTIFY_START_OF_STREAM, 0)
            .map_err(|e| format!("start of stream: {e}"))?;
        self.stream_started = true;
        Ok(())
    }

    /// Codifica um quadro NV12. Retorna os access units produzidos — com
    /// encoder síncrono normalmente um por quadro, mas a API permite zero
    /// (buffering interno) ou vários.
    pub fn encode(&mut self, nv12: &[u8]) -> Result<Vec<EncodedAccessUnit>, String> {
        unsafe {
            self.start_stream()?;

            if self.force_keyframe {
                if let Some(api) = &self.codec_api {
                    // Best-effort: nem todo encoder honra a propriedade; a
                    // cadência de GOP garante keyframes periódicos de qualquer
                    // forma.
                    let _ = api.SetValue(&CODECAPI_AVEncVideoForceKeyFrame, &variant_ui4(1));
                }
                self.force_keyframe = false;
            }

            let buffer_len = nv12.len() as u32;
            let buffer: IMFMediaBuffer =
                MFCreateMemoryBuffer(buffer_len).map_err(|e| format!("MFCreateMemoryBuffer: {e}"))?;
            let mut data_ptr = std::ptr::null_mut();
            buffer
                .Lock(&mut data_ptr, None, None)
                .map_err(|e| format!("lock buffer entrada: {e}"))?;
            std::ptr::copy_nonoverlapping(nv12.as_ptr(), data_ptr, nv12.len());
            buffer.Unlock().ok();
            buffer
                .SetCurrentLength(buffer_len)
                .map_err(|e| format!("SetCurrentLength: {e}"))?;

            let sample: IMFSample = MFCreateSample().map_err(|e| format!("MFCreateSample: {e}"))?;
            sample
                .AddBuffer(&buffer)
                .map_err(|e| format!("AddBuffer: {e}"))?;
            sample
                .SetSampleTime(self.next_timestamp_hns)
                .map_err(|e| format!("SetSampleTime: {e}"))?;
            sample
                .SetSampleDuration(self.frame_duration_hns)
                .map_err(|e| format!("SetSampleDuration: {e}"))?;
            self.next_timestamp_hns += self.frame_duration_hns;

            self.transform
                .ProcessInput(0, &sample, 0)
                .map_err(|e| format!("ProcessInput: {e}"))?;

            self.collect_output()
        }
    }

    unsafe fn collect_output(&mut self) -> Result<Vec<EncodedAccessUnit>, String> {
        let mut units = Vec::new();
        // O encoder exige buffers conforme o cbSize reportado pelo próprio
        // stream — subdimensionar produz MF_E_BUFFERTOOSMALL. Margem sobre o
        // reportado cobre encoders que reportam o quadro comprimido típico e
        // não o pior caso.
        let mut capacity = (self.width * self.height).max(256 * 1024);
        if let Ok(info) = self.transform.GetOutputStreamInfo(0) {
            if info.cbSize as u32 > capacity {
                capacity = info.cbSize as u32;
            }
        }
        capacity += capacity / 2;
        loop {
            let buffer: IMFMediaBuffer =
                MFCreateMemoryBuffer(capacity).map_err(|e| format!("buffer saída: {e}"))?;
            let sample: IMFSample = MFCreateSample().map_err(|e| format!("sample saída: {e}"))?;
            sample.AddBuffer(&buffer).map_err(|e| format!("AddBuffer saída: {e}"))?;

            let mut data_buffer = MFT_OUTPUT_DATA_BUFFER {
                dwStreamID: 0,
                pSample: std::mem::ManuallyDrop::new(Some(sample)),
                dwStatus: 0,
                pEvents: std::mem::ManuallyDrop::new(None),
            };
            let mut output_status = 0u32;
            let buffers = std::slice::from_mut(&mut data_buffer);
            let status = self.transform.ProcessOutput(0, buffers, &mut output_status);
            match status {
                Ok(()) => {
                    let sample = data_buffer.pSample.as_ref().unwrap();
                    let keyframe = sample
                        .GetUINT32(&MFSampleExtension_CleanPoint)
                        .map(|v| v != 0)
                        .unwrap_or(false);
                    let mut total = 0u32;
                    let mut output_bytes = Vec::new();
                    if let Ok(buffer) = sample.GetBufferByIndex(0) {
                        let mut data_ptr = std::ptr::null_mut();
                        let mut max_len = 0u32;
                        let mut cur_len = 0u32;
                        if buffer.Lock(&mut data_ptr, Some(&mut max_len), Some(&mut cur_len)).is_ok() {
                            let len = cur_len as usize;
                            let mut data = vec![0u8; len];
                            std::ptr::copy_nonoverlapping(data_ptr, data.as_mut_ptr(), len);
                            output_bytes = data;
                            let _ = buffer.Unlock();
                        }
                        total = cur_len;
                    }
                    if total > 0 && !output_bytes.is_empty() {
                        units.push(EncodedAccessUnit {
                            data: output_bytes,
                            keyframe,
                        });
                    }
                    if data_buffer.dwStatus == 0 {
                        continue;
                    }
                    continue;
                }
                Err(e) => {
                    let code = e.code();
                    if code == MF_E_TRANSFORM_NEED_MORE_INPUT {
                        break;
                    }
                    // Mudança de formato: aceita o novo tipo de saída e segue.
                    if code == MF_E_TRANSFORM_STREAM_CHANGE {
                        if let Ok(output_type) = self.transform.GetOutputAvailableType(0, 0) {
                            let _ = self.transform.SetOutputType(0, &output_type, 0);
                        }
                        continue;
                    }
                    return Err(format!("ProcessOutput: {e}"));
                }
            }
        }
        Ok(units)
    }
}

/// Inicializa o Media Foundation uma vez por processo.
pub fn mf_startup() -> Result<(), String> {
    unsafe {
        MFStartup(MF_VERSION, MFSTARTUP_FULL).map_err(|e| format!("MFStartup: {e}"))?;
    }
    Ok(())
}

pub fn mf_shutdown() {
    unsafe {
        let _ = MFShutdown();
    }
}

// Silencia warning do helper size_of importado para uso futuro.
#[allow(dead_code)]
fn _keep() -> usize {
    size_of::<u8>()
}
