import { IconButton } from "@chakra-ui/react";
import { Monitor, Moon, Sun } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { Theme } from "../api";
import { useAppStore } from "../stores/appStore";
import { nextTheme } from "../theme";

const icons: Record<Theme, typeof Sun> = { system: Monitor, light: Sun, dark: Moon };

/** The toolbar button that cycles System → Light → Dark (SPEC §19). */
export function ThemeToggle() {
  const { t } = useTranslation();
  const theme = (useAppStore((s) => s.settings?.theme) ?? "system") as Theme;
  const save = useAppStore((s) => s.saveSettings);
  const Icon = icons[theme];
  const label = t("theme.toggle", { theme: t(`theme.${theme}`) });
  return (
    <IconButton aria-label={label} title={label} variant="ghost" size="sm" onClick={() => void save({ theme: nextTheme(theme) })}>
      <Icon size={18} />
    </IconButton>
  );
}
