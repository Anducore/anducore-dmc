import { useEffect, useMemo, useState } from "react";
import { api } from "../../../lib/api";
import { usePreferences } from "../../../lib/preferences";
import type { Device, DeviceInventory, DeviceStartupProgram, StartupProgramOperation, StartupProgramOperationResponse } from "../../../types";
import { versionAtLeast } from "../../RemoteOperations";
import { Alert, Button, ConfirmDialog, DataTable, StatusBadge, TableHead, TableRow, Td, Th } from "../../ui";
import { DetailBlock, EmptyDetail } from "../shared";

interface PendingToggle {
  program: DeviceStartupProgram;
  operation: "enable" | "disable";
}

interface ActiveOperation {
  id: string;
  programID: string;
  operation: "enable" | "disable";
}

function scopeLabel(scope: string | undefined, t: (message: string) => string) {
  if (scope === "system") return t("Sistema");
  if (scope === "user") return t("Usuário");
  return "—";
}

function mechanismLabel(mechanism: string | undefined) {
  switch (mechanism) {
    case "registry_run":
      return "Registro Run";
    case "registry_runonce":
      return "Registro RunOnce";
    case "xdg_autostart":
      return "XDG autostart";
    default:
      return mechanism || "—";
  }
}

function startupStateLabel(enabled: boolean | undefined, t: (message: string) => string) {
  return enabled ? t("Habilitado") : t("Desabilitado");
}

function operationNotice(operation: ActiveOperation, programName: string, t: (message: string, replacements?: Record<string, string | number>) => string) {
  return operation.operation === "disable"
    ? t("{name} foi desabilitado da inicialização.", { name: programName })
    : t("{name} foi habilitado na inicialização.", { name: programName });
}

