import { Button, Checkbox, Code, Field, Input, NativeSelect, RadioGroup, Stack, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type Language, type Layout, type ProjectInfo, type RepoState } from "../../api";
import { FolderTree } from "./FolderTree";
import { Modal } from "./Modal";
import { KeySeparatorChoice } from "./ProjectSetup";

interface DialogProps {
  project: ProjectInfo;
  onClose: () => void;
  onSaved: (s: RepoState) => void;
}

/** Edit a project's name, folder, layout, primary language and key separator (SPEC §8.5). */
export function EditProjectDialog({ project, onClose, onSaved }: DialogProps) {
  const { t } = useTranslation();
  const [name, setName] = useState(project.name);
  const [path, setPath] = useState(project.path);
  const [layout, setLayout] = useState<Layout>(project.layout as Layout);
  const [primary, setPrimary] = useState(project.primary);
  const [literalDots, setLiteralDots] = useState(project.literalDots);
  const [languages, setLanguages] = useState<Language[]>([]);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let live = true;
    api.session
      .projectLanguages(project.id)
      .then((l) => live && setLanguages(l))
      .catch(() => live && setLanguages([]));
    return () => {
      live = false;
    };
  }, [project.id]);

  const save = () => {
    setSaving(true);
    setError("");
    api.session
      .updateProject(project.id, { name, path, layout, primary: primary.trim(), literalDots })
      .then(onSaved)
      .catch((e: unknown) => setError(errorMessage(e)))
      .finally(() => setSaving(false));
  };

  // The current primary stays choosable even if its file is gone.
  const choices = languages.some((l) => l.code === primary) ? languages : [{ code: primary, name: primary }, ...languages];
  return (
    <Modal
      open
      title={t("repo.settingsScreen.editTitle", { project: project.name })}
      onClose={onClose}
      actions={
        <Button colorPalette="blue" loading={saving} disabled={!name.trim() || !path.trim() || !primary.trim()} onClick={save}>
          {t("repo.settingsScreen.save")}
        </Button>
      }
    >
      <Stack gap="4">
        <Field.Root>
          <Field.Label>{t("repo.setup.name")}</Field.Label>
          <Input value={name} onChange={(e) => setName(e.target.value)} />
        </Field.Root>
        <Field.Root>
          <Field.Label>{t("repo.settingsScreen.folder")}</Field.Label>
          <Input fontFamily="mono" value={path} onChange={(e) => setPath(e.target.value)} />
          <Field.HelperText>{t("repo.settingsScreen.folderHelp")}</Field.HelperText>
        </Field.Root>
        <Field.Root>
          <Field.Label>{t("repo.setup.layoutLabel")}</Field.Label>
          <RadioGroup.Root value={layout} onValueChange={(e) => e.value && setLayout(e.value as Layout)} aria-label={t("repo.setup.layoutLabel")}>
            <Stack gap="1">
              {(["flat", "namespaced"] as const).map((l) => (
                <RadioGroup.Item key={l} value={l}>
                  <RadioGroup.ItemHiddenInput />
                  <RadioGroup.ItemIndicator />
                  <RadioGroup.ItemText>{t(`repo.layout.${l}`)}</RadioGroup.ItemText>
                </RadioGroup.Item>
              ))}
            </Stack>
          </RadioGroup.Root>
        </Field.Root>
        <Field.Root>
          <Field.Label>{t("repo.setup.primary")}</Field.Label>
          <NativeSelect.Root size="sm">
            <NativeSelect.Field aria-label={t("repo.setup.primary")} value={primary} onChange={(e) => setPrimary(e.target.value)}>
              {choices.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.name === l.code ? l.code : `${l.name} (${l.code})`}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          {primary !== project.primary && <Field.HelperText>{t("repo.settingsScreen.primaryChangeNote")}</Field.HelperText>}
        </Field.Root>
        <Field.Root>
          <Field.Label>{t("repo.setup.keySeparator")}</Field.Label>
          <KeySeparatorChoice literal={literalDots} onChange={setLiteralDots} />
        </Field.Root>
        {error && <Text color="fg.error">{error}</Text>}
      </Stack>
    </Modal>
  );
}

/** Remove a project, optionally with its snapshot folder (SPEC §8.5). */
export function RemoveProjectDialog({ project, onClose, onSaved }: DialogProps) {
  const { t } = useTranslation();
  const [deleteSnapshots, setDeleteSnapshots] = useState(false);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  return (
    <Modal
      open
      role="alertdialog"
      title={t("repo.settingsScreen.removeTitle", { project: project.name })}
      onClose={onClose}
      actions={
        <Button
          colorPalette="red"
          loading={saving}
          onClick={() => {
            setSaving(true);
            api.session
              .removeProject(project.id, deleteSnapshots)
              .then(onSaved)
              .catch((e: unknown) => setError(errorMessage(e)))
              .finally(() => setSaving(false));
          }}
        >
          {t("repo.settingsScreen.removeConfirm")}
        </Button>
      }
    >
      <Stack gap="3">
        <Text>{t("repo.settingsScreen.removeBody")}</Text>
        <Checkbox.Root checked={deleteSnapshots} onCheckedChange={(e) => setDeleteSnapshots(!!e.checked)}>
          <Checkbox.HiddenInput />
          <Checkbox.Control />
          <Checkbox.Label>{t("repo.settingsScreen.deleteSnapshots", { path: `${project.path}/.openapplocalizer` })}</Checkbox.Label>
        </Checkbox.Root>
        {error && <Text color="fg.error">{error}</Text>}
      </Stack>
    </Modal>
  );
}

/** Point a broken project at its new folder (SPEC §8.6). */
export function RelocateProjectDialog({ project, onClose, onSaved }: DialogProps) {
  const { t } = useTranslation();
  const [path, setPath] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  return (
    <Modal
      open
      size="lg"
      title={t("repo.settingsScreen.relocateTitle", { project: project.name })}
      onClose={onClose}
      actions={
        <Button
          colorPalette="blue"
          loading={saving}
          disabled={!path}
          onClick={() => {
            setSaving(true);
            setError("");
            api.session
              .relocateProject(project.id, path)
              .then(onSaved)
              .catch((e: unknown) => setError(errorMessage(e)))
              .finally(() => setSaving(false));
          }}
        >
          {t("repo.settingsScreen.relocateConfirm")}
        </Button>
      }
    >
      <Stack gap="3">
        <Text>{t("repo.settingsScreen.relocateBody")}</Text>
        <FolderTree selected={path ? [path] : []} onToggle={(p) => setPath(p === path ? "" : p)} />
        {path && <Code alignSelf="flex-start">{path}</Code>}
        {error && <Text color="fg.error">{error}</Text>}
      </Stack>
    </Modal>
  );
}
