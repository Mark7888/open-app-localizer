import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Code,
  Field,
  HStack,
  Heading,
  Input,
  NativeSelect,
  RadioGroup,
  Spinner,
  Stack,
  Text,
} from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type Folder, type Layout, type ProjectInput, type RepoState } from "../../api";
import { FolderTree } from "./FolderTree";

/** One folder being set up as a project (SPEC §8.3 steps 2–5). */
interface Draft {
  folder: Folder;
  layout: Layout;
  primary: string;
  name: string;
  literalDots: boolean;
}

function draftOf(f: Folder): Draft {
  return {
    folder: f,
    layout: (f.layout || "flat") as Layout,
    primary: f.suggestedPrimary,
    name: f.suggestedName,
    literalDots: false,
  };
}

/** Toggles a value in a list. */
function toggle(list: string[], v: string): string[] {
  return list.includes(v) ? list.filter((x) => x !== v) : [...list, v];
}

function LayoutChoice({ value, onChange, label }: { value: Layout; onChange: (l: Layout) => void; label: string }) {
  const { t } = useTranslation();
  return (
    <RadioGroup.Root value={value} onValueChange={(e) => e.value && onChange(e.value as Layout)} aria-label={label}>
      <Stack gap="1">
        {(["flat", "namespaced"] as const).map((l) => (
          <RadioGroup.Item key={l} value={l}>
            <RadioGroup.ItemHiddenInput />
            <RadioGroup.ItemIndicator />
            <RadioGroup.ItemText>
              {t(`repo.layout.${l}`)}{" "}
              <Text as="span" color="fg.muted" fontSize="sm">
                {t(`repo.layout.${l}Help`)}
              </Text>
            </RadioGroup.ItemText>
          </RadioGroup.Item>
        ))}
      </Stack>
    </RadioGroup.Root>
  );
}

