"use client";

import { PermissionGuard } from "@/components/permission-guard";
import { MemoryWorkspace } from "@/components/memory/memory-workspace";

export default function MemoryPage() {
  return (
    <PermissionGuard>
      <MemoryWorkspace />
    </PermissionGuard>
  );
}
