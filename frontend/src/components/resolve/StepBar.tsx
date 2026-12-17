import { Badge, Box, Button, Code, HStack, NativeSelect, Stack, Table, Text } from "@chakra-ui/react";
import { Check, RotateCcw, ShieldCheck, Sparkles, Trash2, Wand2, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { Mode, ModeChoice, RenamePair, RenameRow, ResolveState } from "../../api";
import { useAIEnabled, useAIRunning, useAIStore } from "../../stores/aiStore";
import { useEditorStore } from "../../stores/editorStore";

/** Whether AI buttons work now, and the tooltip when they do not (SPEC §14.12). */
function useAIButton(): { disabled: boolean; title?: string } {
  const { t } = useTranslation();
  const enabled = useAIEnabled();
  const running = useAIRunning();
  const estimating = useAIStore((s) => s.estimating);
  if (!enabled) return { disabled: true, title: t("ai.noKey") };
  return { disabled: running || estimating };
}

/** How tall a step's list may grow before it scrolls, so the editor stays in view. */
const LIST_MAX_H = "38vh";

function nsLabel(ns: string, root: string) {
  return ns || root;
}

/** A key with its namespace, as the step lists show it. */
function KeyText({ ns, k, namespaced }: { ns: string; k: string; namespaced: boolean }) {
  return (
    <Code size="sm" whiteSpace="normal" wordBreak="break-all">
      {namespaced && ns ? `${ns}:` : ""}
      {k}
    </Code>
  );
}

/** Step 1 (SPEC §12.2): per-language counts and Approve all / Revert all for the open language. */
function Step1({ resolve }: { resolve: ResolveState }) {
  const { t } = useTranslation();
  const overview = useEditorStore((s) => s.overview);
  const lang = useEditorStore((s) => s.lang);
  const select = useEditorStore((s) => s.selectLanguage);
  const approveAll = useEditorStore((s) => s.approveAll);
  const revertAll = useEditorStore((s) => s.revertAll);
  const request = useAIStore((s) => s.request);
  const aiButton = useAIButton();
  const nameOf = (code: string) => overview?.languages.find((l) => l.code === code)?.name ?? code;
  const here = resolve.changes.some((c) => c.lang === lang);
  const changed = resolve.changes.map((c) => c.lang);
  // Tokens of these languages the reviewer failed: Fix with AI sends them back to the translator.
  const flagged = [...new Set((overview?.ai ?? []).filter((b) => changed.includes(b.lang) && (b.status === "rejected" || b.status === "minor")).map((b) => b.lang))];
  return (
    <Stack gap="2">
      <Text fontSize="sm">{t("resolve.step1.intro")}</Text>
      <HStack gap="2" wrap="wrap">
        {resolve.changes.map((c) => (
          <Button key={c.lang} size="xs" variant={c.lang === lang ? "subtle" : "outline"} onClick={() => void select(c.lang)}>
            {t("resolve.step1.language", { name: nameOf(c.lang), count: c.count })}
          </Button>
        ))}
        <Box flex="1" />
        <Button size="xs" variant="outline" {...aiButton} title={aiButton.title ?? t("resolve.step1.aiReviewTitle")} onClick={() => void request({ kind: "review", changes: changed })}>
          <ShieldCheck size={14} />
          {t("resolve.step1.aiReview")}
        </Button>
        <Button
          size="xs"
          variant="outline"
          disabled={aiButton.disabled || flagged.length === 0}
          title={aiButton.title ?? t("resolve.step1.fixTitle")}
          onClick={() => void request({ kind: "fix", rejected: flagged })}
        >
          <Wand2 size={14} />
          {t("resolve.step1.fix")}
        </Button>
        <Button size="xs" colorPalette="green" disabled={!here} onClick={() => void approveAll(lang)}>
          <Check size={14} />
          {t("resolve.step1.approveAll")} {here && t("resolve.step1.forLanguage", { name: nameOf(lang) })}
        </Button>
        <Button size="xs" variant="outline" disabled={!here} onClick={() => void revertAll(lang)}>
          <RotateCcw size={14} />
          {t("resolve.step1.revertAll")}
        </Button>
      </HStack>
      <Text fontSize="xs" color="fg.muted">
        {t("resolve.step1.unknownHint")}
      </Text>
    </Stack>
  );
}

function pairOf(row: RenameRow, choice: number): RenamePair | null {
  const c = row.candidates[choice];
  if (!c) return null;
  return { from: { ns: row.ns, path: row.path }, to: { ns: c.ns, path: c.path } };
}

/** Every pair of a row, for Decline: none of its candidates is suggested again. */
function allPairs(row: RenameRow): RenamePair[] {
  return row.candidates.map((_, i) => pairOf(row, i)).filter((p): p is RenamePair => p !== null);
}

/** Step 2 (SPEC §12.3): the matching table. */
export function RenameTable({ resolve, namespaced }: { resolve: ResolveState; namespaced: boolean }) {
  const { t } = useTranslation();
  const confirm = useEditorStore((s) => s.confirmRenames);
  const decline = useEditorStore((s) => s.declineRenames);
  // The user's choice per removed key; rows without one use Go's suggestion.
  const [choices, setChoices] = useState<Record<string, number>>({});
  const rowKey = (r: RenameRow) => `${r.ns}\u0000${r.path}`;
  const choiceOf = (r: RenameRow) => choices[rowKey(r)] ?? r.suggested;
  const root = t("resolve.step2.root");

  const confirmAll = () => {
    const pairs: RenamePair[] = [];
    const declined: RenamePair[] = [];
    for (const r of resolve.renames) {
      const p = pairOf(r, choiceOf(r));
      if (p) pairs.push(p);
      else if (choices[rowKey(r)] === -1) declined.push(...allPairs(r));
    }
    void (async () => {
      if (declined.length > 0) await decline(declined);
      if (pairs.length > 0) await confirm(pairs);
    })();
  };

  return (
    <Stack gap="2">
      <HStack>
        <Text fontSize="sm" flex="1">
          {t("resolve.step2.intro")}
        </Text>
        <Button size="xs" colorPalette="green" onClick={confirmAll}>
          {t("resolve.step2.confirmAll")}
        </Button>
      </HStack>
      <Box maxH={LIST_MAX_H} overflowY="auto" borderWidth="1px" rounded="md">
        <Table.Root size="sm" stickyHeader>
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader>{t("resolve.step2.removed")}</Table.ColumnHeader>
              <Table.ColumnHeader>{t("resolve.step2.newKey")}</Table.ColumnHeader>
              <Table.ColumnHeader />
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {resolve.renames.map((r) => {
              const choice = choiceOf(r);
              const c = r.candidates[choice];
              return (
                <Table.Row key={rowKey(r)} data-testid="rename-row">
                  <Table.Cell verticalAlign="top">
                    <Stack gap="0.5">
                      <KeyText ns={r.ns} k={r.key} namespaced={namespaced} />
                      <Text fontSize="xs" color="fg.muted" lineClamp={2}>
                        {r.value}
                      </Text>
                    </Stack>
                  </Table.Cell>
                  <Table.Cell verticalAlign="top">
                    <Stack gap="1">
                      <NativeSelect.Root size="xs">
                        <NativeSelect.Field
                          aria-label={t("resolve.step2.newKey")}
                          value={String(choice)}
                          onChange={(e) => setChoices({ ...choices, [rowKey(r)]: Number(e.target.value) })}
                        >
                          {r.candidates.map((cand, i) => (
                            <option key={`${cand.ns}\u0000${cand.path}`} value={String(i)}>
                              {namespaced && cand.ns ? `${cand.ns}:` : ""}
                              {cand.key}
                            </option>
                          ))}
                          <option value="-1">{t("resolve.step2.notRename")}</option>
                        </NativeSelect.Field>
                        <NativeSelect.Indicator />
                      </NativeSelect.Root>
                      {c && (
                        <HStack gap="1" wrap="wrap">
                          {c.exact ? (
                            <Badge size="sm" colorPalette="green">
                              {t("resolve.step2.exact")}
                            </Badge>
                          ) : (
                            <Badge size="sm" colorPalette="yellow" title={t("resolve.step2.changedTitle")}>
                              {t("resolve.step2.changed")}
                            </Badge>
                          )}
                          {c.moved && (
                            <Badge size="sm" colorPalette="purple">
                              {t("resolve.step2.moved", { from: nsLabel(r.ns, root), to: nsLabel(c.ns, root) })}
                            </Badge>
                          )}
                        </HStack>
                      )}
                    </Stack>
                  </Table.Cell>
                  <Table.Cell verticalAlign="top" textAlign="end" whiteSpace="nowrap">
                    <Button
                      size="xs"
                      colorPalette="green"
                      disabled={!c}
                      onClick={() => {
                        const p = pairOf(r, choice);
                        if (p) void confirm([p]);
                      }}
                    >
                      <Check size={14} />
                      {t("resolve.step2.confirm")}
                    </Button>{" "}
                    <Button size="xs" variant="outline" onClick={() => void decline(allPairs(r))}>
                      <X size={14} />
                      {t("resolve.step2.decline")}
                    </Button>
                  </Table.Cell>
                </Table.Row>
              );
            })}
          </Table.Body>
        </Table.Root>
      </Box>
    </Stack>
  );
}

/** Step 3 (SPEC §12.4): deletions to accept or restore. */
function Deletions({ resolve, namespaced }: { resolve: ResolveState; namespaced: boolean }) {
  const { t } = useTranslation();
  const accept = useEditorStore((s) => s.acceptDeletions);
  const restore = useEditorStore((s) => s.restoreDeletion);
  return (
    <Stack gap="2">
      <HStack>
        <Text fontSize="sm" flex="1">
          {t("resolve.step3.intro")}
        </Text>
        <Button size="xs" colorPalette="red" onClick={() => void accept(resolve.deletions.map((d) => ({ ns: d.ns, path: d.path })))}>
          <Trash2 size={14} />
          {t("resolve.step3.acceptAll")}
        </Button>
      </HStack>
      <Box maxH={LIST_MAX_H} overflowY="auto" borderWidth="1px" rounded="md">
        <Table.Root size="sm">
          <Table.Body>
            {resolve.deletions.map((d) => (
              <Table.Row key={`${d.ns}\u0000${d.path}`} data-testid="deletion-row">
                <Table.Cell>
                  <KeyText ns={d.ns} k={d.key} namespaced={namespaced} />
                </Table.Cell>
                <Table.Cell color="fg.muted" textDecoration="line-through">
                  {d.value}
                </Table.Cell>
                <Table.Cell textAlign="end" whiteSpace="nowrap">
                  <Button size="xs" colorPalette="red" onClick={() => void accept([{ ns: d.ns, path: d.path }])}>
                    {t("resolve.step3.accept")}
                  </Button>{" "}
                  <Button size="xs" variant="outline" onClick={() => void restore(d.ns, d.path)}>
                    {t("resolve.step3.restore")}
                  </Button>
                </Table.Cell>
              </Table.Row>
            ))}
          </Table.Body>
        </Table.Root>
      </Box>
    </Stack>
  );
}

/** A mode picker; Automatic needs an OpenRouter key (SPEC §14.12). */
function ModeSelect({ value, label, onChange }: { value: Mode | ""; label: string; onChange: (m: Mode) => void }) {
  const { t } = useTranslation();
  const enabled = useAIEnabled();
  return (
    <NativeSelect.Root size="xs" minW="28">
      <NativeSelect.Field aria-label={label} value={value} onChange={(e) => onChange(e.target.value as Mode)}>
        {value === "" && <option value="">—</option>}
        <option value="manual">{t("resolve.step4.manual")}</option>
        <option value="automatic" disabled={!enabled} title={enabled ? undefined : t("resolve.step4.automaticNoKey")}>
          {t("resolve.step4.automatic")}
        </option>
      </NativeSelect.Field>
      <NativeSelect.Indicator />
    </NativeSelect.Root>
  );
}

/** Step 4, first part (SPEC §12.5): a mode per token and language, with bulk choices. */
export function ModeGrid({ resolve, namespaced }: { resolve: ResolveState; namespaced: boolean }) {
  const { t } = useTranslation();
  const overview = useEditorStore((s) => s.overview);
  const start = useEditorStore((s) => s.startTranslations);
  const request = useAIStore((s) => s.request);
  const aiButton = useAIButton();
  const langs = (overview?.languages ?? []).filter((l) => !l.primary);
  const [modes, setModes] = useState<Record<string, Mode>>({});
  const cellKey = (ns: string, path: string, lang: string) => `${ns}\u0000${path}\u0000${lang}`;
  const modeOf = (ns: string, path: string, lang: string): Mode => modes[cellKey(ns, path, lang)] ?? "manual";
  const setLanguage = (lang: string, m: Mode) => {
    const next = { ...modes };
    for (const tok of resolve.translations) next[cellKey(tok.ns, tok.path, lang)] = m;
    setModes(next);
  };
  const setAll = (m: Mode) => {
    const next: Record<string, Mode> = {};
    for (const tok of resolve.translations) for (const l of langs) next[cellKey(tok.ns, tok.path, l.code)] = m;
    setModes(next);
  };
  const submit = () => {
    const choices: ModeChoice[] = resolve.translations.flatMap((tok) =>
      langs.length > 0
        ? langs.map((l) => ({ ns: tok.ns, path: tok.path, lang: l.code, mode: modeOf(tok.ns, tok.path, l.code) }))
        : [{ ns: tok.ns, path: tok.path, lang: "", mode: "manual" as Mode }],
    );
    const manual = choices.filter((c) => c.mode === "manual");
    const automatic = choices.filter((c) => c.mode === "automatic");
    void (async () => {
      if (manual.length > 0) await start(manual);
      // Automatic tokens are approved and nulled by the run itself, once its cost is confirmed (SPEC §12.5, §14.9).
      if (automatic.length > 0) await request({ kind: "translate", choices: automatic });
    })();
  };
  return (
    <Stack gap="2">
      <HStack wrap="wrap">
        <Text fontSize="sm" flex="1" minW="60">
          {t("resolve.step4.intro")}
        </Text>
        <Button size="xs" variant="outline" onClick={() => setAll("manual")}>
          {t("resolve.step4.allManual")}
        </Button>
        <Button size="xs" variant="outline" disabled={aiButton.disabled} title={aiButton.title} onClick={() => setAll("automatic")}>
          <Sparkles size={14} />
          {t("resolve.step4.allAutomatic")}
        </Button>
        <Button size="xs" colorPalette="blue" onClick={submit}>
          {t("resolve.step4.start")}
        </Button>
      </HStack>
      <Box maxH={LIST_MAX_H} overflow="auto" borderWidth="1px" rounded="md">
        <Table.Root size="sm" stickyHeader>
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeader>{t("resolve.step4.key")}</Table.ColumnHeader>
              {langs.map((l) => (
                <Table.ColumnHeader key={l.code}>
                  <Stack gap="1">
                    <Text>{l.name}</Text>
                    <ModeSelect value="" label={l.name} onChange={(m) => setLanguage(l.code, m)} />
                  </Stack>
                </Table.ColumnHeader>
              ))}
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {resolve.translations.map((tok) => (
              <Table.Row key={`${tok.ns}\u0000${tok.path}`} data-testid="translation-row">
                <Table.Cell>
                  <Stack gap="0.5">
                    <HStack gap="1">
                      <KeyText ns={tok.ns} k={tok.key} namespaced={namespaced} />
                      <Badge size="sm" colorPalette={tok.state === "added" ? "green" : "yellow"}>
                        {t(`editor.state.${tok.state}`)}
                      </Badge>
                    </HStack>
                    <Text fontSize="xs" color="fg.muted" lineClamp={2}>
                      {tok.value}
                    </Text>
                  </Stack>
                </Table.Cell>
                {langs.map((l) => (
                  <Table.Cell key={l.code}>
                    <ModeSelect
                      value={modeOf(tok.ns, tok.path, l.code)}
                      label={`${tok.key} · ${l.name}`}
                      onChange={(m) => setModes({ ...modes, [cellKey(tok.ns, tok.path, l.code)]: m })}
                    />
                  </Table.Cell>
                ))}
              </Table.Row>
            ))}
          </Table.Body>
        </Table.Root>
      </Box>
    </Stack>
  );
}

/** Step 4, second part: what is left to fill in, approve or fix. */
function FillIn({ resolve }: { resolve: ResolveState }) {
  const { t } = useTranslation();
  const lang = useEditorStore((s) => s.lang);
  const primary = useEditorStore((s) => s.view?.primary);
  const showOnly = useEditorStore((s) => s.showOnly);
  const addMissing = useEditorStore((s) => s.addMissingKeys);
  const approveAll = useEditorStore((s) => s.approveAll);
  const revertAll = useEditorStore((s) => s.revertAll);
  const setProblemsOpen = useEditorStore((s) => s.setProblemsOpen);
  const request = useAIStore((s) => s.request);
  const aiButton = useAIButton();
  const translation = !!lang && lang !== primary;
  return (
    <Stack gap="2">
      <Text fontSize="sm">{t("resolve.step4.fill")}</Text>
      <HStack gap="3" wrap="wrap">
        {resolve.missing > 0 && (
          <HStack gap="2">
            <Text fontSize="sm">{t("resolve.step4.missing", { count: resolve.missing })}</Text>
            <Button size="xs" variant="outline" onClick={() => showOnly("missing")}>
              {t("resolve.step4.showMissing")}
            </Button>
            {translation && (
              <Button
                size="xs"
                variant="outline"
                disabled={aiButton.disabled}
                title={aiButton.title ?? t("resolve.step4.translateMissingTitle")}
                onClick={() => void request({ kind: "translate", missing: [lang] })}
              >
                <Sparkles size={14} />
                {t("resolve.step4.translateMissing")}
              </Button>
            )}
            {resolve.absent > 0 && (
              <Button size="xs" variant="outline" title={t("resolve.step4.addMissingTitle")} onClick={() => void addMissing()}>
                {t("resolve.step4.addMissing")}
              </Button>
            )}
          </HStack>
        )}
        {resolve.toApprove > 0 && (
          <HStack gap="2">
            <Text fontSize="sm">{t("resolve.step4.toApprove", { count: resolve.toApprove })}</Text>
            <Button size="xs" colorPalette="green" disabled={!translation} onClick={() => void approveAll(lang)}>
              <Check size={14} />
              {t("resolve.step1.approveAll")}
            </Button>
            <Button size="xs" variant="outline" disabled={!translation} onClick={() => void revertAll(lang)}>
              {t("resolve.step1.revertAll")}
            </Button>
          </HStack>
        )}
        {resolve.problems > 0 && (
          <HStack gap="2">
            <Text fontSize="sm">{t("resolve.step4.problems", { count: resolve.problems })}</Text>
            <Button size="xs" variant="outline" onClick={() => setProblemsOpen(true)}>
              {t("resolve.step4.showProblems")}
            </Button>
          </HStack>
        )}
      </HStack>
    </Stack>
  );
}

/** The step bar under the stepper (SPEC §11.1): the current step's actions and lists. */
export function StepBar({ onApply }: { onApply: () => void }) {
  const { t } = useTranslation();
  const overview = useEditorStore((s) => s.overview);
  const resolve = overview?.resolve;
  if (!overview || !resolve) return null;
  const namespaced = overview.namespaced;
  let body;
  switch (resolve.current) {
    case 1:
      body = <Step1 resolve={resolve} />;
      break;
    case 2:
      body = <RenameTable resolve={resolve} namespaced={namespaced} />;
      break;
    case 3:
      body = <Deletions resolve={resolve} namespaced={namespaced} />;
      break;
    case 4:
      body = resolve.translations.length > 0 ? <ModeGrid resolve={resolve} namespaced={namespaced} /> : <FillIn resolve={resolve} />;
      break;
    default:
      body = (
        <HStack>
          <Text fontSize="sm" flex="1">
            {t("resolve.done")}
          </Text>
          <Button size="xs" colorPalette="green" onClick={onApply}>
            {t("resolve.apply")}
          </Button>
        </HStack>
      );
  }
  return (
    <Box px="3" py="2" borderBottomWidth="1px" bg="bg.subtle" data-testid="step-bar">
      {body}
    </Box>
  );
}
