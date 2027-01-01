"use client";

import { Trash2 } from "lucide-react";
import { LoadingButton } from "@/components/shared/loading";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { useT } from "@/lib/i18n";
import { entryChars, memoryChars } from "@/lib/memory";
import { cn, formatInteger } from "@/lib/utils";
import {
  draftFields,
  editable,
  initialDraft,
  nextStatus,
  type Draft,
  type Preview,
  type Target,
} from "./memory-command";
import { kinds, partitionFor } from "./memory-state";
import { MemoryBody, MemoryProblem, Metadata, QuotaMeter } from "./memory-display";
import type { Editor } from "./use-memory-editor";

function fieldKey(target: Target, field: keyof Draft) {
  if (field === "description" && ("entry" in target || target.action === "publish"))
    return "memory.scenario";
  return `memory.${field}`;
}

function DraftFields({ editor }: { editor: Editor }) {
  const t = useT();
  const { target, draft, problem } = editor.state!;
  return (
    <FieldGroup>
      {draftFields(target).map((field) => {
        const id = `memory-${field}`;
        const invalid = problem?.field === field;
        return (
          <Field key={field} data-invalid={invalid}>
            <FieldLabel htmlFor={id}>{t(fieldKey(target, field))}</FieldLabel>
            <Textarea
              id={id}
              name={field}
              rows={field === "body" ? 7 : field === "description" ? 2 : 1}
              className={cn(
                "max-h-[40dvh] min-h-10",
                field === "body" && "min-h-40 leading-relaxed",
              )}
              value={draft[field]}
              onChange={(event) => editor.change(field, event.target.value)}
              autoComplete="off"
              disabled={editor.busy}
              aria-invalid={invalid}
              aria-describedby={invalid ? `${id}-issue` : undefined}
            />
            {invalid && (
              <div id={`${id}-issue`}>
                <MemoryProblem problem={problem} />
              </div>
            )}
          </Field>
        );
      })}
      <p className="text-xs leading-relaxed text-muted-foreground">{t("memory.leaveHint")}</p>
    </FieldGroup>
  );
}

function PreviewValue({ field, text }: { field: keyof Draft; text: string }) {
  const t = useT();
  const original = <p className="whitespace-pre-wrap wrap-anywhere">{text}</p>;
  if (field === "name" || field === "title") return original;
  return (
    <>
      <MemoryBody text={text} />
      {text && (
        <details className="mt-1">
          <summary className="cursor-pointer text-xs text-muted-foreground">
            {t("memory.raw")}
          </summary>
          {original}
        </details>
      )}
    </>
  );
}

function Values({
  target,
  values,
  changes = false,
}: {
  target: Target;
  values: Draft;
  changes?: boolean;
}) {
  const t = useT();
  const previous = initialDraft(target);
  return (
    <dl className="flex min-w-0 flex-col gap-3">
      {draftFields(target).map((key) => {
        const changed = changes && values[key] !== previous[key];
        return (
          <div key={key} className="flex min-w-0 flex-col gap-1">
            <dt className="text-sm font-medium">
              {t(fieldKey(target, key))}
              {changed && (
                <span className="ml-2 text-xs text-muted-foreground">
                  {t("memory.changedField")}
                </span>
              )}
            </dt>
            {changed && previous[key] && (
              <dd className="text-muted-foreground">
                <span className="text-xs">{t("memory.before")}</span>
                <PreviewValue field={key} text={previous[key]} />
              </dd>
            )}
            <dd>
              {changed && previous[key] && (
                <span className="text-xs text-muted-foreground">{t("memory.after")}</span>
              )}
              <PreviewValue field={key} text={values[key]} />
            </dd>
          </div>
        );
      })}
    </dl>
  );
}

