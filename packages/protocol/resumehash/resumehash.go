// Package resumehash implementa o encadeamento criptográfico usado para validar
// prefixos de transferências de arquivos retomáveis do protocolo agente-servidor.
package resumehash

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
)

const ChunkBytes = 256 * 1024

func Next(previous []byte, offset uint64, data []byte) []byte {
	chunkHash := sha256.Sum256(data)
	result := sha256.New()
	_, _ = result.Write(previous)
	var header [16]byte
	binary.BigEndian.PutUint64(header[:8], offset)
	binary.BigEndian.PutUint64(header[8:], uint64(len(data)))
	_, _ = result.Write(header[:])
	_, _ = result.Write(chunkHash[:])
	return result.Sum(nil)
}

func AdvanceHex(previousHex string, offset uint64, data []byte) (string, error) {
	var previous []byte
	if previousHex != "" {
		decoded, err := hex.DecodeString(previousHex)
		if err != nil || len(decoded) != sha256.Size {
			return "", fmt.Errorf("hash de retomada anterior inválido")
		}
		previous = decoded
	}
	return hex.EncodeToString(Next(previous, offset, data)), nil
}

func ValidHex(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func HashPrefix(reader io.Reader, offset uint64) (string, hash.Hash, error) {
	contentHash := sha256.New()
	if offset == 0 {
		return "", contentHash, nil
	}
	var previous []byte
	buffer := make([]byte, ChunkBytes)
	var position uint64
	for position < offset {
		remaining := offset - position
		chunkSize := len(buffer)
		if remaining < uint64(chunkSize) {
			chunkSize = int(remaining)
		}
		if _, err := io.ReadFull(reader, buffer[:chunkSize]); err != nil {
			return "", nil, fmt.Errorf("não foi possível reler o prefixo para validar a retomada: %w", err)
		}
		chunk := buffer[:chunkSize]
		_, _ = contentHash.Write(chunk)
		previous = Next(previous, position, chunk)
		position += uint64(chunkSize)
	}
	return hex.EncodeToString(previous), contentHash, nil
}
