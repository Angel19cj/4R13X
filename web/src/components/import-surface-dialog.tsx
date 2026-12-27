"use client";

import * as React from "react";

import { FileUpIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";

type SpecFormat = "auto" | "openapi" | "postman";

// Reading cap for a pasted/uploaded spec, mirroring the server's intent. A
// larger file is refused in the browser rather than posted and rejected.
const MAX_SPEC_BYTES = 4 << 20; // 4 MiB

// formatFromName guesses a format from a filename so the Select starts sensibly;
// the user can always override, and "auto" lets the server detect.
function formatFromName(name: string): SpecFormat {
  const lower = name.toLowerCase();
  if (lower.includes("postman")) return "postman";
  if (lower.includes("openapi") || lower.includes("swagger")) return "openapi";
  return "auto";
}

// isZipName reports whether a filename looks like a zip archive of a codebase.
function isZipName(name: string): boolean {
  return name.toLowerCase().endsWith(".zip");
}

// toBase64 encodes bytes for the archive_base64 field without a data-URL prefix.
// Files are capped at MAX_SPEC_BYTES, so the per-byte loop stays cheap.
function toBase64(bytes: Uint8Array): string {
  let binary = "";
  for (const b of bytes) binary += String.fromCharCode(b);
  return btoa(binary);
}

// ImportSurfaceDialog lets an operator seed the asset graph from a declared
// surface — an OpenAPI/Swagger spec or a Postman collection — by pasting it or
// uploading the file. It only reads the typed structure server-side; the scope
// gate still applies when the agent later acts on the assets.
export function ImportSurfaceDialog({ onImported }: { onImported: () => void }) {
  const [open, setOpen] = React.useState(false);
  const [format, setFormat] = React.useState<SpecFormat>("auto");
  const [filename, setFilename] = React.useState("");
  const [content, setContent] = React.useState("");
  const [archive, setArchive] = React.useState(""); // base64 zip, when a .zip is chosen
  const [busy, setBusy] = React.useState(false);

  const reset = () => {
    setFormat("auto");
    setFilename("");
    setContent("");
    setArchive("");
  };

  const onFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    if (file.size > MAX_SPEC_BYTES) {
      toast.error(t("File is too large (max 4 MiB)"));
      return;
    }
    try {
      if (isZipName(file.name)) {
        const buf = new Uint8Array(await file.arrayBuffer());
        setArchive(toBase64(buf));
        setContent("");
        setFilename(file.name);
        setFormat("auto");
      } else {
        setContent(await file.text());
        setArchive("");
        setFilename(file.name);
        setFormat(formatFromName(file.name));
      }
    } catch {
      toast.error(t("Could not read the file"));
    }
  };

  const submit = async () => {
    const body = content.trim();
    if (!body && !archive) {
      toast.error(t("Paste a spec or choose a file first"));
      return;
    }
    if (body.length > MAX_SPEC_BYTES) {
      toast.error(t("File is too large (max 4 MiB)"));
      return;
    }
    setBusy(true);
    try {
      const res = archive
        ? await api.importSurface({ archiveBase64: archive, filename: filename || undefined })
        : await api.importSurface({ content: body, format, filename: filename || undefined });
      const failed = res.errors?.length ?? 0;
      const detail = {
        endpoints: res.endpoints,
        servers: res.servers,
        unresolved: res.unresolved_endpoints,
      };
      if (failed > 0) {
        toast.warning(
          t("Imported {endpoints} endpoints, {servers} servers ({unresolved} unresolved); {failed} failed", {
            ...detail,
            failed,
          }),
        );
      } else {
        toast.success(t("Imported {endpoints} endpoints, {servers} servers ({unresolved} unresolved)", detail));
      }
      setOpen(false);
      reset();
      onImported();
    } catch (err) {
      toast.error(t("Import failed: {error}", { error: String((err as Error)?.message ?? err) }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="outline" size="sm">
          <FileUpIcon data-icon="inline-start" /> {t("Import surface")}
        </Button>
      </SheetTrigger>
      <SheetContent className="w-full! max-w-none! gap-0 p-0 sm:w-[560px]! sm:max-w-[560px]!">
        <SheetHeader className="border-b p-6">
          <SheetTitle>{t("Import attack surface")}</SheetTitle>
          <SheetDescription>
            {t(
              "Seed assets from an OpenAPI/Swagger spec, a Postman collection, or a .zip of a codebase (scanned for spec files). Only the declared structure (server URLs, paths, methods, parameters) is read; prose is ignored and nothing is auto-added to scope.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto p-6">
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="is-file">{t("Spec file or .zip")}</FieldLabel>
              <Input
                id="is-file"
                type="file"
                accept=".json,.yaml,.yml,.zip,application/json,text/yaml,application/zip"
                onChange={onFile}
              />
              <FieldDescription>
                {archive
                  ? t("Zip loaded: {name} — it will be scanned for OpenAPI/Postman files.", { name: filename })
                  : t("A single spec (JSON/YAML), or a .zip of a codebase to scan. Or paste a spec below.")}
              </FieldDescription>
            </Field>
            {!archive && (
              <>
                <Field>
                  <FieldLabel htmlFor="is-format">{t("Format")}</FieldLabel>
                  <Select value={format} onValueChange={(v) => setFormat(v as SpecFormat)}>
                    <SelectTrigger id="is-format">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="auto">{t("Auto-detect")}</SelectItem>
                      <SelectItem value="openapi">{t("OpenAPI / Swagger")}</SelectItem>
                      <SelectItem value="postman">{t("Postman collection")}</SelectItem>
                    </SelectContent>
                  </Select>
                </Field>
                <Field>
                  <FieldLabel htmlFor="is-content">{t("Spec content")}</FieldLabel>
                  <Textarea
                    id="is-content"
                    className="min-h-48 font-mono text-xs"
                    placeholder={t("Paste OpenAPI/Swagger JSON or YAML, or a Postman collection…")}
                    value={content}
                    onChange={(e) => setContent(e.target.value)}
                  />
                </Field>
              </>
            )}
          </FieldGroup>
        </div>
        <SheetFooter className="flex-row justify-end gap-2 border-t p-4">
          <Button
            variant="outline"
            onClick={() => {
              reset();
              setOpen(false);
            }}
            disabled={busy}
          >
            {t("Cancel")}
          </Button>
          <Button onClick={submit} disabled={busy || (!content.trim() && !archive)}>
            {busy ? t("Importing…") : t("Import")}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}
