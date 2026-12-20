//! Conversão BGRA→NV12 com redução de escala opcional, BT.601 limited range —
//! o padrão de vídeo dos encoders H.264. Implementação em linhas paralelas
//! entre os núcleos disponíveis: o custo de CPU da conversão é o gargalo do
//! pipeline inteiro em 1080p, então vale o paralelismo simples.

/// Converte um quadro BGRA para NV12, reduzindo para no máximo
/// (max_width, max_height) preservando proporção. Retorna (width, height, nv12).
pub fn bgra_to_nv12(
    src: &[u8],
    src_width: usize,
    src_height: usize,
    max_width: usize,
    max_height: usize,
) -> (usize, usize, Vec<u8>) {
    let (mut width, mut height) = fit_dimensions(src_width, src_height, max_width, max_height);
    // H.264 com chroma subsamplado exige dimensões pares.
    width &= !1;
    height &= !1;
    if width < 2 || height < 2 {
        width = 2;
        height = 2;
    }

    let mut y_plane = vec![0u8; width * height];
    let mut uv_plane = vec![0u8; width * height / 2];

    let threads = std::thread::available_parallelism().map(|n| n.get()).unwrap_or(1).min(8);
    // Faixas de linhas pares preservam o alinhamento do subsample 2x2 do chroma.
    let band_count = threads.max(1);
    let rows_per_band = ((height / 2 + band_count - 1) / band_count) * 2;
    let bands: Vec<(usize, usize)> = (0..height)
        .step_by(rows_per_band.max(2))
        .map(|start| (start, (start + rows_per_band).min(height)))
        .collect();

    let x_ratio = src_width as f64 / width as f64;
    let y_ratio = src_height as f64 / height as f64;

    let y_slices: Vec<&mut [u8]> = {
        let mut slices = Vec::new();
        let mut rest = &mut y_plane[..];
        for &(start, end) in &bands {
            let take = (end - start) * width;
            let (head, tail) = rest.split_at_mut(take);
            slices.push(head);
            rest = tail;
        }
        slices
    };
    let uv_len_per_row = width; // width/2 pares UV por linha de chroma
    let uv_slices: Vec<&mut [u8]> = {
        let mut slices: Vec<&mut [u8]> = Vec::new();
        let mut rest = &mut uv_plane[..];
        for &(start, end) in &bands {
            let take = ((end - start) / 2) * uv_len_per_row;
            if take == 0 {
                slices.push(&mut []);
                continue;
            }
            let (head, tail) = rest.split_at_mut(take.min(rest.len()));
            slices.push(head);
            rest = tail;
        }
        slices
    };

    std::thread::scope(|scope| {
        for ((y_out, uv_out), &(start, end)) in y_slices.into_iter().zip(uv_slices).zip(bands.iter()) {
            let src = src;
            scope.spawn(move || {
                convert_band(
                    src, src_width, src_height, x_ratio, y_ratio, width, height, start, end, y_out, uv_out,
                );
            });
        }
    });

    let mut nv12 = y_plane;
    nv12.extend_from_slice(&uv_plane);
    (width, height, nv12)
}

fn fit_dimensions(width: usize, height: usize, max_width: usize, max_height: usize) -> (usize, usize) {
    if max_width == 0 || max_height == 0 || (width <= max_width && height <= max_height) {
        return (width, height);
    }
    let scale = (max_width as f64 / width as f64).min(max_height as f64 / height as f64);
    (
        ((width as f64 * scale) as usize).max(2),
        ((height as f64 * scale) as usize).max(2),
    )
}

#[allow(clippy::too_many_arguments)]
fn convert_band(
    src: &[u8],
    src_width: usize,
    src_height: usize,
    x_ratio: f64,
    y_ratio: f64,
    out_width: usize,
    out_height: usize,
    start_row: usize,
    end_row: usize,
    y_out: &mut [u8],
    uv_out: &mut [u8],
) {
    let _ = src_height;
    let _ = out_height;
    for out_y in start_row..end_row {
        let src_y = ((out_y as f64 + 0.5) * y_ratio) as usize;
        let src_row = src_y.min((src_height_max(src, src_width)) - 1) * src_width * 4;
        for out_x in 0..out_width {
            let src_x = ((out_x as f64 + 0.5) * x_ratio) as usize;
            let offset = src_row + src_x.min(src_width - 1) * 4;
            let b = src[offset] as i32;
            let g = src[offset + 1] as i32;
            let r = src[offset + 2] as i32;
            let y = ((66 * r + 129 * g + 25 * b + 128) >> 8) + 16;
            y_out[(out_y - start_row) * out_width + out_x] = y.clamp(0, 255) as u8;
        }
    }

    // Chroma subsamplado 2x2: amostra o pixel central do bloco em vez de
    // média — custo 4x menor e diferença visual irrelevante em conteúdo de
    // desktop nesta escala.
    for out_y in (start_row..end_row).step_by(2) {
        let src_y = ((out_y as f64 + 0.5) * y_ratio) as usize;
        let src_row = src_y.min((src_height_max(src, src_width)) - 1) * src_width * 4;
        for out_x in (0..out_width).step_by(2) {
            let src_x = ((out_x as f64 + 0.5) * x_ratio) as usize;
            let offset = src_row + src_x.min(src_width - 1) * 4;
            let b = src[offset] as i32;
            let g = src[offset + 1] as i32;
            let r = src[offset + 2] as i32;
            let u = ((-38 * r - 74 * g + 112 * b + 128) >> 8) + 128;
            let v = ((112 * r - 94 * g - 18 * b + 128) >> 8) + 128;
            let uv_index = ((out_y - start_row) / 2) * out_width + out_x;
            if uv_index + 1 < uv_out.len() {
                uv_out[uv_index] = u.clamp(0, 255) as u8;
                uv_out[uv_index + 1] = v.clamp(0, 255) as u8;
            }
        }
    }
}

fn src_height_max(src: &[u8], src_width: usize) -> usize {
    src.len() / 4 / src_width.max(1)
}