function Budget({ target, preview }: { target: Target; preview: Preview }) {
  const t = useT();
  const { quota, values, preference } = preview;
  if (preference)
    return (
      <p className="text-sm tabular-nums">
        {formatInteger(preference.usedChars)} →{" "}
        {formatInteger(target.action === "clear" ? 0 : memoryChars(values.body))} /{" "}
        {formatInteger(preference.maxChars)} {t("memory.chars")}
      </p>
    );
  if (!quota) return null;
  if (target.action === "removeProject" || target.action === "editProject")
    return (
      <ul className="flex flex-col gap-2">
        {kinds.map((kind) => {
          const part = partitionFor(quota, kind);
          return (
            part && (
              <li key={kind} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <span>{t(`memory.${kind}`)}</span>
                <QuotaMeter part={part} />
              </li>
            )
          );
        })}
      </ul>
    );
  if (target.action !== "publish" && target.action !== "edit") return null;
  const part = partitionFor(quota, target.action === "publish" ? target.kind : target.entry.kind)!;
  const chars = entryChars(values);
  return (
    <div className="flex flex-col gap-1 text-sm tabular-nums">
      <QuotaMeter part={part} />
      <span>
        {t("memory.itemChars")} {formatInteger(chars)} / {formatInteger(part.limit.perItem)}
      </span>
      <span>
        {t("memory.after")} {formatInteger(part.used.count + (target.action === "publish" ? 1 : 0))}{" "}
        {t("memory.count")}
      </span>
    </div>
  );
}

function Review({ editor }: { editor: Editor }) {
  const t = useT();
  const { target, preview } = editor.state!;
  if (!preview) return null;
  if (target.action === "status")
    return (
      <div className="flex flex-col gap-3">
        <PreviewValue field="title" text={target.entry.title} />
        <p>
          {t(`memory.${target.entry.status}`)} → {t(`memory.${nextStatus(target.entry.status)}`)}
        </p>
        <p className="text-sm text-muted-foreground">{t("memory.doneHint")}</p>
      </div>
    );
  return (
    <div className="flex min-w-0 flex-col gap-4">
      {target.action === "remove" ? (
        <PreviewValue field="title" text={target.entry.title} />
      ) : (
        <Values target={target} values={preview.values} changes={editable(target)} />
      )}
      <Budget target={target} preview={preview} />
      {target.action === "publish" && target.kind === "task" && <p>{t("memory.newTaskHint")}</p>}
      {!editable(target) && (
        <p className="text-sm text-destructive">
          {t(`memory.warning.${target.action}`)} {t("memory.copies")}
        </p>
      )}
      {target.action === "removeProject" && (
        <Field>
          <FieldLabel htmlFor="memory-confirm-name">{t("memory.typeName")}</FieldLabel>
          <Input
            id="memory-confirm-name"
            autoComplete="off"
            value={editor.typedName}
            disabled={editor.busy}
            onChange={(event) => editor.setTypedName(event.target.value)}
          />
        </Field>
      )}
    </div>
  );
}

interface EditorProps {
  editor: Editor;
  account: string;
  onCancel: () => void;
  onDeleteProject: () => void;
}

