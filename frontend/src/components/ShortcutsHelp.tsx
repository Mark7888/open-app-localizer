import { IconButton, Kbd, Table } from "@chakra-ui/react";
import { Keyboard } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useIsMac } from "../platform";
import { Modal } from "./repo/Modal";

/** The shortcuts of SPEC §16 as each platform writes them: [label key, Windows/Linux, macOS]. */
const SHORTCUTS: [string, string[], string[]][] = [
  ["undo", ["Ctrl+Z"], ["⌘Z"]],
  ["redo", ["Ctrl+Shift+Z", "Ctrl+Y"], ["⇧⌘Z"]],
  ["search", ["Ctrl+F"], ["⌘F"]],
  ["next", ["F8", "Alt+↓"], ["F8", "⌥↓"]],
  ["previous", ["Shift+F8", "Alt+↑"], ["⇧F8", "⌥↑"]],
  ["approve", ["Ctrl+Enter"], ["⌘↩"]],
  ["revert", ["Ctrl+Backspace"], ["⌘⌫"]],
  ["commitEdit", ["Enter"], ["↩"]],
  ["cancelEdit", ["Esc"], ["Esc"]],
  ["newLine", ["Shift+Enter"], ["⇧↩"]],
  ["problems", ["Ctrl+Shift+M"], ["⇧⌘M"]],
  ["fetch", ["Ctrl+Shift+F"], ["⇧⌘F"]],
  ["settings", ["Ctrl+,"], ["⌘,"]],
  ["nextLanguage", ["Ctrl+PgDn"], ["⌥⌘↓"]],
  ["previousLanguage", ["Ctrl+PgUp"], ["⌥⌘↑"]],
];

/** The ? button in the toolbar and the shortcuts overlay it opens (SPEC §16). */
export function ShortcutsHelp() {
  const { t } = useTranslation();
  const mac = useIsMac();
  const [open, setOpen] = useState(false);
  return (
    <>
      <IconButton aria-label={t("shortcuts.open")} title={t("shortcuts.open")} variant="ghost" size="sm" onClick={() => setOpen(true)}>
        <Keyboard size={18} />
      </IconButton>
      {open && (
        <Modal open title={t("shortcuts.title")} closeLabel={t("app.close")} onClose={() => setOpen(false)}>
          <Table.Root size="sm" data-testid="shortcuts">
            <Table.Body>
              {SHORTCUTS.map(([key, other, macKeys]) => (
                <Table.Row key={key}>
                  <Table.Cell>{t(`shortcuts.${key}`)}</Table.Cell>
                  <Table.Cell textAlign="end">
                    {(mac ? macKeys : other).map((k, i) => (
                      <span key={k}>
                        {i > 0 && " / "}
                        <Kbd size="sm">{k}</Kbd>
                      </span>
                    ))}
                  </Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        </Modal>
      )}
    </>
  );
}
