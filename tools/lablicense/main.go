// lablicense emite uma licença de laboratório para um servidor DMC de
// desenvolvimento: gera um par Ed25519 local, assina um token de licença
// com o mesmo formato do portal comercial e grava license_state coerente
// no banco informado. Uso:
//
//	go run ./tools/lablicense <caminho-do-banco.db>
//
// Imprime a chave pública que deve ser configurada no servidor
// (license_public_key / DMC_LICENSE_PUBLIC_KEY) antes do próximo uso.
// Destinado exclusivamente a ambientes de laboratório — produção usa a
// ativação online contra o portal comercial.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"os"
	"time"

	"github.com/superard/anducore-dmc/packages/licensing"
	_ "modernc.org/sqlite"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: lablicense <caminho-do-banco.db>")
		os.Exit(2)
	}
	dbPath := os.Args[1]

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fatal(err)
	}
	pubB64 := base64.RawURLEncoding.EncodeToString(publicKey)

	now := time.Now()
	nowMs := now.UnixMilli()
	expires := now.Add(30 * 24 * time.Hour)

	claims := licensing.Claims{
		Issuer:         "anducore-lab",
		Subject:        "inst_lab",
		Audience:       licensing.Audience,
		IssuedAt:       now.Unix(),
		NotBefore:      now.Unix(),
		ExpiresAt:      expires.Unix(),
		TokenID:        fmt.Sprintf("lab-%d", now.UnixNano()),
		LicenseID:      "lic_lab",
		AccountID:      "acct_lab",
		InstallationID: "inst_lab",
		Plan:           "lab",
		DeviceLimit:    100,
		LicenseVersion: 1,
	}
	token, err := licensing.Sign(claims, privateKey, "lab")
	if err != nil {
		fatal(err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO license_state (
		id, installation_id, account_id, license_id, plan, device_limit, license_version,
		token, issued_at, expires_at, last_validated_at, created_at, updated_at
	) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		installation_id = excluded.installation_id,
		account_id = excluded.account_id,
		license_id = excluded.license_id,
		plan = excluded.plan,
		device_limit = excluded.device_limit,
		license_version = excluded.license_version,
		token = excluded.token,
		issued_at = excluded.issued_at,
		expires_at = excluded.expires_at,
		last_validated_at = excluded.last_validated_at,
		updated_at = excluded.updated_at`,
		claims.InstallationID, claims.AccountID, claims.LicenseID, claims.Plan,
		claims.DeviceLimit, claims.LicenseVersion, token,
		claims.IssuedAt*1000, claims.ExpiresAt*1000, nowMs, nowMs, nowMs)
	if err != nil {
		fatal(err)
	}

	fmt.Printf("licença de laboratório gravada em %s (expira %s)\n", dbPath, expires.Format("2006-01-02"))
	fmt.Printf("configure o servidor com license_public_key:\n%s\n", pubB64)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "lablicense:", err)
	os.Exit(1)
}
