import { Badge, Box, Checkbox, HStack, IconButton, Spinner, Stack, Text } from "@chakra-ui/react";
import { ChevronDown, ChevronRight, Folder } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type FolderDir } from "../../api";

interface Props {
  /** The selected folder paths. */
  selected: string[];
  onToggle: (path: string) => void;
}

/** The setup wizard's folder tree of the clone (SPEC §8.3), read one level at a time as folders are expanded. */
export function FolderTree({ selected, onToggle }: Props) {
  const { t } = useTranslation();
  return (
    <Box borderWidth="1px" rounded="md" p="2" maxH="80" overflowY="auto" role="tree" aria-label={t("repo.setup.allFolders")}>
      <Children path="" depth={0} selected={selected} onToggle={onToggle} />
    </Box>
  );
}

function Children({ path, depth, selected, onToggle }: Props & { path: string; depth: number }) {
  const { t } = useTranslation();
  const [dirs, setDirs] = useState<FolderDir[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    api.session
      .folderChildren(path)
      .then((d) => live && setDirs(d))
      .catch((e: unknown) => live && setError(errorMessage(e)));
    return () => {
      live = false;
    };
  }, [path]);
  if (error) return <Text color="fg.error">{error}</Text>;
  if (!dirs)
    return (
      <HStack pl={depth * 5} py="1">
        <Spinner size="xs" />
        <Text fontSize="sm">{t("repo.setup.loadingTree")}</Text>
      </HStack>
    );
  return (
    <Stack gap="0" role="group">
      {dirs.map((d) => (
        <Node key={d.path} dir={d} depth={depth} selected={selected} onToggle={onToggle} />
      ))}
    </Stack>
  );
}

function Node({ dir, depth, selected, onToggle }: Props & { dir: FolderDir; depth: number }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <Box role="treeitem" aria-expanded={dir.hasChildren ? open : undefined}>
      <HStack gap="1" pl={depth * 5} py="0.5">
        <Box w="6">
          {dir.hasChildren && (
            <IconButton size="2xs" variant="ghost" aria-label={dir.name} onClick={() => setOpen(!open)}>
              {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            </IconButton>
          )}
        </Box>
        <Checkbox.Root size="sm" checked={selected.includes(dir.path)} onCheckedChange={() => onToggle(dir.path)}>
          <Checkbox.HiddenInput />
          <Checkbox.Control />
          <Checkbox.Label>
            <HStack gap="1">
              <Folder size={14} />
              <Text>{dir.name}</Text>
              {dir.suggested && (
                <Badge size="sm" colorPalette="green">
                  {t("repo.setup.suggested")}
                </Badge>
              )}
            </HStack>
          </Checkbox.Label>
        </Checkbox.Root>
      </HStack>
      {open && <Children path={dir.path} depth={depth + 1} selected={selected} onToggle={onToggle} />}
    </Box>
  );
}
