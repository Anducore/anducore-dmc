//! Conversão BGRA→NV12 com redução de escala opcional, BT.601 limited range —
//! o padrão de vídeo dos encoders H.264.
//!
//! Duas disciplinas de custo:
//! - paralelismo em faixas de linhas entre os núcleos disponíveis quando o
//!   volume de trabalho é grande (tela cheia em movimento);
//! - conversão dirty-aware: linhas cuja fonte não mudou desde o quadro
//!   anterior não são reconvertidas. A correção é exata pelo mapeamento
//!   nearest-neighbor linha a linha — cada linha de saída depende de
//!   exatamente uma linha fonte — e o buffer NV12 persistente preserva o
//!   conteúdo correto das linhas limpas. Em desktop quase estático, o caso
//!   dominante do uso real, o custo de conversão cai para perto de zero.

/// Converte um quadro BGRA para NV12 completo. Retorna (width, height, nv12).
/// Mantida para testes e para o backend GDI, que não tem informação de dirty.
pub fn bgra_to_nv12(
    src: &[u8],
    src_width: usize,
    src_height: usize,
    max_width: usize,
    max_height: usize,
) -> (usize, usize, Vec<u8>) {
    let mut out = Vec::new();
    let (width, height) = bgra_to_nv12_into(src, src_width, src_height, max_width, max_height, None, &mut out);
    (width, height, out)
}

/// Dimensões de saída para uma conversão com estes parâmetros — exposta para
/// que o chamador saiba quando precisa forçar conversão completa (mudança de
/// dimensão invalida o conteúdo preservado do buffer).
pub fn output_dimensions(
    src_width: usize,
    src_height: usize,
    max_width: usize,
    max_height: usize,
) -> (usize, usize) {
    let (mut width, mut height) = fit_dimensions(src_width, src_height, max_width, max_height);
    width &= !1;
    height &= !1;
    if width < 2 || height < 2 {
        width = 2;
        height = 2;
    }
    (width, height)
}

