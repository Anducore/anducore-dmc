import { useState } from "react";
import { downloadBackupExport, importBackupFile, verifyBackupFile } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { BackupImportResponse, BackupVerificationResponse } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";
import { formatTimestamp } from "../lib/format";

function validBackupPassphrase(value: string) {
  return Array.from(value).length >= 12 && Array.from(value).length <= 128;
}

export default function AdvancedPage() {
  const { t } = usePreferences();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [backupPassphrase, setBackupPassphrase] = useState("");
  const [backupPassphraseConfirm, setBackupPassphraseConfirm] = useState("");
  const [exportingBackup, setExportingBackup] = useState(false);
  const [verifyPassphrase, setVerifyPassphrase] = useState("");
  const [backupFile, setBackupFile] = useState<File | null>(null);
  const [verifyingBackup, setVerifyingBackup] = useState(false);
  const [backupVerification, setBackupVerification] = useState<BackupVerificationResponse | null>(null);
  const [importPassphrase, setImportPassphrase] = useState("");
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importConfirmation, setImportConfirmation] = useState("");
  const [importingBackup, setImportingBackup] = useState(false);
  const [backupImport, setBackupImport] = useState<BackupImportResponse | null>(null);

  async function exportBackup(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    if (!validBackupPassphrase(backupPassphrase)) {
      setError(t("A senha do backup deve ter entre 12 e 128 caracteres."));
      return;
    }
    if (backupPassphrase !== backupPassphraseConfirm) {
      setError(t("A confirmação da senha do backup não confere."));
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
      setNotice(t("Backup criptografado exportado. Guarde o arquivo e a senha em locais seguros; a senha não pode ser recuperada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível exportar o backup."));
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
      setError(t("Selecione um arquivo .dmcbackup para verificar."));
      return;
    }
    if (!validBackupPassphrase(verifyPassphrase)) {
      setError(t("Informe a senha do backup com 12 a 128 caracteres."));
      return;
    }
    setVerifyingBackup(true);
    try {
      const result = await verifyBackupFile<BackupVerificationResponse>(verifyPassphrase, backupFile);
      setBackupVerification(result);
      setVerifyPassphrase("");
      setNotice(t("Backup íntegro e autêntico. O banco SQLite passou na verificação de integridade."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível verificar o backup."));
    } finally {
      setVerifyingBackup(false);
    }
  }

  async function importBackup(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    setBackupImport(null);
    if (!importFile) {
      setError(t("Selecione um arquivo .dmcbackup para importar."));
      return;
    }
    if (!validBackupPassphrase(importPassphrase)) {
      setError(t("Informe a senha do backup com 12 a 128 caracteres."));
      return;
    }
    if (importConfirmation !== "RESTAURAR") {
      setError(t("Digite RESTAURAR para confirmar a substituição do banco atual."));
      return;
    }
    setImportingBackup(true);
    try {
      const result = await importBackupFile<BackupImportResponse>(importPassphrase, importFile, importConfirmation);
      setBackupImport(result);
      setImportPassphrase("");
      setImportConfirmation("");
      setNotice(t("Backup importado e banco restaurado. Agentes conectados foram desconectados para reautenticação; se a sessão atual não existir no backup, faça login novamente com as credenciais restauradas."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível importar o backup."));
    } finally {
      setImportingBackup(false);
    }
  }

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Avançado")}</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">{t("Operações avançadas")}</h1>
        <p className="mt-2 text-sm text-slate-400 sm:text-base">{t("Backup, verificação e restauração de dados do servidor.")}</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}

      <Card className="p-4 sm:p-6">
        <h2 className="text-lg font-semibold">{t("Backup criptografado")}</h2>
        <p className="mt-1 text-sm text-slate-400">
          {t("Exporte um snapshot consistente do banco SQLite protegido por XChaCha20-Poly1305 com chave derivada da senha por Argon2id. A senha não é armazenada e não pode ser recuperada.")}
        </p>
        <div className="mt-5 grid gap-6 lg:grid-cols-2">
          <form className="space-y-4 rounded-xl border border-slate-800 bg-slate-950/40 p-4" onSubmit={exportBackup}>
            <h3 className="font-semibold text-slate-100">{t("Exportar backup manual")}</h3>
            <TextField label={t("Senha do backup")} type="password" value={backupPassphrase} onChange={(event) => setBackupPassphrase(event.target.value)} autoComplete="new-password" minLength={12} maxLength={128} required hint={t("Use uma senha forte exclusiva e guarde-a fora do servidor.")} />
            <TextField label={t("Confirmar senha")} type="password" value={backupPassphraseConfirm} onChange={(event) => setBackupPassphraseConfirm(event.target.value)} autoComplete="new-password" minLength={12} maxLength={128} required />
            <PrimaryButton loading={exportingBackup} type="submit">{t("Baixar backup criptografado")}</PrimaryButton>
            <p className="text-xs text-amber-200/90">{t("Sem esta senha o backup não poderá ser restaurado nem verificado futuramente.")}</p>
          </form>

          <form className="space-y-4 rounded-xl border border-slate-800 bg-slate-950/40 p-4" onSubmit={verifyBackup}>
            <h3 className="font-semibold text-slate-100">{t("Verificar arquivo de backup")}</h3>
            <label className="block">
              <span className="mb-2 block text-sm font-medium text-slate-200">{t("Arquivo .dmcbackup")}</span>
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
            <TextField label={t("Senha do backup")} type="password" value={verifyPassphrase} onChange={(event) => setVerifyPassphrase(event.target.value)} autoComplete="off" minLength={12} maxLength={128} required />
            <PrimaryButton loading={verifyingBackup} type="submit">{t("Verificar integridade")}</PrimaryButton>
            {backupVerification ? (
              <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-sm text-emerald-100">
                <div>{t("Válido • criado em {created} • servidor {version}", { created: formatTimestamp(backupVerification.created_at), version: backupVerification.server_version })}</div>
                <div className="mt-1 text-emerald-200/80">{t("Banco: {size} KiB", { size: (backupVerification.database_size_bytes / 1024).toLocaleString(document.documentElement.lang || "pt-BR", { maximumFractionDigits: 1 }) })}</div>
                <code className="mt-2 block break-all text-xs text-emerald-100/80">{t("SHA-256 do banco:")} {backupVerification.database_sha256}</code>
              </div>
            ) : null}
          </form>
        </div>

        <form className="mt-6 space-y-4 rounded-xl border border-red-500/30 bg-red-950/20 p-4" onSubmit={importBackup}>
          <div>
            <h3 className="font-semibold text-red-100">{t("Importar e restaurar backup")}</h3>
            <p className="mt-1 text-sm text-red-100/80">
              {t("Esta operação substitui o banco atual pelo conteúdo do backup. Alterações posteriores ao backup serão perdidas, agentes conectados serão desconectados e a sessão administrativa poderá deixar de existir. Exporte um backup atual antes de continuar.")}
            </p>
          </div>
          <div className="grid gap-4 lg:grid-cols-3">
            <label className="block">
              <span className="mb-2 block text-sm font-medium text-slate-200">{t("Arquivo .dmcbackup")}</span>
              <input
                type="file"
                accept=".dmcbackup,application/octet-stream"
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-300 file:mr-3 file:rounded-md file:border-0 file:bg-red-700 file:px-3 file:py-1.5 file:text-white"
                onChange={(event) => {
                  setImportFile(event.target.files?.[0] ?? null);
                  setBackupImport(null);
                }}
                required
              />
            </label>
            <TextField label={t("Senha do backup")} type="password" value={importPassphrase} onChange={(event) => setImportPassphrase(event.target.value)} autoComplete="off" minLength={12} maxLength={128} required />
            <TextField label={t("Confirmação")} type="text" value={importConfirmation} onChange={(event) => setImportConfirmation(event.target.value)} autoComplete="off" required hint={t("Digite RESTAURAR em letras maiúsculas.")} />
          </div>
          <button className="inline-flex w-full items-center justify-center rounded-lg bg-red-500 px-4 py-2.5 font-semibold text-white transition hover:bg-red-400 focus:outline-none focus:ring-2 focus:ring-red-300 focus:ring-offset-2 focus:ring-offset-slate-950 disabled:cursor-not-allowed disabled:opacity-60" disabled={importingBackup} type="submit">
            {importingBackup ? t("Restaurando...") : t("Importar e substituir banco atual")}
          </button>
          {backupImport ? (
            <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-sm text-emerald-100">
              <div>{t("Restaurado • backup criado em {created} • servidor {version}", { created: formatTimestamp(backupImport.created_at), version: backupImport.server_version })}</div>
              <div className="mt-1 text-emerald-200/80">{t("Banco: {size} KiB • agentes desconectados para reautenticação", { size: (backupImport.database_size_bytes / 1024).toLocaleString(document.documentElement.lang || "pt-BR", { maximumFractionDigits: 1 }) })}</div>
              <code className="mt-2 block break-all text-xs text-emerald-100/80">{t("SHA-256 do banco:")} {backupImport.database_sha256}</code>
              <p className="mt-2 text-xs text-amber-200/90">{t("A configuração efetiva incluída no backup foi validada, mas não é aplicada automaticamente nesta etapa porque caminhos e endereços podem ser específicos da instalação de origem.")}</p>
            </div>
          ) : null}
        </form>
      </Card>
    </div>
  );
}