/** The key separator choice (SPEC §9.4). */
export function KeySeparatorChoice({ literal, onChange }: { literal: boolean; onChange: (literal: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <RadioGroup.Root
      value={literal ? "literal" : "nested"}
      onValueChange={(e) => onChange(e.value === "literal")}
      aria-label={t("repo.setup.keySeparator")}
    >
      <Stack gap="1">
        {(["nested", "literal"] as const).map((v) => (
          <RadioGroup.Item key={v} value={v}>
            <RadioGroup.ItemHiddenInput />
            <RadioGroup.ItemIndicator />
            <RadioGroup.ItemText>
              {t(`repo.setup.${v}`)}
              <Text color="fg.muted" fontSize="sm">
                {t(`repo.setup.${v}Help`)}
              </Text>
            </RadioGroup.ItemText>
          </RadioGroup.Item>
        ))}
      </Stack>
    </RadioGroup.Root>
  );
}

function DraftCard({ draft, onChange }: { draft: Draft; onChange: (d: Draft) => void }) {
  const { t } = useTranslation();
  const f = draft.folder;
  if (f.problem) {
    return (
      <Alert.Root status="error" data-testid="draft">
        <Alert.Indicator />
        <Alert.Content>
          <Alert.Title>
            <Code>{f.path}</Code>
          </Alert.Title>
          <Alert.Description>{t("repo.setup.cannotUse", { problem: f.problem })}</Alert.Description>
        </Alert.Content>
      </Alert.Root>
    );
  }
  const languages = draft.layout === f.layout ? f.languages : [];
  return (
    <Card.Root size="sm" data-testid="draft">
      <Card.Header>
        <Code alignSelf="flex-start">{f.path}</Code>
      </Card.Header>
      <Card.Body>
        <Stack gap="4">
          <Field.Root>
            <Field.Label>{t("repo.setup.layoutLabel")}</Field.Label>
            <Text fontSize="sm">{t("repo.setup.detected", { layout: t(`repo.layout.${f.layout}`) })}</Text>
            <LayoutChoice value={draft.layout} label={t("repo.setup.layoutLabel")} onChange={(layout) => onChange({ ...draft, layout })} />
            {f.unknown.length > 0 && (
              <Field.HelperText>{t("repo.setup.unknownFiles", { files: f.unknown.join(", ") })}</Field.HelperText>
            )}
          </Field.Root>
          <Field.Root>
            <Field.Label>{t("repo.setup.primary")}</Field.Label>
            {languages.length > 0 ? (
              <NativeSelect.Root size="sm">
                <NativeSelect.Field
                  aria-label={t("repo.setup.primary")}
                  value={draft.primary}
                  onChange={(e) => onChange({ ...draft, primary: e.target.value })}
                >
                  {languages.map((l) => (
                    <option key={l.code} value={l.code}>
                      {l.name} ({l.code})
                    </option>
                  ))}
                </NativeSelect.Field>
                <NativeSelect.Indicator />
              </NativeSelect.Root>
            ) : (
              <>
                <Input size="sm" aria-label={t("repo.setup.primary")} value={draft.primary} onChange={(e) => onChange({ ...draft, primary: e.target.value })} />
                <Field.HelperText>{t("repo.setup.noLanguages")}</Field.HelperText>
              </>
            )}
            <Field.HelperText>{t("repo.setup.primaryHelp")}</Field.HelperText>
          </Field.Root>
          <Field.Root>
            <Field.Label>{t("repo.setup.name")}</Field.Label>
            <Input size="sm" value={draft.name} onChange={(e) => onChange({ ...draft, name: e.target.value })} />
          </Field.Root>
          <Field.Root>
            <Field.Label>{t("repo.setup.keySeparator")}</Field.Label>
            <KeySeparatorChoice literal={draft.literalDots} onChange={(literalDots) => onChange({ ...draft, literalDots })} />
          </Field.Root>
        </Stack>
      </Card.Body>
    </Card.Root>
  );
}

interface Props {
  /** "setup" for a repository without projects; "add" from repo settings. */
  mode: "setup" | "add";
  onDone: (s: RepoState) => void;
  onCancel?: () => void;
}

/** The project setup wizard (SPEC §8.3 steps 1–6). */
export function ProjectSetup({ mode, onDone, onCancel }: Props) {
  const { t } = useTranslation();
  const [suggestions, setSuggestions] = useState<Folder[] | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const [drafts, setDrafts] = useState<Draft[] | null>(null);
  const [error, setError] = useState("");
  const [working, setWorking] = useState(false);

  useEffect(() => {
    let live = true;
    api.session
      .suggestions()
      .then((s) => {
        if (!live) return;
        setSuggestions(s);
        // A single suggestion is almost certainly the one; pre-select it.
        const only = s.length === 1 ? s[0] : undefined;
        if (only) setSelected([only.path]);
      })
      .catch((e: unknown) => live && setError(errorMessage(e)));
    return () => {
      live = false;
    };
  }, []);

  const next = async () => {
    setWorking(true);
    setError("");
    try {
      const folders = await Promise.all(selected.map((p) => api.session.inspectFolder(p)));
      setDrafts(folders.map(draftOf));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setWorking(false);
    }
  };

  const save = async () => {
    if (!drafts) return;
    setWorking(true);
    setError("");
    try {
      const inputs: ProjectInput[] = drafts.map((d) => ({
        name: d.name,
        path: d.folder.path,
        layout: d.layout,
        primary: d.primary.trim(),
        literalDots: d.literalDots,
      }));
      onDone(await api.session.addProjects(inputs));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setWorking(false);
    }
  };

  const blocked = !drafts || drafts.some((d) => !!d.folder.problem || !d.primary.trim());
  return (
    <Stack gap="5" data-testid="project-setup">
      <Stack gap="1">
        <Heading size="lg" as="h2">
          {mode === "setup" ? t("repo.setup.title") : t("repo.setup.titleAdd")}
        </Heading>
        <Text color="fg.muted">{t("repo.setup.intro")}</Text>
      </Stack>
      {error && (
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Description>{error}</Alert.Description>
        </Alert.Root>
      )}

      {drafts === null ? (
        <>
          <Stack gap="2">
            <Heading size="md" as="h3">
              {t("repo.setup.suggested")}
            </Heading>
            {suggestions === null && !error && <Spinner />}
            {suggestions?.length === 0 && <Text color="fg.muted">{t("repo.setup.noSuggestions")}</Text>}
            {suggestions?.map((s) => (
              <Checkbox.Root key={s.path} checked={selected.includes(s.path)} onCheckedChange={() => setSelected(toggle(selected, s.path))} data-testid="suggestion">
                <Checkbox.HiddenInput />
                <Checkbox.Control />
                <Checkbox.Label>
                  <HStack gap="2" wrap="wrap">
                    <Code>{s.path}</Code>
                    <Badge size="sm">{t(`repo.layout.${s.layout}`)}</Badge>
                    <Text fontSize="sm" color="fg.muted">
                      {t("repo.setup.languagesFound", { languages: s.languages.map((l) => l.code).join(", ") })}
                    </Text>
                  </HStack>
                </Checkbox.Label>
              </Checkbox.Root>
            ))}
          </Stack>
          <Stack gap="2">
            <Heading size="md" as="h3">
              {t("repo.setup.allFolders")}
            </Heading>
            <FolderTree selected={selected} onToggle={(p) => setSelected(toggle(selected, p))} />
          </Stack>
          <HStack>
            <Text fontSize="sm" color="fg.muted">
              {t("repo.setup.selected", { count: selected.length })}
            </Text>
            {onCancel && (
              <Button variant="outline" ms="auto" onClick={onCancel}>
                {t("app.cancel")}
              </Button>
            )}
            <Button ms={onCancel ? undefined : "auto"} colorPalette="blue" disabled={selected.length === 0} loading={working} onClick={() => void next()}>
              {t("repo.setup.next")}
            </Button>
          </HStack>
        </>
      ) : (
        <>
          <Heading size="md" as="h3">
            {t("repo.setup.configure")}
          </Heading>
          {drafts.map((d, i) => (
            <DraftCard key={d.folder.path} draft={d} onChange={(nd) => setDrafts(drafts.map((x, j) => (j === i ? nd : x)))} />
          ))}
          <Text fontSize="sm" color="fg.muted">
            {t("repo.setup.savedNote")}
          </Text>
          <HStack justify="flex-end">
            <Button variant="outline" onClick={() => setDrafts(null)}>
              {t("repo.setup.back")}
            </Button>
            <Button colorPalette="blue" disabled={blocked} loading={working} loadingText={t("repo.setup.saving")} onClick={() => void save()}>
              {t("repo.setup.save")}
            </Button>
          </HStack>
        </>
      )}
    </Stack>
  );
}
