import { Button, Dialog, Portal } from "@chakra-ui/react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

interface Props {
  open: boolean;
  title: string;
  children: ReactNode;
  /** The buttons; a Cancel/Close button is added before them. */
  actions?: ReactNode;
  closeLabel?: string;
  onClose: () => void;
  size?: "sm" | "md" | "lg" | "xl";
  role?: "dialog" | "alertdialog";
}

/** A dialog with a title, a body and a row of actions. */
export function Modal({ open, title, children, actions, closeLabel, onClose, size = "md", role = "dialog" }: Props) {
  const { t } = useTranslation();
  return (
    <Dialog.Root open={open} onOpenChange={(e) => !e.open && onClose()} role={role} size={size} scrollBehavior="inside">
      <Portal>
        <Dialog.Backdrop />
        <Dialog.Positioner>
          <Dialog.Content>
            <Dialog.Header>
              <Dialog.Title>{title}</Dialog.Title>
            </Dialog.Header>
            <Dialog.Body>{children}</Dialog.Body>
            <Dialog.Footer>
              <Button variant="outline" onClick={onClose}>
                {closeLabel ?? t("app.cancel")}
              </Button>
              {actions}
            </Dialog.Footer>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog.Root>
  );
}
