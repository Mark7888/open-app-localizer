import { Box, Button, Checkbox, Input, Spinner, Stack, Text } from "@chakra-ui/react";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type KnownLanguage, type LanguageEntry } from "../../api";
import { useAIEnabled, useAIStore } from "../../stores/aiStore";
import { useEditorStore } from "../../stores/editorStore";
import { ConfirmDialog } from "../ConfirmDialog";
import { Modal } from "../repo/Modal";

/** How many matches the add dialog lists at once; typing narrows the rest. */
const MAX_SHOWN = 200;

/** Looks like a BCP 47 code someone typed (Go checks it properly). */
const codeLike = /^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$/;

/**
 * Add language: a searchable list of codes with English names, or any typed
 * code (SPEC §10.8), optionally translated with AI once it exists (SPEC
 * §14.11).
 */
export function AddLanguageDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const add = useEditorStore((s) => s.addLanguage);
  const [known, setKnown] = useState<KnownLanguage[] | null>(null);
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const aiEnabled = useAIEnabled();
  const request = useAIStore((s) => s.request);
  const [translate, setTranslate] = useState(false);

  useEffect(() => {
    api.editor
      .knownLanguages()
      .then(setKnown)
      .catch((e: unknown) => setError(errorMessage(e)));
  }, []);

  const q = query.trim().toLowerCase();
  const matches = useMemo(
    () => (known ?? []).filter((l) => !q || l.code.toLowerCase().includes(q) || l.name.toLowerCase().includes(q)),
    [known, q],
  );
  const typed = query.trim();
  const offerTyped = codeLike.test(typed) && !matches.some((m) => m.code.toLowerCase() === typed.toLowerCase());

  const choose = async (code: string) => {
    setBusy(true);
    setError("");
    const ok = await add(code);
    setBusy(false);
    if (!ok) {
      setError(useEditorStore.getState().error);
      return;
    }
    onClose();
    if (translate && aiEnabled) void request({ kind: "translate", missing: [code] });
  };

  return (
    <Modal open title={t("editor.add.title")} onClose={onClose} size="md">
      <Stack gap="3">
        <Text fontSize="sm" color="fg.muted">
          {t("editor.add.intro")}
        </Text>
        <Input
          autoFocus
          placeholder={t("editor.add.search")}
          aria-label={t("editor.add.search")}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <Checkbox.Root checked={translate && aiEnabled} disabled={!aiEnabled} onCheckedChange={(e) => setTranslate(e.checked === true)}>
          <Checkbox.HiddenInput />
          <Checkbox.Control />
          <Checkbox.Label>
            {t("editor.add.translate")}
            {!aiEnabled && (
              <Text as="span" color="fg.muted" fontSize="xs">
                {" "}
                {t("editor.add.translateNoKey")}
              </Text>
            )}
          </Checkbox.Label>
        </Checkbox.Root>
        {error && (
          <Text color="fg.error" fontSize="sm" data-testid="add-language-error">
            {error}
          </Text>
        )}
        {known === null && !error ? (
          <Spinner />
        ) : (
          <Stack gap="0" maxH="320px" overflowY="auto" role="listbox" aria-label={t("editor.add.title")}>
            {offerTyped && (
              <Button variant="ghost" justifyContent="flex-start" disabled={busy} onClick={() => void choose(typed)}>
                {t("editor.add.useCode", { code: typed })}
              </Button>
            )}
            {matches.slice(0, MAX_SHOWN).map((l) => (
              <Button key={l.code} variant="ghost" justifyContent="flex-start" role="option" disabled={busy} onClick={() => void choose(l.code)}>
                <Box as="span" truncate>
                  {l.name}{" "}
                  <Text as="span" color="fg.muted">
                    ({l.code})
                  </Text>
                </Box>
              </Button>
            ))}
            {matches.length === 0 && !offerTyped && (
              <Text fontSize="sm" color="fg.muted" p="2">
                {t("editor.add.none")}
              </Text>
            )}
          </Stack>
        )}
      </Stack>
    </Modal>
  );
}

/** Remove language: lists the files that go, then deletes them (SPEC §10.8). */
export function RemoveLanguageDialog({ entry, onClose }: { entry: LanguageEntry; onClose: () => void }) {
  const { t } = useTranslation();
  const remove = useEditorStore((s) => s.removeLanguage);
  const [files, setFiles] = useState<string[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.editor
      .languageFiles(entry.code)
      .then(setFiles)
      .catch((e: unknown) => setError(errorMessage(e)));
  }, [entry.code]);

  return (
    <ConfirmDialog
      open
      title={t("editor.remove.title", { name: entry.name })}
      confirmLabel={t("editor.remove.confirm")}
      loading={busy || (files === null && !error)}
      onCancel={onClose}
      onConfirm={() => {
        setBusy(true);
        void remove(entry.code).then((ok) => {
          setBusy(false);
          if (ok) onClose();
          else setError(useEditorStore.getState().error);
        });
      }}
      body={
        <Stack gap="2">
          <Text>{t("editor.remove.body")}</Text>
          {files && (
            <Stack as="ul" gap="0.5" pl="4" listStyleType="disc" fontFamily="mono" fontSize="sm">
              {files.map((f) => (
                <li key={f}>{f}</li>
              ))}
            </Stack>
          )}
          {error && <Text color="fg.error">{error}</Text>}
        </Stack>
      }
    />
  );
}
