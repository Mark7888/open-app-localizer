import { Alert, Box, Grid, HStack, IconButton, Stack, Text } from "@chakra-ui/react";
import { observeElementRect, useVirtualizer, type Virtualizer } from "@tanstack/react-virtual";
import { Check, ChevronDown, ChevronRight, CircleAlert, FolderOpen, ShieldCheck, Sparkles, Trash2, TriangleAlert, Undo2 } from "lucide-react";
import { useEffect, useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import type { AIBadge as Badge, Cell, EditorView, Row, RowProblem } from "../../api";
import { cellOf, isChange, isUnknownKey, visibleRows, type Side } from "../../editor/rows";
import { hasMod, shortcut, useIsMac } from "../../platform";
import { useAIEnabled, useAIRunning, useAIStore } from "../../stores/aiStore";
import { useAppStore } from "../../stores/appStore";
import { AIBadge } from "../ai/AIBadge";
import { useEditorStore } from "../../stores/editorStore";
import { CharDiff } from "./CharDiff";
import { ValueCell } from "./ValueCell";

/** Background per token state (SPEC §10.2). */
const stateBg: Record<string, string | undefined> = {
  added: "green.subtle",
  changed: "yellow.subtle",
  deleted: "red.subtle",
  missing: "purple.subtle",
};

/** A container measured at zero height (not laid out yet, or under test) counts as this tall, so rows still draw. */
const FALLBACK_HEIGHT = 800;

function ProblemIcons({ problems }: { problems: RowProblem[] }) {
  if (problems.length === 0) return null;
  const error = problems.some((p) => p.level === "error");
  return (
    <Box color={error ? "fg.error" : "fg.warning"} title={problems.map((p) => p.message).join("\n")} flexShrink={0} data-testid="row-problem">
      {error ? <CircleAlert size={14} /> : <TriangleAlert size={14} />}
    </Box>
  );
}

interface SideProps {
  row: Row;
  side: Side;
  /** The language this side shows. */
  lang: string;
  editable: boolean;
  /** The side is greyed out: the primary is selected and edited on the left (SPEC §11.3). */
  disabled: boolean;
  collapsed: boolean;
  selected: boolean;
  multiline: boolean;
  /** The token's AI status on this side, if an AI run touched it (SPEC §14.4). */
  badge?: Badge;
}

/** Translate with AI and Review with AI for one cell (SPEC §14.11). */
function AIActions({ lang, row, reviewable, visible }: { lang: string; row: Row; reviewable: boolean; visible: boolean }) {
  const { t } = useTranslation();
  const enabled = useAIEnabled();
  const running = useAIRunning();
  const request = useAIStore((s) => s.request);
  const targets = [{ lang, ns: row.ns, path: row.path }];
  const disabled = !enabled || running;
  const title = (label: string) => (enabled ? label : `${label}: ${t("ai.noKey")}`);
  return (
    <HStack gap="0.5" opacity={visible ? 1 : 0} _groupHover={{ opacity: 1 }} _focusWithin={{ opacity: 1 }}>
      <IconButton
        size="2xs"
        variant="ghost"
        colorPalette="purple"
        aria-label={t("ai.actions.translate")}
        title={title(t("ai.actions.translate"))}
        disabled={disabled}
        onClick={() => void request({ kind: "translate", targets })}
      >
        <Sparkles size={14} />
      </IconButton>
      {reviewable && (
        <IconButton
          size="2xs"
          variant="ghost"
          colorPalette="purple"
          aria-label={t("ai.actions.review")}
          title={title(t("ai.actions.review"))}
          disabled={disabled}
          onClick={() => void request({ kind: "review", targets })}
        >
          <ShieldCheck size={14} />
        </IconButton>
      )}
    </HStack>
  );
}

/** One half of a row: indentation, toggle, key, value and the token's actions. */
function RowSide({ row, side, lang, editable, disabled, collapsed, selected, multiline, badge }: SideProps) {
  const { t } = useTranslation();
  const mac = useIsMac();
  const toggle = useEditorStore((s) => s.toggleCollapsed);
  const select = useEditorStore((s) => s.select);
  const setValue = useEditorStore((s) => s.setValue);
  const approve = useEditorStore((s) => s.approve);
  const revert = useEditorStore((s) => s.revert);
  const deleteKey = useEditorStore((s) => s.deleteKey);
  const cell = cellOf(row, side);
  const problems = (side === "left" ? row.leftProblems : row.rightProblems) ?? [];

  if (disabled) return <Box bg="bg.muted" opacity={0.5} />;
  if (!cell) {
    // A placeholder: this side has no such key (SPEC §11.3).
    return (
      <HStack pl={`${row.depth * 16 + 24}px`} pr="2" minH="8" bg="bg.subtle" color="fg.subtle" gap="2">
        <Text fontSize="xs" fontStyle="italic" truncate>
          {row.kind === "token" ? t("editor.placeholder") : ""}
        </Text>
        <ProblemIcons problems={problems} />
      </HStack>
    );
  }
  const token = row.kind === "token";
  const canEdit = editable && token && cell.present;
  // A key the primary does not have can only be deleted (SPEC §12.2).
  const unknown = editable && side === "right" && isUnknownKey(row);
  const showActions = editable && token && canRevert(cell) && !unknown;
  // AI works on translations of keys the primary has (SPEC §14.11).
  const showAI = editable && token && side === "right" && !unknown;
  return (
    <HStack
      align="flex-start"
      pl={`${row.depth * 16}px`}
      pr="1"
      py="0.5"
      minH="8"
      gap="1"
      bg={token ? stateBg[cell.state] : undefined}
      className="group"
      data-state={cell.state}
    >
      <Box w="6" flexShrink={0} pt="1">
        {!token && (
          <IconButton
            size="2xs"
            variant="ghost"
            aria-label={collapsed ? t("editor.expand", { key: row.key }) : t("editor.collapse", { key: row.key })}
            onClick={() => toggle(row.id)}
          >
            {collapsed ? <ChevronRight size={14} /> : <ChevronDown size={14} />}
          </IconButton>
        )}
      </Box>
      <HStack gap="1" flexShrink={0} maxW="45%" pt="1" onClick={() => select(row.id)} cursor="default">
        {row.kind === "namespace" && <FolderOpen size={14} />}
        <Text fontSize="sm" fontFamily="mono" fontWeight={row.kind === "namespace" ? "semibold" : undefined} color={token ? "fg.muted" : undefined} truncate title={row.dotted}>
          {row.key}
        </Text>
      </HStack>
      {token ? (
        <ValueCell
          cell={cell}
          label={row.dotted}
          editable={canEdit}
          multiline={multiline}
          onFocus={() => select(row.id)}
          onSave={(v) => setValue(lang, row.ns, row.path, v)}
        />
      ) : (
        <Box flex="1" />
      )}
      <HStack gap="0.5" pt="1" flexShrink={0}>
        <ProblemIcons problems={problems} />
        {badge && <AIBadge badge={badge} />}
        {showAI && <AIActions lang={lang} row={row} reviewable={cell.kind === "string"} visible={selected} />}
        {unknown && (
          <IconButton
            size="2xs"
            variant="ghost"
            colorPalette="red"
            aria-label={t("editor.deleteKey")}
            title={t("editor.deleteKeyTitle")}
            opacity={selected ? 1 : 0}
            _groupHover={{ opacity: 1 }}
            _focusVisible={{ opacity: 1 }}
            onClick={() => void deleteKey(lang, row.ns, row.path)}
          >
            <Trash2 size={14} />
          </IconButton>
        )}
        {showActions && (
          <HStack gap="0.5" opacity={selected ? 1 : 0} _groupHover={{ opacity: 1 }} _focusWithin={{ opacity: 1 }}>
            {isChange(cell) && (
              <IconButton
                size="2xs"
                variant="ghost"
                colorPalette="green"
                aria-label={t("editor.approve")}
                title={t("editor.approveTitle", { shortcut: mac ? "⌘↩" : "Ctrl+Enter" })}
                onClick={() => void approve(lang, row.ns, row.path)}
              >
                <Check size={14} />
              </IconButton>
            )}
            <IconButton
              size="2xs"
              variant="ghost"
              aria-label={t("editor.revert")}
              title={t("editor.revertTitle", { shortcut: mac ? "⌘⌫" : shortcut(false, "Backspace") })}
              onClick={() => void revert(lang, row.ns, row.path)}
            >
              <Undo2 size={14} />
            </IconButton>
          </HStack>
        )}
      </HStack>
    </HStack>
  );
}

/** The previous value and the character diff of one side, shown under a selected row (SPEC §11.3, §11.5). */
function Details({ cell, problems, depth }: { cell: Cell | null | undefined; problems: RowProblem[]; depth: number }) {
  const { t } = useTranslation();
  if (!cell && problems.length === 0) return <Box />;
  return (
    <Stack gap="1" pl={`${depth * 16 + 24}px`} pr="2" py="1" fontSize="xs">
      {cell?.previous != null && (
        <Box data-testid="previous-value">
          <Text as="span" color="fg.muted" mr="1">
            {t("editor.previous")}
          </Text>
          {cell.state === "changed" ? (
            <CharDiff from={cell.previous} to={cell.value} />
          ) : (
            <Text as="span" whiteSpace="pre-wrap">
              {cell.previous || t("editor.previousEmpty")}
            </Text>
          )}
        </Box>
      )}
      {problems.map((p) => (
        <HStack key={p.id} gap="1" align="flex-start" color={p.level === "error" ? "fg.error" : "fg.warning"}>
          <Box pt="0.5">{p.level === "error" ? <CircleAlert size={12} /> : <TriangleAlert size={12} />}</Box>
          <Text>{p.message}</Text>
        </HStack>
      ))}
    </Stack>
  );
}

/** Scrolls to the row a problem jump asked for, once it is in the list. */
function useScrollTo(virtualizer: Virtualizer<HTMLDivElement, Element>, rows: Row[]) {
  const scrollTo = useEditorStore((s) => s.scrollTo);
  const clear = useEditorStore((s) => s.clearScrollTo);
  useEffect(() => {
    if (!scrollTo) return;
    const i = rows.findIndex((r) => r.id === scrollTo);
    if (i < 0) return;
    virtualizer.scrollToIndex(i, { align: "center" });
    clear();
  }, [scrollTo, rows, virtualizer, clear]);
}

/** Whether a cell offers Revert: a change, or a filled-in value that was missing (SPEC §10.4). */
function canRevert(c: Cell | null | undefined): boolean {
  return isChange(c) || (!!c && c.state === "missing" && c.previous != null);
}

/**
 * Ctrl+Enter (⌘↩) approves and Ctrl+Backspace (⌘⌫) reverts the selected
 * token (SPEC §16). Inside a text field the keys keep their usual meaning.
 */
function useTokenShortcuts(view: EditorView, side: Side) {
  const mac = useIsMac();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Settings covers the editor; its keys must not act on the hidden rows.
      if (useAppStore.getState().settingsOpen) return;
      if (!hasMod(e, mac) || e.shiftKey || e.altKey) return;
      if (e.key !== "Enter" && e.key !== "Backspace") return;
      if (e.target instanceof HTMLElement && e.target.closest("input, textarea")) return;
      const s = useEditorStore.getState();
      const row = view.rows.find((r) => r.id === s.selected);
      if (!row || row.kind !== "token") return;
      const cell = cellOf(row, side);
      const lang = side === "left" ? view.primary : view.lang;
      if (e.key === "Enter" && isChange(cell) && !(side === "right" && isUnknownKey(row))) {
        e.preventDefault();
        void s.approve(lang, row.ns, row.path);
      } else if (e.key === "Backspace" && canRevert(cell)) {
        e.preventDefault();
        void s.revert(lang, row.ns, row.path);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [view, side, mac]);
}

/**
 * The two panes (SPEC §11.3): the primary on the left, the selected language
 * on the right, drawn as one virtualised list of shared rows so they scroll,
 * expand and line up together.
 */
export function Panes({ view }: { view: EditorView }) {
  const { t } = useTranslation();
  const overview = useEditorStore((s) => s.overview);
  const collapsed = useEditorStore((s) => s.collapsed);
  const filters = useEditorStore((s) => s.filters);
  const search = useEditorStore((s) => s.search);
  const selected = useEditorStore((s) => s.selected);
  const multiline = !useAppStore((s) => s.settings?.singleLineCells);
  const primarySelected = view.lang === view.primary;
  const side: Side = primarySelected ? "left" : "right";
  const rows = useMemo(() => visibleRows(view.rows, { collapsed, filters, search, side }), [view.rows, collapsed, filters, search, side]);
  const scroller = useRef<HTMLDivElement | null>(null);
  // The virtualiser keeps its own mutable state, so the React Compiler leaves this component alone; that is expected.
  // eslint-disable-next-line react-hooks/incompatible-library
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => 34,
    overscan: 12,
    getItemKey: (i) => rows[i]?.id ?? i,
    observeElementRect: (instance, cb) =>
      observeElementRect(instance, (rect) => cb(rect.height > 0 ? rect : { width: rect.width, height: FALLBACK_HEIGHT })),
  });
  useScrollTo(virtualizer, rows);
  useTokenShortcuts(view, side);

  const nameOf = (code: string) => overview?.languages.find((l) => l.code === code)?.name ?? code;
  const badges = useMemo(() => {
    const m = new Map<string, Badge>();
    for (const b of overview?.ai ?? []) m.set(`${b.lang}\u0000${b.ns}\u0000${b.path}`, b);
    return m;
  }, [overview?.ai]);
  const readOnly = [...view.leftFiles, ...view.rightFiles].filter((f) => f.readOnly);

  return (
    <Stack flex="1" minW="0" minH="0" gap="0">
      <Grid templateColumns="1fr 1fr" borderBottomWidth="1px" bg="bg.subtle" fontSize="sm" fontWeight="semibold">
        <Text px="3" py="1.5" truncate data-testid="left-title">
          {primarySelected
            ? t("editor.primaryPaneEditable", { name: nameOf(view.primary), code: view.primary })
            : t("editor.primaryPane", { name: nameOf(view.primary), code: view.primary })}
        </Text>
        <Text px="3" py="1.5" borderLeftWidth="1px" truncate color={primarySelected ? "fg.muted" : undefined} data-testid="right-title">
          {primarySelected ? t("editor.primarySelected") : t("editor.targetPane", { name: nameOf(view.lang), code: view.lang })}
        </Text>
      </Grid>
      {readOnly.map((f) => (
        <Alert.Root key={f.rel} status="error" size="sm" borderRadius="0">
          <Alert.Indicator />
          <Alert.Description>{t("editor.readOnly", { file: f.rel, error: f.error })}</Alert.Description>
        </Alert.Root>
      ))}
      <Box ref={scroller} flex="1" minH="0" overflowY="auto" data-testid="rows">
        {rows.length === 0 ? (
          <Text p="4" color="fg.muted">
            {view.rows.length === 0 ? t("editor.noRows") : t("editor.noMatches")}
          </Text>
        ) : (
          <Box position="relative" h={`${virtualizer.getTotalSize()}px`}>
            {virtualizer.getVirtualItems().map((item) => {
              const row = rows[item.index];
              if (!row) return null;
              const isSelected = row.id === selected;
              const common = { row, collapsed: collapsed.has(row.id), selected: isSelected, multiline };
              return (
                <Box
                  key={item.key}
                  ref={virtualizer.measureElement}
                  data-index={item.index}
                  data-row={row.id}
                  position="absolute"
                  top="0"
                  left="0"
                  w="100%"
                  transform={`translateY(${item.start}px)`}
                  borderBottomWidth="1px"
                  borderColor="border.muted"
                  outline={isSelected ? "2px solid" : undefined}
                  outlineColor="blue.focusRing"
                  outlineOffset="-2px"
                  aria-selected={isSelected}
                >
                  <Grid templateColumns="1fr 1fr">
                    <RowSide {...common} side="left" lang={view.primary} editable={primarySelected} disabled={false} />
                    <Box borderLeftWidth="1px">
                      <RowSide
                        {...common}
                        side="right"
                        lang={view.lang}
                        editable={!primarySelected}
                        disabled={primarySelected}
                        badge={badges.get(`${view.lang}\u0000${row.ns}\u0000${row.path}`)}
                      />
                    </Box>
                  </Grid>
                  {isSelected && (
                    <Grid templateColumns="1fr 1fr" borderTopWidth="1px" borderColor="border.muted">
                      <Details cell={row.left} problems={row.leftProblems ?? []} depth={row.depth} />
                      <Box borderLeftWidth="1px">
                        {!primarySelected && <Details cell={row.right} problems={row.rightProblems ?? []} depth={row.depth} />}
                      </Box>
                    </Grid>
                  )}
                </Box>
              );
            })}
          </Box>
        )}
      </Box>
    </Stack>
  );
}