export default function StartupProgramsSection({ device, inventory, isAdmin }: { device: Device; inventory: DeviceInventory | null; isAdmin: boolean }) {
  const { t } = usePreferences();
  const startupInventory = inventory?.startupPrograms;
  const allPrograms = useMemo(() => startupInventory?.items ?? [], [startupInventory]);
  const [programFilter, setProgramFilter] = useState("");
  const [confirmToggle, setConfirmToggle] = useState<PendingToggle | null>(null);
  const [activeOperation, setActiveOperation] = useState<ActiveOperation | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [localPrograms, setLocalPrograms] = useState<Record<string, DeviceStartupProgram>>({});

  useEffect(() => {
    setConfirmToggle(null);
    setActiveOperation(null);
    setBusy(false);
    setError("");
    setNotice("");
    setLocalPrograms({});
    setProgramFilter("");
  }, [device.id]);

  useEffect(() => {
    if (!activeOperation) {
      return;
    }
    const currentOperation = activeOperation;
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const response = await api<StartupProgramOperationResponse>(`/devices/${encodeURIComponent(device.id)}/startup-program-operations/${encodeURIComponent(currentOperation.id)}`);
          const operation = response.operation;
          if (operation.state === "running") {
            setActiveOperation({ ...currentOperation });
            return;
          }
          setActiveOperation(null);
          if (operation.state === "completed") {
            if (operation.program?.id) {
              setLocalPrograms((current) => ({ ...current, [operation.program!.id!]: operation.program! }));
            }
            const name = operation.program?.name || allPrograms.find((item) => item.id === operation.program_id)?.name || operation.program_id;
            setNotice(operationNotice(currentOperation, name, t));
            setError("");
          } else {
            setError(operation.error || t("A alteração do programa de inicialização falhou."));
            setNotice("");
          }
        } catch (cause) {
          setActiveOperation(null);
          setError(cause instanceof Error ? cause.message : t("Não foi possível consultar a operação do programa de inicialização."));
        }
      })();
    }, 650);
    return () => window.clearTimeout(timer);
  }, [activeOperation, allPrograms, device.id, t]);

  const programs = useMemo(() => {
    const merged = allPrograms.map((item) => item.id && localPrograms[item.id] ? localPrograms[item.id] : item);
    const query = programFilter.trim().toLowerCase();
    const filtered = query
      ? merged.filter((item) =>
        (item.name ?? "").toLowerCase().includes(query)
        || (item.command ?? "").toLowerCase().includes(query)
        || (item.location ?? "").toLowerCase().includes(query)
        || (item.user ?? "").toLowerCase().includes(query)
      )
      : merged;
    return [...filtered].sort((left, right) => (left.name ?? "").localeCompare(right.name ?? "", undefined, { sensitivity: "base" }));
  }, [allPrograms, localPrograms, programFilter]);

  const enabledCount = useMemo(() => allPrograms.filter((item) => item.enabled).length, [allPrograms]);
  const platformSupported = device.os_type?.toLowerCase() === "windows" || device.os_type?.toLowerCase() === "linux";
  const agentSupported = versionAtLeast(device.agent_version, 0, 2, 16);
  const canUseInventory = platformSupported && agentSupported;
  const canOperate = isAdmin && device.status === "online" && canUseInventory && !activeOperation;

  let inventoryMessage = "";
  if (!platformSupported) {
    inventoryMessage = t("O gerenciamento de programas de inicialização está disponível apenas para agentes Windows e Linux nesta etapa.");
  } else if (!agentSupported) {
    inventoryMessage = t("Requer agente 0.2.16 ou superior. Atualize o agente para coletar e alterar programas de inicialização.");
  } else if (startupInventory?.collectionState === "unsupported") {
    inventoryMessage = t("A plataforma do agente não suporta esta coleta.");
  } else if (startupInventory?.collectionState === "unavailable") {
    inventoryMessage = t("A coleta desta fonte ficou temporariamente indisponível no agente.");
  }

  async function submitToggle() {
    if (!confirmToggle || busy) {
      return;
    }
    setBusy(true);
    try {
      const response = await api<StartupProgramOperationResponse>(`/devices/${encodeURIComponent(device.id)}/startup-program-operations`, {
        method: "POST",
        body: {
          program_id: confirmToggle.program.id,
          operation: confirmToggle.operation,
        },
      });
      const operation: StartupProgramOperation = response.operation;
      setActiveOperation({ id: operation.id, programID: operation.program_id, operation: confirmToggle.operation });
      setConfirmToggle(null);
      setNotice(t("Solicitação enviada ao agente. Aguardando confirmação da alteração..."));
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível enviar a alteração ao agente."));
      setNotice("");
    } finally {
      setBusy(false);
    }
  }

  return (
    <DetailBlock
      title={t("Programas de inicialização")}
      description={allPrograms.length > 0
        ? t("{enabled} habilitados de {total} itens reportados", { enabled: enabledCount, total: allPrograms.length })
        : t("Itens que iniciam automaticamente no logon ou na inicialização, conforme suporte do agente.")}
      actions={allPrograms.length > 0 ? (
        <input
          type="search"
          value={programFilter}
          onChange={(event) => setProgramFilter(event.target.value)}
          placeholder={t("Filtrar programas...")}
          className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-slate-200 placeholder-slate-500 focus:border-cyan-500 focus:outline-none sm:w-56"
        />
      ) : undefined}
    >
      {inventoryMessage ? <div className="mb-4"><Alert variant="info">{inventoryMessage}</Alert></div> : null}
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant={activeOperation ? "info" : "success"}>{notice}</Alert></div> : null}
     
      {startupInventory?.collectionState === "partial" ? (
        <div className="mb-4">
          <Alert variant="info">
            {t("Inventário parcial: algumas fontes de inicialização não puderam ser lidas ou ainda não são cobertas pelo agente.")}
          </Alert>
        </div>
      ) : null}

      {!startupInventory || allPrograms.length === 0 ? (
        <EmptyDetail>
          {canUseInventory
            ? t("Nenhum programa de inicialização foi reportado. A cobertura atual inclui entradas Run/RunOnce do Registro do Windows e arquivos XDG autostart do Linux.")
            : t("Nenhum inventário de programas de inicialização está disponível para este agente.")}
        </EmptyDetail>
      ) : (
        <>
          <div className="max-h-96 overflow-y-auto">
            <DataTable minWidth="58rem">
              <TableHead>
                <tr>
                  <Th>{t("Programa")}</Th>
                  <Th>{t("Escopo")}</Th>
                  <Th>{t("Mecanismo")}</Th>
                  <Th>{t("Estado")}</Th>
                  {isAdmin ? <Th>{t("Ação")}</Th> : null}
                </tr>
              </TableHead>
              <tbody className="divide-y divide-slate-800">
                {programs.slice(0, 200).map((program) => {
                  const nextOperation = program.enabled ? "disable" : "enable";
                  const rowBusy = activeOperation?.programID === program.id || (busy && confirmToggle?.program.id === program.id);
                  return (
                    <TableRow key={program.id || `${program.mechanism}:${program.location}:${program.name}`}>
                      <Td className="max-w-sm break-words">
                        <span className="font-medium text-slate-100">{program.name || "—"}</span>
                        {program.command ? <span className="mt-1 block break-all font-mono text-xs text-slate-500">{program.command}</span> : null}
                        {!isAdmin ? <span className="mt-1 block text-xs text-slate-600">{t("Comando visível somente para administradores.")}</span> : null}
                      </Td>
                      <Td className="whitespace-nowrap text-xs text-slate-400">
                        {scopeLabel(program.scope, t)}
                        {program.user ? <span className="block text-slate-500">{program.user}</span> : null}
                      </Td>
                      <Td className="max-w-56 break-all text-xs text-slate-400">
                        {mechanismLabel(program.mechanism)}
                        {program.location ? <span className="mt-1 block font-mono text-slate-600">{program.location}</span> : null}
                      </Td>
                      <Td><StatusBadge tone={program.enabled ? "success" : "neutral"}>{startupStateLabel(program.enabled, t)}</StatusBadge></Td>
                      {isAdmin ? (
                        <Td>
                          {program.canToggle ? (
                            <Button
                              type="button"
                              size="sm"
                              variant={program.enabled ? "danger" : "secondary"}
                              disabled={!canOperate || !program.id}
                              loading={rowBusy}
                              onClick={() => setConfirmToggle({ program, operation: nextOperation })}
                            >
                              {program.enabled ? t("Desabilitar") : t("Habilitar")}
                            </Button>
                          ) : (
                            <span className="text-xs text-slate-500">{t("Somente leitura")}</span>
                          )}
                        </Td>
                      ) : null}
                    </TableRow>
                  );
                })}
              </tbody>
            </DataTable>
            {programs.length > 200 ? <p className="mt-2 text-xs text-slate-500">{t("Mostrando os primeiros 200 de {count} programas filtrados.", { count: programs.length })}</p> : null}
          </div>
          {startupInventory.missingSources?.length ? (
            <details className="mt-3 rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2 text-xs text-slate-400">
              <summary className="cursor-pointer text-slate-300">{t("Cobertura e fontes não incluídas")}</summary>
              <ul className="mt-2 list-disc space-y-1 pl-5">
                {startupInventory.missingSources.map((source) => <li key={source}>{source}</li>)}
              </ul>
              <p className="mt-2 text-slate-500">{t("Exclusão permanente, tarefas agendadas e outras fontes não reversíveis não são alteradas nesta etapa.")}</p>
            </details>
          ) : null}
        </>
      )}

      {confirmToggle ? (
        <ConfirmDialog
          title={confirmToggle.operation === "disable" ? t("Desabilitar programa na inicialização?") : t("Habilitar programa na inicialização?")}
          description={confirmToggle.operation === "disable"
            ? t("{name} não será iniciado automaticamente nos próximos logons ou inicializações. A alteração é reversível e será registrada em auditoria; arquivos do programa não serão excluídos.", { name: confirmToggle.program.name || t("Este programa") })
            : t("{name} voltará a iniciar automaticamente nos próximos logons ou inicializações. A alteração será registrada em auditoria.", { name: confirmToggle.program.name || t("Este programa") })}
          confirmLabel={confirmToggle.operation === "disable" ? t("Desabilitar") : t("Habilitar")}
          destructive={confirmToggle.operation === "disable"}
          busy={busy}
          onConfirm={() => void submitToggle()}
          onCancel={() => setConfirmToggle(null)}
        >
          <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/60 px-3 py-2.5 text-sm text-slate-300">
            <p className="font-medium text-slate-100">{confirmToggle.program.name}</p>
            <p className="mt-1 break-all font-mono text-xs text-slate-500">{confirmToggle.program.command || confirmToggle.program.location}</p>
          </div>
        </ConfirmDialog>
      ) : null}
    </DetailBlock>
  );
}
