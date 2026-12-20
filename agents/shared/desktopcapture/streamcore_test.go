package desktopcapture

import (
	"bytes"
	"image"
	"testing"
)

func TestStreamDifferFirstFrameIsKeyframe(t *testing.T) {
	differ := newStreamDiffer()
	frame := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	tiles, keyframe := differ.diff(frame)
	if !keyframe {
		t.Fatal("primeiro frame deve ser keyframe")
	}
	// 128x128 em tiles de 64 = 2x2 = 4 tiles
	if len(tiles) != 4 {
		t.Fatalf("keyframe 128x128 deve ter 4 tiles, veio %d", len(tiles))
	}
}

func TestStreamDifferDetectsChangedTile(t *testing.T) {
	differ := newStreamDiffer()
	first := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	differ.diff(first)

	second := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	copy(second.Pix, first.Pix)
	// Altera um pixel no tile (1,0) — x=70, y=10
	offset := second.PixOffset(70, 10)
	second.Pix[offset] = 255

	tiles, keyframe := differ.diff(second)
	if keyframe {
		t.Fatal("frame com mesmas dimensões não deve ser keyframe")
	}
	if len(tiles) != 1 {
		t.Fatalf("deve haver exatamente 1 tile alterado, veio %d", len(tiles))
	}
	if tiles[0][0] != 64 || tiles[0][1] != 0 {
		t.Fatalf("tile alterado em posição incorreta: %v", tiles[0])
	}
}

func TestStreamDifferUnchangedFrameProducesNoTiles(t *testing.T) {
	differ := newStreamDiffer()
	first := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	differ.diff(first)

	second := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	copy(second.Pix, first.Pix)
	tiles, keyframe := differ.diff(second)
	if keyframe {
		t.Fatal("frame sem mudança não deve ser keyframe")
	}
	if len(tiles) != 0 {
		t.Fatalf("frame sem mudança não deve produzir tiles, veio %d", len(tiles))
	}
}

func TestStreamDifferDimensionChangeForcesKeyframe(t *testing.T) {
	differ := newStreamDiffer()
	differ.diff(image.NewNRGBA(image.Rect(0, 0, 128, 128)))
	tiles, keyframe := differ.diff(image.NewNRGBA(image.Rect(0, 0, 200, 100)))
	if !keyframe {
		t.Fatal("mudança de dimensões deve forçar keyframe")
	}
	// 200x100: tilesX=4 (200/64 arredondado), tilesY=2 (100/64) = 8 tiles
	if len(tiles) != 8 {
		t.Fatalf("keyframe 200x100 deve ter 8 tiles, veio %d", len(tiles))
	}
}

func TestStreamDifferKeyframeInterval(t *testing.T) {
	differ := newStreamDiffer()
	frame := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	differ.diff(frame)
	keyframes := 0
	for i := 0; i < streamKeyframeInterval+5; i++ {
		next := image.NewNRGBA(image.Rect(0, 0, 128, 128))
		copy(next.Pix, frame.Pix)
		_, keyframe := differ.diff(next)
		if keyframe {
			keyframes++
		}
	}
	if keyframes == 0 {
		t.Fatal("keyframe periódico deve ocorrer dentro do intervalo configurado")
	}
}

func TestStreamFrameRoundtrip(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for i := range source.Pix {
		source.Pix[i] = byte(i % 251)
	}
	tiles := [][4]int{{0, 0, 64, 64}, {64, 64, 64, 64}}
	metas, payloads, err := encodeStreamTiles(source, tiles, 75)
	if err != nil {
		t.Fatalf("codificar tiles: %v", err)
	}
	if len(metas) != 2 || len(payloads) != 2 {
		t.Fatal("quantidade de tiles/payloads incorreta")
	}

	meta := streamFrameMeta{Sequence: 7, Width: 128, Height: 128, Keyframe: true, Tiles: metas, CaptureMS: 12, EncodeMS: 34}
	var buffer bytes.Buffer
	if err := writeStreamFrame(&buffer, meta, payloads); err != nil {
		t.Fatalf("escrever frame: %v", err)
	}
	readMeta, readPayloads, err := readStreamFrame(&buffer)
	if err != nil {
		t.Fatalf("ler frame: %v", err)
	}
	if readMeta.Sequence != 7 || readMeta.Width != 128 || readMeta.Height != 128 || !readMeta.Keyframe {
		t.Fatalf("metadados não sobreviveram ao roundtrip: %+v", readMeta)
	}
	if readMeta.CaptureMS != 12 || readMeta.EncodeMS != 34 {
		t.Fatal("tempos de captura/encode não sobreviveram ao roundtrip")
	}
	if len(readPayloads) != 2 {
		t.Fatal("payloads não sobreviveram ao roundtrip")
	}
	for index := range payloads {
		if !bytes.Equal(payloads[index], readPayloads[index]) {
			t.Fatalf("payload %d difere após roundtrip", index)
		}
	}
}

func TestReadStreamFrameRejectsOversizedMeta(t *testing.T) {
	var buffer bytes.Buffer
	buffer.Write([]byte{0xff, 0xff, 0xff, 0xff})
	if _, _, err := readStreamFrame(&buffer); err == nil {
		t.Fatal("metadados acima do limite devem ser recusados")
	}
}

func TestScaleStreamSourceDownscale(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 3840, 2160))
	scaled := scaleStreamSource(source, 1920, 1080)
	if scaled.Rect.Dx() != 1920 || scaled.Rect.Dy() != 1080 {
		t.Fatalf("redução incorreta: %dx%d", scaled.Rect.Dx(), scaled.Rect.Dy())
	}
}

func TestScaleStreamSourceKeepsSmall(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 800, 600))
	scaled := scaleStreamSource(source, 1920, 1080)
	if scaled.Rect.Dx() != 800 || scaled.Rect.Dy() != 600 {
		t.Fatalf("imagem pequena não deve ser ampliada: %dx%d", scaled.Rect.Dx(), scaled.Rect.Dy())
	}
}

func TestNormalizeStreamParamsClamps(t *testing.T) {
	params := normalizeStreamParams(streamParams{FPS: 60, Quality: 100, MaxWidth: 99999, MaxHeight: 0})
	if params.FPS != streamMaximumFPS {
		t.Fatalf("fps deve ser limitado a %d, veio %d", streamMaximumFPS, params.FPS)
	}
	if params.Quality != maximumJPEGQuality {
		t.Fatalf("qualidade deve ser limitada a %d, veio %d", maximumJPEGQuality, params.Quality)
	}
	if params.MaxWidth != maximumMaxWidth {
		t.Fatal("largura deve ser limitada")
	}
	if params.MaxHeight != defaultMaxHeight {
		t.Fatal("altura zero deve usar padrão")
	}
}
