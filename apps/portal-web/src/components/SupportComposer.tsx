import { useRef, useState, type ClipboardEvent, type ChangeEvent } from "react";
import { ApiError, errorMessage } from "../lib/api";
import { usePortalLang } from "../lib/i18n";
import type { SupportAttachmentUploadResponse, SupportTicketAttachment } from "../types";
import { Button } from "./ui";

// Composer de mensagens de ticket: texto puro com capturas de tela coladas ou
// anexadas como imagem. O upload acontece no momento do paste/select e o id
// retornado é vinculado quando a mensagem é criada — o backend associa o
// anexo ao ticket/mensagem e valida a autoria.

const ticketMaxAttachments = 4;
const ticketMaxAttachmentMB = 3;

interface SupportComposerProps {
  onSubmit: (body: string, attachmentIDs: string[]) => Promise<boolean>;
  sending: boolean;
  placeholder: string;
  submitLabel: string;
  showInternalToggle?: boolean;
  internalOnly?: boolean;
  onInternalOnlyChange?: (value: boolean) => void;
}

async function uploadImage(file: File): Promise<SupportTicketAttachment> {
  const response = await fetch("/api/v1/support/attachments", {
    method: "POST",
    headers: { "Content-Type": file.type || "image/png", "X-DMC-Requested-With": "XMLHttpRequest" },
    body: file,
    credentials: "same-origin",
  });
  if (!response.ok) {
    let message = "Falha ao enviar a imagem.";
    try {
      const data = (await response.json()) as { message?: string };
      if (data.message) {
        message = data.message;
      }
    } catch {
      // mantém a mensagem padrão
    }
    throw new ApiError(response.status, "upload_failed", message);
  }
  const data = (await response.json()) as SupportAttachmentUploadResponse;
  return data.attachment;
}

export function SupportComposer({ onSubmit, sending, placeholder, submitLabel, showInternalToggle, internalOnly, onInternalOnlyChange }: SupportComposerProps) {
  const { t } = usePortalLang();
  const [body, setBody] = useState("");
  const [attachments, setAttachments] = useState<SupportTicketAttachment[]>([]);
  const [uploading, setUploading] = useState(0);
  const [error, setError] = useState("");
  const fileInput = useRef<HTMLInputElement>(null);

  async function attachFiles(files: Iterable<File>) {
    const images = Array.from(files).filter((file) => file.type.startsWith("image/"));
    if (images.length === 0) {
      return;
    }
    if (attachments.length + images.length > ticketMaxAttachments) {
      setError(t("Máximo de {max} imagens por mensagem.", { max: ticketMaxAttachments }));
      return;
    }
    setError("");
    setUploading((count) => count + images.length);
    for (const file of images) {
      try {
        if (file.size > ticketMaxAttachmentMB * 1024 * 1024) {
          throw new ApiError(0, "too_large", t("Imagem acima de {mb} MB.", { mb: ticketMaxAttachmentMB }));
        }
        const uploaded = await uploadImage(file);
        setAttachments((current) => [...current, uploaded]);
      } catch (cause) {
        setError(errorMessage(cause, t("Não foi possível enviar a imagem.")));
      } finally {
        setUploading((count) => count - 1);
      }
    }
  }

  function handlePaste(event: ClipboardEvent<HTMLTextAreaElement>) {
    const items = event.clipboardData?.items;
    if (!items) {
      return;
    }
    const files: File[] = [];
    for (const item of Array.from(items)) {
      if (item.type.startsWith("image/")) {
        const file = item.getAsFile();
        if (file) {
          files.push(file);
        }
      }
    }
    if (files.length > 0) {
      event.preventDefault();
      void attachFiles(files);
    }
  }

  function handleFilePick(event: ChangeEvent<HTMLInputElement>) {
    const files = event.target.files ? Array.from(event.target.files) : [];
    event.target.value = "";
    void attachFiles(files);
  }

  async function submit() {
    const text = body.trim();
    if (text === "" || sending || uploading > 0) {
      return;
    }
    setError("");
    const ok = await onSubmit(text, attachments.map((attachment) => attachment.id));
    if (ok) {
      setBody("");
      setAttachments([]);
    }
  }

  return (
    <div className="space-y-3">
      <textarea
        className="min-h-28 w-full resize-y rounded-xl border border-slate-700 bg-slate-950/70 px-3.5 py-2.5 text-sm leading-6 text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-500 focus:ring-4 focus:ring-cyan-500/15 disabled:opacity-60"
        value={body}
        onChange={(event) => setBody(event.target.value)}
        onPaste={handlePaste}
        placeholder={placeholder}
        maxLength={16000}
        disabled={sending}
      />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <input ref={fileInput} type="file" accept="image/png,image/jpeg,image/webp,image/gif" multiple className="hidden" onChange={handleFilePick} />
          <Button size="sm" variant="secondary" type="button" onClick={() => fileInput.current?.click()} disabled={sending || attachments.length >= ticketMaxAttachments}>
            {t("Anexar imagem")}
          </Button>
          <span className="text-xs text-slate-500">{t("Você também pode colar uma captura de tela diretamente na caixa de texto.")}</span>
        </div>
        {showInternalToggle ? (
          <label className="flex cursor-pointer items-center gap-2 text-sm text-slate-300">
            <input type="checkbox" className="h-4 w-4 rounded border-slate-600 bg-slate-900 accent-amber-500" checked={internalOnly} onChange={(event) => onInternalOnlyChange?.(event.target.checked)} />
            {t("Nota interna (invisível ao cliente)")}
          </label>
        ) : null}
      </div>

      {attachments.length > 0 ? (
        <div className="flex flex-wrap gap-2">
          {attachments.map((attachment) => (
            <figure key={attachment.id} className="relative rounded-lg border border-slate-700 bg-slate-900/60 p-1">
              <img src={attachment.url} alt={attachment.file_name ?? t("imagem anexada")} className="h-16 w-auto rounded object-cover" />
              <button
                type="button"
                className="absolute -right-1.5 -top-1.5 flex h-5 w-5 items-center justify-center rounded-full border border-slate-600 bg-slate-900 text-[10px] font-bold text-slate-300 transition hover:border-red-400 hover:text-red-300"
                onClick={() => setAttachments((current) => current.filter((item) => item.id !== attachment.id))}
                aria-label={t("Remover imagem")}
              >
                ×
              </button>
            </figure>
          ))}
        </div>
      ) : null}

      {error !== "" ? <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-sm text-red-200">{error}</div> : null}

      <div className="flex items-center justify-end gap-3">
        {uploading > 0 ? <span className="text-xs text-slate-400">{t("Enviando imagem...")}</span> : null}
        <Button size="sm" type="button" loading={sending} disabled={body.trim() === "" || uploading > 0} onClick={() => void submit()}>
          {submitLabel}
        </Button>
      </div>
    </div>
  );
}
