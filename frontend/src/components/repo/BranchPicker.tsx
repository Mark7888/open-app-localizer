import { Badge, Box, Button, Field, HStack, Input, Popover, Portal, Separator, Spinner, Stack, Text } from "@chakra-ui/react";
import { Check, ChevronDown, GitBranch, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type Branch, type Change } from "../../api";
import { useRepoStore } from "../../stores/repoStore";
import { ConfirmDialog } from "../ConfirmDialog";
import { filterBranches } from "./filterBranches";
import { LossList } from "./LossList";

/**
 * The branch picker in the top bar (SPEC §7.2): local and remote branches in
 * one list, switching (with a confirmation listing what is lost when the
 * working tree has changes), and creating a branch from the current HEAD.
 */
export function BranchPicker() {
  const { t } = useTranslation();
  const current = useRepoStore((s) => s.state?.branch ?? "");
  const busy = useRepoStore((s) => s.busy);
  const setBusy = useRepoStore((s) => s.setBusy);
  const setState = useRepoStore((s) => s.setState);
  const setError = useRepoStore((s) => s.setError);
  const [open, setOpen] = useState(false);
  const [branches, setBranches] = useState<Branch[] | null>(null);
  const [query, setQuery] = useState("");
  const [newName, setNewName] = useState("");
  const [createError, setCreateError] = useState("");
  const [pending, setPending] = useState<{ name: string; changes: Change[] } | null>(null);

  const load = () => {
    setBranches(null);
    api.session
      .branches()
      .then(setBranches)
      .catch((e: unknown) => {
        setBranches([]);
        setError(e);
      });
  };

  const switchTo = async (name: string, discard: boolean) => {
    setOpen(false);
    setBusy("branch");
    try {
      const r = await api.session.switchBranch(name, discard);
      if (r.switched) {
        setState(r.state);
        setPending(null);
      } else {
        setPending({ name, changes: r.changes });
      }
    } catch (e) {
      setPending(null);
      setError(e);
    } finally {
      setBusy("");
    }
  };

  const create = async () => {
    setBusy("branch");
    setCreateError("");
    try {
      setState(await api.session.createBranch(newName.trim()));
      setNewName("");
      setOpen(false);
    } catch (e) {
      setCreateError(errorMessage(e));
    } finally {
      setBusy("");
    }
  };

  const shown = filterBranches(branches ?? [], query);
  return (
    <>
      <Popover.Root
        open={open}
        onOpenChange={(e) => {
          setOpen(e.open);
          if (e.open) {
            setQuery("");
            setCreateError("");
            load();
          }
        }}
        positioning={{ placement: "bottom-start" }}
      >
        <Popover.Trigger asChild>
          <Button size="sm" variant="outline" disabled={busy !== ""} aria-label={t("repo.branch.label")} title={t("repo.branch.label")}>
            {busy === "branch" ? <Spinner size="xs" /> : <GitBranch size={14} />}
            <Text maxW="48" truncate>
              {current || t("repo.branch.detached")}
            </Text>
            <ChevronDown size={14} />
          </Button>
        </Popover.Trigger>
        <Portal>
          <Popover.Positioner>
            <Popover.Content w="sm">
              <Popover.Body p="3">
                <Stack gap="2">
                  <Input
                    size="sm"
                    autoFocus
                    value={query}
                    aria-label={t("repo.branch.search")}
                    placeholder={t("repo.branch.search")}
                    onChange={(e) => setQuery(e.target.value)}
                  />
                  <Box maxH="64" overflowY="auto" data-testid="branch-list">
                    {branches === null && <Spinner size="sm" />}
                    {branches !== null && shown.length === 0 && (
                      <Text fontSize="sm" color="fg.muted">
                        {t("repo.branch.none")}
                      </Text>
                    )}
                    {shown.map((b) => (
                      <Button
                        key={b.name}
                        variant="ghost"
                        size="sm"
                        w="full"
                        justifyContent="flex-start"
                        disabled={b.current}
                        onClick={() => void switchTo(b.name, false)}
                      >
                        <Box w="4">{b.current && <Check size={14} />}</Box>
                        <Text truncate>{b.name}</Text>
                        {!b.local && <Badge size="sm">{t("repo.branch.remoteOnly")}</Badge>}
                        {!b.remote && <Badge size="sm" colorPalette="purple">{t("repo.branch.localOnly")}</Badge>}
                      </Button>
                    ))}
                  </Box>
                  <Separator />
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (newName.trim()) void create();
                    }}
                  >
                    <Field.Root invalid={!!createError}>
                      <Field.Label fontSize="sm">{t("repo.branch.createFrom", { branch: current || "HEAD" })}</Field.Label>
                      <HStack w="full">
                        <Input
                          size="sm"
                          value={newName}
                          aria-label={t("repo.branch.newName")}
                          placeholder={t("repo.branch.newName")}
                          onChange={(e) => setNewName(e.target.value)}
                        />
                        <Button size="sm" type="submit" disabled={!newName.trim()}>
                          <Plus size={14} />
                          {t("repo.branch.create")}
                        </Button>
                      </HStack>
                      {createError && <Field.ErrorText>{createError}</Field.ErrorText>}
                    </Field.Root>
                  </form>
                </Stack>
              </Popover.Body>
            </Popover.Content>
          </Popover.Positioner>
        </Portal>
      </Popover.Root>
      <ConfirmDialog
        open={pending !== null}
        title={t("repo.branch.switchTitle", { branch: pending?.name ?? "" })}
        body={
          <Stack gap="3">
            <Text>{t("repo.branch.switchBody")}</Text>
            <LossList changes={pending?.changes ?? []} />
          </Stack>
        }
        confirmLabel={t("repo.branch.switchConfirm")}
        loading={busy === "branch"}
        onCancel={() => setPending(null)}
        onConfirm={() => pending && void switchTo(pending.name, true)}
      />
    </>
  );
}
