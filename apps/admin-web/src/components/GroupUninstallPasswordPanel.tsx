import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { GroupUninstallPasswordResponse } from "../types";
import { Alert } from "./ui";
import UninstallPasswordManager from "./UninstallPasswordManager";

// Senha de desinstalação de um grupo de dispositivos: válida para todos os
// membros do grupo, além das senhas global e individuais. Útil para entregar
// ao responsável por um conjunto de máquinas sem expor a chave-mestra global.
export default function GroupUninstallPasswordPanel({ groupId }: { groupId: string }) {
  const { t } = usePreferences();
  const [data, setData] = useState<GroupUninstallPasswordResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");

  const load = useCallback(async () => {
    try {
      const response = await api<GroupUninstallPasswordResponse>(`/device-groups/${encodeURIComponent(groupId)}/uninstall-password`);
      setData(response);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a senha de desinstalação do grupo."));
    } finally {
      setLoading(false);
    }
  }, [groupId, t]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);

  async function setPassword(password: string) {
    setBusy(true);
    setFeedback("");
    try {
      await api<GroupUninstallPasswordResponse>(`/device-groups/${encodeURIComponent(groupId)}/uninstall-password`, { method: "PUT", body: { password } });
      setFeedback(t("Senha de desinstalação do grupo atualizada. Membros online recebem a nova configuração imediatamente; os demais na próxima conexão."));
      await load();
      return true;
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível definir a senha de desinstalação do grupo."));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function removePassword() {
    setBusy(true);
    setFeedback("");
    try {
      await api<GroupUninstallPasswordResponse>(`/device-groups/${encodeURIComponent(groupId)}/uninstall-password`, { method: "DELETE" });
      setFeedback(t("Senha de desinstalação do grupo removida."));
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover a senha de desinstalação do grupo."));
    } finally {
      setBusy(false);
    }
  }

  if (loading && !data) {
    return <p className="text-sm text-slate-400">{t("Carregando senha de desinstalação do grupo...")}</p>;
  }

  return (
    <div className="space-y-3">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {feedback ? <Alert variant="success">{feedback}</Alert> : null}
      {data ? (
        <UninstallPasswordManager view={data.protection} busy={busy} onSet={setPassword} onRemove={removePassword} />
      ) : null}
    </div>
  );
}
