import { Box, Button, Code, Stack, Text, Textarea } from "@chakra-ui/react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Cell } from "../../api";
import { oneLine } from "../../editor/rows";
import { Modal } from "../repo/Modal";

/** How long typing must pause before a cell saves on its own (SPEC §11.6). */
export const AUTO_SAVE_DELAY = 2000;

interface Props {
  cell: Cell;
  /** The key, for labels. */
  label: string;
  editable: boolean;
  /** Cells grow into multi-line text areas; otherwise they stay one line and show ↵. */
  multiline: boolean;
  onSave: (value: string) => Promise<boolean>;
  onFocus: () => void;
}

/** What a cell shows when it is not being edited. */
function Display({ cell, multiline }: { cell: Cell; multiline: boolean }) {
  const { t } = useTranslation();
  if (cell.kind === "null") {
    return (
      <Text as="span" fontStyle="italic" color="purple.fg">
        {t("editor.missing")}
      </Text>
    );
  }
  if (cell.kind === "invalid") {
    return (
      <Text as="span" color="fg.error">
        <Code size="sm">{cell.value}</Code> {t("editor.invalid")}
      </Text>
    );
  }
  return (
    <Text
      as="span"
      whiteSpace={multiline ? "pre-wrap" : "nowrap"}
      overflow={multiline ? undefined : "hidden"}
      textOverflow={multiline ? undefined : "ellipsis"}
      wordBreak="break-word"
      textDecoration={cell.present ? undefined : "line-through"}
      color={cell.present ? undefined : "fg.muted"}
    >
      {multiline ? cell.value : oneLine(cell.value)}
    </Text>
  );
}

/**
 * One editable value (SPEC §11.6): Enter commits, Esc cancels, Shift+Enter
 * adds a line break. It saves when the cell loses focus and after two
 * seconds without typing. When the value changes on disk while the user has
 * unsaved input, it asks which version to keep (SPEC §10.7).
 */
export function ValueCell({ cell, label, editable, multiline, onSave, onFocus }: Props) {
  const { t } = useTranslation();
  // null is a missing value: saving even an empty string fills it.
  const diskValue: string | null = cell.kind === "null" ? null : cell.value;
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(diskValue ?? "");
  // base is the value the draft started from, or last saved: input that differs from it is unsaved.
  const [base, setBase] = useState<string | null>(diskValue);
  const [conflict, setConflict] = useState<{ mine: string; disk: string | null } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const area = useRef<HTMLTextAreaElement | null>(null);
  // Whether the user typed since the cell opened: only typing fills a missing value (SPEC §11.6).
  const typed = useRef(false);

  // The value on disk changed: take it, unless the user has unsaved input that differs.
  // Adjusted while rendering rather than in an effect, so the cell never shows a stale value.
  const [seen, setSeen] = useState<string | null>(diskValue);
  if (diskValue !== seen) {
    setSeen(diskValue);
    if (diskValue !== base) {
      if (editing && draft !== (base ?? "")) {
        setConflict({ mine: draft, disk: diskValue });
      } else {
        setBase(diskValue);
        setDraft(diskValue ?? "");
      }
    }
  }

  useEffect(() => () => clearTimeout(timer.current), []);
  useEffect(() => {
    if (editing) area.current?.focus();
  }, [editing]);

  const save = async (value: string) => {
    clearTimeout(timer.current);
    if (value === base) return;
    // Opening a missing value and leaving it without typing keeps it missing.
    if (base === null && !typed.current) return;
    setBase(value);
    await onSave(value);
  };

  const start = () => {
    if (!editable) return;
    setDraft(diskValue ?? "");
    setBase(diskValue);
    typed.current = false;
    setEditing(true);
    onFocus();
  };

  const finish = (keep: boolean) => {
    clearTimeout(timer.current);
    setEditing(false);
    if (keep) void save(draft);
    else setDraft(base ?? "");
  };

  if (!editing) {
    return (
      <Box
        flex="1"
        minW="0"
        px="1"
        py="0.5"
        rounded="sm"
        cursor={editable ? "text" : "default"}
        tabIndex={editable ? 0 : undefined}
        role={editable ? "button" : undefined}
        aria-label={editable ? t("editor.edit", { key: label }) : undefined}
        _hover={editable ? { bg: "bg.emphasized" } : undefined}
        onClick={start}
        onFocus={onFocus}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
            e.preventDefault();
            start();
          }
        }}
        data-testid="cell"
      >
        <Display cell={cell} multiline={multiline} />
      </Box>
    );
  }

  return (
    <>
      <Textarea
        ref={area}
        size="sm"
        flex="1"
        minW="0"
        value={draft}
        aria-label={t("editor.edit", { key: label })}
        autoresize={multiline}
        rows={1}
        resize="none"
        whiteSpace={multiline ? "pre-wrap" : "pre"}
        overflowX={multiline ? undefined : "hidden"}
        onChange={(e) => {
          const v = e.target.value;
          typed.current = true;
          setDraft(v);
          clearTimeout(timer.current);
          timer.current = setTimeout(() => void save(v), AUTO_SAVE_DELAY);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.shiftKey && !e.ctrlKey && !e.metaKey) {
            e.preventDefault();
            finish(true);
          } else if (e.key === "Escape") {
            e.preventDefault();
            finish(false);
          }
        }}
        onBlur={() => {
          if (!conflict) finish(true);
        }}
      />
      {conflict && (
        <Modal
          open
          title={t("editor.conflict.title")}
          closeLabel={t("editor.conflict.useDisk")}
          onClose={() => {
            setBase(conflict.disk);
            setDraft(conflict.disk ?? "");
            setConflict(null);
            setEditing(false);
          }}
          actions={
            <Button
              colorPalette="blue"
              onClick={() => {
                const mine = conflict.mine;
                setConflict(null);
                setEditing(false);
                setBase(mine);
                void onSave(mine);
              }}
            >
              {t("editor.conflict.keepMine")}
            </Button>
          }
        >
          <Stack gap="3">
            <Text>{t("editor.conflict.body", { key: label })}</Text>
            <Stack gap="1">
              <Text fontWeight="semibold">{t("editor.conflict.mine")}</Text>
              <Code display="block" whiteSpace="pre-wrap" p="2" data-testid="conflict-mine">
                {conflict.mine}
              </Code>
            </Stack>
            <Stack gap="1">
              <Text fontWeight="semibold">{t("editor.conflict.disk")}</Text>
              <Code display="block" whiteSpace="pre-wrap" p="2" data-testid="conflict-disk">
                {conflict.disk ?? t("editor.missing")}
              </Code>
            </Stack>
          </Stack>
        </Modal>
      )}
    </>
  );
}
