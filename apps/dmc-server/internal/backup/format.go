// Package backup implementa o formato criptografado de backups do servidor DMC.
package backup

import (
	"bytes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	formatMagic         = "DMCBKUP1"
	formatName          = "dmc-backup"
	formatVersion       = 1
	cipherName          = "xchacha20-poly1305"
	kdfName             = "argon2id"
	defaultChunkSize    = 1024 * 1024
	maxHeaderSize       = 16 * 1024
	maxChunkSize        = 8 * 1024 * 1024
	minChunkSize        = 64 * 1024
	chunkFinalFlag      = uint32(1 << 31)
	chunkLengthMask     = ^chunkFinalFlag
	argonMemoryKib      = 128 * 1024
	argonIterations     = 4
	argonParallelism    = 2
	argonSaltSize       = 16
	argonKeySize        = 32
	maxCipherChunkSize  = maxChunkSize + chacha20poly1305.Overhead
	minPassphraseRunes  = 12
	maxPassphraseRunes  = 128
	maxArgonMemoryKib   = 256 * 1024
	maxArgonIterations  = 8
	maxArgonParallelism = 4
)

var errInvalidPassphrase = errors.New("a senha do backup deve ter entre 12 e 128 caracteres")

var argonConcurrency = make(chan struct{}, 1)

type encryptionHeader struct {
	Format    string        `json:"format"`
	Version   int           `json:"version"`
	Cipher    string        `json:"cipher"`
	ChunkSize int           `json:"chunk_size"`
	KDF       encryptionKDF `json:"kdf"`
}

type encryptionKDF struct {
	Name        string `json:"name"`
	Salt        []byte `json:"salt"`
	Iterations  uint32 `json:"iterations"`
	MemoryKib   uint32 `json:"memory_kib"`
	Parallelism uint8  `json:"parallelism"`
	KeySize     uint32 `json:"key_size"`
}

// ValidatePassphrase aplica a política mínima da senha local do backup. A senha
// nunca é gravada no servidor; sem ela o conteúdo criptografado não é recuperável.
func ValidatePassphrase(passphrase string) error {
	length := utf8.RuneCountInString(passphrase)
	if length < minPassphraseRunes || length > maxPassphraseRunes {
		return errInvalidPassphrase
	}
	return nil
}

func deriveBackupKey(passphrase string, salt []byte, iterations, memoryKib uint32, parallelism uint8, keySize uint32) []byte {
	argonConcurrency <- struct{}{}
	defer func() { <-argonConcurrency }()
	return argon2.IDKey([]byte(passphrase), salt, iterations, memoryKib, parallelism, keySize)
}

func writeAll(output io.Writer, data []byte) error {
	for len(data) > 0 {
		written, err := output.Write(data)
		if err != nil {
			return err
		}
		if written <= 0 {
			return io.ErrShortWrite
		}
		data = data[written:]
	}
	return nil
}

func associatedData(headerHash []byte, index uint64, final bool) []byte {
	result := make([]byte, 0, len(formatMagic)+sha256.Size+8+1)
	result = append(result, formatMagic...)
	result = append(result, headerHash...)
	var indexBytes [8]byte
	binary.BigEndian.PutUint64(indexBytes[:], index)
	result = append(result, indexBytes[:]...)
	if final {
		result = append(result, 1)
	} else {
		result = append(result, 0)
	}
	return result
}

func writeEncryptedChunk(output io.Writer, aead cipher.AEAD, headerHash []byte, index uint64, plaintext []byte, final bool) error {
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("gerar nonce do backup: %w", err)
	}
	ciphertext := aead.Seal(nil, nonce, plaintext, associatedData(headerHash, index, final))
	if len(ciphertext) > maxCipherChunkSize {
		return errors.New("chunk criptografado excede o limite do formato")
	}
	length := uint32(len(ciphertext))
	if final {
		length |= chunkFinalFlag
	}
	var lengthBytes [4]byte
	binary.BigEndian.PutUint32(lengthBytes[:], length)
	if err := writeAll(output, lengthBytes[:]); err != nil {
		return err
	}
	if err := writeAll(output, nonce); err != nil {
		return err
	}
	return writeAll(output, ciphertext)
}

