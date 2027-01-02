import Apple from "@lobehub/icons/es/Apple/components/Mono";
import Windows from "@lobehub/icons/es/Microsoft/components/Mono";
import { Laptop, Monitor, Server } from "lucide-react";
import { TooltipContent, TooltipRoot, TooltipTrigger } from "@/components/ui/tooltip";
import type { AgentMachine } from "@/lib/types";
import { cn } from "@/lib/utils";

// 小尺寸角标用单色轮廓，留白处透出当前行的背景。
function linuxMark(name: string, path: string) {
  return {
    name,
    icon: (
      <svg
        aria-hidden
        className="size-full"
        viewBox="0 0 24 24"
        fill="currentColor"
        fillRule="evenodd"
      >
        <path d={path} />
      </svg>
    ),
  };
}

const macOS = { name: "macOS", icon: <Apple aria-hidden className="size-full" /> };
const windows = { name: "Windows", icon: <Windows aria-hidden className="size-full" /> };
const linux = linuxMark(
  "Linux",
  "M12 0C6 0 8 6 6 9S2 15 3 17L1 21L8 23L10 22H14L16 23L23 21L21 17C22 15 20 12 18 9S18 0 12 0ZM9 5a1 1 0 1 0 2 0a1 1 0 1 0-2 0M13 5a1 1 0 1 0 2 0a1 1 0 1 0-2 0M9 8L12 6L15 8L12 10ZM9 10L12 12L15 10Q20 17 15 20H9Q4 17 9 10Z",
);
const distributions = new Map([
  [
    "ubuntu",
    linuxMark(
      "Ubuntu",
      "M18 0a3 3 0 1 0 0 6a3 3 0 1 0 0-6M18 18a3 3 0 1 0 0 6a3 3 0 1 0 0-6M3 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6M4 7Q7 1 13 2L12 6Q9 6 7 10ZM4 17Q7 23 13 22L12 18Q9 18 7 14ZM17 8L21 7Q24 12 21 17L17 16Q20 12 17 8Z",
    ),
  ],
  [
    "debian",
    linuxMark(
      "Debian",
      "M13 24C-3 20-1 0 13 0C26 0 26 18 14 18C5 18 6 6 14 7C9 8 9 15 14 15C21 15 21 4 13 4C2 4 3 20 13 24Z",
    ),
  ],
  [
    "fedora",
    linuxMark(
      "Fedora",
      "M1 12a11 11 0 1 1 11 11H1ZM18 4H16Q11 4 11 9V11H9a4.5 4.5 0 1 0 4.5 4.5V13.5H17V11H13.5V9Q13.5 6.5 16 6.5H18ZM11 13.5H9a2 2 0 1 0 2 2Z",
    ),
  ],
  [
    "rhel",
    linuxMark(
      "RHEL",
      "M5 10L8 3Q9 1 12 3L17 4L20 13Q11 14 5 10ZM4 12Q10 16 20 15L20 13Q27 17 22 20C16 24-5 16 1 12Q2 11 4 11Z",
    ),
  ],
  [
    "centos",
    linuxMark(
      "CentOS",
      "M8 1H16V6L12 10L8 6ZM23 8V16H18L14 12L18 8ZM16 23H8V18L12 14L16 18ZM1 16V8H6L10 12L6 16ZM2 6L6 2V6ZM18 2L22 6H18ZM22 18L18 22V18ZM6 22L2 18H6Z",
    ),
  ],
  [
    "rocky",
    linuxMark(
      "Rocky Linux",
      "M3 18A11 11 0 1 1 22 16L15 9L10 14L8 13ZM5 20L8 17L10 18L15 13L21 19A11 11 0 0 1 5 20Z",
    ),
  ],
  [
    "almalinux",
    linuxMark(
      "AlmaLinux",
      "M10 10Q0 1 10 0Q16 1 10 10M14 10Q19-2 23 6Q24 12 14 10M15 14Q28 13 22 21Q16 24 15 14M11 16Q17 27 7 23Q2 19 11 16M8 13Q-1 22 0 11Q2 6 8 13",
    ),
  ],
  ["arch", linuxMark("Arch Linux", "M12 0L23 23L15 19C16 11 8 11 9 19L1 23L8 9L12 11L9 7Z")],
  ["manjaro", linuxMark("Manjaro", "M1 1H15V7H7V23H1ZM9 9H15V23H9ZM17 1H23V23H17Z")],
  [
    "opensuse",
    linuxMark(
      "openSUSE",
      "M1 14C1 3 15 4 19 3L24 12L18 11L23 14Q18 18 12 13C8 6 1 12 4 17C6 20 11 17 8 15L6 16C3 12 10 10 11 15C13 22 1 23 1 14ZM15 8a2 2 0 1 0 4 0a2 2 0 1 0-4 0",
    ),
  ],
  [
    "alpine",
    linuxMark(
      "Alpine Linux",
      "M12 0L23 6V18L12 24L1 18V6ZM2 16H6L11 10L13 12L9 16H13L16 13L19 16H22L16 9L15 10L11 6Z",
    ),
  ],
  [
    "linuxmint",
    linuxMark(
      "Linux Mint",
      "M0 2H15Q23 2 23 10V15Q23 22 15 22H10Q3 22 3 15V6ZM6 6V15Q6 19 10 19H16Q20 19 20 15V11Q20 6 15 8Q13 7 10 8V15H12V10H14V15H16V10H18V15Q18 17 16 17H10Q8 17 8 15V6Z",
    ),
  ],
]);

function systemMark(machine?: AgentMachine) {
  switch (machine?.os) {
    case "darwin":
      return macOS;
    case "windows":
      return windows;
    case "linux":
      return distributions.get(machine.distro ?? "") ?? linux;
  }
}

export function systemName(machine: AgentMachine) {
  return systemMark(machine)?.name ?? "";
}

export function MachineIcon({ machine }: { machine?: AgentMachine }) {
  const Icon = /book|laptop|notebook/i.test(machine?.name ?? "")
    ? Laptop
    : machine?.os === "linux" || /server/i.test(machine?.name ?? "")
      ? Server
      : Monitor;
  const mark = systemMark(machine);
  return (
    <span className="relative flex h-5.5 w-6 shrink-0 items-center justify-center">
      {/* 在轮廓上给两个角标留白，透出选中或悬停时的真实底色。 */}
      <span
        className={
          machine && "mask-[radial-gradient(circle_at_85%_85%,transparent_4px,black_4.5px)]"
        }
      >
        <Icon
          aria-hidden
          className={cn(
            "size-5",
            mark && "mask-[radial-gradient(circle_at_85%_10%,transparent_6px,black_6.5px)]",
          )}
        />
      </span>
      {machine && (
        <span
          aria-hidden
          className={cn(
            "absolute right-0.5 bottom-px size-1.5 rounded-full",
            machine.online ? "bg-positive" : "bg-muted-foreground",
          )}
        />
      )}
      {mark && (
        <TooltipRoot>
          <TooltipTrigger
            render={<span role="img" aria-label={mark.name} />}
            className="absolute -top-0.5 right-0 size-2.5"
          >
            {mark.icon}
          </TooltipTrigger>
          <TooltipContent>{mark.name}</TooltipContent>
        </TooltipRoot>
      )}
    </span>
  );
}
