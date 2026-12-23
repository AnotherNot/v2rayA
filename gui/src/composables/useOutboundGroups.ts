// Creating and deleting outbound groups, shared by the group menu and
// the proxies page: a prompt for the name, a confirmation before the
// delete, the store's list refreshed from the backend's answer.
import { useI18n } from "vue-i18n";
import { deleteOutbound, getOutbounds, getRoutingA, postOutbound } from "@/api";
import { watchConnected } from "@/api/connect";
import { errorText } from "@/api/errors";
import {
  isReservedOutboundName,
  isValidOutboundName,
  OUTBOUND_NAME_MAX_LENGTH,
} from "@/lib/outboundName";
import { outboundReferences } from "@/dialogs/settings/routingA/rules";
import { useAppStore } from "@/stores/app";
import { useConfirm } from "./useConfirm";
import { usePrompt } from "./useConfirm";
import { useNotify } from "./useNotify";

export interface OutboundGroups {
  add(): Promise<boolean>;
  remove(outbound: string): Promise<boolean>;
}

export function useOutboundGroups(): OutboundGroups {
  const { t } = useI18n();
  const store = useAppStore();
  const notify = useNotify();
  const prompt = usePrompt();
  const confirm = useConfirm();

  /** add asks for a name and creates the group; resolves true when one was created. */
  async function add(): Promise<boolean> {
    const validate = (value: string) => {
      const name = value.trim();
      if (!name) return t("outbound.nameRequired");
      if (!isValidOutboundName(name)) return t("outbound.nameInvalid");
      if (isReservedOutboundName(name)) return t("outbound.nameReserved");
      if (
        store.outbounds.some(
          (outbound) => outbound.toLowerCase() === name.toLowerCase(),
        )
      )
        return t("outbound.nameDuplicate");
      return true;
    };
    const entered = await prompt({
      message: t("outbound.addMessage"),
      input: { maxlength: OUTBOUND_NAME_MAX_LENGTH, validate },
    });
    if (entered === null) return false;
    const outbound = entered.trim();
    const control = new AbortController();
    try {
      const res = await watchConnected(
        postOutbound({ outbound }, { signal: control.signal }),
        () => control.abort(),
      );
      if (res) {
        notify.success(t("outbound.added"));
        store.setOutbounds((res as { outbounds: unknown }).outbounds);
      } else {
        store.setOutbounds((await getOutbounds()).outbounds);
      }
      return true;
    } catch (err) {
      notify.warning(t("outbound.addFailed", { message: errorText(err) }));
      return false;
    }
  }

  /** remove confirms and deletes the group; resolves true when it was deleted. */
  async function remove(outbound: string): Promise<boolean> {
    let usage: string[] = [];
    try {
      const res = await getRoutingA();
      usage = outboundReferences(res.routingA)
        .filter((reference) => reference.outbound === outbound)
        .map((reference) => reference.text);
    } catch {
      // The backend still rejects deleting a group used by RoutingA, so an
      // unreadable rules endpoint must not trap the group here.
    }
    if (usage.length) {
      notify.warning(
        t("outbound.deleteUsedInRoutingA", {
          group: outbound,
          rules: usage.join("; "),
        }),
        { timeout: 8000 },
      );
      return false;
    }
    const ok = await confirm({
      message: t("outbound.deleteMessage", { outboundName: outbound }),
      confirmText: t("operations.delete"),
      destructive: true,
    });
    if (!ok) return false;
    try {
      const res = (await deleteOutbound({ outbound })) as {
        outbounds: unknown;
      };
      notify.success(t("outbound.deleted"));
      store.setOutbounds(res.outbounds);
      return true;
    } catch (err) {
      notify.warning(
        t("outbound.deleteFailed", {
          group: outbound,
          message: errorText(err),
        }),
      );
      return false;
    }
  }

  return { add, remove };
}
