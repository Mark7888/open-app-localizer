import { Alert, Button, Checkbox, Field, HStack, Heading, IconButton, Input, SimpleGrid, Stack, Text, Textarea } from "@chakra-ui/react";
import { Plus, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type AIOverride, type GlossaryEntry, type LocalSettings, type RepoAIConfig, type RepoState } from "../../api";
import { AdvancedFields } from "./AdvancedFields";
import { AdvancedToggle, RoundsField } from "./AISettings";
import { noAdvanced } from "./advanced";
import { ModelPicker } from "./ModelPicker";

/** The languages of every project of the repository, for the glossary columns. */
function useLanguages(state: RepoState): { code: string; name: string }[] {
  const [langs, setLangs] = useState<{ code: string; name: string }[]>([]);
  const ids = state.config.projects.map((p) => p.id).join(",");
  useEffect(() => {
    let live = true;
    void Promise.all(state.config.projects.map((p) => api.session.projectLanguages(p.id).catch(() => [])))
      .then((lists) => {
        const seen = new Map<string, string>();
        for (const l of lists.flat()) seen.set(l.code, l.name);
        for (const p of state.config.projects) seen.delete(p.primary);
        if (live) setLangs([...seen].map(([code, name]) => ({ code, name })).sort((a, b) => a.code.localeCompare(b.code)));
      });
    return () => {
      live = false;
    };
    // The project list is what matters, not the state object.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ids]);
  return langs;
}

/** Repo-wide overrides of the global AI settings (SPEC §14.2, §18.2). */
function Overrides({ rc, onSaved }: { rc: RepoAIConfig; onSaved: (rc: RepoAIConfig) => void }) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const o = rc.override;
  const save = (patch: Partial<AIOverride>) => {
    setError("");
    api.ai
      .saveRepoOverride({ ...o, ...patch } as AIOverride)
      .then(onSaved)
      .catch((e: unknown) => setError(errorMessage(e)));
  };
  const reset = () => {
    setError("");
    api.ai
      .resetRepoOverride()
      .then(onSaved)
      .catch((e: unknown) => setError(errorMessage(e)));
  };
  const global = (m: string) => t("ai.repo.global", { value: m || t("ai.models.none") });
  const roles = [
    { label: t("ai.settings.translator"), model: "translatorModel", adv: "translatorAdvanced", g: rc.global.translator },
    { label: t("ai.settings.reviewer"), model: "reviewerModel", adv: "reviewerAdvanced", g: rc.global.reviewer },
  ] as const;
  return (
    <Stack gap="3">
      <Text fontSize="sm" color="fg.muted">
        {t("ai.repo.intro")}
      </Text>
      {rc.error && (
        <Alert.Root status="error">
          <Alert.Indicator />
          <Alert.Description>{t("ai.repo.unreadable", { error: rc.error })}</Alert.Description>
        </Alert.Root>
      )}
      {roles.map((r) => {
        const adv = o[r.adv];
        return (
          <Stack key={r.model} gap="2" borderWidth="1px" rounded="md" p="3" data-testid={`override-${r.model}`}>
            <Heading size="sm" as="h3">
              {r.label}
            </Heading>
            <ModelPicker label={r.label} value={o[r.model] ?? ""} globalLabel={`${t("ai.models.useGlobal")} · ${global(r.g.model)}`} onChange={(id) => save({ [r.model]: id })} />
            <Checkbox.Root checked={!!adv} onCheckedChange={(e) => save({ [r.adv]: e.checked === true ? { ...(r.g.advanced ?? noAdvanced()) } : undefined })}>
              <Checkbox.HiddenInput />
              <Checkbox.Control />
              <Checkbox.Label>{t("ai.repo.overrideAdvanced")}</Checkbox.Label>
            </Checkbox.Root>
            {adv && (
              <AdvancedToggle>
                <AdvancedFields value={adv} onChange={(a) => save({ [r.adv]: a })} />
              </AdvancedToggle>
            )}
          </Stack>
        );
      })}
      <RoundsField key={o.maxRounds ?? 0} value={o.maxRounds} placeholder={global(String(rc.global.maxRounds))} onCommit={(maxRounds) => save({ maxRounds })} />
      <HStack>
        <Button size="sm" variant="outline" onClick={reset}>
          {t("ai.repo.reset")}
        </Button>
      </HStack>
      {error && <Text color="fg.error">{error}</Text>}
    </Stack>
  );
}

/** One glossary entry: the term, never-translate, a fixed translation per language and a note. */
function GlossaryRow({
  entry,
  langs,
  onChange,
  onRemove,
}: {
  entry: GlossaryEntry;
  langs: { code: string; name: string }[];
  onChange: (e: GlossaryEntry) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Stack gap="2" borderWidth="1px" rounded="md" p="3" data-testid="glossary-row">
      <HStack align="flex-end">
        <Field.Root flex="1">
          <Field.Label>{t("ai.repo.term")}</Field.Label>
          <Input size="sm" value={entry.term} onChange={(e) => onChange({ ...entry, term: e.target.value } as GlossaryEntry)} />
        </Field.Root>
        <Checkbox.Root checked={entry.neverTranslate} onCheckedChange={(e) => onChange({ ...entry, neverTranslate: e.checked === true } as GlossaryEntry)} pb="2">
          <Checkbox.HiddenInput />
          <Checkbox.Control />
          <Checkbox.Label>{t("ai.repo.neverTranslate")}</Checkbox.Label>
        </Checkbox.Root>
        <IconButton size="sm" variant="ghost" colorPalette="red" aria-label={t("ai.repo.removeTerm", { term: entry.term })} onClick={onRemove}>
          <Trash2 size={14} />
        </IconButton>
      </HStack>
      {!entry.neverTranslate && langs.length > 0 && (
        <SimpleGrid columns={{ base: 2, md: 4 }} gap="2">
          {langs.map((l) => (
            <Field.Root key={l.code}>
              <Field.Label fontSize="xs">{t("ai.repo.translationIn", { name: `${l.name} (${l.code})` })}</Field.Label>
              <Input
                size="sm"
                value={entry.translations?.[l.code] ?? ""}
                onChange={(e) => onChange({ ...entry, translations: { ...(entry.translations ?? {}), [l.code]: e.target.value } } as GlossaryEntry)}
              />
            </Field.Root>
          ))}
        </SimpleGrid>
      )}
      <Field.Root>
        <Field.Label fontSize="xs">{t("ai.repo.note")}</Field.Label>
        <Input size="sm" value={entry.note ?? ""} onChange={(e) => onChange({ ...entry, note: e.target.value } as GlossaryEntry)} />
      </Field.Root>
    </Stack>
  );
}

/** Project context and glossary (SPEC §14.6): local to this computer, repo-wide. */
function ContextAndGlossary({ initial, langs }: { initial: LocalSettings; langs: { code: string; name: string }[] }) {
  const { t } = useTranslation();
  const [local, setLocal] = useState<LocalSettings>(initial);
  const [status, setStatus] = useState<"" | "saved" | "saving">("");
  const [error, setError] = useState("");
  const glossary = local.glossary ?? [];
  const setGlossary = (g: GlossaryEntry[]) => {
    setLocal({ ...local, glossary: g } as LocalSettings);
    setStatus("");
  };
  const save = async () => {
    setStatus("saving");
    setError("");
    try {
      setLocal(await api.ai.saveLocal(local));
      setStatus("saved");
    } catch (e) {
      setError(errorMessage(e));
      setStatus("");
    }
  };
  return (
    <Stack gap="4">
      <Field.Root>
        <Field.Label>{t("ai.repo.context")}</Field.Label>
        <Textarea
          rows={4}
          placeholder={t("ai.repo.contextPlaceholder")}
          value={local.context}
          onChange={(e) => {
            setLocal({ ...local, context: e.target.value } as LocalSettings);
            setStatus("");
          }}
        />
        <Field.HelperText>{t("ai.repo.contextHelp")}</Field.HelperText>
      </Field.Root>
      <Stack gap="2">
        <Heading size="sm" as="h3">
          {t("ai.repo.glossary")}
        </Heading>
        <Text fontSize="sm" color="fg.muted">
          {t("ai.repo.glossaryHelp")}
        </Text>
        {glossary.map((g, i) => (
          <GlossaryRow
            key={i}
            entry={g}
            langs={langs}
            onChange={(e) => setGlossary(glossary.map((x, j) => (j === i ? e : x)))}
            onRemove={() => setGlossary(glossary.filter((_, j) => j !== i))}
          />
        ))}
        <HStack>
          <Button size="sm" variant="outline" onClick={() => setGlossary([...glossary, { term: "", neverTranslate: false, translations: {} } as GlossaryEntry])}>
            <Plus size={14} />
            {t("ai.repo.addTerm")}
          </Button>
        </HStack>
      </Stack>
      <HStack>
        <Button size="sm" colorPalette="blue" loading={status === "saving"} onClick={() => void save()}>
          {t("ai.repo.save")}
        </Button>
        {status === "saved" && (
          <Text fontSize="sm" color="fg.success">
            {t("ai.repo.saved")}
          </Text>
        )}
        {error && <Text color="fg.error">{error}</Text>}
      </HStack>
    </Stack>
  );
}

/** Repo settings → AI: overrides, project context and glossary (SPEC §18.2). */
export function RepoAISettings({ state }: { state: RepoState }) {
  const { t } = useTranslation();
  const [rc, setRc] = useState<RepoAIConfig | null>(null);
  const [local, setLocal] = useState<LocalSettings | null>(null);
  const [error, setError] = useState("");
  const langs = useLanguages(state);
  useEffect(() => {
    api.ai.repoConfig().then(setRc).catch((e: unknown) => setError(errorMessage(e)));
    api.ai.local().then(setLocal).catch((e: unknown) => setError(errorMessage(e)));
  }, []);
  return (
    <Stack gap="4" as="section">
      <Heading size="lg" as="h2">
        {t("ai.repo.title")}
      </Heading>
      {error && <Text color="fg.error">{error}</Text>}
      {rc && state.config.status !== "unreadable" && <Overrides rc={rc} onSaved={setRc} />}
      {local && <ContextAndGlossary initial={local} langs={langs} />}
    </Stack>
  );
}