// Encrypt grava plaintext em output usando XChaCha20-Poly1305 em chunks. Cada
// chunk autentica seu índice, sua marca de finalização e o cabeçalho de KDF,
// impedindo reordenação, truncamento silencioso e substituição de parâmetros.
func Encrypt(passphrase string, plaintext io.Reader, output io.Writer) error {
	if err := ValidatePassphrase(passphrase); err != nil {
		return err
	}
	salt := make([]byte, argonSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("gerar salt do backup: %w", err)
	}
	header := encryptionHeader{
		Format:    formatName,
		Version:   formatVersion,
		Cipher:    cipherName,
		ChunkSize: defaultChunkSize,
		KDF: encryptionKDF{
			Name:        kdfName,
			Salt:        salt,
			Iterations:  argonIterations,
			MemoryKib:   argonMemoryKib,
			Parallelism: argonParallelism,
			KeySize:     argonKeySize,
		},
	}
	headerBytes, err := json.Marshal(header)
	if err != nil {
		return fmt.Errorf("serializar cabeçalho do backup: %w", err)
	}
	key := deriveBackupKey(passphrase, salt, argonIterations, argonMemoryKib, argonParallelism, argonKeySize)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return fmt.Errorf("inicializar criptografia do backup: %w", err)
	}

	if err := writeAll(output, []byte(formatMagic)); err != nil {
		return err
	}
	var headerLength [4]byte
	binary.BigEndian.PutUint32(headerLength[:], uint32(len(headerBytes)))
	if err := writeAll(output, headerLength[:]); err != nil {
		return err
	}
	if err := writeAll(output, headerBytes); err != nil {
		return err
	}
	headerHash := sha256.Sum256(headerBytes)

	buffer := make([]byte, defaultChunkSize)
	index := uint64(0)
	for {
		read, readErr := io.ReadFull(plaintext, buffer)
		final := errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF)
		if read > 0 || final {
			if err := writeEncryptedChunk(output, aead, headerHash[:], index, buffer[:read], final); err != nil {
				return fmt.Errorf("gravar chunk criptografado: %w", err)
			}
			index++
		}
		if readErr == nil {
			continue
		}
		if final {
			return nil
		}
		return fmt.Errorf("ler conteúdo do backup: %w", readErr)
	}
}

func validKDFParameters(kdf encryptionKDF) error {
	if kdf.Name != kdfName || kdf.KeySize != argonKeySize {
		return errors.New("parâmetros de derivação de chave não suportados")
	}
	if len(kdf.Salt) < 16 || len(kdf.Salt) > 64 {
		return errors.New("salt de backup inválido")
	}
	if kdf.Iterations == 0 || kdf.Iterations > maxArgonIterations {
		return errors.New("iterações de Argon2id fora do intervalo suportado")
	}
	if kdf.MemoryKib < 8*1024 || kdf.MemoryKib > maxArgonMemoryKib {
		return errors.New("memória de Argon2id fora do intervalo suportado")
	}
	if kdf.Parallelism == 0 || kdf.Parallelism > maxArgonParallelism {
		return errors.New("paralelismo de Argon2id fora do intervalo suportado")
	}
	return nil
}

// Reader descriptografa streaming no formato DMCBKUP1. A autenticidade de cada
// chunk é verificada antes de qualquer byte do chunk ser entregue ao consumidor.
type Reader struct {
	source     io.Reader
	aead       cipher.AEAD
	chunkSize  int
	headerHash [sha256.Size]byte
	index      uint64
	plaintext  []byte
	finalSeen  bool
	finished   bool
}

