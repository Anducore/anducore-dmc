import { useState } from "react";
import { usePreferences } from "../lib/preferences";
import type { UninstallPasswordView } from "../types";
import { Alert, Button, ConfirmDialog, TextField } from "./ui";

// Gerencia a senha de desinstalação de um escopo (global, grupo ou
// dispositivo). O servidor nunca devolve a senha nem o verificador — apenas
// se há senha definida e quando foi alterada. Definir novamente substitui a
// senha anterior; remover desativa o nível.
export default function UninstallPasswordManager({
  view,
  busy,
  onSet,
  onRemove,
}: {
  view: UninstallPasswordView;
  busy: boolean;
  onSet: (password: string) => Promise<boolean>;
  onRemove: () => Promise<void>;
}) {
  const { t } = usePreferences();
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [localError, setLocalError] = useState("");
  const [confirmRemoval, setConfirmRemoval] = useState(false);
  const [removing, setRemoving] = useState(false);

  async function submit() {
    setLocalError("");
    if (password.length < 8) {
      setLocalError(t("A senha de desinstalação deve ter pelo menos 8 caracteres."));
      return;
    }
    if (password !== confirmation) {
      setLocalError(t("A confirmação não confere com a senha informada."));
      return;
    }
    const changed = await onSet(password);
    if (changed) {
      setPassword("");
      setConfirmation("");
    }
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span className="text-slate-500">{t("Situação")}:</span>
        {view.active ? (
          <span className="font-medium text-cyan-200">{t("Senha definida — proteção ativa neste nível")}</span>
        ) : (
          <span className="font-medium text-slate-300">{t("Sem senha — nível desativado")}</span>
        )}
        {view.active && view.updated_at ? (
          <span className="text-xs text-slate-500">{t("alterada em {timestamp}", { timestamp: new Date(view.updated_at).toLocaleString() })}</span>
        ) : null}
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        <TextField
          label={view.active ? t("Nova senha de desinstalação") : t("Senha de desinstalação")}
          type="password"
          value={password}
          disabled={busy}
          autoComplete="new-password"
          onChange={(event) => setPassword(event.target.value)}
          hint={t("Mínimo de 8 caracteres. Somente o verificador bcrypt é armazenado; a senha nunca é exibida ou recuperável pelo servidor.")}
        />
        <TextField
          label={t("Confirmar a senha")}
          type="password"
          value={confirmation}
          disabled={busy}
          autoComplete="new-password"
          onChange={(event) => setConfirmation(event.target.value)}
        />
      </div>

      {localError ? <Alert variant="error">{localError}</Alert> : null}

      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" loading={busy} disabled={busy || password === ""} onClick={() => void submit()}>
          {view.active ? t("Substituir senha") : t("Definir senha e ativar")}
        </Button>
        {view.active ? (
          <Button type="button" size="sm" variant="ghost" className="text-red-300 hover:text-red-200" disabled={busy} onClick={() => setConfirmRemoval(true)}>
            {t("Remover senha e desativar nível")}
          </Button>
        ) : null}
      </div>

      {confirmRemoval ? (
        <ConfirmDialog
          title={t("Remover senha de desinstalação")}
          description={t("Os agentes deixarão de exigir esta senha para desinstalação assim que receberem a nova configuração. Outros níveis ativos (global, grupos ou dispositivo) continuam protegendo normalmente.")}
          confirmLabel={t("Remover senha")}
          destructive
          busy={removing}
          onCancel={() => setConfirmRemoval(false)}
          onConfirm={() => {
            setRemoving(true);
            void onRemove().finally(() => {
              setRemoving(false);
              setConfirmRemoval(false);
            });
          }}
        />
      ) : null}
    </div>
  );
}