/// Converte para dentro de `nv12_out` persistente, recomputando apenas as
/// linhas de saída cuja linha fonte consta em `dirty_src_rows` (None = tudo).
/// Se as dimensões de saída mudarem ou o buffer estiver vazio, converte tudo.
/// Retorna as dimensões de saída.
pub fn bgra_to_nv12_into(
    src: &[u8],
    src_width: usize,
    src_height: usize,
    max_width: usize,
    max_height: usize,
    dirty_src_rows: Option<&[bool]>,
    nv12_out: &mut Vec<u8>,
) -> (usize, usize) {
    let (width, height) = output_dimensions(src_width, src_height, max_width, max_height);
    let required_len = width * height * 3 / 2;
    let dirty = if nv12_out.len() != required_len {
        nv12_out.clear();
        nv12_out.resize(required_len, 0);
        None // buffer novo: tudo precisa ser convertido
    } else {
        dirty_src_rows
    };

    let x_ratio = src_width as f64 / width as f64;
    let y_ratio = src_height as f64 / height as f64;

    // Fração suja decide o caminho: pouco trabalho não paga o custo de
    // spawnar threads; muito trabalho exige o paralelismo.
    let dirty_fraction = match dirty {
        None => 1.0,
        Some(rows) => {
            let dirty_count = rows.iter().filter(|&&d| d).count();
            dirty_count as f64 / rows.len().max(1) as f64
        }
    };

    if dirty_fraction < 0.35 {
        convert_range_sequential(
            src, src_width, x_ratio, y_ratio, width, 0, height, dirty, nv12_out,
        );
        return (width, height);
    }

    let threads = std::thread::available_parallelism().map(|n| n.get()).unwrap_or(1).min(8);
    // Faixas de linhas pares preservam o alinhamento do subsample 2x2 do chroma.
    let band_count = threads.max(1);
    let rows_per_band = ((height / 2 + band_count - 1) / band_count) * 2;
    let bands: Vec<(usize, usize)> = (0..height)
        .step_by(rows_per_band.max(2))
        .map(|start| (start, (start + rows_per_band).min(height)))
        .collect();

    // Fatias disjuntas por faixa sobre os dois planos do buffer persistente.
    // O layout NV12 é plano Y completo seguido de UV intercalado; cada faixa
    // ocupa um intervalo contíguo em cada plano, então os splits são exatos.
    let y_plane_len = width * height;
    let band_count_actual = bands.len();
    let mut y_slices: Vec<&mut [u8]> = Vec::with_capacity(band_count_actual);
    let mut uv_slices: Vec<&mut [u8]> = Vec::with_capacity(band_count_actual);
    {
        let (y_plane, uv_plane) = nv12_out.split_at_mut(y_plane_len);
        let mut y_rest = &mut y_plane[..];
        let mut uv_rest = &mut uv_plane[..];
        for &(start, end) in &bands {
            let y_take = (end - start) * width;
            let (y_head, y_tail) = y_rest.split_at_mut(y_take.min(y_rest.len()));
            y_slices.push(y_head);
            y_rest = y_tail;
            let uv_take = ((end - start) / 2) * width;
            let (uv_head, uv_tail) = uv_rest.split_at_mut(uv_take.min(uv_rest.len()));
            uv_slices.push(uv_head);
            uv_rest = uv_tail;
        }
    }

    std::thread::scope(|scope| {
        for ((y_out, uv_out), &(start, end)) in y_slices.into_iter().zip(uv_slices).zip(bands.iter()) {
            let src = src;
            scope.spawn(move || {
                convert_band(
                    src, src_width, x_ratio, y_ratio, width, start, end, dirty, y_out, uv_out,
                );
            });
        }
    });

    (width, height)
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

/// Caminho sequencial para pouco trabalho: opera diretamente sobre o layout
/// NV12 plano sem splits de faixa — as linhas limpas são puladas dentro dos
/// loops, então faixas não importam aqui.
#[allow(clippy::too_many_arguments)]
fn convert_range_sequential(
    src: &[u8],
    src_width: usize,
    x_ratio: f64,
    y_ratio: f64,
    out_width: usize,
    start_row: usize,
    end_row: usize,
    dirty: Option<&[bool]>,
    nv12: &mut [u8],
) {
    let y_plane_len = out_width * (end_row - start_row).max(0) + out_width * start_row;
    let _ = y_plane_len;
    let total_y = out_width * end_row;
    let _ = total_y;
    // Índices absolutos no layout NV12: plano Y completo seguido do UV.
    let nv12_len = nv12.len();
    let height = nv12_len * 2 / 3 / out_width.max(1);
    let y_plane_len = out_width * height;
    let (y_plane, uv_plane) = nv12.split_at_mut(y_plane_len);

    for out_y in start_row..end_row {
        let src_y = ((out_y as f64 + 0.5) * y_ratio) as usize;
        if !row_dirty(dirty, src_y) {
            continue;
        }
        let src_row = src_y.min(src_height_max(src, src_width) - 1) * src_width * 4;
        for out_x in 0..out_width {
            let src_x = ((out_x as f64 + 0.5) * x_ratio) as usize;
            let offset = src_row + src_x.min(src_width - 1) * 4;
            let b = src[offset] as i32;
            let g = src[offset + 1] as i32;
            let r = src[offset + 2] as i32;
            let y = ((66 * r + 129 * g + 25 * b + 128) >> 8) + 16;
            y_plane[out_y * out_width + out_x] = y.clamp(0, 255) as u8;
        }
    }

    for out_y in (start_row..end_row).step_by(2) {
        let src_y = ((out_y as f64 + 0.5) * y_ratio) as usize;
        if !row_dirty(dirty, src_y) {
            continue;
        }
        let src_row = src_y.min(src_height_max(src, src_width) - 1) * src_width * 4;
        for out_x in (0..out_width).step_by(2) {
            let src_x = ((out_x as f64 + 0.5) * x_ratio) as usize;
            let offset = src_row + src_x.min(src_width - 1) * 4;
            let b = src[offset] as i32;
            let g = src[offset + 1] as i32;
            let r = src[offset + 2] as i32;
            let u = ((-38 * r - 74 * g + 112 * b + 128) >> 8) + 128;
            let v = ((112 * r - 94 * g - 18 * b + 128) >> 8) + 128;
            let uv_index = (out_y / 2) * out_width + out_x;
            if uv_index + 1 < uv_plane.len() {
                uv_plane[uv_index] = u.clamp(0, 255) as u8;
                uv_plane[uv_index + 1] = v.clamp(0, 255) as u8;
            }
        }
    }
}

#[inline]
fn row_dirty(dirty: Option<&[bool]>, src_y: usize) -> bool {
    match dirty {
        None => true,
        Some(rows) => rows.get(src_y).copied().unwrap_or(true),
    }
}

#[allow(clippy::too_many_arguments)]
fn convert_band(
    src: &[u8],
    src_width: usize,
    x_ratio: f64,
    y_ratio: f64,
    out_width: usize,
    start_row: usize,
    end_row: usize,
    dirty: Option<&[bool]>,
    y_out: &mut [u8],
    uv_out: &mut [u8],
) {
    for out_y in start_row..end_row {
        let src_y = ((out_y as f64 + 0.5) * y_ratio) as usize;
        if !row_dirty(dirty, src_y) {
            continue;
        }
        let src_row = src_y.min(src_height_max(src, src_width) - 1) * src_width * 4;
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
        if !row_dirty(dirty, src_y) {
            continue;
        }
        let src_row = src_y.min(src_height_max(src, src_width) - 1) * src_width * 4;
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
