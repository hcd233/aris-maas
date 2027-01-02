import { Laptop, Monitor, Server } from "lucide-react";
import { TooltipContent, TooltipRoot, TooltipTrigger } from "@/components/ui/tooltip";
import type { AgentMachine } from "@/lib/types";

const distributions = new Map([
  ["ubuntu", "Ubuntu"],
  ["debian", "Debian"],
  ["fedora", "Fedora"],
  ["rhel", "RHEL"],
  ["centos", "CentOS"],
  ["rocky", "Rocky Linux"],
  ["almalinux", "AlmaLinux"],
  ["arch", "Arch Linux"],
  ["manjaro", "Manjaro"],
  ["opensuse", "openSUSE"],
  ["alpine", "Alpine Linux"],
  ["linuxmint", "Linux Mint"],
]);

export function systemName(machine: AgentMachine) {
  switch (machine.os) {
    case "darwin":
      return "macOS";
    case "windows":
      return "Windows";
    case "linux":
      return distributions.get(machine.distro ?? "") ?? "Linux";
    default:
      return "";
  }
}

export function MachineIcon({ machine }: { machine?: AgentMachine }) {
  const Icon = /book|laptop|notebook/i.test(machine?.name ?? "")
    ? Laptop
    : machine?.os === "linux" || /server/i.test(machine?.name ?? "")
      ? Server
      : Monitor;
  const name = machine && systemName(machine);
  const mark = name === "Linux Mint" ? "Mint" : name?.slice(0, 3);
  return (
    <span className="relative inline-flex h-5 w-6 shrink-0 items-end">
      <Icon aria-hidden className="size-4" />
      {name && (
        <TooltipRoot>
          <TooltipTrigger
            render={<span role="img" aria-label={name} />}
            className="absolute -top-0.5 -right-0.5 rounded-sm bg-foreground px-0.5 text-[8px] leading-[11px] font-semibold text-background"
          >
            {mark}
          </TooltipTrigger>
          <TooltipContent>{name}</TooltipContent>
        </TooltipRoot>
      )}
    </span>
  );
}
