import { Badge, Box, Button, HStack, IconButton, Menu, Portal, Stack, Text } from "@chakra-ui/react";
import { EllipsisVertical, Plus, Star, TriangleAlert } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { LanguageEntry } from "../../api";
import { useEditorStore } from "../../stores/editorStore";
import { AddLanguageDialog, RemoveLanguageDialog } from "./LanguageDialogs";

/** Coloured counts like git's: added, changed, deleted, missing, then problems (SPEC §11.2). */
function Counts({ entry }: { entry: LanguageEntry }) {
  const { t } = useTranslation();
  const { counts, errors, warnings } = entry;
  const items: { n: number; color: string; label: string; sign: string }[] = [
    { n: counts.added, color: "green", label: t("editor.counts.added", { count: counts.added }), sign: "+" },
    { n: counts.changed, color: "yellow", label: t("editor.counts.changed", { count: counts.changed }), sign: "~" },
    { n: counts.deleted, color: "red", label: t("editor.counts.deleted", { count: counts.deleted }), sign: "−" },
    { n: counts.missing, color: "purple", label: t("editor.counts.missing", { count: counts.missing }), sign: "?" },
  ];
  return (
    <HStack gap="1" wrap="wrap">
      {items
        .filter((i) => i.n > 0)
        .map((i) => (
          <Badge key={i.sign} size="xs" colorPalette={i.color} variant="subtle" title={i.label} aria-label={i.label}>
            {i.sign}
            {i.n}
          </Badge>
        ))}
      {errors > 0 && (
        <Badge size="xs" colorPalette="red" variant="solid" title={t("editor.counts.errors", { count: errors })} aria-label={t("editor.counts.errors", { count: errors })}>
          {errors}
        </Badge>
      )}
      {warnings > 0 && (
        <Badge size="xs" colorPalette="orange" variant="outline" title={t("editor.counts.warnings", { count: warnings })} aria-label={t("editor.counts.warnings", { count: warnings })}>
          {warnings}
        </Badge>
      )}
    </HStack>
  );
}

/** One language: selects it on click; the menu (or a right click) offers Remove (SPEC §10.8). */
function Entry({ entry, selected, onRemove }: { entry: LanguageEntry; selected: boolean; onRemove: () => void }) {
  const { t } = useTranslation();
  const selectLanguage = useEditorStore((s) => s.selectLanguage);
  const [menuOpen, setMenuOpen] = useState(false);
  return (
    <HStack
      gap="0"
      rounded="md"
      bg={selected ? "bg.emphasized" : undefined}
      _hover={{ bg: selected ? "bg.emphasized" : "bg.muted" }}
      onContextMenu={(e) => {
        e.preventDefault();
        setMenuOpen(true);
      }}
    >
      <Box
        as="button"
        flex="1"
        minW="0"
        textAlign="left"
        px="2"
        py="1.5"
        onClick={() => void selectLanguage(entry.code)}
        aria-current={selected ? "true" : undefined}
        data-testid={`lang-${entry.code}`}
      >
        <HStack gap="1">
          {entry.primary && (
            <Box color="yellow.fg" title={t("editor.primary")} flexShrink={0}>
              <Star size={12} />
            </Box>
          )}
          <Text fontSize="sm" fontWeight={selected ? "semibold" : undefined} truncate>
            {entry.name} <Text as="span" color="fg.muted">({entry.file})</Text>
          </Text>
        </HStack>
        <Counts entry={entry} />
      </Box>
      <Menu.Root open={menuOpen} onOpenChange={(e) => setMenuOpen(e.open)} positioning={{ placement: "bottom-end" }}>
        <Menu.Trigger asChild>
          <IconButton size="2xs" variant="ghost" aria-label={t("editor.languageMenu", { name: entry.name })}>
            <EllipsisVertical size={14} />
          </IconButton>
        </Menu.Trigger>
        <Portal>
          <Menu.Positioner>
            <Menu.Content>
              <Menu.Item
                value="remove"
                disabled={entry.primary}
                color="fg.error"
                // Open the dialog once the menu has closed, so the click that chose the item does not count as a click outside it.
                onSelect={() => setTimeout(onRemove, 0)}
              >
                {t("editor.removeLanguage")}
              </Menu.Item>
            </Menu.Content>
          </Menu.Positioner>
        </Portal>
      </Menu.Root>
    </HStack>
  );
}

/** The narrow list of languages on the left (SPEC §11.2). */
export function FileList() {
  const { t } = useTranslation();
  const overview = useEditorStore((s) => s.overview);
  const lang = useEditorStore((s) => s.lang);
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState<LanguageEntry | null>(null);
  if (!overview) return null;
  return (
    <Stack w="240px" flexShrink={0} borderRightWidth="1px" gap="0" minH="0">
      <Text px="3" py="1.5" fontSize="xs" fontWeight="semibold" textTransform="uppercase" color="fg.muted" borderBottomWidth="1px">
        {t("editor.languages")}
      </Text>
      <Stack as="nav" gap="0.5" p="1" overflowY="auto" flex="1" aria-label={t("editor.languages")}>
        {overview.languages.map((l) => (
          <Entry key={l.code} entry={l} selected={l.code === lang} onRemove={() => setRemoving(l)} />
        ))}
        {overview.strays.map((s) => (
          <HStack
            key={s.file}
            px="2"
            py="1"
            gap="1"
            color="fg.muted"
            title={s.unknownLanguage ? t("editor.strayUnknown") : t("editor.strayLayout")}
            data-testid="stray"
          >
            <Box color="fg.warning">
              <TriangleAlert size={12} />
            </Box>
            <Text fontSize="sm" truncate>
              {s.file}
            </Text>
          </HStack>
        ))}
      </Stack>
      <Box p="1" borderTopWidth="1px">
        <Button size="sm" variant="ghost" w="full" justifyContent="flex-start" onClick={() => setAdding(true)}>
          <Plus size={14} />
          {t("editor.addLanguage")}
        </Button>
      </Box>
      {adding && <AddLanguageDialog onClose={() => setAdding(false)} />}
      {removing && <RemoveLanguageDialog entry={removing} onClose={() => setRemoving(null)} />}
    </Stack>
  );
}