export function MemoryEditor({ editor, account, onCancel, onDeleteProject }: EditorProps) {
  const t = useT();
  const { state, busy } = editor;
  if (!state) return null;
  const { target, problem, preview, recovery, latest } = state;
  const inline = "preference" in target;
  const kind =
    "entry" in target ? target.entry.kind : target.action === "publish" ? target.kind : undefined;
  const version = inline
    ? target.preference.version
    : "entry" in target
      ? target.entry.version
      : "project" in target
        ? target.project.version
        : undefined;
  const destructive = !editable(target) && target.action !== "status";
  const label =
    target.action === "status"
      ? target.entry.status === "active"
        ? "complete"
        : "reopen"
      : target.action;
  const title = t(`memory.${label}`);
  const confirm =
    destructive || target.action === "status"
      ? title
      : t(target.action === "publish" ? "memory.confirmPublish" : "memory.confirmSave");
  const editing = !preview && !recovery && editable(target);
  const content = (
    <div className="flex min-w-0 flex-col gap-4 text-sm wrap-anywhere" aria-busy={busy}>
      <div className="flex flex-col gap-1 rounded-lg bg-muted/60 p-3">
        <p>
          {t("memory.account")} {account}
        </p>
        {inline && <p>{t("memory.shared")}</p>}
        {"project" in target && (
          <p>
            {t("memory.name")} {target.project.name}
            {kind && <> / {t(`memory.${kind}`)}</>}
          </p>
        )}
        {version !== undefined && <Metadata version={version} />}
        {target.action === "edit" && (
          <span>
            {t("memory.projectVersion")} {target.project.version}
          </span>
        )}
      </div>
      {editing && <DraftFields editor={editor} />}
      {preview && <Review editor={editor} />}
      {recovery && !preview && (
        <>
          <h3 className="font-medium">{t("memory.draft")}</h3>
          <Values values={state.draft} target={target} />
        </>
      )}
      {latest && (
        <div className="flex flex-col gap-3 border-t pt-3">
          <h3 className="font-medium">{t("memory.latest")}</h3>
          {"project" in latest && (
            <p>
              {latest.project.name} · {t("memory.projectVersion")} {latest.project.version}
            </p>
          )}
          {"entry" in latest && (
            <>
              <Metadata version={latest.entry.version} updatedAt={latest.entry.updatedAt} />
              {latest.entry.status && (
                <p>
                  {t("memory.status")} {t(`memory.${latest.entry.status}`)}
                </p>
              )}
            </>
          )}
          {"preference" in latest && <Metadata version={latest.preference.version} />}
          {latest.action === "publish" ? (
            <PreviewValue field="description" text={latest.project.description} />
          ) : (
            <Values target={latest} values={initialDraft(latest)} />
          )}
        </div>
      )}
      {preview && !destructive && (
        <p className="text-xs leading-relaxed text-muted-foreground">{t("memory.keyHint")}</p>
      )}
      {problem && (!problem.field || !editing) && <MemoryProblem problem={problem} />}
      {recovery && (
        <p role="status" className="text-sm font-medium">
          {t(`memory.recovery.${recovery}`)}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-end gap-2 border-t pt-4">
        {editing && target.action === "editProject" && (
          <Button
            size="sm"
            variant="destructive-ghost"
            className="mr-auto"
            disabled={busy}
            onClick={onDeleteProject}
          >
            <Trash2 data-icon="inline-start" />
            {t("memory.removeProject")}
          </Button>
        )}
        <Button variant="outline" onClick={onCancel} disabled={busy}>
          {t("common.cancel")}
        </Button>
        {preview && !recovery && editable(target) && (
          <Button variant="outline" onClick={editor.back} disabled={busy}>
            {t("memory.back")}
          </Button>
        )}
        {(recovery === "receipt" || recovery === "verify") && (
          <LoadingButton onClick={editor.recheck} loading={busy}>
            {t("memory.check")}
          </LoadingButton>
        )}
        {latest && editable(latest) && (
          <Button onClick={editor.revise} disabled={busy}>
            {t("memory.revise")}
          </Button>
        )}
        {!preview && !recovery && (
          <LoadingButton onClick={editor.preview} loading={busy}>
            {t(editing ? "memory.preview" : "common.retry")}
          </LoadingButton>
        )}
        {preview && (!recovery || recovery === "absent") && (
          <LoadingButton
            variant={destructive ? "destructive" : "default"}
            disabled={!editor.canSubmit}
            loading={busy}
            loadingLabel={t("common.processing")}
            onClick={editor.submit}
          >
            {confirm}
          </LoadingButton>
        )}
      </div>
    </div>
  );
  if (inline)
    return (
      <section className="flex min-w-0 flex-col gap-4">
        <h2 className="font-display text-xl font-semibold">{title}</h2>
        {content}
      </section>
    );
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
    >
      <DialogContent
        className="grid-cols-[minmax(0,1fr)] sm:max-w-xl sm:p-6"
        showCloseButton={!busy}
      >
        <DialogHeader className="pr-6">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="sr-only">{t("memory.leaveHint")}</DialogDescription>
        </DialogHeader>
        {content}
      </DialogContent>
    </Dialog>
  );
}
