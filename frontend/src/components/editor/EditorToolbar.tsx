import { Button, HStack, IconButton, Input, InputGroup, Text } from "@chakra-ui/react";
import { Redo2, Search, Undo, WrapText } from "lucide-react";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { FILTERS } from "../../editor/rows";
import { hasMod, shortcut, useIsMac } from "../../platform";
import { useAppStore } from "../../stores/appStore";
import { useEditorStore } from "../../stores/editorStore";

/** Search, the "show only" filters and the multi-line toggle above the panes (SPEC §11.4). */
export function EditorToolbar() {
  const { t } = useTranslation();
  const mac = useIsMac();
  const search = useEditorStore((s) => s.search);
  const setSearch = useEditorStore((s) => s.setSearch);
  const filters = useEditorStore((s) => s.filters);
  const toggleFilter = useEditorStore((s) => s.toggleFilter);
  const undo = useEditorStore((s) => s.undo);
  const redo = useEditorStore((s) => s.redo);
  const singleLine = useAppStore((s) => s.settings?.singleLineCells ?? false);
  const saveSettings = useAppStore((s) => s.saveSettings);
  const input = useRef<HTMLInputElement | null>(null);

  // Ctrl+F (⌘F) focuses the search; Ctrl+Shift+F stays the fetch shortcut (SPEC §16).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Settings covers the editor; its keys must not act on the hidden rows.
      if (useAppStore.getState().settingsOpen) return;
      if (hasMod(e, mac) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        input.current?.focus();
        input.current?.select();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mac]);

  return (
    <HStack px="3" py="1.5" gap="3" borderBottomWidth="1px" wrap="wrap">
      <HStack gap="0.5">
        <IconButton size="xs" variant="ghost" aria-label={t("editor.undo")} title={t("editor.undoTitle", { shortcut: shortcut(mac, "Z") })} onClick={() => void undo()}>
          <Undo size={14} />
        </IconButton>
        <IconButton
          size="xs"
          variant="ghost"
          aria-label={t("editor.redo")}
          title={t("editor.redoTitle", { shortcut: mac ? "⇧⌘Z" : "Ctrl+Shift+Z" })}
          onClick={() => void redo()}
        >
          <Redo2 size={14} />
        </IconButton>
      </HStack>
      <InputGroup startElement={<Search size={14} />} maxW="320px" flex="1">
        <Input
          ref={input}
          size="sm"
          type="search"
          value={search}
          placeholder={t("editor.search")}
          aria-label={t("editor.search")}
          title={t("editor.searchShortcut", { shortcut: shortcut(mac, "F") })}
          onChange={(e) => setSearch(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              setSearch("");
              e.currentTarget.blur();
            }
          }}
        />
      </InputGroup>
      <HStack gap="1" role="group" aria-label={t("editor.filters.label")}>
        <Text fontSize="sm" color="fg.muted">
          {t("editor.filters.label")}
        </Text>
        {FILTERS.map((f) => {
          const on = filters.includes(f);
          return (
            <Button key={f} size="xs" variant={on ? "solid" : "outline"} aria-pressed={on} onClick={() => toggleFilter(f)}>
              {t(`editor.filters.${f}`)}
            </Button>
          );
        })}
      </HStack>
      <Button
        size="xs"
        variant={singleLine ? "outline" : "subtle"}
        ml="auto"
        aria-pressed={!singleLine}
        title={singleLine ? t("editor.multilineOff") : t("editor.multilineOn")}
        onClick={() => void saveSettings({ singleLineCells: !singleLine })}
      >
        <WrapText size={14} />
        {t("editor.multiline")}
      </Button>
    </HStack>
  );
}