func readEncryptionHeader(source io.Reader) (encryptionHeader, [sha256.Size]byte, error) {
	var emptyHash [sha256.Size]byte
	magic := make([]byte, len(formatMagic))
	if _, err := io.ReadFull(source, magic); err != nil {
		return encryptionHeader{}, emptyHash, errors.New("backup inválido ou truncado no cabeçalho")
	}
	if string(magic) != formatMagic {
		return encryptionHeader{}, emptyHash, errors.New("arquivo não é um backup DMC reconhecido")
	}
	var lengthBytes [4]byte
	if _, err := io.ReadFull(source, lengthBytes[:]); err != nil {
		return encryptionHeader{}, emptyHash, errors.New("backup truncado no cabeçalho de criptografia")
	}
	headerLength := binary.BigEndian.Uint32(lengthBytes[:])
	if headerLength == 0 || headerLength > maxHeaderSize {
		return encryptionHeader{}, emptyHash, errors.New("cabeçalho de criptografia inválido")
	}
	headerBytes := make([]byte, headerLength)
	if _, err := io.ReadFull(source, headerBytes); err != nil {
		return encryptionHeader{}, emptyHash, errors.New("backup truncado no cabeçalho de criptografia")
	}
	var header encryptionHeader
	decoder := json.NewDecoder(bytes.NewReader(headerBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&header); err != nil {
		return encryptionHeader{}, emptyHash, errors.New("cabeçalho de criptografia inválido")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return encryptionHeader{}, emptyHash, errors.New("cabeçalho de criptografia possui dados excedentes")
	}
	if header.Format != formatName || header.Version != formatVersion || header.Cipher != cipherName {
		return encryptionHeader{}, emptyHash, errors.New("formato de criptografia de backup não suportado")
	}
	if header.ChunkSize < minChunkSize || header.ChunkSize > maxChunkSize {
		return encryptionHeader{}, emptyHash, errors.New("tamanho de chunk fora do intervalo suportado")
	}
	if err := validKDFParameters(header.KDF); err != nil {
		return encryptionHeader{}, emptyHash, err
	}
	return header, sha256.Sum256(headerBytes), nil
}

// NewReader inicializa a descriptografia. Os parâmetros de KDF possuem limites
// rígidos porque o cabeçalho ainda não pode ser autenticado antes da derivação.
func NewReader(passphrase string, source io.Reader) (*Reader, error) {
	if err := ValidatePassphrase(passphrase); err != nil {
		return nil, err
	}
	header, headerHash, err := readEncryptionHeader(source)
	if err != nil {
		return nil, err
	}
	key := deriveBackupKey(passphrase, header.KDF.Salt, header.KDF.Iterations, header.KDF.MemoryKib, header.KDF.Parallelism, header.KDF.KeySize)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, errors.New("não foi possível inicializar a descriptografia")
	}
	return &Reader{source: source, aead: aead, chunkSize: header.ChunkSize, headerHash: headerHash}, nil
}

func (r *Reader) readChunk() error {
	var lengthBytes [4]byte
	_, err := io.ReadFull(r.source, lengthBytes[:])
	if err != nil {
		if errors.Is(err, io.EOF) && r.finalSeen {
			r.finished = true
			return io.EOF
		}
		if r.finalSeen {
			return errors.New("backup possui dados truncados após o chunk final")
		}
		return errors.New("backup truncado antes do chunk final autenticado")
	}
	if r.finalSeen {
		return errors.New("backup possui dados após o chunk final")
	}
	lengthAndFlags := binary.BigEndian.Uint32(lengthBytes[:])
	final := lengthAndFlags&chunkFinalFlag != 0
	ciphertextLength := lengthAndFlags & chunkLengthMask
	if ciphertextLength < chacha20poly1305.Overhead || ciphertextLength > uint32(r.chunkSize+chacha20poly1305.Overhead) {
		return errors.New("chunk de backup com tamanho inválido")
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := io.ReadFull(r.source, nonce); err != nil {
		return errors.New("backup truncado no nonce do chunk")
	}
	ciphertext := make([]byte, ciphertextLength)
	if _, err := io.ReadFull(r.source, ciphertext); err != nil {
		return errors.New("backup truncado no conteúdo do chunk")
	}
	plaintext, err := r.aead.Open(nil, nonce, ciphertext, associatedData(r.headerHash[:], r.index, final))
	if err != nil {
		return errors.New("senha incorreta ou backup corrompido/adulterado")
	}
	if len(plaintext) == 0 && !final {
		return errors.New("backup contém chunk intermediário vazio")
	}
	r.plaintext = plaintext
	r.index++
	if final {
		r.finalSeen = true
	}
	return nil
}

func (r *Reader) Read(target []byte) (int, error) {
	if len(target) == 0 {
		return 0, nil
	}
	for len(r.plaintext) == 0 {
		if r.finished {
			return 0, io.EOF
		}
		if err := r.readChunk(); err != nil {
			return 0, err
		}
	}
	read := copy(target, r.plaintext)
	r.plaintext = r.plaintext[read:]
	return read, nil
}

// Decrypt copia todo o conteúdo descriptografado para output e só retorna
// sucesso depois de validar o chunk final e a ausência de dados excedentes.
func Decrypt(passphrase string, source io.Reader, output io.Writer) error {
	reader, err := NewReader(passphrase, source)
	if err != nil {
		return err
	}
	_, err = io.Copy(output, reader)
	return err
}
