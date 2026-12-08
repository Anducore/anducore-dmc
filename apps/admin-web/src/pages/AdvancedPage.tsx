import { useState } from "react";
import { downloadBackupExport, verifyBackupFile } from "../lib/api";
import type { BackupVerificationResponse } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";
import { formatTimestamp } from "../lib/format";

function validBackupPassphrase(value: string) {
  return Array.from(value).length >= 12 && Array.from(value).length <= 128;
}

export default function AdvancedPage() {
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [backupPassphrase, setBackupPassphrase] = useState("");
  const [backupPassphraseConfirm, setBackupPassphraseConfirm] = useState("");
  const [exportingBackup, setExportingBackup] = useState(false);
  const [verifyPassphrase, setVerifyPassphrase] = useState("");
  const [backupFile, setBackupFile] = useState<File | null>(null);
  const [verifyingBackup, setVerifyingBackup] = useState(false);
  const [backupVerification, setBackupVerification] = useState<BackupVerificationResponse | null>(null);

  async function exportBackup(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    if (!validBackupPassphrase(backupPassphrase)) {
      setError("A senha do backup deve ter entre 12 e 128 caracteres.");
      return;
    }
    if (backupPassphrase !== backupPassphraseConfirm) {
      setError("A confirmação da senha do backup não confere.");
      return;
    }
    setExportingBackup(true);
    try {
      const download = await downloadBackupExport(backupPassphrase);
      const url = window.URL.createObjectURL(download.blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = download.filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => window.URL.revokeObjectURL(url), 1000);
      setBackupPassphrase("");
      setBackupPassphraseConfirm("");
      setNotice("Backup criptografado exportado. Guarde o arquivo e a senha em locais seguros; a senha não pode ser recuperada.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível exportar o backup.");
    } finally {
      setExportingBackup(false);
    }
  }

  async function verifyBackup(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    setBackupVerification(null);
    if (!backupFile) {
      setError("Selecione um arquivo .dmcbackup para verificar.");
      return;
    }
    if (!validBackupPassphrase(verifyPassphrase)) {
      setError("Informe a senha do backup com 12 a 128 caracteres.");
      return;
    }
    setVerifyingBackup(true);
    try {
      const result = await verifyBackupFile<BackupVerificationResponse>(verifyPassphrase, backupFile);
      setBackupVerification(result);
      setVerifyPassphrase("");
      setNotice("Backup íntegro e autêntico. O banco SQLite passou na verificação de integridade.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível verificar o backup.");
    } finally {
      setVerifyingBackup(false);
    }
  }

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Avançado</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">Operações avançadas</h1>
        <p className="mt-2 text-sm text-slate-400 sm:text-base">Backup, verificação e restauração de dados do servidor.</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}

      <Card className="p-4 sm:p-6">
        <h2 className="text-lg font-semibold">Backup criptografado</h2>
        <p className="mt-1 text-sm text-slate-400">
          Exporte um snapshot consistente do banco SQLite protegido por XChaCha20-Poly1305 com chave derivada da senha por Argon2id. A senha não é armazenada e não pode ser recuperada.
        </p>
        <div className="mt-5 grid gap-6 lg:grid-cols-2">
          <form className="space-y-4 rounded-xl border border-slate-800 bg-slate-950/40 p-4" onSubmit={exportBackup}>
            <h3 className="font-semibold text-slate-100">Exportar backup manual</h3>
            <TextField label="Senha do backup" type="password" value={backupPassphrase} onChange={(event) => setBackupPassphrase(event.target.value)} autoComplete="new-password" minLength={12} maxLength={128} required hint="Use uma senha forte exclusiva e guarde-a fora do servidor." />
            <TextField label="Confirmar senha" type="password" value={backupPassphraseConfirm} onChange={(event) => setBackupPassphraseConfirm(event.target.value)} autoComplete="new-password" minLength={12} maxLength={128} required />
            <PrimaryButton loading={exportingBackup} type="submit">Baixar backup criptografado</PrimaryButton>
            <p className="text-xs text-amber-200/90">Sem esta senha o backup não poderá ser restaurado nem verificado futuramente.</p>
          </form>

          <form className="space-y-4 rounded-xl border border-slate-800 bg-slate-950/40 p-4" onSubmit={verifyBackup}>
            <h3 className="font-semibold text-slate-100">Verificar arquivo de backup</h3>
            <label className="block">
              <span className="mb-2 block text-sm font-medium text-slate-200">Arquivo .dmcbackup</span>
              <input
                type="file"
                accept=".dmcbackup,application/octet-stream"
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-300 file:mr-3 file:rounded-md file:border-0 file:bg-cyan-700 file:px-3 file:py-1.5 file:text-white"
                onChange={(event) => {
                  setBackupFile(event.target.files?.[0] ?? null);
                  setBackupVerification(null);
                }}
                required
              />
            </label>
            <TextField label="Senha do backup" type="password" value={verifyPassphrase} onChange={(event) => setVerifyPassphrase(event.target.value)} autoComplete="off" minLength={12} maxLength={128} required />
            <PrimaryButton loading={verifyingBackup} type="submit">Verificar integridade</PrimaryButton>
            {backupVerification ? (
              <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-sm text-emerald-100">
                <div>Válido • criado em {formatTimestamp(backupVerification.created_at)} • servidor {backupVerification.server_version}</div>
                <div className="mt-1 text-emerald-200/80">Banco: {(backupVerification.database_size_bytes / 1024).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} KiB</div>
                <code className="mt-2 block break-all text-xs text-emerald-100/80">SHA-256 do banco: {backupVerification.database_sha256}</code>
              </div>
            ) : null}
          </form>
        </div>
      </Card>
    </div>
  );
}
