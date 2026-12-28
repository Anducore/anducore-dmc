import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceNote, DeviceNoteResponse, DeviceNotesResponse, User } from "../types";
import { Alert, Button, ConfirmDialog, EmptyState, Panel } from "./ui";

const maxNoteLength = 4000;

interface DeviceNotesPanelProps {
  device: Device;
  currentUserId: string;
  currentUserRole: User["role"];
}

function noteAuthor(note: DeviceNote) {
  return note.created_by_display_name || note.created_by_username || note.created_by_user_id;
}

function noteEditor(note: DeviceNote) {
  return note.updated_by_display_name || note.updated_by_username || note.updated_by_user_id || "";
}

export default function DeviceNotesPanel({ device, currentUserId, currentUserRole }: DeviceNotesPanelProps) {
  const { t } = usePreferences();
  const [notes, setNotes] = useState<DeviceNote[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [newNote, setNewNote] = useState("");
  const [creating, setCreating] = useState(false);
  const [editingId, setEditingId] = useState("");
  const [editingContent, setEditingContent] = useState("");
  const [busyNoteId, setBusyNoteId] = useState("");
  const [notePendingDelete, setNotePendingDelete] = useState<DeviceNote | null>(null);

  const canWrite = currentUserRole === "admin" || currentUserRole === "manager" || currentUserRole === "operator";
  const canModify = useCallback((note: DeviceNote) => {
    return currentUserRole === "admin" || currentUserRole === "manager" || (currentUserRole === "operator" && note.created_by_user_id === currentUserId);
  }, [currentUserId, currentUserRole]);

  const loadNotes = useCallback(async (showLoading = false) => {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const response = await api<DeviceNotesResponse>(`/devices/${encodeURIComponent(device.id)}/notes`);
      setNotes(response.notes);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar as anotações."));
    } finally {
      setLoading(false);
    }
  }, [device.id, t]);

  useEffect(() => {
    setNotes([]);
    setNewNote("");
    setEditingId("");
    setNotice("");
    void loadNotes(true);
  }, [loadNotes]);

  async function createNote() {
    const content = newNote.trim();
    if (!content) {
      setError(t("A anotação não pode estar vazia."));
      return;
    }
    setCreating(true);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceNoteResponse>(`/devices/${encodeURIComponent(device.id)}/notes`, {
        method: "POST",
        body: { content },
      });
      setNotes((current) => [response.note, ...current]);
      setNewNote("");
      setNotice(t("Anotação registrada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível registrar a anotação."));
    } finally {
      setCreating(false);
    }
  }

  function startEditing(note: DeviceNote) {
    setEditingId(note.id);
    setEditingContent(note.content);
    setError("");
    setNotice("");
  }

  function cancelEditing() {
    setEditingId("");
    setEditingContent("");
  }

  async function saveEdit(note: DeviceNote) {
    const content = editingContent.trim();
    if (!content) {
      setError(t("A anotação não pode estar vazia."));
      return;
    }
    setBusyNoteId(note.id);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceNoteResponse>(`/devices/${encodeURIComponent(device.id)}/notes/${encodeURIComponent(note.id)}`, {
        method: "PATCH",
        body: { content },
      });
      setNotes((current) => current.map((item) => item.id === note.id ? response.note : item));
      cancelEditing();
      setNotice(t("Anotação atualizada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar a anotação."));
    } finally {
      setBusyNoteId("");
    }
  }

  async function deleteNote() {
    const note = notePendingDelete;
    if (!note) {
      return;
    }
    setBusyNoteId(note.id);
    setError("");
    setNotice("");
    try {
      await api(`/devices/${encodeURIComponent(device.id)}/notes/${encodeURIComponent(note.id)}`, { method: "DELETE" });
      setNotes((current) => current.filter((item) => item.id !== note.id));
      setNotePendingDelete(null);
      setNotice(t("Anotação excluída."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível excluir a anotação."));
    } finally {
      setBusyNoteId("");
    }
  }

  return (
    <div className="min-h-0 flex-1 overflow-y-auto p-3 sm:p-4">
      <div className="mx-auto flex max-w-5xl flex-col gap-4">
        {error ? <Alert variant="error">{error}</Alert> : null}
        {notice ? <Alert variant="success">{notice}</Alert> : null}

        <Panel
          title={t("Anotações operacionais")}
          description={t("Registros compartilhados no servidor DMC, sem executar ações no dispositivo remoto.")}
          actions={<Button type="button" size="sm" variant="secondary" onClick={() => void loadNotes(false)} disabled={loading}>{t("Atualizar")}</Button>}
        >
          {canWrite ? (
            <form
              className="mb-5 rounded-lg border border-slate-800 bg-slate-950/50 p-3"
              onSubmit={(event) => {
                event.preventDefault();
                void createNote();
              }}
            >
              <label className="block" htmlFor="new-device-note">
                <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Nova anotação")}</span>
                <textarea
                  id="new-device-note"
                  className="min-h-28 w-full resize-y rounded-md border border-slate-700 bg-slate-950 px-3 py-2.5 text-base text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60 sm:text-sm"
                  value={newNote}
                  maxLength={maxNoteLength}
                  placeholder={t("Ex.: contexto do suporte, pendências, credenciais em cofre externo ou orientações para o próximo técnico.")}
                  onChange={(event) => setNewNote(event.target.value)}
                />
              </label>
              <div className="mt-2 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                <span className="text-xs text-slate-500">{newNote.length}/{maxNoteLength}</span>
                <Button type="submit" size="sm" loading={creating} disabled={!newNote.trim()}>{t("Registrar anotação")}</Button>
              </div>
            </form>
          ) : (
            <Alert variant="info">{t("Seu papel permite visualizar anotações, mas não criar ou alterar registros.")}</Alert>
          )}

          {loading ? <Alert variant="info">{t("Carregando anotações...")}</Alert> : null}
          {!loading && notes.length === 0 ? (
            <EmptyState
              title={t("Nenhuma anotação registrada")}
              description={t("Use este espaço para compartilhar contexto operacional com outros técnicos que administrarem este dispositivo.")}
            />
          ) : null}

          <div className="space-y-3">
            {notes.map((note) => {
              const editing = editingId === note.id;
              const modified = Boolean(note.updated_by_user_id);
              return (
                <article key={note.id} className="rounded-lg border border-slate-800 bg-slate-950/55 p-3.5">
                  <header className="flex flex-col gap-2 border-b border-slate-800/80 pb-2.5 sm:flex-row sm:items-start sm:justify-between">
                    <div className="min-w-0 text-xs text-slate-400">
                      <div className="font-medium text-slate-200">{noteAuthor(note)}</div>
                      <div className="mt-0.5">{t("Criada em {time}", { time: formatTimestamp(note.created_at) })}</div>
                      {modified ? <div className="mt-0.5">{t("Editada por {editor} em {time}", { editor: noteEditor(note), time: formatTimestamp(note.updated_at) })}</div> : null}
                    </div>
                    {canModify(note) && !editing ? (
                      <div className="flex shrink-0 gap-2">
                        <Button type="button" size="sm" variant="secondary" onClick={() => startEditing(note)}>{t("Editar")}</Button>
                        <Button type="button" size="sm" variant="danger" onClick={() => setNotePendingDelete(note)}>{t("Excluir")}</Button>
                      </div>
                    ) : null}
                  </header>

                  {editing ? (
                    <div className="mt-3">
                      <textarea
                        className="min-h-28 w-full resize-y rounded-md border border-slate-700 bg-slate-950 px-3 py-2.5 text-base text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60 sm:text-sm"
                        value={editingContent}
                        maxLength={maxNoteLength}
                        data-autofocus="true"
                        onChange={(event) => setEditingContent(event.target.value)}
                      />
                      <div className="mt-2 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                        <span className="text-xs text-slate-500">{editingContent.length}/{maxNoteLength}</span>
                        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
                          <Button type="button" size="sm" variant="secondary" onClick={cancelEditing} disabled={busyNoteId === note.id}>{t("Cancelar")}</Button>
                          <Button type="button" size="sm" loading={busyNoteId === note.id} disabled={!editingContent.trim()} onClick={() => void saveEdit(note)}>{t("Salvar alterações")}</Button>
                        </div>
                      </div>
                    </div>
                  ) : (
                    <p className="mt-3 whitespace-pre-wrap break-words text-sm leading-6 text-slate-200">{note.content}</p>
                  )}
                </article>
              );
            })}
          </div>
        </Panel>
      </div>

      {notePendingDelete ? (
        <ConfirmDialog
          title={t("Excluir anotação?")}
          description={t("A anotação será removida para todos os técnicos. A ação será registrada na auditoria.")}
          confirmLabel={t("Excluir anotação")}
          destructive
          busy={busyNoteId === notePendingDelete.id}
          onCancel={() => setNotePendingDelete(null)}
          onConfirm={() => void deleteNote()}
        >
          <div className="mt-4 max-h-36 overflow-y-auto whitespace-pre-wrap break-words rounded-md border border-slate-800 bg-slate-950/70 p-3 text-sm text-slate-300">
            {notePendingDelete.content}
          </div>
        </ConfirmDialog>
      ) : null}
    </div>
  );
}
